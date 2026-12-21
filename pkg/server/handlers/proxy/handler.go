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

package proxy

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
	svcproxy "github.com/go-sigma/sigma/pkg/service/proxy"
	"github.com/go-sigma/sigma/pkg/utils"
	"github.com/go-sigma/sigma/pkg/utils/ptr"
)

// Handler is the interface for proxy upstream management handlers.
type Handler interface {
	ListAvailable(c *gin.Context)
	List(c *gin.Context, req *api.ListProxyUpstreamRequest)
	Create(c *gin.Context, req *api.PostProxyUpstreamRequest)
	Update(c *gin.Context, req *api.PutProxyUpstreamRequest)
	Delete(c *gin.Context, req *api.DeleteProxyUpstreamRequest)
	Test(c *gin.Context, req *api.TestProxyUpstreamRequest)
}

var _ Handler = &handler{}

type handler struct {
	dig.In

	ProxySvc svcproxy.Service
}

// Initialize registers proxy management routes.
func Initialize(e *gin.Engine, h handler) error {
	group := e.Group(consts.APIV1 + "/systems/proxy/upstreams")
	group.GET("/available", h.ListAvailable)
	group.GET("/", server.WrapRequest(h.List))
	group.POST("/", server.WrapRequest(h.Create))
	group.PUT("/:id", server.WrapRequest(h.Update))
	group.DELETE("/:id", server.WrapRequest(h.Delete))
	group.POST("/:id/test", server.WrapRequest(h.Test))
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

func toProxyUpstreamItem(upstream *models.ProxyUpstream) api.ProxyUpstreamItem {
	return api.ProxyUpstreamItem{
		ID:          string(upstream.ID),
		Name:        upstream.Name,
		Endpoint:    upstream.Endpoint,
		Username:    ptr.To(upstream.Username),
		HasPassword: upstream.Password != nil && *upstream.Password != "",
		HasToken:    upstream.Token != nil && *upstream.Token != "",
		TLSVerify:   upstream.TLSVerify,
		RetryCount:  upstream.RetryCount,
		CreatedAt:   time.Unix(0, upstream.CreatedAt*int64(time.Millisecond)).UTC().Format(consts.DefaultTimePattern),
		UpdatedAt:   time.Unix(0, upstream.UpdatedAt*int64(time.Millisecond)).UTC().Format(consts.DefaultTimePattern),
	}
}

func handleError(c *gin.Context, err error) {
	if err == nil {
		return
	}
	if e, ok := errcode.AsType[errcode.ErrCode](err); ok {
		errcode.NewHTTPError(c, e)
		return
	}
	slog.Error("proxy upstream request failed", "err", err)
	errcode.NewHTTPError(c, errcode.HTTPErrCodeInternalError)
}

// ListAvailable lists proxy upstreams for namespace configuration.
//
//	@Summary	List available proxy upstreams
//	@Tags		Proxy
//	@Accept		json
//	@Produce	json
//	@Router		/systems/proxy/upstreams/available [get]
//	@Success	200	{object}	[]api.ProxyUpstreamAvailableItem
//	@Failure	401	{object}	errcode.ErrCode
func (h *handler) ListAvailable(c *gin.Context) {
	user, ok := utils.GetFromCtx[*models.User](c, consts.ContextUser)
	if !ok || user == nil || user.Role == enums.UserRoleAnonymous {
		errcode.NewHTTPError(c, errcode.HTTPErrCodeUnauthorized)
		return
	}
	upstreams, err := h.ProxySvc.ListAvailableUpstreams(c.Request.Context())
	if err != nil {
		handleError(c, err)
		return
	}
	items := make([]api.ProxyUpstreamAvailableItem, 0, len(upstreams))
	for _, upstream := range upstreams {
		items = append(items, api.ProxyUpstreamAvailableItem{
			ID:       string(upstream.ID),
			Name:     upstream.Name,
			Endpoint: upstream.Endpoint,
		})
	}
	c.JSON(http.StatusOK, items)
}

// List lists proxy upstreams.
//
//	@Summary	List proxy upstreams
//	@Tags		Proxy
//	@Accept		json
//	@Produce	json
//	@Router		/systems/proxy/upstreams/ [get]
//	@Param		name	query		string	false	"Upstream name"
//	@Success	200		{object}	api.ProxyUpstreamListResponse
//	@Failure	401		{object}	errcode.ErrCode
func (h *handler) List(c *gin.Context, req *api.ListProxyUpstreamRequest) {
	if !requireAdmin(c) {
		return
	}
	upstreams, total, err := h.ProxySvc.ListUpstreams(c.Request.Context(), req.Name, req.Pagination, req.Sortable)
	if err != nil {
		handleError(c, err)
		return
	}
	items := make([]api.ProxyUpstreamItem, 0, len(upstreams))
	for _, upstream := range upstreams {
		items = append(items, toProxyUpstreamItem(upstream))
	}
	c.JSON(http.StatusOK, api.ProxyUpstreamListResponse{Total: total, Items: items})
}

// Create creates a proxy upstream.
//
//	@Summary	Create proxy upstream
//	@Tags		Proxy
//	@Accept		json
//	@Produce	json
//	@Router		/systems/proxy/upstreams/ [post]
//	@Param		message	body		api.PostProxyUpstreamRequest	true	"Proxy upstream"
//	@Success	201		{object}	api.PostProxyUpstreamResponse
//	@Failure	400		{object}	errcode.ErrCode
func (h *handler) Create(c *gin.Context, req *api.PostProxyUpstreamRequest) {
	if !requireAdmin(c) {
		return
	}
	upstream, err := h.ProxySvc.CreateUpstream(c.Request.Context(), *req)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, api.PostProxyUpstreamResponse{ID: string(upstream.ID)})
}

// Update updates a proxy upstream.
//
//	@Summary	Update proxy upstream
//	@Tags		Proxy
//	@Accept		json
//	@Produce	json
//	@Router		/systems/proxy/upstreams/{id} [put]
//	@Param		id		path	string						true	"Upstream ID"
//	@Param		message	body	api.PutProxyUpstreamRequest	true	"Proxy upstream"
//	@Success	204
//	@Failure	400	{object}	errcode.ErrCode
//	@Failure	404	{object}	errcode.ErrCode
func (h *handler) Update(c *gin.Context, req *api.PutProxyUpstreamRequest) {
	if !requireAdmin(c) {
		return
	}
	if err := h.ProxySvc.UpdateUpstream(c.Request.Context(), req.ID, *req); err != nil {
		handleError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// Delete deletes a proxy upstream.
//
//	@Summary	Delete proxy upstream
//	@Tags		Proxy
//	@Router		/systems/proxy/upstreams/{id} [delete]
//	@Param		id	path	string	true	"Upstream ID"
//	@Success	204
//	@Failure	404	{object}	errcode.ErrCode
//	@Failure	409	{object}	errcode.ErrCode
func (h *handler) Delete(c *gin.Context, req *api.DeleteProxyUpstreamRequest) {
	if !requireAdmin(c) {
		return
	}
	if err := h.ProxySvc.DeleteUpstream(c.Request.Context(), req.ID); err != nil {
		handleError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// Test tests connectivity to a proxy upstream.
//
//	@Summary	Test proxy upstream
//	@Tags		Proxy
//	@Router		/systems/proxy/upstreams/{id}/test [post]
//	@Param		id	path	string	true	"Upstream ID"
//	@Success	204
//	@Failure	400	{object}	errcode.ErrCode
//	@Failure	401	{object}	errcode.ErrCode
//	@Failure	404	{object}	errcode.ErrCode
//	@Failure	502	{object}	errcode.ErrCode
func (h *handler) Test(c *gin.Context, req *api.TestProxyUpstreamRequest) {
	if !requireAdmin(c) {
		return
	}
	if err := h.ProxySvc.TestUpstream(c.Request.Context(), req.ID); err != nil {
		handleError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
