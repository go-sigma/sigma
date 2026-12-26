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

package artifacts

import (
	"context"
	"errors"
	"fmt"

	"go.uber.org/dig"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/dal/models"
	reponamespace "github.com/go-sigma/sigma/pkg/dal/repository/namespace"
	reporegistry "github.com/go-sigma/sigma/pkg/dal/repository/registry"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	"github.com/go-sigma/sigma/pkg/storage"
)

//go:generate go tool mockgen -mock_names Service=MockArtifactService -destination=mocks/artifacts_mocks.go -package=mocks github.com/go-sigma/sigma/pkg/service/artifacts Service

// Service encapsulates artifact-related business logic.
type Service interface {
	// ResolveRepository resolves a namespace/repository name pair and verifies ownership.
	ResolveRepository(ctx context.Context, namespaceName, repositoryName string) (*models.Repository, error)
	// ListArtifacts lists artifacts of a repository with pagination.
	ListArtifacts(ctx context.Context, repositoryID string, pagination api.Pagination) ([]*models.Artifact, int64, error)
	// GetArtifact gets an artifact by repository ID and digest.
	GetArtifact(ctx context.Context, repositoryID string, digest string) (*models.Artifact, error)
	// GetArtifactLayers gets an artifact of a repository with the layers of its manifest.
	GetArtifactLayers(ctx context.Context, namespaceID, repositoryID, digest string) (*api.ArtifactLayers, error)
	// ListArtifactVulnerabilities gets every vulnerability grype reported for an artifact of a repository.
	ListArtifactVulnerabilities(ctx context.Context, namespaceID, repositoryID, digest string) (*api.ArtifactVulnerabilities, error)
	// DeleteArtifact deletes an artifact by repository ID and digest (includes: cascade delete blobs and tags).
	DeleteArtifact(ctx context.Context, repositoryID string, digest string) error
}

type service struct {
	dig.In

	RepoNs       reponamespace.Namespace
	RepoRegistry reporegistry.Repository
	RepoArtifact reporegistry.Artifact
	Storage      storage.StorageDriver
}

func NewService(params service) Service {
	return &params
}

func (s *service) ResolveRepository(ctx context.Context, namespaceName, repositoryName string) (*models.Repository, error) {
	namespaceObj, err := s.RepoNs.GetByName(ctx, namespaceName)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.HTTPErrCodeNotFound.Detail(fmt.Sprintf("Namespace(%s) not found", namespaceName))
		}
		return nil, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get namespace(%s) failed: %v", namespaceName, err))
	}

	repositoryObj, err := s.RepoRegistry.GetByName(ctx, repositoryName)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.HTTPErrCodeNotFound.Detail(fmt.Sprintf("Repository(%s) not found", repositoryName))
		}
		return nil, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get repository(%s) failed: %v", repositoryName, err))
	}
	if repositoryObj.NamespaceID != namespaceObj.ID {
		return nil, errcode.HTTPErrCodeNotFound.Detail("Repository's namespace ref id not equal namespace id")
	}
	return repositoryObj, nil
}

func (s *service) ListArtifacts(ctx context.Context, repositoryID string, pagination api.Pagination) ([]*models.Artifact, int64, error) {
	artifactObjs, err := s.RepoArtifact.ListArtifact(ctx, repositoryID, pagination)
	if err != nil {
		return nil, 0, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("List artifact from db failed: %v", err))
	}
	total, err := s.RepoArtifact.CountArtifact(ctx, repositoryID)
	if err != nil {
		return nil, 0, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Count artifact from db failed: %v", err))
	}
	return artifactObjs, total, nil
}

func (s *service) GetArtifact(ctx context.Context, repositoryID string, digest string) (*models.Artifact, error) {
	artifactObj, err := s.RepoArtifact.GetByDigest(ctx, repositoryID, digest)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.HTTPErrCodeNotFound.Detail(fmt.Sprintf("Artifact not found: %v", err))
		}
		return nil, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get artifact failed: %v", err))
	}
	return artifactObj, nil
}

func (s *service) DeleteArtifact(ctx context.Context, repositoryID string, digest string) error {
	err := s.RepoArtifact.DeleteByDigest(ctx, repositoryID, digest)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errcode.HTTPErrCodeNotFound.Detail(fmt.Sprintf("Artifact not found: %v", err))
		}
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Delete artifact failed: %v", err))
	}
	return nil
}
