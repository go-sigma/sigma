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
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	repositoriesmocks "github.com/go-sigma/sigma/pkg/service/repositories/mocks"
)

func TestListRepositoriesReturnsPageAndLink(t *testing.T) {
	ctrl := gomock.NewController(t)
	svc := repositoriesmocks.NewMockRepositoryService(ctrl)
	svc.EXPECT().ListCatalog(gomock.Any(), "user-1", "library/alpine", 3).
		Return([]*models.Repository{
			{Name: "library/busybox"},
			{Name: "library/nginx"},
			{Name: "library/redis"},
		}, nil)
	recorder, c := newDistributionContext("/v2/_catalog?n=2&last=library%2Falpine")
	c.Request.Host = "registry.example.com"
	c.Set(consts.ContextUser, &models.User{ID: "user-1"})

	(&handler{RepoSvc: svc}).ListRepositories(c)
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusOK, recorder.Code)
	require.JSONEq(t, `{"repositories":["library/busybox","library/nginx"]}`, recorder.Body.String())
	require.Equal(t, `<http://registry.example.com/v2/_catalog?last=library%2Fnginx&n=2>; rel="next"`, recorder.Header().Get("Link"))
}

func TestListRepositoriesNoLinkOnLastPage(t *testing.T) {
	ctrl := gomock.NewController(t)
	svc := repositoriesmocks.NewMockRepositoryService(ctrl)
	svc.EXPECT().ListCatalog(gomock.Any(), "user-1", "library/busybox", 3).
		Return([]*models.Repository{{Name: "library/nginx"}, {Name: "library/redis"}}, nil)
	recorder, c := newDistributionContext("/v2/_catalog?n=2&last=library%2Fbusybox")
	c.Set(consts.ContextUser, &models.User{ID: "user-1"})

	(&handler{RepoSvc: svc}).ListRepositories(c)
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusOK, recorder.Code)
	require.JSONEq(t, `{"repositories":["library/nginx","library/redis"]}`, recorder.Body.String())
	require.Empty(t, recorder.Header().Get("Link"))
}

func TestListRepositoriesCapsLimit(t *testing.T) {
	ctrl := gomock.NewController(t)
	svc := repositoriesmocks.NewMockRepositoryService(ctrl)
	svc.EXPECT().ListCatalog(gomock.Any(), "user-1", "", maxDSPageSize+1).
		Return([]*models.Repository{{Name: "library/alpine"}}, nil)
	recorder, c := newDistributionContext("/v2/_catalog?n=200")
	c.Set(consts.ContextUser, &models.User{ID: "user-1"})

	(&handler{RepoSvc: svc}).ListRepositories(c)
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusOK, recorder.Code)
	require.JSONEq(t, `{"repositories":["library/alpine"]}`, recorder.Body.String())
	require.Empty(t, recorder.Header().Get("Link"))
}

func TestListRepositoriesZeroLimit(t *testing.T) {
	recorder, c := newDistributionContext("/v2/_catalog?n=0")
	c.Set(consts.ContextUser, &models.User{ID: "user-1"})

	(&handler{}).ListRepositories(c)
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusOK, recorder.Code)
	require.JSONEq(t, `{"repositories":[]}`, recorder.Body.String())
	require.Empty(t, recorder.Header().Get("Link"))
}

func TestListRepositoriesInvalidLimit(t *testing.T) {
	for _, target := range []string{"/v2/_catalog?n=invalid", "/v2/_catalog?n=-1"} {
		t.Run(target, func(t *testing.T) {
			recorder, c := newDistributionContext(target)
			c.Set(consts.ContextUser, &models.User{ID: "user-1"})

			(&handler{}).ListRepositories(c)
			c.Writer.WriteHeaderNow()

			require.Equal(t, http.StatusBadRequest, recorder.Code)
		})
	}
}

func TestListRepositoriesServiceError(t *testing.T) {
	ctrl := gomock.NewController(t)
	svc := repositoriesmocks.NewMockRepositoryService(ctrl)
	svc.EXPECT().ListCatalog(gomock.Any(), "user-1", "", maxDSPageSize+1).Return(nil, errors.New("list failed"))
	recorder, c := newDistributionContext("/v2/_catalog")
	c.Set(consts.ContextUser, &models.User{ID: "user-1"})

	(&handler{RepoSvc: svc}).ListRepositories(c)
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusInternalServerError, recorder.Code)
}

func newDistributionContext(target string) (*httptest.ResponseRecorder, *gin.Context) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, target, nil)
	return recorder, c
}
