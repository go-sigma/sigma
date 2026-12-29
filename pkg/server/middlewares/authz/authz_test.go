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

package authz

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/authz"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
)

// stubAuthorizer only answers the middleware call; the embedded interface panics if another
// method is used, which would mean the test exercised an unexpected path.
type stubAuthorizer struct {
	authz.Authorizer
	allowed          bool
	calls            int
	namespaceAllowed bool
	namespaceCalls   int
	namespaceID      string
	namespaceAuth    enums.Auth
}

func (s *stubAuthorizer) Authorize(_ context.Context, _ string, _ bool, _ string, _ string) (bool, error) {
	s.calls++
	return s.allowed, nil
}

func (s *stubAuthorizer) Namespace(_ context.Context, _ models.User, namespaceID string, auth enums.Auth) (bool, error) {
	s.namespaceCalls++
	s.namespaceID = namespaceID
	s.namespaceAuth = auth
	return s.namespaceAllowed, nil
}

func TestAuthzSelfScopedPaths(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name               string
		role               enums.UserRole
		status             enums.UserStatus
		method             string
		path               string
		authorizerAllows   bool
		namespaceAllows    bool
		wantStatus         int
		wantCalls          int
		wantNamespaceCalls int
		wantNamespaceID    string
		wantNamespaceAuth  enums.Auth
	}{
		{name: "self profile", role: enums.UserRoleUser, method: http.MethodGet, path: "/api/v1/users/self", wantStatus: http.StatusOK},
		{name: "self update", role: enums.UserRoleUser, method: http.MethodPut, path: "/api/v1/users/self", wantStatus: http.StatusOK},
		{name: "self reset password", role: enums.UserRoleUser, method: http.MethodPut, path: "/api/v1/users/self/reset-password", wantStatus: http.StatusOK},
		{name: "logout", role: enums.UserRoleUser, method: http.MethodPost, path: "/api/v1/users/logout", wantStatus: http.StatusOK},
		{name: "password validator", role: enums.UserRoleUser, method: http.MethodPost, path: "/api/v1/validators/password", wantStatus: http.StatusOK},
		{name: "system config", role: enums.UserRoleUser, method: http.MethodGet, path: "/api/v1/systems/config", wantStatus: http.StatusOK},
		{name: "overview", role: enums.UserRoleUser, method: http.MethodGet, path: "/api/v1/overview", wantStatus: http.StatusOK},
		{name: "daily activity", role: enums.UserRoleUser, method: http.MethodGet, path: "/api/v1/activity/daily", wantStatus: http.StatusOK},
		{name: "daily builds", role: enums.UserRoleUser, method: http.MethodGet, path: "/api/v1/builds/daily", wantStatus: http.StatusOK},
		{name: "activity heatmap", role: enums.UserRoleUser, method: http.MethodGet, path: "/api/v1/users/01a1/activity/heatmap", wantStatus: http.StatusOK},
		{name: "user list read allowed", role: enums.UserRoleUser, method: http.MethodGet, path: "/api/v1/users/", wantStatus: http.StatusOK},
		{name: "user create stays denied", role: enums.UserRoleUser, method: http.MethodPost, path: "/api/v1/users/", wantStatus: http.StatusUnauthorized},
		{name: "token endpoint", role: enums.UserRoleUser, method: http.MethodGet, path: "/api/v1/tokens", wantStatus: http.StatusOK},
		{name: "anonymous token endpoint allowed", role: enums.UserRoleAnonymous, method: http.MethodGet, path: "/api/v1/tokens", wantStatus: http.StatusOK},
		{name: "endpoints available", role: enums.UserRoleUser, method: http.MethodGet, path: "/api/v1/endpoints/available", wantStatus: http.StatusOK},
		{name: "endpoints management stays denied", role: enums.UserRoleUser, method: http.MethodGet, path: "/api/v1/endpoints/", wantStatus: http.StatusUnauthorized},
		{name: "coderepos allowed", role: enums.UserRoleUser, method: http.MethodGet, path: "/api/v1/coderepos/providers", wantStatus: http.StatusOK},
		{name: "anonymous coderepos denied", role: enums.UserRoleAnonymous, method: http.MethodGet, path: "/api/v1/coderepos/providers", wantStatus: http.StatusUnauthorized},
		{name: "webhooks allowed for handler checks", role: enums.UserRoleUser, method: http.MethodGet, path: "/api/v1/webhooks/", wantStatus: http.StatusOK},
		{name: "daemons namespace list allowed", role: enums.UserRoleUser, method: http.MethodGet, path: "/api/v1/daemons/?namespace_id=ns-1", namespaceAllows: true, wantStatus: http.StatusOK, wantNamespaceCalls: 1, wantNamespaceID: "ns-1", wantNamespaceAuth: enums.AuthRead},
		{name: "daemons namespace list denied", role: enums.UserRoleUser, method: http.MethodGet, path: "/api/v1/daemons/?namespace_id=ns-1", wantStatus: http.StatusUnauthorized, wantNamespaceCalls: 1, wantNamespaceID: "ns-1", wantNamespaceAuth: enums.AuthRead},
		{name: "daemons global list denied", role: enums.UserRoleUser, method: http.MethodGet, path: "/api/v1/daemons/", wantStatus: http.StatusUnauthorized},
		{name: "daemon runner create uses manage", role: enums.UserRoleUser, method: http.MethodPost, path: "/api/v1/daemons/gc-repository/ns-1/runners/", namespaceAllows: true, wantStatus: http.StatusOK, wantNamespaceCalls: 1, wantNamespaceID: "ns-1", wantNamespaceAuth: enums.AuthManage},
		{name: "daemon runners read uses read", role: enums.UserRoleUser, method: http.MethodGet, path: "/api/v1/daemons/gc-tag/ns-1/runners/", namespaceAllows: true, wantStatus: http.StatusOK, wantNamespaceCalls: 1, wantNamespaceID: "ns-1", wantNamespaceAuth: enums.AuthRead},
		{name: "global blob gc stays denied", role: enums.UserRoleUser, method: http.MethodPut, path: "/api/v1/daemons/gc-blob/0/", namespaceAllows: true, wantStatus: http.StatusUnauthorized},
		{name: "namespace list with pagination", role: enums.UserRoleUser, method: http.MethodGet, path: "/api/v1/namespaces/?limit=20", wantStatus: http.StatusOK},
		{name: "anonymous can list namespaces", role: enums.UserRoleAnonymous, method: http.MethodGet, path: "/api/v1/namespaces/", wantStatus: http.StatusOK},
		{name: "anonymous can head namespaces", role: enums.UserRoleAnonymous, method: http.MethodHead, path: "/api/v1/namespaces/", wantStatus: http.StatusOK},
		{name: "anonymous cannot create namespace", role: enums.UserRoleAnonymous, method: http.MethodPost, path: "/api/v1/namespaces/", wantStatus: http.StatusUnauthorized},
		{name: "anonymous cannot create namespace with query", role: enums.UserRoleAnonymous, method: http.MethodPost, path: "/api/v1/namespaces/?limit=20", wantStatus: http.StatusUnauthorized},
		{name: "anonymous cannot update namespace collection", role: enums.UserRoleAnonymous, method: http.MethodPut, path: "/api/v1/namespaces/", wantStatus: http.StatusUnauthorized},
		{name: "authenticated user can create namespace", role: enums.UserRoleUser, method: http.MethodPost, path: "/api/v1/namespaces/", wantStatus: http.StatusOK},
		{name: "authenticated user cannot delete namespace collection", role: enums.UserRoleUser, method: http.MethodDelete, path: "/api/v1/namespaces/", wantStatus: http.StatusUnauthorized},
		{name: "namespace allowed by authorizer", role: enums.UserRoleUser, method: http.MethodGet, path: "/api/v1/namespaces/01a1", authorizerAllows: true, wantStatus: http.StatusOK, wantCalls: 1},
		{name: "namespace denied by authorizer", role: enums.UserRoleUser, method: http.MethodGet, path: "/api/v1/namespaces/01a1", wantStatus: http.StatusUnauthorized, wantCalls: 1},
		{name: "admin bypasses the authorizer", role: enums.UserRoleAdmin, method: http.MethodGet, path: "/api/v1/users/", wantStatus: http.StatusOK},
		{name: "inactive user denied", role: enums.UserRoleUser, status: enums.UserStatusInactive, method: http.MethodGet, path: "/api/v1/overview", wantStatus: http.StatusUnauthorized},
		{name: "inactive admin denied", role: enums.UserRoleRoot, status: enums.UserStatusInactive, method: http.MethodGet, path: "/api/v1/users/", wantStatus: http.StatusUnauthorized},
		{name: "encoded password reset denied", role: enums.UserRoleUser, method: http.MethodPut, path: "/%61pi/v1/users/01a1/reset-password", wantStatus: http.StatusUnauthorized},
		{name: "encoded namespace denied", role: enums.UserRoleUser, method: http.MethodGet, path: "/%61pi/v1/namespaces/01a1", wantStatus: http.StatusUnauthorized, wantCalls: 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			authorizer := &stubAuthorizer{allowed: test.authorizerAllows, namespaceAllowed: test.namespaceAllows}
			engine := gin.New()
			engine.Use(func(c *gin.Context) {
				c.Set(consts.ContextUser, &models.User{ID: "01a1", Role: test.role, Status: test.status})
				c.Next()
			})
			engine.Use(AuthzWithConfig(Config{Authorizer: authorizer}))
			engine.Any("/*path", func(c *gin.Context) { c.Status(http.StatusOK) })

			request := httptest.NewRequest(test.method, test.path, nil)
			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, request)

			require.Equal(t, test.wantStatus, recorder.Code)
			require.Equal(t, test.wantCalls, authorizer.calls)
			require.Equal(t, test.wantNamespaceCalls, authorizer.namespaceCalls)
			require.Equal(t, test.wantNamespaceID, authorizer.namespaceID)
			require.Equal(t, test.wantNamespaceAuth, authorizer.namespaceAuth)
		})
	}
}
