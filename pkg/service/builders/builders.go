// Copyright 2023 sigma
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
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"go.uber.org/dig"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	buildlogger "github.com/go-sigma/sigma/pkg/background/build/logger"
	"github.com/go-sigma/sigma/pkg/background/build/runtime"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	repobuilder "github.com/go-sigma/sigma/pkg/dal/repository/builder"
	repocoderepo "github.com/go-sigma/sigma/pkg/dal/repository/coderepo"
	reporegistry "github.com/go-sigma/sigma/pkg/dal/repository/registry"
	"github.com/go-sigma/sigma/pkg/infra/workq"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	svccredential "github.com/go-sigma/sigma/pkg/service/credential"
	"github.com/go-sigma/sigma/pkg/utils"
	"github.com/go-sigma/sigma/pkg/utils/compress"
	"github.com/go-sigma/sigma/pkg/utils/ptr"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

//go:generate go tool mockgen -mock_names Service=MockBuilderService -destination=mocks/builders_mocks.go -package=mocks github.com/go-sigma/sigma/pkg/service/builders Service

// Service encapsulates builder-related business logic.
type Service interface {
	// ResolveRepository resolves a repository and checks that it belongs to the namespace.
	ResolveRepository(ctx context.Context, namespaceID, repositoryID string) (*models.Repository, error)
	// CreateBuilder creates a builder (includes: validate + check existing + compress dockerfile + resolve credentials + create).
	CreateBuilder(ctx context.Context, userID string, req api.CreateBuilderRequest) error
	// UpdateBuilder updates a builder (includes: compress dockerfile + resolve credentials + update).
	UpdateBuilder(ctx context.Context, userID string, builderID string, req api.UpdateBuilderRequest) error
	// GetBuilderByRepositoryID gets a builder by repository ID.
	GetBuilderByRepositoryID(ctx context.Context, repositoryID string) (*models.Builder, error)
	// GetRunner gets a runner by ID.
	GetRunner(ctx context.Context, runnerID string) (*models.BuilderRunner, error)
	// ListRunners lists builder runners with pagination.
	ListRunners(ctx context.Context, builderID string, tag *string, pagination api.Pagination, sort api.Sortable) ([]*models.BuilderRunner, int64, error)
	// RunRunner creates a new runner and produces a build start event.
	RunRunner(ctx context.Context, userID string, req api.PostRunnerRun) (string, error)
	// RerunRunner creates a new runner from an existing one and produces a build start event.
	RerunRunner(ctx context.Context, userID string, req api.GetRunnerStop) (string, error)
	// StopRunner updates runner status to stopping and produces a build stop event.
	StopRunner(ctx context.Context, req api.GetRunnerStop) error
	// RunnerLogReader returns a log reader for the runner and whether the stream is gzip-compressed.
	RunnerLogReader(ctx context.Context, builderID string, runnerID string, status enums.BuildStatus) (io.Reader, bool, error)
}

type service struct {
	dig.In

	RepoBuilder   repobuilder.Builder
	RepoRegistry  reporegistry.Repository
	RepoCode      repocoderepo.CodeRepository
	Producer      workq.Producer
	SvcCredential svccredential.Service
}

func NewService(params service) Service {
	return &params
}

// createBuilderValidator validates the create builder request.
func createBuilderValidator(req api.CreateBuilderRequest) error {
	switch req.Source {
	case enums.BuilderSourceSelfCodeRepository:
		if req.ScmCredentialType == nil {
			slog.Error("scmCredentialType cannot be nil", "ScmCredentialType", ptr.To(req.ScmCredentialType))
			return errcode.HTTPErrCodeBadRequest.Detail("parameter 'scm credential_type' is invalid")
		}
		switch ptr.To(req.ScmCredentialType) {
		case enums.ScmCredentialTypeNone:
		case enums.ScmCredentialTypeUsername:
			if len(ptr.To(req.ScmUsername)) == 0 || len(ptr.To(req.ScmPassword)) == 0 {
				slog.Error("scmUsername and ScmPassword cannot be nil", "ScmUsername", ptr.To(req.ScmUsername), "ScmPassword", ptr.To(req.ScmPassword))
				return errcode.HTTPErrCodeBadRequest.Detail("parameter 'scm_username' or 'scm_password' is invalid")
			}
		case enums.ScmCredentialTypeToken:
			if len(ptr.To(req.ScmToken)) == 0 {
				slog.Error("scmToken cannot be nil", "ScmToken", ptr.To(req.ScmToken))
				return errcode.HTTPErrCodeBadRequest.Detail("parameter 'scm_token' is invalid")
			}
		case enums.ScmCredentialTypeSsh:
			if len(ptr.To(req.ScmSshKey)) == 0 {
				slog.Error("scmSshKey cannot be nil", "ScmSshKey", ptr.To(req.ScmSshKey))
				return errcode.HTTPErrCodeBadRequest.Detail("parameter 'scm_ssh_key' is invalid")
			}
		default:
			slog.Error("scmCredentialType cannot be nil", "ScmCredentialType", ptr.To(req.ScmCredentialType))
			return errcode.HTTPErrCodeBadRequest.Detail("parameter 'scm credential_type' is invalid")
		}
	case enums.BuilderSourceCodeRepository:
		if req.CodeRepositoryID == nil {
			slog.Error("codeRepositoryID cannot be nil")
			return errcode.HTTPErrCodeBadRequest.Detail("parameter 'code_repository_id' is invalid")
		}
	case enums.BuilderSourceDockerfile:
		if req.Dockerfile == nil || len(ptr.To(req.Dockerfile)) == 0 {
			slog.Error("dockerfile cannot be nil", "Dockerfile", ptr.To(req.Dockerfile))
			return errcode.HTTPErrCodeBadRequest.Detail("parameter 'dockerfile' is invalid")
		}
	default:
		slog.Error("source is invalid", "Source", string(req.Source))
		return errcode.HTTPErrCodeBadRequest.Detail("parameter 'source' is invalid")
	}
	return nil
}

func (s *service) RunnerLogReader(ctx context.Context, builderID string, runnerID string, status enums.BuildStatus) (io.Reader, bool, error) {
	if status == enums.BuildStatusFailed || status == enums.BuildStatusSuccess || status == enums.BuildStatusStopped {
		if buildlogger.LogStoreDriver == nil {
			return strings.NewReader(""), true, nil
		}
		reader, err := buildlogger.LogStoreDriver.Read(ctx, runnerID)
		return reader, true, err
	}

	if status == enums.BuildStatusBuilding || status == enums.BuildStatusStopping {
		if runtime.Driver == nil {
			return strings.NewReader("live build log is unavailable on this server; refresh after the build finishes\n"), false, nil
		}
		reader, writer := io.Pipe()
		go func() {
			defer func() {
				if err := writer.Close(); err != nil {
					slog.Error("close log pipe writer failed", "err", err)
				}
			}()
			if err := runtime.Driver.LogStream(ctx, builderID, runnerID, writer); err != nil {
				if !errors.Is(err, context.Canceled) {
					slog.Error("read log failed", "err", err)
				}
				if _, writeErr := writer.Write([]byte{10}); writeErr != nil {
					slog.Error("write log failed", "err", writeErr)
				}
			}
		}()
		return reader, false, nil
	}

	return strings.NewReader(""), false, nil
}

// compressDockerfile decodes a base64 dockerfile and compresses it.
func compressDockerfile(str *string) ([]byte, error) {
	if str == nil {
		return nil, nil
	}
	data, err := base64.StdEncoding.DecodeString(ptr.To(str))
	if err != nil {
		return nil, err
	}
	return compress.CompressBytes(data)
}

// ResolveRepository resolves a repository and checks that it belongs to the namespace.
func (s *service) ResolveRepository(ctx context.Context, namespaceID, repositoryID string) (*models.Repository, error) {
	repositoryObj, err := s.RepoRegistry.Get(ctx, repositoryID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.HTTPErrCodeNotFound.Detail("Repository not found")
		}
		slog.Error("repository find failed", "err", err, "id", repositoryID)
		return nil, errcode.HTTPErrCodeInternalError.Detail("Repository find failed")
	}
	if string(repositoryObj.NamespaceID) != namespaceID {
		return nil, errcode.HTTPErrCodeNotFound.Detail("Repository not found")
	}
	return repositoryObj, nil
}

// getOwnedCodeRepository loads a code repository and verifies it is bound to the caller's
// third-party account. The id is user input, so a repository owned by another account must
// be indistinguishable from a missing one.
func (s *service) getOwnedCodeRepository(ctx context.Context, userID, codeRepositoryID string) (*models.CodeRepository, error) {
	codeRepositoryObj, err := s.RepoCode.Get(ctx, codeRepositoryID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("get code repository by id not found", "err", err, "code_repository_id", codeRepositoryID)
			return nil, errcode.HTTPErrCodeNotFound.Detail(fmt.Sprintf("Get code repository by id(%s) not found", codeRepositoryID))
		}
		slog.Error("get code repository by id failed", "err", err, "code_repository_id", codeRepositoryID)
		return nil, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get code repository by id(%s) failed: %v", codeRepositoryID, err))
	}
	if string(codeRepositoryObj.User3rdParty.UserID) != userID {
		slog.Warn("code repository does not belong to caller", "code_repository_id", codeRepositoryID, "user_id", userID)
		return nil, errcode.HTTPErrCodeNotFound.Detail(fmt.Sprintf("Get code repository by id(%s) not found", codeRepositoryID))
	}
	return codeRepositoryObj, nil
}

func (s *service) CreateBuilder(ctx context.Context, userID string, req api.CreateBuilderRequest) error {
	if err := createBuilderValidator(req); err != nil {
		return err
	}

	repositoryObj, err := s.ResolveRepository(ctx, req.NamespaceID, req.RepositoryID)
	if err != nil {
		return err
	}

	_, err = s.RepoBuilder.GetByRepositoryID(ctx, req.RepositoryID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		slog.Error("get builder by repository id failed", "err", err, "id", req.RepositoryID)
		return errcode.HTTPErrCodeInternalError.Detail(err.Error())
	}
	if err == nil {
		slog.Error("repository has been already create builder", "err", err, "id", req.RepositoryID)
		return errcode.HTTPErrCodeConflict.Detail("Repository has been already create builder")
	}

	compressedDockerfile, err := compressDockerfile(req.Dockerfile)
	if err != nil {
		slog.Error("dockerfile base64 decode failed", "err", err)
		return errcode.HTTPErrCodeBadRequest.Detail(fmt.Sprintf("Dockerfile base64 decode failed: %v", err))
	}

	builderObj := &models.Builder{
		ID:           ulid.NewString(),
		RepositoryID: ulid.ID(req.RepositoryID),
		CreatorID:    ulid.Ptr(&userID),

		Source: req.Source,

		CodeRepositoryID: ulid.Ptr(req.CodeRepositoryID),

		Dockerfile: compressedDockerfile,

		ScmRepository:     req.ScmRepository,
		ScmCredentialType: req.ScmCredentialType,
		ScmToken:          req.ScmToken,
		ScmSshKey:         req.ScmSshKey,
		ScmUsername:       req.ScmUsername,
		ScmPassword:       req.ScmPassword,

		ScmBranch: req.ScmBranch,

		ScmDepth:     req.ScmDepth,
		ScmSubmodule: req.ScmSubmodule,

		CronRule:        req.CronRule,
		CronBranch:      req.CronBranch,
		CronTagTemplate: req.CronTagTemplate,

		WebhookBranchName:        req.WebhookBranchName,
		WebhookBranchTagTemplate: req.WebhookBranchTagTemplate,
		WebhookTagTagTemplate:    req.WebhookTagTagTemplate,

		BuildkitInsecureRegistries: strings.Join(req.BuildkitInsecureRegistries, ","),
		BuildkitContext:            req.BuildkitContext,
		BuildkitDockerfile:         req.BuildkitDockerfile,
		BuildkitPlatforms:          utils.StringsJoin(req.BuildkitPlatforms, ","),
		BuildkitBuildArgs:          req.BuildkitBuildArgs,
		BuildkitCacheEnabled:       req.BuildkitCacheEnabled,
	}
	if builderObj.Source == enums.BuilderSourceCodeRepository {
		codeRepositoryObj, err := s.getOwnedCodeRepository(ctx, userID, ptr.To(req.CodeRepositoryID))
		if err != nil {
			return err
		}
		if req.ScmCredentialType == nil {
			credentialObj, err := s.decryptedCredential(ctx, string(codeRepositoryObj.User3rdPartyID))
			if err != nil {
				return err
			}
			scmCredentialType := credentialObj.Type
			builderObj.ScmCredentialType = &scmCredentialType
			builderObj.ScmUsername = credentialObj.Username
			builderObj.ScmPassword = credentialObj.Password
			builderObj.ScmSshKey = credentialObj.SshKey
			builderObj.ScmToken = credentialObj.Token
		}
	}
	if err = s.sealBuilderCredentialFields(builderObj); err != nil {
		return err
	}
	err = query.Q.Transaction(func(tx *query.Query) error {
		repoBuilder := repobuilder.NewBuilder(tx)
		err = repoBuilder.Create(ctx, builderObj)
		if err != nil {
			slog.Error("create builder for repository failed", "err", err, "id", req.RepositoryID)
			return errcode.HTTPErrCodeInternalError.Detail("Create builder for repository failed")
		}
		return nil
	})
	if err != nil {
		return err
	}
	// The repository payload embeds its builder, so the cached copy must be dropped for the
	// repository reads that follow this call to see the new builder.
	s.invalidateRepositoryCache(ctx, repositoryObj)
	return nil
}

func (s *service) UpdateBuilder(ctx context.Context, userID string, builderID string, req api.UpdateBuilderRequest) error {
	builderObj, err := s.RepoBuilder.GetByRepositoryID(ctx, req.RepositoryID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errcode.HTTPErrCodeNotFound.Detail("Builder not found")
		}
		slog.Error("get builder by repository id failed", "err", err, "id", req.RepositoryID)
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get builder by repository id failed: %v", err))
	}
	if string(builderObj.ID) != builderID {
		return errcode.HTTPErrCodeNotFound.Detail("Builder not found")
	}

	compressedDockerfile, err := compressDockerfile(req.Dockerfile)
	if err != nil {
		slog.Error("dockerfile base64 decode failed", "err", err)
		return errcode.HTTPErrCodeBadRequest.Detail(fmt.Sprintf("Dockerfile base64 decode failed: %v", err))
	}

	sealedSshKey, err := s.sealBuilderCredential("scm ssh key", req.ScmSshKey)
	if err != nil {
		return err
	}
	sealedToken, err := s.sealBuilderCredential("scm token", req.ScmToken)
	if err != nil {
		return err
	}
	sealedPassword, err := s.sealBuilderCredential("scm password", req.ScmPassword)
	if err != nil {
		return err
	}

	updates := map[string]any{
		query.Builder.Source.ColumnName().String():                     req.Source,
		query.Builder.CodeRepositoryID.ColumnName().String():           req.CodeRepositoryID,
		query.Builder.Dockerfile.ColumnName().String():                 compressedDockerfile,
		query.Builder.ScmRepository.ColumnName().String():              req.ScmRepository,
		query.Builder.ScmCredentialType.ColumnName().String():          req.ScmCredentialType,
		query.Builder.ScmSshKey.ColumnName().String():                  sealedSshKey,
		query.Builder.ScmToken.ColumnName().String():                   sealedToken,
		query.Builder.ScmUsername.ColumnName().String():                req.ScmUsername,
		query.Builder.ScmPassword.ColumnName().String():                sealedPassword,
		query.Builder.ScmBranch.ColumnName().String():                  req.ScmBranch,
		query.Builder.ScmDepth.ColumnName().String():                   req.ScmDepth,
		query.Builder.ScmSubmodule.ColumnName().String():               req.ScmSubmodule,
		query.Builder.CronRule.ColumnName().String():                   req.CronRule,
		query.Builder.CronBranch.ColumnName().String():                 req.CronBranch,
		query.Builder.CronTagTemplate.ColumnName().String():            req.CronTagTemplate,
		query.Builder.WebhookBranchName.ColumnName().String():          req.WebhookBranchName,
		query.Builder.WebhookBranchTagTemplate.ColumnName().String():   req.WebhookBranchTagTemplate,
		query.Builder.WebhookTagTagTemplate.ColumnName().String():      req.WebhookTagTagTemplate,
		query.Builder.BuildkitInsecureRegistries.ColumnName().String(): strings.Join(req.BuildkitInsecureRegistries, ","),
		query.Builder.BuildkitContext.ColumnName().String():            req.BuildkitContext,
		query.Builder.BuildkitDockerfile.ColumnName().String():         req.BuildkitDockerfile,
		query.Builder.BuildkitPlatforms.ColumnName().String():          utils.StringsJoin(req.BuildkitPlatforms, ","),
		query.Builder.BuildkitBuildArgs.ColumnName().String():          req.BuildkitBuildArgs,
		query.Builder.BuildkitCacheEnabled.ColumnName().String():       req.BuildkitCacheEnabled,
	}
	if req.Source == enums.BuilderSourceCodeRepository {
		if req.CodeRepositoryID == nil {
			return errcode.HTTPErrCodeBadRequest.Detail("parameter 'code_repository_id' is invalid")
		}
		codeRepositoryObj, err := s.getOwnedCodeRepository(ctx, userID, ptr.To(req.CodeRepositoryID))
		if err != nil {
			return err
		}
		if req.ScmCredentialType == nil {
			credentialObj, err := s.decryptedCredential(ctx, string(codeRepositoryObj.User3rdPartyID))
			if err != nil {
				return err
			}
			scmCredentialType := credentialObj.Type
			updates[query.Builder.ScmCredentialType.ColumnName().String()] = &scmCredentialType
			updates[query.Builder.ScmUsername.ColumnName().String()] = credentialObj.Username
			var sealedCredentialToken, sealedCredentialPassword, sealedCredentialSshKey *string
			sealedCredentialToken, err = s.sealBuilderCredential("scm token", credentialObj.Token)
			if err != nil {
				return err
			}
			sealedCredentialPassword, err = s.sealBuilderCredential("scm password", credentialObj.Password)
			if err != nil {
				return err
			}
			sealedCredentialSshKey, err = s.sealBuilderCredential("scm ssh key", credentialObj.SshKey)
			if err != nil {
				return err
			}
			updates[query.Builder.ScmToken.ColumnName().String()] = sealedCredentialToken
			updates[query.Builder.ScmPassword.ColumnName().String()] = sealedCredentialPassword
			updates[query.Builder.ScmSshKey.ColumnName().String()] = sealedCredentialSshKey
		}
	}
	err = query.Q.Transaction(func(tx *query.Query) error {
		repoBuilder := repobuilder.NewBuilder(tx)
		err = repoBuilder.Update(ctx, builderID, updates)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				slog.Error("builder id not found", "err", err, "builder_id", builderID)
				return errcode.HTTPErrCodeNotFound.Detail(fmt.Sprintf("Builder id(%s) not found", builderID))
			}
			slog.Error("builder find failed", "err", err, "builder_id", builderID)
			return errcode.HTTPErrCodeNotFound.Detail(fmt.Sprintf("Builder id(%s) find failed: %v", builderID, err))
		}
		return nil
	})
	if err != nil {
		return err
	}
	// The repository payload embeds its builder, so the cached copy must be dropped for the
	// repository reads that follow this call to see the updated builder.
	repositoryObj, err := s.RepoRegistry.Get(ctx, req.RepositoryID)
	if err != nil {
		slog.Warn("get repository for cache invalidation failed", "err", err, "repository_id", req.RepositoryID)
		return nil
	}
	s.invalidateRepositoryCache(ctx, repositoryObj)
	return nil
}

// invalidateRepositoryCache drops the cached repository metadata so the next read reloads it
// from the database. A builder change makes the cached copy stale because the repository
// payload embeds the builder it belongs to.
func (s *service) invalidateRepositoryCache(ctx context.Context, repositoryObj *models.Repository) {
	if repositoryObj == nil {
		return
	}
	invalidator, ok := s.RepoRegistry.(reporegistry.RepositoryCacheInvalidator)
	if !ok {
		return
	}
	if err := invalidator.InvalidateRepository(ctx, repositoryObj); err != nil {
		slog.Warn("invalidate repository cache failed", "err", err, "repository_id", repositoryObj.ID)
	}
}

func (s *service) GetBuilderByRepositoryID(ctx context.Context, repositoryID string) (*models.Builder, error) {
	builderObj, err := s.RepoBuilder.GetByRepositoryID(ctx, repositoryID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		slog.Error("get builder by repository id failed", "err", err, "id", repositoryID)
		return nil, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get builder by repository id failed: %v", err))
	}
	return builderObj, err
}

func (s *service) GetRunner(ctx context.Context, runnerID string) (*models.BuilderRunner, error) {
	runnerObj, err := s.RepoBuilder.GetRunner(ctx, runnerID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("builder runner not found", "err", err)
			return nil, errcode.HTTPErrCodeNotFound.Detail("Builder runner not found")
		}
		slog.Error("builder runner find failed", "err", err)
		return nil, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Builder runner find failed: %v", err))
	}
	return runnerObj, nil
}

// triggeredBy returns the acting user of a build, or nil when there is no session user.
func triggeredBy(userID string) *string {
	if userID == "" {
		return nil
	}
	return &userID
}

func (s *service) ListRunners(ctx context.Context, builderID string, tag *string, pagination api.Pagination, sort api.Sortable) ([]*models.BuilderRunner, int64, error) {
	return s.RepoBuilder.ListRunners(ctx, builderID, tag, pagination, sort)
}

// renderRunnerTag evaluates the tag template when the runner is created so the run record has its
// final tag immediately and the build pushes exactly that tag.
func renderRunnerTag(rawTag string, branch *string) (string, error) {
	tag, err := utils.RenderTagTemplate(rawTag, api.BuildTagOption{ScmBranch: ptr.To(branch)})
	if err != nil {
		return "", errcode.HTTPErrCodeBadRequest.Detail(fmt.Sprintf("Render tag template failed: %v", err))
	}
	if !consts.TagRegexp.MatchString(tag) {
		return "", errcode.HTTPErrCodeBadRequest.Detail(fmt.Sprintf("Tag %q is invalid", tag))
	}
	return tag, nil
}

func (s *service) RunRunner(ctx context.Context, userID string, req api.PostRunnerRun) (string, error) {
	builderObj, err := s.RepoBuilder.GetByRepositoryID(ctx, req.RepositoryID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("get builder by repository id not found", "err", err, "id", req.RepositoryID)
			return "", errcode.HTTPErrCodeNotFound.Detail("Builder not found")
		}
		slog.Error("get builder by repository id failed", "err", err, "id", req.RepositoryID)
		return "", errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get builder by repository id failed: %v", err))
	}
	if string(builderObj.ID) != req.BuilderID {
		slog.Error("get builder by id failed", "builder_id", req.BuilderID, "builder_id", builderObj.ID)
		return "", errcode.HTTPErrCodeNotFound.Detail("Builder not found")
	}

	tag, err := renderRunnerTag(req.RawTag, req.ScmBranch)
	if err != nil {
		return "", err
	}

	var runnerObj *models.BuilderRunner
	err = query.Q.Transaction(func(tx *query.Query) error {
		repoBuilder := repobuilder.NewBuilder(tx)
		runnerObj = &models.BuilderRunner{
			ID:          ulid.NewString(),
			BuilderID:   ulid.ID(req.BuilderID),
			TriggeredBy: ulid.Ptr(triggeredBy(userID)),
			Tag:         &tag,
			RawTag:      req.RawTag,
			ScmBranch:   req.ScmBranch,
		}
		err = repoBuilder.CreateRunner(ctx, runnerObj)
		if err != nil {
			slog.Error("create builder runner failed", "err", err)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Create builder runner failed: %v", err))
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if err = s.produceBuilderStart(ctx, req.RepositoryID, req.BuilderID, string(runnerObj.ID)); err != nil {
		s.failRunner(ctx, req.BuilderID, string(runnerObj.ID), err)
		return "", err
	}
	return string(runnerObj.ID), nil
}

func (s *service) RerunRunner(ctx context.Context, userID string, req api.GetRunnerStop) (string, error) {
	builderObj, err := s.RepoBuilder.GetByRepositoryID(ctx, req.RepositoryID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("get builder by repository id not found", "err", err, "id", req.RepositoryID)
			return "", errcode.HTTPErrCodeNotFound.Detail("Builder not found")
		}
		slog.Error("get builder by repository id failed", "err", err, "id", req.RepositoryID)
		return "", errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get builder by repository id failed: %v", err))
	}
	if string(builderObj.ID) != req.BuilderID {
		slog.Error("get builder by id failed", "builder_id", req.BuilderID, "builder_id", builderObj.ID)
		return "", errcode.HTTPErrCodeNotFound.Detail("Builder not found")
	}

	runnerObj, err := s.RepoBuilder.GetRunner(ctx, req.RunnerID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("builder runner not found", "err", err)
			return "", errcode.HTTPErrCodeNotFound.Detail("Builder runner not found")
		}
		slog.Error("builder runner find failed", "err", err)
		return "", errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Builder runner find failed: %v", err))
	}
	if string(runnerObj.BuilderID) != req.BuilderID {
		return "", errcode.HTTPErrCodeNotFound.Detail("Builder runner not found")
	}

	if runnerObj.Status != enums.BuildStatusSuccess && runnerObj.Status != enums.BuildStatusFailed && runnerObj.Status != enums.BuildStatusStopped {
		slog.Error(fmt.Sprintf("Builder runner status %s not support rerun", runnerObj.Status.String()), "status", runnerObj.Status.String())
		return "", errcode.HTTPErrCodeBadRequest.Detail(fmt.Sprintf("Builder runner status %s not support rerun", runnerObj.Status.String()))
	}

	rawTag := runnerObj.RawTag
	if runnerObj.Tag != nil && rawTag == "" {
		rawTag = ptr.To(runnerObj.Tag)
	}
	tag, err := renderRunnerTag(rawTag, runnerObj.ScmBranch)
	if err != nil {
		return "", err
	}

	var newRunnerObj *models.BuilderRunner
	err = query.Q.Transaction(func(tx *query.Query) error {
		repoBuilder := repobuilder.NewBuilder(tx)
		newRunnerObj = &models.BuilderRunner{
			ID:          ulid.NewString(),
			BuilderID:   ulid.ID(req.BuilderID),
			TriggeredBy: ulid.Ptr(triggeredBy(userID)),
			Tag:         &tag,
			RawTag:      rawTag,
			ScmBranch:   runnerObj.ScmBranch,
		}
		err = repoBuilder.CreateRunner(ctx, newRunnerObj)
		if err != nil {
			slog.Error("create builder runner failed", "err", err)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Create builder runner failed: %v", err))
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if err = s.produceBuilderStart(ctx, req.RepositoryID, req.BuilderID, string(newRunnerObj.ID)); err != nil {
		s.failRunner(ctx, req.BuilderID, string(newRunnerObj.ID), err)
		return "", err
	}
	return string(newRunnerObj.ID), nil
}

// produceBuilderStart enqueues the build of a runner. The message is produced only after the runner
// row is committed: the in-memory queue hands it to the builder daemon right away, and that daemon
// cannot update a row it cannot see yet.
func (s *service) produceBuilderStart(ctx context.Context, repositoryID, builderID, runnerID string) error {
	err := s.Producer.Produce(ctx, enums.DaemonBuilder, api.DaemonBuilderPayload{
		Action:       enums.DaemonBuilderActionStart,
		RepositoryID: repositoryID,
		BuilderID:    builderID,
		RunnerID:     runnerID,
	})
	if err != nil {
		slog.Error(fmt.Sprintf("Send topic %s to work queue failed", enums.DaemonBuilder.String()), "err", err)
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Send topic %s to work queue failed", enums.DaemonBuilder.String()))
	}
	return nil
}

// failRunner marks a runner as failed when its build could not be enqueued, so it does not stay in
// Pending forever.
func (s *service) failRunner(ctx context.Context, builderID, runnerID string, reason error) {
	err := s.RepoBuilder.UpdateRunner(ctx, builderID, runnerID, map[string]any{
		query.BuilderRunner.Status.ColumnName().String():        enums.BuildStatusFailed,
		query.BuilderRunner.StatusMessage.ColumnName().String(): fmt.Sprintf("Enqueue build failed: %v", reason),
		query.BuilderRunner.EndedAt.ColumnName().String():       time.Now().UnixMilli(),
	})
	if err != nil {
		slog.Error("update runner status failed", "err", err, "runner_id", runnerID)
	}
}

func (s *service) StopRunner(ctx context.Context, req api.GetRunnerStop) error {
	builderObj, err := s.RepoBuilder.GetByRepositoryID(ctx, req.RepositoryID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("builder not found", "err", err, "repository_id", req.RepositoryID)
			return errcode.HTTPErrCodeNotFound.Detail("Builder not found")
		}
		slog.Error("get builder by repository id failed", "err", err, "id", req.RepositoryID)
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get builder by repository id failed: %v", err))
	}
	if string(builderObj.ID) != req.BuilderID {
		slog.Error("get builder by id failed", "builder_id", req.BuilderID, "builder_id", builderObj.ID)
		return errcode.HTTPErrCodeNotFound.Detail("Builder not found")
	}

	runnerObj, err := s.RepoBuilder.GetRunner(ctx, req.RunnerID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("builder runner not found", "err", err)
			return errcode.HTTPErrCodeNotFound.Detail("Builder runner not found")
		}
		slog.Error("builder runner find failed", "err", err)
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Builder runner find failed: %v", err))
	}
	if string(runnerObj.BuilderID) != req.BuilderID {
		return errcode.HTTPErrCodeNotFound.Detail("Builder runner not found")
	}

	if runnerObj.Status != enums.BuildStatusBuilding {
		slog.Error(fmt.Sprintf("Builder runner status %s not support stop", runnerObj.Status.String()), "status", runnerObj.Status.String())
		return errcode.HTTPErrCodeBadRequest.Detail(fmt.Sprintf("Builder runner status %s not support stop", runnerObj.Status.String()))
	}

	return query.Q.Transaction(func(tx *query.Query) error {
		repoBuilder := repobuilder.NewBuilder(tx)
		err = repoBuilder.UpdateRunner(ctx, req.BuilderID, req.RunnerID, map[string]any{
			query.BuilderRunner.Status.ColumnName().String(): enums.BuildStatusStopping,
		})
		if err != nil {
			slog.Error("update runner status failed", "err", err)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Update runner status failed: %v", err))
		}
		err = s.Producer.Produce(ctx, enums.DaemonBuilder, api.DaemonBuilderPayload{
			Action:       enums.DaemonBuilderActionStop,
			RepositoryID: req.RepositoryID,
			BuilderID:    req.BuilderID,
			RunnerID:     req.RunnerID,
		})
		if err != nil {
			slog.Error(fmt.Sprintf("Send topic %s to work queue failed", enums.DaemonBuilder.String()), "err", err)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Send topic %s to work queue failed", enums.DaemonBuilder.String()))
		}
		return nil
	})
}

// sealBuilderCredential encrypts one plaintext builder SCM secret with the credential
// master key. Nil and empty values are stored as-is so an unset credential stays unset.
func (s *service) sealBuilderCredential(name string, plaintext *string) (*string, error) {
	if plaintext == nil || *plaintext == "" {
		return plaintext, nil
	}
	sealed, err := s.SvcCredential.Seal(*plaintext)
	if err != nil {
		slog.Error("seal builder credential failed", "err", err, "field", name)
		return nil, errcode.HTTPErrCodeInternalError.Detail("Seal builder credential failed")
	}
	return &sealed, nil
}

// sealBuilderCredentialFields seals every secret SCM credential field of a builder.
func (s *service) sealBuilderCredentialFields(builderObj *models.Builder) error {
	for _, field := range []struct {
		name string
		dst  **string
	}{
		{name: "scm token", dst: &builderObj.ScmToken},
		{name: "scm ssh key", dst: &builderObj.ScmSshKey},
		{name: "scm password", dst: &builderObj.ScmPassword},
	} {
		sealed, err := s.sealBuilderCredential(field.name, *field.dst)
		if err != nil {
			return err
		}
		*field.dst = sealed
	}
	return nil
}

// decryptedCredential returns the SCM credential of a third-party user with its
// sealed secret fields opened, and rejects builders that would clone without one.
func (s *service) decryptedCredential(ctx context.Context, user3rdPartyID string) (*models.CodeRepositoryCloneCredential, error) {
	credentialObj, err := s.RepoCode.GetCloneCredential(ctx, user3rdPartyID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("code repository has no credential", "user_3rdparty_id", user3rdPartyID)
			return nil, errcode.HTTPErrCodeBadRequest.Detail("Code repository has no credential, configure it in settings first")
		}
		slog.Error("get code repository credential failed", "err", err)
		return nil, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get code repository credential failed: %v", err))
	}
	if credentialObj.Type == enums.ScmCredentialTypeNone {
		slog.Error("code repository has no credential", "user_3rdparty_id", user3rdPartyID)
		return nil, errcode.HTTPErrCodeBadRequest.Detail("Code repository has no credential, configure it in settings first")
	}

	for _, field := range []**string{&credentialObj.Token, &credentialObj.SshKey, &credentialObj.Password} {
		if *field == nil || **field == "" {
			continue
		}
		plaintext, err := s.SvcCredential.Open(**field)
		if err != nil {
			slog.Error("decrypt code repository credential failed", "err", err, "user_3rdparty_id", user3rdPartyID)
			return nil, errcode.HTTPErrCodeInternalError.Detail("Decrypt code repository credential failed")
		}
		*field = &plaintext
	}
	return credentialObj, nil
}
