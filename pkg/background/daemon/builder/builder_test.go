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

package builder

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	buildruntime "github.com/go-sigma/sigma/pkg/background/build/runtime"
	"github.com/go-sigma/sigma/pkg/dal/models"
	repobuildermocks "github.com/go-sigma/sigma/pkg/dal/repository/builder/mocks"
	reporegistrymocks "github.com/go-sigma/sigma/pkg/dal/repository/registry/mocks"
	credentialmocks "github.com/go-sigma/sigma/pkg/service/credential/mocks"
	"github.com/go-sigma/sigma/pkg/utils/ptr"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestOpenBuilderCredential(t *testing.T) {
	ctrl := gomock.NewController(t)
	credSvc := credentialmocks.NewMockCredentialService(ctrl)
	b := taskRunner{svcCredential: credSvc}

	got, err := b.openBuilderCredential(nil)
	require.NoError(t, err)
	require.Nil(t, got)

	empty := ""
	got, err = b.openBuilderCredential(&empty)
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Empty(t, *got)

	credSvc.EXPECT().Open("sealed-token").Return("plain-token", nil)
	got, err = b.openBuilderCredential(new("sealed-token"))
	require.NoError(t, err)
	require.Equal(t, "plain-token", ptr.To(got))

	credSvc.EXPECT().Open("broken").Return("", errors.New("bad ciphertext"))
	_, err = b.openBuilderCredential(new("broken"))
	require.Error(t, err)
}

func TestTaskRunnerRunOpensBuilderScmCredentials(t *testing.T) {
	ctrl := gomock.NewController(t)
	previousDriver := buildruntime.Driver
	driver := buildruntime.NewMockBuilder(ctrl)
	buildruntime.Driver = driver
	t.Cleanup(func() { buildruntime.Driver = previousDriver })

	builderID := ulid.NewString().String()
	runnerID := ulid.NewString().String()
	repositoryID := ulid.NewString().String()
	sealedToken := "sealed-token"

	repoBuilder := repobuildermocks.NewMockBuilder(ctrl)
	repoRegistry := reporegistrymocks.NewMockRepository(ctrl)
	credSvc := credentialmocks.NewMockCredentialService(ctrl)

	repoRegistry.EXPECT().
		Get(gomock.Any(), repositoryID).
		Return(&models.Repository{ID: ulid.ID(repositoryID), Name: "library/test"}, nil)
	repoBuilder.EXPECT().
		GetByRepositoryID(gomock.Any(), repositoryID).
		Return(&models.Builder{
			ID:                 ulid.ID(builderID),
			RepositoryID:       ulid.ID(repositoryID),
			Source:             enums.BuilderSourceCodeRepository,
			ScmCredentialType:  new(enums.ScmCredentialTypeToken),
			ScmToken:           &sealedToken,
			BuildkitPlatforms:  "linux/amd64",
			BuildkitDockerfile: new("Dockerfile"),
			CodeRepository: &models.CodeRepository{
				CloneUrl:     "https://github.com/go-sigma/sigma.git",
				User3rdParty: models.User3rdParty{Provider: enums.ProviderGithub},
			},
		}, nil)
	repoBuilder.EXPECT().
		GetRunner(gomock.Any(), runnerID).
		Return(&models.BuilderRunner{
			ID:        ulid.ID(runnerID),
			BuilderID: ulid.ID(builderID),
			RawTag:    "v1",
			Tag:       new("v1"),
		}, nil)
	credSvc.EXPECT().Open(sealedToken).Return("plain-token", nil)
	driver.EXPECT().
		Start(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, cfg buildruntime.Config) error {
			require.Equal(t, "plain-token", ptr.To(cfg.ScmToken))
			require.Equal(t, "https://github.com/go-sigma/sigma.git", ptr.To(cfg.ScmRepository))
			require.Nil(t, cfg.ScmPassword)
			require.Nil(t, cfg.ScmSshKey)
			return nil
		})

	b := taskRunner{
		repoBuilder:    repoBuilder,
		repoRepository: repoRegistry,
		svcCredential:  credSvc,
	}
	require.NoError(t, b.run(t.Context(), api.DaemonBuilderPayload{
		Action:       enums.DaemonBuilderActionStart,
		BuilderID:    builderID,
		RunnerID:     runnerID,
		RepositoryID: repositoryID,
	}))
}
