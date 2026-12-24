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

package endpoint

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/dig"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/server/validators"
	svcendpoint "github.com/go-sigma/sigma/pkg/service/endpoint"
	endpointmocks "github.com/go-sigma/sigma/pkg/service/endpoint/mocks"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestInitialize(t *testing.T) {
	digCon := dig.New()
	require.NoError(t, digCon.Provide(func() svcendpoint.Service { return nil }))
	require.NoError(t, digCon.Provide(testkit.NewGin))
	require.NoError(t, digCon.Invoke(Initialize))
	require.NoError(t, digCon.Invoke(func(engine *gin.Engine) {
		routes := engine.Routes()
		require.Len(t, routes, 6)
		require.True(t, hasRoute(routes, http.MethodGet, "/api/v1/endpoints/available"))
		require.True(t, hasRoute(routes, http.MethodPost, "/api/v1/endpoints/:id/test"))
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

func TestEndpointHandlerRequiresAdmin(t *testing.T) {
	require.NoError(t, validators.Initialize())
	ctrl := gomock.NewController(t)
	svc := endpointmocks.NewMockEndpointService(ctrl)
	h := handler{EndpointSvc: svc}

	router := testkit.NewGin()
	router.Use(func(c *gin.Context) {
		c.Set(consts.ContextUser, &models.User{ID: "u1", Role: enums.UserRoleUser})
	})
	router.GET(consts.APIV1+"/endpoints/", func(c *gin.Context) {
		h.List(c, &api.ListRegistryEndpointRequest{})
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, consts.APIV1+"/endpoints/", nil)
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestEndpointHandlerListAndCreate(t *testing.T) {
	require.NoError(t, validators.Initialize())
	ctrl := gomock.NewController(t)
	svc := endpointmocks.NewMockEndpointService(ctrl)
	h := handler{EndpointSvc: svc}

	endpoint := &models.RegistryEndpoint{
		ID:         ulid.NewString(),
		Name:       "dockerhub",
		Endpoint:   "https://registry-1.docker.io",
		TLSVerify:  true,
		RetryCount: 3,
	}
	svc.EXPECT().ListEndpoints(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return([]*models.RegistryEndpoint{endpoint}, int64(1), nil)
	svc.EXPECT().CreateEndpoint(gomock.Any(), gomock.Any()).Return(endpoint, nil)

	router := testkit.NewGin()
	router.Use(func(c *gin.Context) {
		c.Set(consts.ContextUser, &models.User{ID: "u1", Role: enums.UserRoleAdmin})
	})
	router.GET(consts.APIV1+"/endpoints/", func(c *gin.Context) { h.List(c, &api.ListRegistryEndpointRequest{}) })
	router.POST(consts.APIV1+"/endpoints/", func(c *gin.Context) {
		h.Create(c, &api.PostRegistryEndpointRequest{Name: "dockerhub", Endpoint: "https://registry-1.docker.io"})
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, consts.APIV1+"/endpoints/", nil)
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), "dockerhub")

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, consts.APIV1+"/endpoints/", strings.NewReader(`{}`))
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code)
	require.Contains(t, rec.Body.String(), string(endpoint.ID))
}
