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

package replication

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/dig"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	svcreplication "github.com/go-sigma/sigma/pkg/service/replication"
	replicationmocks "github.com/go-sigma/sigma/pkg/service/replication/mocks"
	"github.com/go-sigma/sigma/pkg/testkit"
)

func TestInitialize(t *testing.T) {
	digCon := dig.New()
	require.NoError(t, digCon.Provide(func() svcreplication.Service { return nil }))
	require.NoError(t, digCon.Provide(testkit.NewGin))
	require.NoError(t, digCon.Invoke(Initialize))
	require.NoError(t, digCon.Invoke(func(engine *gin.Engine) {
		routes := engine.Routes()
		require.Len(t, routes, 9)
		require.True(t, hasRoute(routes, http.MethodGet, "/api/v1/replication/rules/"))
		require.True(t, hasRoute(routes, http.MethodPost, "/api/v1/replication/rules/:id/trigger"))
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

func TestReplicationHandlerRequiresAdmin(t *testing.T) {
	ctrl := gomock.NewController(t)
	svc := replicationmocks.NewMockReplicationService(ctrl)
	h := handler{ReplicationSvc: svc}
	router := testkit.NewGin()
	router.Use(func(c *gin.Context) {
		c.Set(consts.ContextUser, &models.User{ID: "u1", Role: enums.UserRoleUser})
	})
	router.GET(consts.APIV1+"/replication/rules/", func(c *gin.Context) {
		h.ListRules(c, &api.ListReplicationRuleRequest{})
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, consts.APIV1+"/replication/rules/", nil)
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
}
