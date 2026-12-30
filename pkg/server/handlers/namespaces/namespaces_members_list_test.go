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

package namespaces

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/server"
	namespacesmocks "github.com/go-sigma/sigma/pkg/service/namespaces/mocks"
	"github.com/go-sigma/sigma/pkg/testkit"
)

func newNamespaceMembersRouter(h handler, user *models.User) *gin.Engine {
	router := testkit.NewGin()
	router.Use(func(c *gin.Context) {
		if user != nil {
			c.Set(consts.ContextUser, user)
		}
	})
	router.GET(consts.APIV1+"/namespaces/:namespace_id/members/", server.WrapRequest(h.ListNamespaceMembers))
	return router
}

func TestListNamespaceMembersRequiresMembership(t *testing.T) {
	ctrl := gomock.NewController(t)
	serviceObj := namespacesmocks.NewMockNamespaceService(ctrl)
	authorizer := fakeAuthorizer{
		namespaceRole: func(context.Context, models.User, string) (*enums.NamespaceRole, error) {
			return nil, gorm.ErrRecordNotFound
		},
	}
	router := newNamespaceMembersRouter(handler{NsSvc: serviceObj, Authorizer: authorizer}, &models.User{ID: "10", Role: enums.UserRoleUser})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, consts.APIV1+"/namespaces/1/members/", nil)
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.NotContains(t, rec.Body.String(), "alice")
}

func TestListNamespaceMembersAllowsMember(t *testing.T) {
	ctrl := gomock.NewController(t)
	serviceObj := namespacesmocks.NewMockNamespaceService(ctrl)
	serviceObj.EXPECT().
		ListNamespaceMembers(gomock.Any(), "1", nil, gomock.Any(), gomock.Any()).
		Return([]*models.NamespaceMember{{
			ID:          "member-1",
			NamespaceID: "1",
			UserID:      "20",
			Role:        enums.NamespaceRoleReader,
			User:        models.User{ID: "20", Username: "alice"},
		}}, int64(1), nil)
	authorizer := fakeAuthorizer{
		namespaceRole: func(_ context.Context, _ models.User, namespaceID string) (*enums.NamespaceRole, error) {
			require.Equal(t, "1", namespaceID)
			role := enums.NamespaceRoleReader
			return &role, nil
		},
	}
	router := newNamespaceMembersRouter(handler{NsSvc: serviceObj, Authorizer: authorizer}, &models.User{ID: "10", Role: enums.UserRoleUser})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, consts.APIV1+"/namespaces/1/members/", nil)
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"username":"alice"`)
}

func TestListNamespaceMembersAllowsAdminWithoutMembership(t *testing.T) {
	ctrl := gomock.NewController(t)
	serviceObj := namespacesmocks.NewMockNamespaceService(ctrl)
	serviceObj.EXPECT().
		ListNamespaceMembers(gomock.Any(), "1", nil, gomock.Any(), gomock.Any()).
		Return(nil, int64(0), nil)
	router := newNamespaceMembersRouter(handler{NsSvc: serviceObj}, &models.User{ID: "10", Role: enums.UserRoleAdmin})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, consts.APIV1+"/namespaces/1/members/", nil)
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
}
