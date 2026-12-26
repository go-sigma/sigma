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

package artifacts

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/dal/models"
	reponamespacemocks "github.com/go-sigma/sigma/pkg/dal/repository/namespace/mocks"
	reporegistrymocks "github.com/go-sigma/sigma/pkg/dal/repository/registry/mocks"
)

func TestListArtifacts(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoArtifact := reporegistrymocks.NewMockArtifact(ctrl)
	pagination := api.Pagination{Page: new(int), Limit: new(int)}
	items := []*models.Artifact{{ID: "artifact-1"}}

	repoArtifact.EXPECT().ListArtifact(gomock.Any(), "repository-1", pagination).Return(items, nil)
	repoArtifact.EXPECT().CountArtifact(gomock.Any(), "repository-1").Return(int64(1), nil)

	got, total, err := (&service{RepoArtifact: repoArtifact}).
		ListArtifacts(t.Context(), "repository-1", pagination)
	require.NoError(t, err)
	require.Equal(t, items, got)
	require.Equal(t, int64(1), total)
}

func TestResolveRepository(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoNamespace := reponamespacemocks.NewMockNamespace(ctrl)
	repoRepository := reporegistrymocks.NewMockRepository(ctrl)
	service := &service{
		RepoNs:       repoNamespace,
		RepoRegistry: repoRepository,
	}
	repoNamespace.EXPECT().GetByName(gomock.Any(), "sigma").
		Return(&models.Namespace{ID: "namespace-1"}, nil)
	repoRepository.EXPECT().GetByName(gomock.Any(), "sigma/demo").
		Return(&models.Repository{ID: "repository-1", NamespaceID: "namespace-1"}, nil)

	got, err := service.ResolveRepository(t.Context(), "sigma", "sigma/demo")
	require.NoError(t, err)
	require.Equal(t, "repository-1", string(got.ID))

	repoNamespace.EXPECT().GetByName(gomock.Any(), "other").
		Return(&models.Namespace{ID: "namespace-2"}, nil)
	repoRepository.EXPECT().GetByName(gomock.Any(), "sigma/demo").
		Return(&models.Repository{ID: "repository-1", NamespaceID: "namespace-1"}, nil)
	_, err = service.ResolveRepository(t.Context(), "other", "sigma/demo")
	require.Error(t, err)

	repoNamespace.EXPECT().GetByName(gomock.Any(), "missing").
		Return(nil, gorm.ErrRecordNotFound)
	_, err = service.ResolveRepository(t.Context(), "missing", "sigma/demo")
	require.Error(t, err)
}

func TestGetArtifact(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoArtifact := reporegistrymocks.NewMockArtifact(ctrl)
	service := &service{RepoArtifact: repoArtifact}
	repoArtifact.EXPECT().
		GetByDigest(gomock.Any(), "repository-1", "sha256:digest").
		Return(&models.Artifact{ID: "artifact-1"}, nil)

	got, err := service.GetArtifact(t.Context(), "repository-1", "sha256:digest")
	require.NoError(t, err)
	require.Equal(t, "artifact-1", string(got.ID))

	repoArtifact.EXPECT().
		GetByDigest(gomock.Any(), "missing", "sha256:digest").
		Return(nil, gorm.ErrRecordNotFound)
	_, err = service.GetArtifact(t.Context(), "missing", "sha256:digest")
	require.Error(t, err)
}

func TestDeleteArtifactError(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoArtifact := reporegistrymocks.NewMockArtifact(ctrl)
	repoArtifact.EXPECT().
		DeleteByDigest(gomock.Any(), "repository-1", "sha256:digest").
		Return(errors.New("delete failed"))

	err := (&service{RepoArtifact: repoArtifact}).
		DeleteArtifact(t.Context(), "repository-1", "sha256:digest")
	require.Error(t, err)
}
