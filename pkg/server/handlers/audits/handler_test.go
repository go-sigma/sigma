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

package audits

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/dig"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/authz"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	svcaudits "github.com/go-sigma/sigma/pkg/service/audits"
	svcauditsmocks "github.com/go-sigma/sigma/pkg/service/audits/mocks"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestInitialize(t *testing.T) {
	digCon := dig.New()
	require.NoError(t, digCon.Provide(func() svcaudits.Service { return nil }))
	require.NoError(t, digCon.Provide(func() authz.Authorizer { return nil }))
	require.NoError(t, digCon.Provide(testkit.NewGin))
	require.NoError(t, digCon.Invoke(Initialize))
	require.NoError(t, digCon.Invoke(func(e *gin.Engine) {
		routes := e.Routes()
		require.Len(t, routes, 4)
		require.True(t, hasRoute(routes, http.MethodGet, "/api/v1/audits/"))
		require.True(t, hasRoute(routes, http.MethodGet, "/api/v1/namespaces/:namespace_id/audits/export"))
	}))
}

func hasRoute(routes gin.RoutesInfo, method, path string) bool {
	for _, route := range routes {
		if route.Method == method && route.Path == path {
			return true
		}
	}
	return false
}

func newAuditContext(user *models.User) (*gin.Context, *httptest.ResponseRecorder) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	if user != nil {
		c.Set(consts.ContextUser, user)
	}
	return c, rec
}

func testAudit() *models.Audit {
	ns := ulid.NewString()
	return &models.Audit{
		ID: ulid.NewString(), UserID: ulid.NewString(), Username: "alice", UserRole: "User", NamespaceID: &ns,
		Method: "POST", Path: "/api/v1/namespaces", Route: "/api/v1/namespaces/", Query: "password=secret&x=1",
		StatusCode: 201, ClientIP: "127.0.0.1", UserAgent: "ua", LatencyMs: 12, CreatedAt: 1700000000000,
	}
}

func TestListGlobalAndExport(t *testing.T) {
	ctrl := gomock.NewController(t)
	svc := svcauditsmocks.NewMockAuditService(ctrl)
	h := handler{AuditSvc: svc, Authorizer: authz.NewMockAuthorizer(ctrl)}
	item := testAudit()
	admin := &models.User{ID: ulid.NewString(), Role: enums.UserRoleAdmin}

	svc.EXPECT().List(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return([]*models.Audit{item}, int64(1), nil)
	c, rec := newAuditContext(admin)
	h.ListGlobal(c, &api.ListAuditRequest{})
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), "alice")
	require.Contains(t, rec.Body.String(), "password=%2A%2A%2A")
	require.Contains(t, rec.Body.String(), "201")

	// Time range validation.
	c, rec = newAuditContext(admin)
	invalidRange := api.AuditFilter{StartAt: new(int64(20)), EndAt: new(int64(10))}
	h.ListGlobal(c, &api.ListAuditRequest{AuditFilter: invalidRange})
	require.Equal(t, http.StatusBadRequest, rec.Code)

	// Generic service error maps to 500.
	svc.EXPECT().List(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, int64(0), errors.New("boom"))
	c, rec = newAuditContext(admin)
	h.ListGlobal(c, &api.ListAuditRequest{})
	require.Equal(t, http.StatusInternalServerError, rec.Code)

	// Non-admin is rejected.
	c, rec = newAuditContext(&models.User{ID: ulid.NewString(), Role: enums.UserRoleUser})
	h.ListGlobal(c, &api.ListAuditRequest{})
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	c, rec = newAuditContext(nil)
	h.ListGlobal(c, &api.ListAuditRequest{})
	require.Equal(t, http.StatusUnauthorized, rec.Code)

	// CSV export redacts sensitive query values and escapes formulas.
	item.Path = "=cmd"
	svc.EXPECT().ListAll(gomock.Any(), gomock.Any(), gomock.Any()).Return([]*models.Audit{item}, nil)
	c, rec = newAuditContext(admin)
	h.ExportGlobal(c, &api.ListAuditRequest{})
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Header().Get(consts.HeaderContentType), "text/csv")
	require.Contains(t, rec.Body.String(), "'=cmd")
	require.Contains(t, rec.Body.String(), "password=%2A%2A%2A")

	svc.EXPECT().ListAll(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, errcode.HTTPErrCodeInternalError.Detail("list failed"))
	c, rec = newAuditContext(admin)
	h.ExportGlobal(c, &api.ListAuditRequest{})
	require.Equal(t, http.StatusInternalServerError, rec.Code)
}

func TestListNamespaceAndExport(t *testing.T) {
	ctrl := gomock.NewController(t)
	svc := svcauditsmocks.NewMockAuditService(ctrl)
	authorizer := authz.NewMockAuthorizer(ctrl)
	h := handler{AuditSvc: svc, Authorizer: authorizer}
	ns := string(ulid.NewString())
	user := &models.User{ID: ulid.NewString(), Role: enums.UserRoleUser}
	item := testAudit()

	authorizer.EXPECT().Namespace(gomock.Any(), *user, ns, enums.AuthManage).Return(true, nil)
	svc.EXPECT().List(gomock.Any(), gomock.Any(), &ns, gomock.Any(), gomock.Any()).Return([]*models.Audit{item}, int64(1), nil)
	c, rec := newAuditContext(user)
	h.ListNamespace(c, &api.ListNamespaceAuditRequest{NamespaceID: ns})
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), "alice")

	// Unauthorized namespace access.
	authorizer.EXPECT().Namespace(gomock.Any(), *user, ns, enums.AuthManage).Return(false, nil)
	c, rec = newAuditContext(user)
	h.ListNamespace(c, &api.ListNamespaceAuditRequest{NamespaceID: ns})
	require.Equal(t, http.StatusUnauthorized, rec.Code)

	// Missing namespace.
	authorizer.EXPECT().Namespace(gomock.Any(), *user, ns, enums.AuthManage).Return(false, errcode.HTTPErrCodeNotFound.Detail("missing"))
	c, rec = newAuditContext(user)
	h.ListNamespace(c, &api.ListNamespaceAuditRequest{NamespaceID: ns})
	require.Equal(t, http.StatusInternalServerError, rec.Code)

	authorizer.EXPECT().Namespace(gomock.Any(), *user, ns, enums.AuthManage).Return(false, errors.New("boom"))
	c, rec = newAuditContext(user)
	h.ListNamespace(c, &api.ListNamespaceAuditRequest{NamespaceID: ns})
	require.Equal(t, http.StatusInternalServerError, rec.Code)

	// Unauthenticated.
	c, rec = newAuditContext(nil)
	h.ListNamespace(c, &api.ListNamespaceAuditRequest{NamespaceID: ns})
	require.Equal(t, http.StatusUnauthorized, rec.Code)

	// Export namespace CSV.
	authorizer.EXPECT().Namespace(gomock.Any(), *user, ns, enums.AuthManage).Return(true, nil)
	svc.EXPECT().ListAll(gomock.Any(), gomock.Any(), &ns).Return([]*models.Audit{item}, nil)
	c, rec = newAuditContext(user)
	h.ExportNamespace(c, &api.ListNamespaceAuditRequest{NamespaceID: ns})
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Header().Get("Content-Disposition"), "namespace-audits.csv")

	// Invalid time range on namespace list.
	authorizer.EXPECT().Namespace(gomock.Any(), *user, ns, enums.AuthManage).Return(true, nil)
	c, rec = newAuditContext(user)
	invalidRange := api.AuditFilter{StartAt: new(int64(20)), EndAt: new(int64(10))}
	h.ListNamespace(c, &api.ListNamespaceAuditRequest{NamespaceID: ns, AuditFilter: invalidRange})
	require.Equal(t, http.StatusBadRequest, rec.Code)
}
