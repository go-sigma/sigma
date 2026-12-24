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
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	svcreplication "github.com/go-sigma/sigma/pkg/service/replication"
	replicationmocks "github.com/go-sigma/sigma/pkg/service/replication/mocks"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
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

func newAdminContext() (*gin.Context, *httptest.ResponseRecorder) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	c.Set(consts.ContextUser, &models.User{ID: "u1", Role: enums.UserRoleAdmin})
	return c, recorder
}

func TestReplicationHandlerRules(t *testing.T) {
	ctrl := gomock.NewController(t)
	svc := replicationmocks.NewMockReplicationService(ctrl)
	h := handler{ReplicationSvc: svc}
	now := int64(1700000000000)
	lastRun := ulid.NewString()
	source := ulid.NewString()
	rule := &models.ReplicationRule{
		ID: ulid.NewString(), Name: "rule", NamespaceID: ulid.NewString(),
		SourceEndpointID: &source, DestEndpointID: ulid.NewString(),
		TriggerMode: enums.ReplicationTriggerModeEvent, Cron: new("*/5 * * * *"),
		FilterRepo: new("mirror/"), FilterTag: new("^v"), FilterLabels: new("a=b"),
		Override: true, Prune: true, Enabled: true, LastRunID: &lastRun, LastRunAt: &now,
		CreatedAt: now, UpdatedAt: now,
	}
	ruleNoSource := &models.ReplicationRule{
		ID: ulid.NewString(), Name: "rule2", NamespaceID: ulid.NewString(),
		DestEndpointID: ulid.NewString(), TriggerMode: enums.ReplicationTriggerModeManual,
		CreatedAt: now, UpdatedAt: now,
	}
	svc.EXPECT().ListRules(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return([]*models.ReplicationRule{rule, ruleNoSource}, int64(2), nil)
	svc.EXPECT().CreateRule(gomock.Any(), gomock.Any()).Return(rule, nil)
	svc.EXPECT().UpdateRule(gomock.Any(), string(rule.ID), gomock.Any()).Return(nil)
	svc.EXPECT().DeleteRule(gomock.Any(), string(rule.ID)).Return(nil)

	c, rec := newAdminContext()
	h.ListRules(c, &api.ListReplicationRuleRequest{})
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), "rule2")

	c, rec = newAdminContext()
	h.CreateRule(c, &api.PostReplicationRuleRequest{Name: "rule", NamespaceID: string(rule.NamespaceID), DestEndpointID: string(rule.DestEndpointID), TriggerMode: enums.ReplicationTriggerModeEvent})
	require.Equal(t, http.StatusCreated, rec.Code)
	require.Contains(t, rec.Body.String(), string(rule.ID))

	c, rec = newAdminContext()
	h.UpdateRule(c, &api.PutReplicationRuleRequest{ID: string(rule.ID)})
	c.Writer.WriteHeaderNow()
	require.Equal(t, http.StatusNoContent, rec.Code)

	c, rec = newAdminContext()
	h.DeleteRule(c, &api.DeleteReplicationRuleRequest{ID: string(rule.ID)})
	c.Writer.WriteHeaderNow()
	require.Equal(t, http.StatusNoContent, rec.Code)
}

func TestReplicationHandlerRunsAndTasks(t *testing.T) {
	ctrl := gomock.NewController(t)
	svc := replicationmocks.NewMockReplicationService(ctrl)
	h := handler{ReplicationSvc: svc}
	now := int64(1700000000000)
	operator := ulid.NewString()
	ruleID := ulid.NewString()
	run := &models.ReplicationRun{
		ID: ulid.NewString(), RuleID: ruleID, Trigger: enums.ReplicationTriggerModeManual,
		Status: enums.ReplicationRunStatusSuccess, Operator: &operator, Message: new("ok"),
		StartedAt: &now, EndedAt: &now, Duration: new(int64(10)), SuccessCount: 2, FailedCount: 1,
		CreatedAt: now, UpdatedAt: now,
	}
	runNoOperator := &models.ReplicationRun{
		ID: ulid.NewString(), RuleID: ruleID, Trigger: enums.ReplicationTriggerModeEvent,
		Status: enums.ReplicationRunStatusDoing, CreatedAt: now, UpdatedAt: now,
	}
	task := &models.ReplicationTask{
		ID: ulid.NewString(), RunID: run.ID, Action: enums.ReplicationActionPush,
		Repository: "mirror/app", Digest: "sha256:a", Tag: "latest",
		Status: enums.TaskCommonStatusFailed, Message: new("boom"), Attempts: 2,
		CreatedAt: now, UpdatedAt: now,
	}
	taskNoMessage := &models.ReplicationTask{
		ID: ulid.NewString(), RunID: run.ID, Action: enums.ReplicationActionDelete,
		Repository: "mirror/app", Tag: "old", Status: enums.TaskCommonStatusSuccess,
		CreatedAt: now, UpdatedAt: now,
	}
	svc.EXPECT().TriggerRule(gomock.Any(), string(ruleID), "u1").Return(run, nil)
	svc.EXPECT().ListRuns(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return([]*models.ReplicationRun{run, runNoOperator}, int64(2), nil)
	svc.EXPECT().GetRun(gomock.Any(), string(run.ID)).Return(run, nil)
	svc.EXPECT().ListTasks(gomock.Any(), string(run.ID), gomock.Any(), gomock.Any()).Return([]*models.ReplicationTask{task, taskNoMessage}, int64(2), nil)
	svc.EXPECT().RetryTask(gomock.Any(), string(task.ID)).Return(nil)

	c, rec := newAdminContext()
	h.TriggerRule(c, &api.TriggerReplicationRuleRequest{ID: string(ruleID)})
	require.Equal(t, http.StatusCreated, rec.Code)
	require.Contains(t, rec.Body.String(), string(run.ID))

	c, rec = newAdminContext()
	h.ListRuns(c, &api.ListReplicationRunRequest{})
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), string(runNoOperator.ID))

	c, rec = newAdminContext()
	h.GetRun(c, &api.GetReplicationRunRequest{ID: string(run.ID)})
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), "Success")

	c, rec = newAdminContext()
	h.ListTasks(c, &api.ListReplicationTaskRequest{RunID: string(run.ID)})
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), "mirror/app")

	c, rec = newAdminContext()
	h.RetryTask(c, &api.RetryReplicationTaskRequest{ID: string(task.ID)})
	c.Writer.WriteHeaderNow()
	require.Equal(t, http.StatusNoContent, rec.Code)
}

func TestReplicationHandlerErrors(t *testing.T) {
	ctrl := gomock.NewController(t)
	svc := replicationmocks.NewMockReplicationService(ctrl)
	h := handler{ReplicationSvc: svc}

	svc.EXPECT().ListRules(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, int64(0), errors.New("boom"))
	c, rec := newAdminContext()
	h.ListRules(c, &api.ListReplicationRuleRequest{})
	require.Equal(t, http.StatusInternalServerError, rec.Code)

	svc.EXPECT().GetRun(gomock.Any(), gomock.Any()).Return(nil, errcode.HTTPErrCodeNotFound.Detail("missing"))
	c, rec = newAdminContext()
	h.GetRun(c, &api.GetReplicationRunRequest{ID: "missing"})
	require.Equal(t, http.StatusNotFound, rec.Code)
}
