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
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/dig"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/authz"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/server"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	svcaudits "github.com/go-sigma/sigma/pkg/service/audits"
	"github.com/go-sigma/sigma/pkg/utils"
)

// Handler is the interface for audit query handlers.
type Handler interface {
	ListGlobal(c *gin.Context, req *api.ListAuditRequest)
	ListNamespace(c *gin.Context, req *api.ListNamespaceAuditRequest)
}

var _ Handler = &handler{}

type handler struct {
	dig.In

	AuditSvc   svcaudits.Service
	Authorizer authz.Authorizer
}

// Initialize registers audit query routes.
func Initialize(e *gin.Engine, h handler) error {
	group := e.Group(consts.APIV1)
	group.GET("/audits/", server.WrapRequest(h.ListGlobal))

	namespaceGroup := group.Group("/namespaces/:namespace_id/audits")
	namespaceGroup.GET("/", server.WrapRequest(h.ListNamespace))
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

func (h *handler) authorizeNamespace(c *gin.Context, namespaceID string) bool {
	user, ok := utils.GetFromCtx[*models.User](c, consts.ContextUser)
	if !ok || user == nil {
		errcode.NewHTTPError(c, errcode.HTTPErrCodeUnauthorized)
		return false
	}
	checked, err := h.Authorizer.Namespace(c.Request.Context(), *user, namespaceID, enums.AuthManage)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			errcode.NewHTTPError(c, errcode.HTTPErrCodeNotFound, "namespace not found")
			return false
		}
		errcode.NewHTTPError(c, errcode.HTTPErrCodeInternalError, err.Error())
		return false
	}
	if !checked {
		errcode.NewHTTPError(c, errcode.HTTPErrCodeUnauthorized, "no permission with this api")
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
	slog.Error("audit request failed", "err", err)
	errcode.NewHTTPError(c, errcode.HTTPErrCodeInternalError)
}

func validateTimeRange(filter api.AuditFilter) error {
	if filter.StartAt != nil && filter.EndAt != nil && *filter.StartAt > *filter.EndAt {
		return errcode.HTTPErrCodeBadRequest.Detail("start_at must be less than or equal to end_at")
	}
	return nil
}

func toAuditItem(obj *models.Audit) api.AuditItem {
	item := api.AuditItem{
		ID:         string(obj.ID),
		UserID:     string(obj.UserID),
		Username:   obj.Username,
		UserRole:   obj.UserRole,
		Method:     obj.Method,
		Path:       obj.Path,
		Route:      obj.Route,
		Query:      redactQuery(obj.Query),
		StatusCode: obj.StatusCode,
		ClientIP:   obj.ClientIP,
		UserAgent:  obj.UserAgent,
		LatencyMs:  obj.LatencyMs,
		CreatedAt:  time.UnixMilli(obj.CreatedAt).UTC().Format(consts.DefaultTimePattern),
	}
	if obj.NamespaceID != nil {
		value := string(*obj.NamespaceID)
		item.NamespaceID = &value
	}
	return item
}

// ListGlobal lists audit records across all namespaces.
//
//	@Summary	List audit records
//	@Tags		Audit
//	@Router		/audits/ [get]
//	@Success	200	{object}	api.AuditListResponse
func (h *handler) ListGlobal(c *gin.Context, req *api.ListAuditRequest) {
	if !requireAdmin(c) {
		return
	}
	if err := validateTimeRange(req.AuditFilter); err != nil {
		handleError(c, err)
		return
	}
	items, total, err := h.AuditSvc.List(c.Request.Context(), req.AuditFilter, req.NamespaceID, req.Pagination, req.Sortable)
	if err != nil {
		handleError(c, err)
		return
	}
	resp := api.AuditListResponse{Total: total, Items: make([]api.AuditItem, 0, len(items))}
	for _, item := range items {
		resp.Items = append(resp.Items, toAuditItem(item))
	}
	c.JSON(http.StatusOK, resp)
}

// ListNamespace lists audit records of one namespace.
//
//	@Summary	List namespace audit records
//	@Tags		Audit
//	@Router		/namespaces/{namespace_id}/audits/ [get]
//	@Success	200	{object}	api.AuditListResponse
func (h *handler) ListNamespace(c *gin.Context, req *api.ListNamespaceAuditRequest) {
	if !h.authorizeNamespace(c, req.NamespaceID) {
		return
	}
	if err := validateTimeRange(req.AuditFilter); err != nil {
		handleError(c, err)
		return
	}
	namespaceID := req.NamespaceID
	items, total, err := h.AuditSvc.List(c.Request.Context(), req.AuditFilter, &namespaceID, req.Pagination, req.Sortable)
	if err != nil {
		handleError(c, err)
		return
	}
	resp := api.AuditListResponse{Total: total, Items: make([]api.AuditItem, 0, len(items))}
	for _, item := range items {
		resp.Items = append(resp.Items, toAuditItem(item))
	}
	c.JSON(http.StatusOK, resp)
}

func redactQuery(raw string) string {
	if raw == "" {
		return ""
	}
	values, err := url.ParseQuery(raw)
	if err != nil {
		return raw
	}
	changed := false
	for key := range values {
		lower := strings.ToLower(key)
		if strings.Contains(lower, "token") || strings.Contains(lower, "password") || strings.Contains(lower, "secret") || strings.Contains(lower, "authorization") {
			for i := range values[key] {
				values[key][i] = "***"
			}
			changed = true
		}
	}
	if !changed {
		return raw
	}
	return values.Encode()
}
