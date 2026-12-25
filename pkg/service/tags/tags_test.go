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

package tags

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/dal/models"
	reponamespacemocks "github.com/go-sigma/sigma/pkg/dal/repository/namespace/mocks"
	reporegistrymocks "github.com/go-sigma/sigma/pkg/dal/repository/registry/mocks"
)

func TestListTags(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoNamespace := reponamespacemocks.NewMockNamespace(ctrl)
	repoRepository := reporegistrymocks.NewMockRepository(ctrl)
	repoTag := reporegistrymocks.NewMockTag(ctrl)
	service := &service{
		RepoNs:       repoNamespace,
		RepoRegistry: repoRepository,
		RepoTag:      repoTag,
	}
	repoNamespace.EXPECT().
		Get(gomock.Any(), "namespace-1").
		Return(&models.Namespace{ID: "namespace-1"}, nil)
	repoRepository.EXPECT().
		Get(gomock.Any(), "repository-1").
		Return(&models.Repository{ID: "repository-1", NamespaceID: "namespace-1"}, nil)
	repoTag.EXPECT().
		ListTag(gomock.Any(), "repository-1", nil, nil, api.Pagination{}, api.Sortable{}).
		Return([]*models.Tag{{ID: "tag-1"}}, int64(1), nil)

	items, total, err := service.ListTags(
		t.Context(), "namespace-1", "repository-1", nil, nil, api.Pagination{}, api.Sortable{},
	)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, int64(1), total)
}

func TestGetTagAndInvalidArtifactDigest(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoTag := reporegistrymocks.NewMockTag(ctrl)
	service := &service{RepoTag: repoTag}
	repoTag.EXPECT().
		GetByID(gomock.Any(), "tag-1").
		Return(&models.Tag{ID: "tag-1"}, nil)

	tag, err := service.GetTag(t.Context(), "tag-1")
	require.NoError(t, err)
	require.Equal(t, "tag-1", string(tag.ID))

	_, err = service.GetArtifactRaw(t.Context(), "invalid")
	require.Error(t, err)
}

func TestListTagNames(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoNamespace := reponamespacemocks.NewMockNamespace(ctrl)
	repoRepository := reporegistrymocks.NewMockRepository(ctrl)
	repoTag := reporegistrymocks.NewMockTag(ctrl)
	service := &service{
		RepoNs:       repoNamespace,
		RepoRegistry: repoRepository,
		RepoTag:      repoTag,
	}
	repoNamespace.EXPECT().
		Get(gomock.Any(), "namespace-1").
		Return(&models.Namespace{ID: "namespace-1"}, nil)
	repoRepository.EXPECT().
		Get(gomock.Any(), "repository-1").
		Return(&models.Repository{ID: "repository-1", NamespaceID: "namespace-1"}, nil)
	repoTag.EXPECT().
		ListTagNames(gomock.Any(), "repository-1", "v1", 11).
		Return([]*models.Tag{{Name: "v2"}}, nil)

	items, err := service.ListTagNames(t.Context(), "namespace-1", "repository-1", "v1", 11)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, "v2", items[0].Name)
}
