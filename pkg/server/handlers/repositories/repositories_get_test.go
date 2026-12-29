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

package repositories

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/server"
	"github.com/go-sigma/sigma/pkg/server/validators"
	repositoriesmocks "github.com/go-sigma/sigma/pkg/service/repositories/mocks"
	"github.com/go-sigma/sigma/pkg/testkit"
)

func TestGetRepositoryNeverReturnsBuilderCredentials(t *testing.T) {
	require.NoError(t, validators.Initialize())

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	builderObj := &models.Builder{
		ID:                 "20",
		RepositoryID:       "20",
		ScmRepository:      new("https://github.com/go-sigma/sigma.git"),
		ScmUsername:        new("sigma"),
		ScmToken:           new("scm-token-value"),
		ScmPassword:        new("scm-password-value"),
		ScmSshKey:          new("scm-ssh-key-value"),
		BuildkitPlatforms:  "linux/amd64",
		BuildkitDockerfile: new("Dockerfile"),
	}
	serviceObj := repositoriesmocks.NewMockRepositoryService(ctrl)
	serviceObj.EXPECT().
		GetRepository(gomock.Any(), "20").
		Return(&models.Repository{
			ID:          "20",
			NamespaceID: "10",
			Name:        "library/busybox",
			Builder:     builderObj,
		}, nil)

	h := handler{
		RepoSvc: serviceObj,
		Authorizer: fakeAuthorizer{
			repository: func(_ context.Context, _ models.User, repositoryID string, auth enums.Auth) (bool, error) {
				require.Equal(t, "20", repositoryID)
				require.Equal(t, enums.AuthRead, auth)
				return true, nil
			},
		},
	}
	router := newRepositoriesGetTestRouter(h, &models.User{ID: "123"})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/namespaces/10/repositories/20", nil)

	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	require.Equal(t, "sigma", gjson.Get(body, "builder.scm_username").String())
	require.False(t, gjson.Get(body, "builder.scm_token").Exists())
	require.False(t, gjson.Get(body, "builder.scm_password").Exists())
	require.False(t, gjson.Get(body, "builder.scm_ssh_key").Exists())
	require.NotContains(t, body, "scm-token-value")
	require.NotContains(t, body, "scm-password-value")
	require.NotContains(t, body, "scm-ssh-key-value")
}

func newRepositoriesGetTestRouter(h handler, user *models.User) *gin.Engine {
	router := testkit.NewGin()
	router.Use(func(c *gin.Context) {
		if user != nil {
			c.Set(consts.ContextUser, user)
		}
	})
	group := router.Group(consts.APIV1 + "/namespaces/:namespace_id/repositories")
	group.GET("/:repository_id", server.WrapRequest(h.GetRepository))
	return router
}
