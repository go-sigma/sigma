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
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/dig"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/server"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	svcreplication "github.com/go-sigma/sigma/pkg/service/replication"
	"github.com/go-sigma/sigma/pkg/utils"
)

// Handler is the interface for replication handlers.
type Handler interface {
	ListRules(c *gin.Context, req *api.ListReplicationRuleRequest)
	CreateRule(c *gin.Context, req *api.PostReplicationRuleRequest)
	UpdateRule(c *gin.Context, req *api.PutReplicationRuleRequest)
	DeleteRule(c *gin.Context, req *api.DeleteReplicationRuleRequest)
	TriggerRule(c *gin.Context, req *api.TriggerReplicationRuleRequest)
	ListRuns(c *gin.Context, req *api.ListReplicationRunRequest)
	GetRun(c *gin.Context, req *api.GetReplicationRunRequest)
	ListTasks(c *gin.Context, req *api.ListReplicationTaskRequest)
	RetryTask(c *gin.Context, req *api.RetryReplicationTaskRequest)
}

var _ Handler = &handler{}

type handler struct {
	dig.In

	ReplicationSvc svcreplication.Service
}

// Initialize registers replication management routes.
func Initialize(e *gin.Engine, h handler) error {
	group := e.Group(consts.APIV1 + "/replication")
	group.GET("/rules/", server.WrapRequest(h.ListRules))
	group.POST("/rules/", server.WrapRequest(h.CreateRule))
	group.PUT("/rules/:id", server.WrapRequest(h.UpdateRule))
	group.DELETE("/rules/:id", server.WrapRequest(h.DeleteRule))
	group.POST("/rules/:id/trigger", server.WrapRequest(h.TriggerRule))
	group.GET("/runs/", server.WrapRequest(h.ListRuns))
	group.GET("/runs/:id", server.WrapRequest(h.GetRun))
	group.GET("/runs/:id/tasks/", server.WrapRequest(h.ListTasks))
	group.POST("/tasks/:id/retry", server.WrapRequest(h.RetryTask))
	return nil
}

func requireAdmin(c *gin.Context) bool {
	user, ok := utils.GetFromCtx[*models.User](c, consts.ContextUser)
	if !ok || user == nil {
		errcode.NewHTTPError(c, errcode.HTTPErrCodeUnauthorized)
		return false
	}
	if user.Role != enums.UserRoleAdmin && user.Role != enums.UserRoleRoot {
		errcode.NewHTTPError(c, errcode.HTTPErrCodeUnauthorized, "admin role is required")
		return false
	}
	return true
}

func handleError(c *gin.Context, err error) {
	if err == nil {
		return
	}
	if e, ok := errcode.AsType[errcode.ErrCode](err); ok {
		errcode.NewHTTPError(c, e)
		return
	}
	slog.Error("replication request failed", "err", err)
	errcode.NewHTTPError(c, errcode.HTTPErrCodeInternalError)
}

func formatTime(millis int64) string {
	return time.Unix(0, millis*int64(time.Millisecond)).UTC().Format(consts.DefaultTimePattern)
}

func toRuleItem(rule *models.ReplicationRule) api.ReplicationRuleItem {
	item := api.ReplicationRuleItem{
		ID:             string(rule.ID),
		Name:           rule.Name,
		NamespaceID:    string(rule.NamespaceID),
		DestEndpointID: string(rule.DestEndpointID),
		TriggerMode:    rule.TriggerMode,
		Cron:           rule.Cron,
		FilterRepo:     rule.FilterRepo,
		FilterTag:      rule.FilterTag,
		FilterLabels:   rule.FilterLabels,
		Override:       rule.Override,
		Prune:          rule.Prune,
		Enabled:        rule.Enabled,
		LastRunAt:      rule.LastRunAt,
		CreatedAt:      formatTime(rule.CreatedAt),
		UpdatedAt:      formatTime(rule.UpdatedAt),
	}
	if rule.SourceEndpointID != nil {
		v := string(*rule.SourceEndpointID)
		item.SourceEndpointID = &v
	}
	if rule.LastRunID != nil {
		v := string(*rule.LastRunID)
		item.LastRunID = &v
	}
	return item
}

func toRunItem(run *models.ReplicationRun) api.ReplicationRunItem {
	item := api.ReplicationRunItem{
		ID:           string(run.ID),
		RuleID:       string(run.RuleID),
		Trigger:      run.Trigger,
		Status:       run.Status,
		Message:      run.Message,
		StartedAt:    run.StartedAt,
		EndedAt:      run.EndedAt,
		Duration:     run.Duration,
		SuccessCount: run.SuccessCount,
		FailedCount:  run.FailedCount,
		CreatedAt:    formatTime(run.CreatedAt),
		UpdatedAt:    formatTime(run.UpdatedAt),
	}
	if run.Operator != nil {
		v := string(*run.Operator)
		item.Operator = &v
	}
	return item
}

func toTaskItem(task *models.ReplicationTask) api.ReplicationTaskItem {
	return api.ReplicationTaskItem{
		ID:         string(task.ID),
		RunID:      string(task.RunID),
		Action:     task.Action,
		Repository: task.Repository,
		Digest:     task.Digest,
		Tag:        task.Tag,
		Status:     task.Status,
		Message:    task.Message,
		Attempts:   task.Attempts,
		CreatedAt:  formatTime(task.CreatedAt),
		UpdatedAt:  formatTime(task.UpdatedAt),
	}
}

// ListRules lists replication rules.
//
//	@Summary	List replication rules
//	@Tags		Replication
//	@Router		/replication/rules/ [get]
//	@Success	200	{object}	api.ReplicationRuleListResponse
func (h *handler) ListRules(c *gin.Context, req *api.ListReplicationRuleRequest) {
	if !requireAdmin(c) {
		return
	}
	rules, total, err := h.ReplicationSvc.ListRules(c.Request.Context(), req.Name, req.Pagination, req.Sortable)
	if err != nil {
		handleError(c, err)
		return
	}
	items := make([]api.ReplicationRuleItem, 0, len(rules))
	for _, rule := range rules {
		items = append(items, toRuleItem(rule))
	}
	c.JSON(http.StatusOK, api.ReplicationRuleListResponse{Total: total, Items: items})
}

// CreateRule creates a replication rule.
//
//	@Summary	Create replication rule
//	@Tags		Replication
//	@Router		/replication/rules/ [post]
//	@Success	201	{object}	api.PostReplicationRuleResponse
func (h *handler) CreateRule(c *gin.Context, req *api.PostReplicationRuleRequest) {
	if !requireAdmin(c) {
		return
	}
	rule, err := h.ReplicationSvc.CreateRule(c.Request.Context(), *req)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, api.PostReplicationRuleResponse{ID: string(rule.ID)})
}

// UpdateRule updates a replication rule.
//
//	@Summary	Update replication rule
//	@Tags		Replication
//	@Router		/replication/rules/{id} [put]
//	@Success	204
func (h *handler) UpdateRule(c *gin.Context, req *api.PutReplicationRuleRequest) {
	if !requireAdmin(c) {
		return
	}
	if err := h.ReplicationSvc.UpdateRule(c.Request.Context(), req.ID, *req); err != nil {
		handleError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// DeleteRule deletes a replication rule.
//
//	@Summary	Delete replication rule
//	@Tags		Replication
//	@Router		/replication/rules/{id} [delete]
//	@Success	204
func (h *handler) DeleteRule(c *gin.Context, req *api.DeleteReplicationRuleRequest) {
	if !requireAdmin(c) {
		return
	}
	if err := h.ReplicationSvc.DeleteRule(c.Request.Context(), req.ID); err != nil {
		handleError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// TriggerRule manually triggers a replication rule.
//
//	@Summary	Trigger replication rule
//	@Tags		Replication
//	@Router		/replication/rules/{id}/trigger [post]
//	@Success	201	{object}	api.ReplicationRunItem
func (h *handler) TriggerRule(c *gin.Context, req *api.TriggerReplicationRuleRequest) {
	if !requireAdmin(c) {
		return
	}
	user, _ := utils.GetFromCtx[*models.User](c, consts.ContextUser)
	operatorID := ""
	if user != nil {
		operatorID = string(user.ID)
	}
	run, err := h.ReplicationSvc.TriggerRule(c.Request.Context(), req.ID, operatorID)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, toRunItem(run))
}

// ListRuns lists replication runs.
//
//	@Summary	List replication runs
//	@Tags		Replication
//	@Router		/replication/runs/ [get]
//	@Success	200	{object}	api.ReplicationRunListResponse
func (h *handler) ListRuns(c *gin.Context, req *api.ListReplicationRunRequest) {
	if !requireAdmin(c) {
		return
	}
	runs, total, err := h.ReplicationSvc.ListRuns(c.Request.Context(), req.RuleID, req.Pagination, req.Sortable)
	if err != nil {
		handleError(c, err)
		return
	}
	items := make([]api.ReplicationRunItem, 0, len(runs))
	for _, run := range runs {
		items = append(items, toRunItem(run))
	}
	c.JSON(http.StatusOK, api.ReplicationRunListResponse{Total: total, Items: items})
}

// GetRun gets a replication run.
//
//	@Summary	Get replication run
//	@Tags		Replication
//	@Router		/replication/runs/{id} [get]
//	@Success	200	{object}	api.ReplicationRunItem
func (h *handler) GetRun(c *gin.Context, req *api.GetReplicationRunRequest) {
	if !requireAdmin(c) {
		return
	}
	run, err := h.ReplicationSvc.GetRun(c.Request.Context(), req.ID)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, toRunItem(run))
}

// ListTasks lists tasks of a replication run.
//
//	@Summary	List replication tasks
//	@Tags		Replication
//	@Router		/replication/runs/{id}/tasks/ [get]
//	@Success	200	{object}	api.ReplicationTaskListResponse
func (h *handler) ListTasks(c *gin.Context, req *api.ListReplicationTaskRequest) {
	if !requireAdmin(c) {
		return
	}
	tasks, total, err := h.ReplicationSvc.ListTasks(c.Request.Context(), req.RunID, req.Pagination, req.Sortable)
	if err != nil {
		handleError(c, err)
		return
	}
	items := make([]api.ReplicationTaskItem, 0, len(tasks))
	for _, task := range tasks {
		items = append(items, toTaskItem(task))
	}
	c.JSON(http.StatusOK, api.ReplicationTaskListResponse{Total: total, Items: items})
}

// RetryTask retries a failed replication task.
//
//	@Summary	Retry replication task
//	@Tags		Replication
//	@Router		/replication/tasks/{id}/retry [post]
//	@Success	204
func (h *handler) RetryTask(c *gin.Context, req *api.RetryReplicationTaskRequest) {
	if !requireAdmin(c) {
		return
	}
	if err := h.ReplicationSvc.RetryTask(c.Request.Context(), req.ID); err != nil {
		handleError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
