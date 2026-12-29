// Copyright 2026 sigma
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package builders

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/background/build/runtime"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	repobuilder "github.com/go-sigma/sigma/pkg/dal/repository/builder"
	repobuildermocks "github.com/go-sigma/sigma/pkg/dal/repository/builder/mocks"
	repocoderepomocks "github.com/go-sigma/sigma/pkg/dal/repository/coderepo/mocks"
	reporegistry "github.com/go-sigma/sigma/pkg/dal/repository/registry"
	reporegistrymocks "github.com/go-sigma/sigma/pkg/dal/repository/registry/mocks"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	credentialmocks "github.com/go-sigma/sigma/pkg/service/credential/mocks"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/compress"
	"github.com/go-sigma/sigma/pkg/utils/ptr"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestCreateBuilderValidator(t *testing.T) {
	dockerfile := base64.StdEncoding.EncodeToString([]byte("FROM scratch"))

	require.NoError(t, createBuilderValidator(api.CreateBuilderRequest{
		Source:     enums.BuilderSourceDockerfile,
		Dockerfile: &dockerfile,
	}))
	require.Error(t, createBuilderValidator(api.CreateBuilderRequest{
		Source: enums.BuilderSourceDockerfile,
	}))
	require.Error(t, createBuilderValidator(api.CreateBuilderRequest{}))
}

func TestCompressDockerfile(t *testing.T) {
	data := base64.StdEncoding.EncodeToString([]byte("FROM scratch"))
	compressed, err := compressDockerfile(&data)
	require.NoError(t, err)

	got, err := compress.Decompress(compressed)
	require.NoError(t, err)
	require.Equal(t, "FROM scratch", got)

	_, err = compressDockerfile(new("invalid base64"))
	require.Error(t, err)

	compressed, err = compressDockerfile(nil)
	require.NoError(t, err)
	require.Nil(t, compressed)
}

// cachedRepositoryRepository is a repository implementation that records the cache invalidations so
// the builder service can be tested without a cache backend.
type cachedRepositoryRepository struct {
	reporegistry.Repository
	invalidated []*models.Repository
}

func (c *cachedRepositoryRepository) InvalidateRepository(_ context.Context, repositoryObj *models.Repository) error {
	c.invalidated = append(c.invalidated, repositoryObj)
	return nil
}

func (c *cachedRepositoryRepository) InvalidateRepositoryID(_ context.Context, _ string) error {
	return nil
}

func TestInvalidateRepositoryCache(t *testing.T) {
	repositoryObj := &models.Repository{ID: "repository-1", Name: "library/test"}
	cached := &cachedRepositoryRepository{}

	(&service{RepoRegistry: cached}).invalidateRepositoryCache(t.Context(), repositoryObj)
	require.Equal(t, []*models.Repository{repositoryObj}, cached.invalidated)

	// A repository implementation without cache support is skipped instead of panicking.
	(&service{RepoRegistry: struct {
		reporegistry.Repository
	}{}}).invalidateRepositoryCache(t.Context(), repositoryObj)

	// A nil repository cannot be invalidated and is ignored.
	(&service{}).invalidateRepositoryCache(t.Context(), nil)
}

func TestRunnerLogReaderForInactiveRunner(t *testing.T) {
	reader, compressed, err := (&service{}).RunnerLogReader(
		t.Context(), "builder-1", "runner-1", enums.BuildStatusPending,
	)
	require.NoError(t, err)
	require.False(t, compressed)
	data, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.Empty(t, data)
}

func TestRunnerLogReaderForActiveRunnerWithoutRuntime(t *testing.T) {
	previous := runtime.Driver
	runtime.Driver = nil
	t.Cleanup(func() { runtime.Driver = previous })

	reader, compressed, err := (&service{}).RunnerLogReader(
		t.Context(), "builder-1", "runner-1", enums.BuildStatusBuilding,
	)
	require.NoError(t, err)
	require.False(t, compressed)
	data, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.Contains(t, string(data), "live build log is unavailable")
}

// visibleRunnerProducer asserts that the runner row is committed before its build is enqueued: the
// builder daemon consumes the message immediately and cannot update a row it does not see.
type visibleRunnerProducer struct {
	t         *testing.T
	runnerIDs []string
	err       error
}

func (p *visibleRunnerProducer) Produce(_ context.Context, topic enums.Daemon, payload any) error {
	p.t.Helper()

	require.Equal(p.t, enums.DaemonBuilder, topic)
	builderPayload, ok := payload.(api.DaemonBuilderPayload)
	require.True(p.t, ok)
	require.Equal(p.t, enums.DaemonBuilderActionStart, builderPayload.Action)

	runnerObj, err := query.Q.BuilderRunner.WithContext(context.Background()).
		Where(query.Q.BuilderRunner.ID.Eq(ulid.ID(builderPayload.RunnerID))).First()
	require.NoError(p.t, err, "the runner row must be committed before the build is enqueued")
	require.Equal(p.t, enums.BuildStatusPending, runnerObj.Status)

	p.runnerIDs = append(p.runnerIDs, builderPayload.RunnerID)
	return p.err
}

func TestRunRunnerEnqueuesAfterTheRunnerIsCommitted(t *testing.T) {
	require.NotNil(t, testkit.InitRepository(t))

	ctx := t.Context()
	builderObj := &models.Builder{
		ID:           ulid.NewString(),
		RepositoryID: ulid.NewString(),
		Source:       enums.BuilderSourceDockerfile,
	}
	require.NoError(t, query.Q.Builder.WithContext(ctx).Create(builderObj))

	producer := &visibleRunnerProducer{t: t}
	runnerID, err := (&service{
		RepoBuilder: repobuilder.NewBuilder(),
		Producer:    producer,
	}).RunRunner(ctx, "", api.PostRunnerRun{
		RepositoryID: string(builderObj.RepositoryID),
		BuilderID:    string(builderObj.ID),
		RawTag:       "v1",
	})

	require.NoError(t, err)
	require.Equal(t, []string{runnerID}, producer.runnerIDs)
}

func TestRunRunnerFailsTheRunnerWhenEnqueueFails(t *testing.T) {
	require.NotNil(t, testkit.InitRepository(t))

	ctx := t.Context()
	builderObj := &models.Builder{
		ID:           ulid.NewString(),
		RepositoryID: ulid.NewString(),
		Source:       enums.BuilderSourceDockerfile,
	}
	require.NoError(t, query.Q.Builder.WithContext(ctx).Create(builderObj))

	repoBuilder := repobuilder.NewBuilder()
	producer := &visibleRunnerProducer{t: t, err: errors.New("queue is full")}
	_, err := (&service{
		RepoBuilder: repoBuilder,
		Producer:    producer,
	}).RunRunner(ctx, "", api.PostRunnerRun{
		RepositoryID: string(builderObj.RepositoryID),
		BuilderID:    string(builderObj.ID),
		RawTag:       "v1",
	})

	require.Error(t, err)
	require.Len(t, producer.runnerIDs, 1)
	runnerObj, getErr := repoBuilder.GetRunner(ctx, producer.runnerIDs[0])
	require.NoError(t, getErr)
	require.Equal(t, enums.BuildStatusFailed, runnerObj.Status)
	require.Contains(t, ptr.To(runnerObj.StatusMessage), "Enqueue build failed")
	require.NotNil(t, runnerObj.EndedAt)
}

func TestRunRunnerResolvesTagAtCreation(t *testing.T) {
	require.NotNil(t, testkit.InitRepository(t))

	ctx := t.Context()
	builderObj := &models.Builder{
		ID:           ulid.NewString(),
		RepositoryID: ulid.NewString(),
		Source:       enums.BuilderSourceDockerfile,
	}
	require.NoError(t, query.Q.Builder.WithContext(ctx).Create(builderObj))

	producer := &visibleRunnerProducer{t: t}
	rawTag := "nightly-{{ .ScmBranch }}-{{ now | unixEpoch }}"
	branch := "main"
	runnerID, err := (&service{
		RepoBuilder: repobuilder.NewBuilder(),
		Producer:    producer,
	}).RunRunner(ctx, "", api.PostRunnerRun{
		RepositoryID: string(builderObj.RepositoryID),
		BuilderID:    string(builderObj.ID),
		RawTag:       rawTag,
		ScmBranch:    &branch,
	})
	require.NoError(t, err)

	runnerObj, err := repobuilder.NewBuilder().GetRunner(ctx, runnerID)
	require.NoError(t, err)
	require.Equal(t, rawTag, runnerObj.RawTag)
	require.NotNil(t, runnerObj.Tag)
	require.Regexp(t, `^nightly-main-\d+$`, *runnerObj.Tag)
}

func TestRunRunnerRejectsInvalidTag(t *testing.T) {
	require.NotNil(t, testkit.InitRepository(t))

	ctx := t.Context()
	builderObj := &models.Builder{
		ID:           ulid.NewString(),
		RepositoryID: ulid.NewString(),
		Source:       enums.BuilderSourceDockerfile,
	}
	require.NoError(t, query.Q.Builder.WithContext(ctx).Create(builderObj))

	producer := &visibleRunnerProducer{t: t}
	_, err := (&service{
		RepoBuilder: repobuilder.NewBuilder(),
		Producer:    producer,
	}).RunRunner(ctx, "", api.PostRunnerRun{
		RepositoryID: string(builderObj.RepositoryID),
		BuilderID:    string(builderObj.ID),
		RawTag:       "bad/tag",
	})
	require.Error(t, err)
	require.Empty(t, producer.runnerIDs)
}

func TestStopRunnerMissingBuilderReturnsNotFound(t *testing.T) {
	require.NotNil(t, testkit.InitRepository(t))

	err := (&service{RepoBuilder: repobuilder.NewBuilder()}).StopRunner(t.Context(), api.GetRunnerStop{
		RepositoryID: ulid.NewString().String(),
		BuilderID:    ulid.NewString().String(),
		RunnerID:     ulid.NewString().String(),
	})
	require.Error(t, err)
	code, ok := errcode.AsType[errcode.ErrCode](err)
	require.True(t, ok)
	require.Equal(t, errcode.HTTPErrCodeNotFound.Code, code.Code)
}

func TestResolveRepositoryRejectsOtherNamespace(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoRegistry := reporegistrymocks.NewMockRepository(ctrl)
	repoRegistry.EXPECT().Get(gomock.Any(), "repo-1").Return(&models.Repository{ID: "repo-1", NamespaceID: "ns-other"}, nil)

	_, err := (&service{RepoRegistry: repoRegistry}).ResolveRepository(t.Context(), "ns-1", "repo-1")
	require.Error(t, err)
	code, ok := errcode.AsType[errcode.ErrCode](err)
	require.True(t, ok)
	require.Equal(t, errcode.HTTPErrCodeNotFound.Code, code.Code)
}

func TestUpdateBuilderRejectsOtherRepositoryBuilder(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoBuilder := repobuildermocks.NewMockBuilder(ctrl)
	repoBuilder.EXPECT().GetByRepositoryID(gomock.Any(), "repo-1").Return(&models.Builder{ID: "builder-other"}, nil)

	err := (&service{RepoBuilder: repoBuilder}).UpdateBuilder(t.Context(), "user-1", "builder-1", api.UpdateBuilderRequest{
		NamespaceID:  "ns-1",
		RepositoryID: "repo-1",
	})
	require.Error(t, err)
	code, ok := errcode.AsType[errcode.ErrCode](err)
	require.True(t, ok)
	require.Equal(t, errcode.HTTPErrCodeNotFound.Code, code.Code)
}

func TestStopRunnerRejectsOtherBuilderRunner(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoBuilder := repobuildermocks.NewMockBuilder(ctrl)
	repoBuilder.EXPECT().GetByRepositoryID(gomock.Any(), "repo-1").Return(&models.Builder{ID: "builder-1"}, nil)
	repoBuilder.EXPECT().GetRunner(gomock.Any(), "runner-1").Return(&models.BuilderRunner{
		ID:        "runner-1",
		BuilderID: "builder-other",
		Status:    enums.BuildStatusBuilding,
	}, nil)

	err := (&service{RepoBuilder: repoBuilder}).StopRunner(t.Context(), api.GetRunnerStop{
		NamespaceID:  "ns-1",
		RepositoryID: "repo-1",
		BuilderID:    "builder-1",
		RunnerID:     "runner-1",
	})
	require.Error(t, err)
	code, ok := errcode.AsType[errcode.ErrCode](err)
	require.True(t, ok)
	require.Equal(t, errcode.HTTPErrCodeNotFound.Code, code.Code)
}

func TestRerunRunnerRejectsOtherBuilderRunner(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoBuilder := repobuildermocks.NewMockBuilder(ctrl)
	repoBuilder.EXPECT().GetByRepositoryID(gomock.Any(), "repo-1").Return(&models.Builder{ID: "builder-1"}, nil)
	repoBuilder.EXPECT().GetRunner(gomock.Any(), "runner-1").Return(&models.BuilderRunner{
		ID:        "runner-1",
		BuilderID: "builder-other",
		Status:    enums.BuildStatusSuccess,
	}, nil)

	_, err := (&service{RepoBuilder: repoBuilder}).RerunRunner(t.Context(), "user-1", api.GetRunnerStop{
		NamespaceID:  "ns-1",
		RepositoryID: "repo-1",
		BuilderID:    "builder-1",
		RunnerID:     "runner-1",
	})
	require.Error(t, err)
	code, ok := errcode.AsType[errcode.ErrCode](err)
	require.True(t, ok)
	require.Equal(t, errcode.HTTPErrCodeNotFound.Code, code.Code)
}

func TestSealBuilderCredentialFields(t *testing.T) {
	ctrl := gomock.NewController(t)
	credSvc := credentialmocks.NewMockCredentialService(ctrl)
	credSvc.EXPECT().Seal("plain-token").Return("sealed-token", nil)
	credSvc.EXPECT().Seal("plain-ssh-key").Return("sealed-ssh-key", nil)
	credSvc.EXPECT().Seal("plain-password").Return("sealed-password", nil)

	builderObj := &models.Builder{
		ScmToken:    new("plain-token"),
		ScmSshKey:   new("plain-ssh-key"),
		ScmPassword: new("plain-password"),
	}
	require.NoError(t, (&service{SvcCredential: credSvc}).sealBuilderCredentialFields(builderObj))
	require.Equal(t, "sealed-token", ptr.To(builderObj.ScmToken))
	require.Equal(t, "sealed-ssh-key", ptr.To(builderObj.ScmSshKey))
	require.Equal(t, "sealed-password", ptr.To(builderObj.ScmPassword))

	empty := &models.Builder{ScmToken: nil, ScmPassword: new("")}
	require.NoError(t, (&service{SvcCredential: credSvc}).sealBuilderCredentialFields(empty))
	require.Nil(t, empty.ScmToken)
	require.NotNil(t, empty.ScmPassword)
	require.Empty(t, *empty.ScmPassword)

	credSvc.EXPECT().Seal("boom").Return("", errors.New("seal failed"))
	_, err := (&service{SvcCredential: credSvc}).sealBuilderCredential("scm token", new("boom"))
	require.Error(t, err)
	code, ok := errcode.AsType[errcode.ErrCode](err)
	require.True(t, ok)
	require.Equal(t, errcode.HTTPErrCodeInternalError.Code, code.Code)
}

func TestCreateBuilderSealsScmCredentials(t *testing.T) {
	require.NotNil(t, testkit.InitRepository(t))
	ctx := t.Context()

	ctrl := gomock.NewController(t)
	repoRegistry := reporegistrymocks.NewMockRepository(ctrl)
	credSvc := credentialmocks.NewMockCredentialService(ctrl)

	userID := ulid.NewString().String()
	namespaceID := ulid.NewString().String()
	repositoryID := ulid.NewString().String()
	repositoryObj := &models.Repository{ID: ulid.ID(repositoryID), NamespaceID: ulid.ID(namespaceID), Name: "library/test"}
	repoRegistry.EXPECT().Get(gomock.Any(), repositoryID).Return(repositoryObj, nil)
	credSvc.EXPECT().Seal("plain-token").Return("sealed-token", nil)
	credSvc.EXPECT().Seal("plain-ssh-key").Return("sealed-ssh-key", nil)
	credSvc.EXPECT().Seal("plain-password").Return("sealed-password", nil)

	credentialType := enums.ScmCredentialTypeUsername
	svc := &service{
		RepoRegistry:  repoRegistry,
		RepoBuilder:   repobuilder.NewBuilder(),
		SvcCredential: credSvc,
	}
	require.NoError(t, svc.CreateBuilder(ctx, userID, api.CreateBuilderRequest{
		NamespaceID:       namespaceID,
		RepositoryID:      repositoryID,
		Source:            enums.BuilderSourceSelfCodeRepository,
		ScmCredentialType: &credentialType,
		ScmUsername:       new("sigma"),
		ScmToken:          new("plain-token"),
		ScmSshKey:         new("plain-ssh-key"),
		ScmPassword:       new("plain-password"),
	}))

	stored, err := query.Q.Builder.WithContext(ctx).Where(query.Q.Builder.RepositoryID.Eq(ulid.ID(repositoryID))).First()
	require.NoError(t, err)
	require.Equal(t, "sealed-token", ptr.To(stored.ScmToken))
	require.Equal(t, "sealed-ssh-key", ptr.To(stored.ScmSshKey))
	require.Equal(t, "sealed-password", ptr.To(stored.ScmPassword))
	require.Equal(t, "sigma", ptr.To(stored.ScmUsername))
}

func TestCreateBuilderSealsCodeRepositoryCredentials(t *testing.T) {
	require.NotNil(t, testkit.InitRepository(t))
	ctx := t.Context()

	ctrl := gomock.NewController(t)
	repoRegistry := reporegistrymocks.NewMockRepository(ctrl)
	repoCode := repocoderepomocks.NewMockCodeRepository(ctrl)
	credSvc := credentialmocks.NewMockCredentialService(ctrl)

	userID := ulid.NewString().String()
	namespaceID := ulid.NewString().String()
	repositoryID := ulid.NewString().String()
	codeRepositoryID := ulid.NewString().String()
	user3rdPartyID := ulid.NewString().String()
	repositoryObj := &models.Repository{ID: ulid.ID(repositoryID), NamespaceID: ulid.ID(namespaceID), Name: "library/test"}
	repoRegistry.EXPECT().Get(gomock.Any(), repositoryID).Return(repositoryObj, nil)
	repoCode.EXPECT().Get(gomock.Any(), codeRepositoryID).Return(&models.CodeRepository{
		ID:             ulid.ID(codeRepositoryID),
		User3rdPartyID: ulid.ID(user3rdPartyID),
		User3rdParty: models.User3rdParty{
			ID:     ulid.ID(user3rdPartyID),
			UserID: ulid.ID(userID),
		},
	}, nil)
	repoCode.EXPECT().GetCloneCredential(gomock.Any(), user3rdPartyID).Return(&models.CodeRepositoryCloneCredential{
		Type:  enums.ScmCredentialTypeToken,
		Token: new("clone-sealed-token"),
	}, nil)
	credSvc.EXPECT().Open("clone-sealed-token").Return("plain-token", nil)
	credSvc.EXPECT().Seal("plain-token").Return("builder-sealed-token", nil)

	svc := &service{
		RepoRegistry:  repoRegistry,
		RepoCode:      repoCode,
		RepoBuilder:   repobuilder.NewBuilder(),
		SvcCredential: credSvc,
	}
	require.NoError(t, svc.CreateBuilder(ctx, userID, api.CreateBuilderRequest{
		NamespaceID:      namespaceID,
		RepositoryID:     repositoryID,
		Source:           enums.BuilderSourceCodeRepository,
		CodeRepositoryID: &codeRepositoryID,
	}))

	stored, err := query.Q.Builder.WithContext(ctx).Where(query.Q.Builder.RepositoryID.Eq(ulid.ID(repositoryID))).First()
	require.NoError(t, err)
	require.Equal(t, enums.ScmCredentialTypeToken, ptr.To(stored.ScmCredentialType))
	require.Equal(t, "builder-sealed-token", ptr.To(stored.ScmToken))
	require.Nil(t, stored.ScmPassword)
	require.Nil(t, stored.ScmSshKey)
}

func TestCreateBuilderRejectsOtherUsersCodeRepository(t *testing.T) {
	require.NotNil(t, testkit.InitRepository(t))
	ctx := t.Context()

	ctrl := gomock.NewController(t)
	repoRegistry := reporegistrymocks.NewMockRepository(ctrl)
	repoCode := repocoderepomocks.NewMockCodeRepository(ctrl)

	userID := ulid.NewString().String()
	namespaceID := ulid.NewString().String()
	repositoryID := ulid.NewString().String()
	codeRepositoryID := ulid.NewString().String()
	user3rdPartyID := ulid.NewString().String()
	repositoryObj := &models.Repository{ID: ulid.ID(repositoryID), NamespaceID: ulid.ID(namespaceID), Name: "library/test"}
	repoRegistry.EXPECT().Get(gomock.Any(), repositoryID).Return(repositoryObj, nil)
	repoCode.EXPECT().Get(gomock.Any(), codeRepositoryID).Return(&models.CodeRepository{
		ID:             ulid.ID(codeRepositoryID),
		User3rdPartyID: ulid.ID(user3rdPartyID),
		User3rdParty: models.User3rdParty{
			ID:     ulid.ID(user3rdPartyID),
			UserID: ulid.ID(ulid.NewString().String()),
		},
	}, nil)

	svc := &service{
		RepoRegistry: repoRegistry,
		RepoCode:     repoCode,
		RepoBuilder:  repobuilder.NewBuilder(),
	}
	err := svc.CreateBuilder(ctx, userID, api.CreateBuilderRequest{
		NamespaceID:      namespaceID,
		RepositoryID:     repositoryID,
		Source:           enums.BuilderSourceCodeRepository,
		CodeRepositoryID: &codeRepositoryID,
	})
	require.Error(t, err)
	code, ok := errcode.AsType[errcode.ErrCode](err)
	require.True(t, ok)
	require.Equal(t, errcode.HTTPErrCodeNotFound.Code, code.Code)

	count, err := query.Q.Builder.WithContext(ctx).Where(query.Q.Builder.RepositoryID.Eq(ulid.ID(repositoryID))).Count()
	require.NoError(t, err)
	require.Zero(t, count)
}

func TestUpdateBuilderRejectsOtherUsersCodeRepository(t *testing.T) {
	require.NotNil(t, testkit.InitRepository(t))
	ctx := t.Context()

	ctrl := gomock.NewController(t)
	repoCode := repocoderepomocks.NewMockCodeRepository(ctrl)

	userID := ulid.NewString().String()
	repositoryID := ulid.NewString().String()
	builderID := ulid.NewString().String()
	codeRepositoryID := ulid.NewString().String()
	user3rdPartyID := ulid.NewString().String()
	require.NoError(t, query.Q.Builder.WithContext(ctx).Create(&models.Builder{
		ID:           ulid.ID(builderID),
		RepositoryID: ulid.ID(repositoryID),
		Source:       enums.BuilderSourceSelfCodeRepository,
	}))
	repoCode.EXPECT().Get(gomock.Any(), codeRepositoryID).Return(&models.CodeRepository{
		ID:             ulid.ID(codeRepositoryID),
		User3rdPartyID: ulid.ID(user3rdPartyID),
		User3rdParty: models.User3rdParty{
			ID:     ulid.ID(user3rdPartyID),
			UserID: ulid.ID(ulid.NewString().String()),
		},
	}, nil)

	svc := &service{
		RepoBuilder: repobuilder.NewBuilder(),
		RepoCode:    repoCode,
	}
	err := svc.UpdateBuilder(ctx, userID, builderID, api.UpdateBuilderRequest{
		RepositoryID:     repositoryID,
		BuilderID:        builderID,
		Source:           enums.BuilderSourceCodeRepository,
		CodeRepositoryID: &codeRepositoryID,
	})
	require.Error(t, err)
	code, ok := errcode.AsType[errcode.ErrCode](err)
	require.True(t, ok)
	require.Equal(t, errcode.HTTPErrCodeNotFound.Code, code.Code)
}

func TestUpdateBuilderSealsScmCredentials(t *testing.T) {
	require.NotNil(t, testkit.InitRepository(t))
	ctx := t.Context()

	ctrl := gomock.NewController(t)
	repoRegistry := reporegistrymocks.NewMockRepository(ctrl)
	credSvc := credentialmocks.NewMockCredentialService(ctrl)

	repositoryID := ulid.NewString().String()
	builderID := ulid.NewString().String()
	require.NoError(t, query.Q.Builder.WithContext(ctx).Create(&models.Builder{
		ID:           ulid.ID(builderID),
		RepositoryID: ulid.ID(repositoryID),
		Source:       enums.BuilderSourceSelfCodeRepository,
	}))
	repoRegistry.EXPECT().Get(gomock.Any(), repositoryID).Return(&models.Repository{
		ID:          ulid.ID(repositoryID),
		NamespaceID: ulid.NewString(),
		Name:        "library/test",
	}, nil)
	credSvc.EXPECT().Seal("plain-ssh-key").Return("sealed-ssh-key", nil)
	credSvc.EXPECT().Seal("plain-token").Return("sealed-token", nil)
	credSvc.EXPECT().Seal("plain-password").Return("sealed-password", nil)

	credentialType := enums.ScmCredentialTypeUsername
	svc := &service{
		RepoRegistry:  repoRegistry,
		RepoBuilder:   repobuilder.NewBuilder(),
		SvcCredential: credSvc,
	}
	require.NoError(t, svc.UpdateBuilder(ctx, ulid.NewString().String(), builderID, api.UpdateBuilderRequest{
		RepositoryID:      repositoryID,
		BuilderID:         builderID,
		Source:            enums.BuilderSourceSelfCodeRepository,
		ScmCredentialType: &credentialType,
		ScmUsername:       new("sigma"),
		ScmToken:          new("plain-token"),
		ScmSshKey:         new("plain-ssh-key"),
		ScmPassword:       new("plain-password"),
	}))

	stored, err := query.Q.Builder.WithContext(ctx).Where(query.Q.Builder.ID.Eq(ulid.ID(builderID))).First()
	require.NoError(t, err)
	require.Equal(t, "sealed-token", ptr.To(stored.ScmToken))
	require.Equal(t, "sealed-ssh-key", ptr.To(stored.ScmSshKey))
	require.Equal(t, "sealed-password", ptr.To(stored.ScmPassword))
	require.Equal(t, "sigma", ptr.To(stored.ScmUsername))
}
