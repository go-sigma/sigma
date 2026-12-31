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

package distribution

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/authz"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	repositoriesmocks "github.com/go-sigma/sigma/pkg/service/repositories/mocks"
	tagsmocks "github.com/go-sigma/sigma/pkg/service/tags/mocks"
	"github.com/go-sigma/sigma/pkg/utils"
)

func TestListTagsReturnsPageAndLink(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoSvc := repositoriesmocks.NewMockRepositoryService(ctrl)
	tagSvc := tagsmocks.NewMockTagService(ctrl)
	authorizer := authz.NewMockAuthorizer(ctrl)
	repoSvc.EXPECT().GetRepositoryByName(gomock.Any(), "library/alpine").Return(&models.Repository{ID: "repository-1", NamespaceID: "namespace-1"}, nil)
	authorizer.EXPECT().Repository(gomock.Any(), gomock.Any(), "repository-1", enums.AuthRead).Return(true, nil)
	tagSvc.EXPECT().ListTagNames(gomock.Any(), "namespace-1", "repository-1", "v1", 3).
		Return([]*models.Tag{{Name: "v2"}, {Name: "v3"}, {Name: "v4"}}, nil)
	recorder, c := newDistributionContext("/v2/library/alpine/tags/list?n=2&last=v1")
	c.Request.Host = "registry.example.com"
	c.Set(consts.ContextUser, &models.User{ID: "user-1"})

	(&handler{RepoSvc: repoSvc, TagSvc: tagSvc, Authorizer: authorizer}).ListTags(c)
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusOK, recorder.Code)
	require.JSONEq(t, `{"name":"library/alpine","tags":["v2","v3"]}`, recorder.Body.String())
	require.Equal(t, `<http://registry.example.com/v2/library/alpine/tags/list?last=v3&n=2>; rel="next"`, recorder.Header().Get("Link"))
	namespaceID, ok := utils.GetFromCtx[string](c, consts.ContextNamespaceID)
	require.True(t, ok)
	require.Equal(t, "namespace-1", namespaceID)
}

func TestListTagsNoLinkOnLastPage(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoSvc := repositoriesmocks.NewMockRepositoryService(ctrl)
	tagSvc := tagsmocks.NewMockTagService(ctrl)
	authorizer := authz.NewMockAuthorizer(ctrl)
	repoSvc.EXPECT().GetRepositoryByName(gomock.Any(), "library/alpine").Return(&models.Repository{ID: "repository-1", NamespaceID: "namespace-1"}, nil)
	authorizer.EXPECT().Repository(gomock.Any(), gomock.Any(), "repository-1", enums.AuthRead).Return(true, nil)
	tagSvc.EXPECT().ListTagNames(gomock.Any(), "namespace-1", "repository-1", "", maxDSPageSize+1).
		Return([]*models.Tag{{Name: "latest"}}, nil)
	recorder, c := newDistributionContext("/v2/library/alpine/tags/list")
	c.Set(consts.ContextUser, &models.User{ID: "user-1"})

	(&handler{RepoSvc: repoSvc, TagSvc: tagSvc, Authorizer: authorizer}).ListTags(c)
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusOK, recorder.Code)
	require.JSONEq(t, `{"name":"library/alpine","tags":["latest"]}`, recorder.Body.String())
	require.Empty(t, recorder.Header().Get("Link"))
}

func TestListTagsCapsLimit(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoSvc := repositoriesmocks.NewMockRepositoryService(ctrl)
	tagSvc := tagsmocks.NewMockTagService(ctrl)
	authorizer := authz.NewMockAuthorizer(ctrl)
	repoSvc.EXPECT().GetRepositoryByName(gomock.Any(), "library/alpine").Return(&models.Repository{ID: "repository-1", NamespaceID: "namespace-1"}, nil)
	authorizer.EXPECT().Repository(gomock.Any(), gomock.Any(), "repository-1", enums.AuthRead).Return(true, nil)
	tagSvc.EXPECT().ListTagNames(gomock.Any(), "namespace-1", "repository-1", "", maxDSPageSize+1).
		Return([]*models.Tag{{Name: "latest"}}, nil)
	recorder, c := newDistributionContext("/v2/library/alpine/tags/list?n=200")
	c.Set(consts.ContextUser, &models.User{ID: "user-1"})

	(&handler{RepoSvc: repoSvc, TagSvc: tagSvc, Authorizer: authorizer}).ListTags(c)
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusOK, recorder.Code)
	require.JSONEq(t, `{"name":"library/alpine","tags":["latest"]}`, recorder.Body.String())
	require.Empty(t, recorder.Header().Get("Link"))
}

func TestListTagsZeroLimit(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoSvc := repositoriesmocks.NewMockRepositoryService(ctrl)
	authorizer := authz.NewMockAuthorizer(ctrl)
	repoSvc.EXPECT().GetRepositoryByName(gomock.Any(), "library/alpine").Return(&models.Repository{ID: "repository-1", NamespaceID: "namespace-1"}, nil)
	authorizer.EXPECT().Repository(gomock.Any(), gomock.Any(), "repository-1", enums.AuthRead).Return(true, nil)
	recorder, c := newDistributionContext("/v2/library/alpine/tags/list?n=0")
	c.Set(consts.ContextUser, &models.User{ID: "user-1"})

	(&handler{RepoSvc: repoSvc, Authorizer: authorizer}).ListTags(c)
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusOK, recorder.Code)
	require.JSONEq(t, `{"name":"library/alpine","tags":[]}`, recorder.Body.String())
	require.Empty(t, recorder.Header().Get("Link"))
}

func TestListTagsInvalidLimit(t *testing.T) {
	for _, target := range []string{"/v2/library/alpine/tags/list?n=invalid", "/v2/library/alpine/tags/list?n=-1"} {
		t.Run(target, func(t *testing.T) {
			recorder, c := newDistributionContext(target)
			c.Set(consts.ContextUser, &models.User{ID: "user-1"})

			(&handler{}).ListTags(c)
			c.Writer.WriteHeaderNow()

			require.Equal(t, http.StatusBadRequest, recorder.Code)
		})
	}
}

func TestListTagsInvalidRepository(t *testing.T) {
	recorder, c := newDistributionContext("/v2/INVALID/tags/list")
	c.Set(consts.ContextUser, &models.User{ID: "user-1"})

	(&handler{}).ListTags(c)
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusBadRequest, recorder.Code)
}
