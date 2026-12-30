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

package middlewares

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/authz"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/dal/models"
	reponamespace "github.com/go-sigma/sigma/pkg/dal/repository/namespace"
	reporegistry "github.com/go-sigma/sigma/pkg/dal/repository/registry"
	repousermocks "github.com/go-sigma/sigma/pkg/dal/repository/user/mocks"
	passwordmocks "github.com/go-sigma/sigma/pkg/service/password/mocks"
	tokenmocks "github.com/go-sigma/sigma/pkg/service/token/mocks"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestRedirectRepositoryRequiresAuthenticatedReadAccess(t *testing.T) {
	require.NotNil(t, testkit.InitRepository(t))
	ctx := t.Context()

	namespaceID := ulid.NewString()
	repositoryID := ulid.NewString()
	require.NoError(t, reponamespace.NewNamespace().Create(ctx, &models.Namespace{
		ID:   namespaceID,
		Name: "library",
	}))
	require.NoError(t, reporegistry.NewRepository().Create(ctx, &models.Repository{
		ID:          repositoryID,
		NamespaceID: namespaceID,
		Name:        "library/alpine",
	}))

	newEngine := func(params RedirectRepositoryConfig) *gin.Engine {
		engine := testkit.NewGin()
		engine.Use(RedirectRepository(params))
		engine.NoRoute(func(c *gin.Context) {
			c.Status(http.StatusNotFound)
		})
		return engine
	}

	t.Run("unauthenticated request is not redirected", func(t *testing.T) {
		engine := newEngine(RedirectRepositoryConfig{
			Config: &config.Configuration{HTTP: config.ConfigurationHTTP{Endpoint: "https://sigma.test"}},
		})
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/library/alpine", nil))
		require.Equal(t, http.StatusNotFound, recorder.Code)
		require.Empty(t, recorder.Header().Get("Location"))
	})

	t.Run("authenticated reader is redirected", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		tokenSvc := tokenmocks.NewMockService(ctrl)
		passwordSvc := passwordmocks.NewMockService(ctrl)
		userRepo := repousermocks.NewMockUser(ctrl)
		authorizer := authz.NewMockAuthorizer(ctrl)
		userID := ulid.NewString()
		tokenSvc.EXPECT().Validate(gomock.Any(), "valid-token").Return("jti", string(userID), time.Now().Add(time.Hour), nil)
		userRepo.EXPECT().Get(gomock.Any(), string(userID)).Return(&models.User{ID: userID, Status: enums.UserStatusActive}, nil)
		authorizer.EXPECT().Namespace(gomock.Any(), gomock.Any(), string(namespaceID), enums.AuthRead).Return(true, nil)

		engine := newEngine(RedirectRepositoryConfig{
			Config:         &config.Configuration{HTTP: config.ConfigurationHTTP{Endpoint: "https://sigma.test"}},
			TokenSvc:       tokenSvc,
			PasswordSvc:    passwordSvc,
			UserRepository: userRepo,
			Authorizer:     authorizer,
		})
		req := httptest.NewRequest(http.MethodGet, "/library/alpine", nil)
		req.Header.Set("Authorization", "Bearer valid-token")
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, req)
		require.Equal(t, http.StatusTemporaryRedirect, recorder.Code)
		require.Contains(t, recorder.Header().Get("Location"), "repository_id="+string(repositoryID))
	})

	t.Run("authenticated user without read access is not redirected", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		tokenSvc := tokenmocks.NewMockService(ctrl)
		passwordSvc := passwordmocks.NewMockService(ctrl)
		userRepo := repousermocks.NewMockUser(ctrl)
		authorizer := authz.NewMockAuthorizer(ctrl)
		userID := ulid.NewString()
		tokenSvc.EXPECT().Validate(gomock.Any(), "valid-token").Return("jti", string(userID), time.Now().Add(time.Hour), nil)
		userRepo.EXPECT().Get(gomock.Any(), string(userID)).Return(&models.User{ID: userID, Status: enums.UserStatusActive}, nil)
		authorizer.EXPECT().Namespace(gomock.Any(), gomock.Any(), string(namespaceID), enums.AuthRead).Return(false, nil)

		engine := newEngine(RedirectRepositoryConfig{
			Config:         &config.Configuration{HTTP: config.ConfigurationHTTP{Endpoint: "https://sigma.test"}},
			TokenSvc:       tokenSvc,
			PasswordSvc:    passwordSvc,
			UserRepository: userRepo,
			Authorizer:     authorizer,
		})
		req := httptest.NewRequest(http.MethodGet, "/library/alpine", nil)
		req.Header.Set("Authorization", "Bearer valid-token")
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, req)
		require.Equal(t, http.StatusNotFound, recorder.Code)
		require.Empty(t, recorder.Header().Get("Location"))
	})
}
