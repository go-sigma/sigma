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
	svcendpoint "github.com/go-sigma/sigma/pkg/service/endpoint"
	"github.com/go-sigma/sigma/pkg/utils"
	"github.com/go-sigma/sigma/pkg/utils/ptr"
)

// Handler is the interface for registry endpoint management handlers.
type Handler interface {
	ListAvailable(c *gin.Context)
	List(c *gin.Context, req *api.ListRegistryEndpointRequest)
	Create(c *gin.Context, req *api.PostRegistryEndpointRequest)
	Update(c *gin.Context, req *api.PutRegistryEndpointRequest)
	Delete(c *gin.Context, req *api.DeleteRegistryEndpointRequest)
	Test(c *gin.Context, req *api.TestRegistryEndpointRequest)
}

var _ Handler = &handler{}

type handler struct {
	dig.In

	EndpointSvc svcendpoint.Service
}

// Initialize registers proxy management routes.
func Initialize(e *gin.Engine, h handler) error {
	group := e.Group(consts.APIV1 + "/endpoints")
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

func toRegistryEndpointItem(endpoint *models.RegistryEndpoint) api.RegistryEndpointItem {
	return api.RegistryEndpointItem{
		ID:          string(endpoint.ID),
		Name:        endpoint.Name,
		Endpoint:    endpoint.Endpoint,
		Username:    ptr.To(endpoint.Username),
		HasPassword: endpoint.Password != nil && *endpoint.Password != "",
		HasToken:    endpoint.Token != nil && *endpoint.Token != "",
		TLSVerify:   endpoint.TLSVerify,
		RetryCount:  endpoint.RetryCount,
		CreatedAt:   time.Unix(0, endpoint.CreatedAt*int64(time.Millisecond)).UTC().Format(consts.DefaultTimePattern),
		UpdatedAt:   time.Unix(0, endpoint.UpdatedAt*int64(time.Millisecond)).UTC().Format(consts.DefaultTimePattern),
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
	slog.Error("registry endpoint request failed", "err", err)
	errcode.NewHTTPError(c, errcode.HTTPErrCodeInternalError)
}

// ListAvailable lists registry endpoints for namespace configuration.
//
//	@Summary	List available registry endpoints
//	@Tags		Endpoint
//	@Accept		json
//	@Produce	json
//	@Router		/endpoints/available [get]
//	@Success	200	{object}	[]api.RegistryEndpointAvailableItem
//	@Failure	401	{object}	errcode.ErrCode
func (h *handler) ListAvailable(c *gin.Context) {
	user, ok := utils.GetFromCtx[*models.User](c, consts.ContextUser)
	if !ok || user == nil || user.Role == enums.UserRoleAnonymous {
		errcode.NewHTTPError(c, errcode.HTTPErrCodeUnauthorized)
		return
	}
	endpoints, err := h.EndpointSvc.ListAvailableEndpoints(c.Request.Context())
	if err != nil {
		handleError(c, err)
		return
	}
	items := make([]api.RegistryEndpointAvailableItem, 0, len(endpoints))
	for _, endpoint := range endpoints {
		items = append(items, api.RegistryEndpointAvailableItem{
			ID:       string(endpoint.ID),
			Name:     endpoint.Name,
			Endpoint: endpoint.Endpoint,
		})
	}
	c.JSON(http.StatusOK, items)
}

// List lists registry endpoints.
//
//	@Summary	List registry endpoints
//	@Tags		Endpoint
//	@Accept		json
//	@Produce	json
//	@Router		/endpoints/ [get]
//	@Param		name	query		string	false	"Upstream name"
//	@Success	200		{object}	api.RegistryEndpointListResponse
//	@Failure	401		{object}	errcode.ErrCode
func (h *handler) List(c *gin.Context, req *api.ListRegistryEndpointRequest) {
	if !requireAdmin(c) {
		return
	}
	endpoints, total, err := h.EndpointSvc.ListEndpoints(c.Request.Context(), req.Name, req.Pagination, req.Sortable)
	if err != nil {
		handleError(c, err)
		return
	}
	items := make([]api.RegistryEndpointItem, 0, len(endpoints))
	for _, endpoint := range endpoints {
		items = append(items, toRegistryEndpointItem(endpoint))
	}
	c.JSON(http.StatusOK, api.RegistryEndpointListResponse{Total: total, Items: items})
}

// Create creates a registry endpoint.
//
//	@Summary	Create registry endpoint
//	@Tags		Endpoint
//	@Accept		json
//	@Produce	json
//	@Router		/endpoints/ [post]
//	@Param		message	body		api.PostRegistryEndpointRequest	true	"Registry endpoint"
//	@Success	201		{object}	api.PostRegistryEndpointResponse
//	@Failure	400		{object}	errcode.ErrCode
func (h *handler) Create(c *gin.Context, req *api.PostRegistryEndpointRequest) {
	if !requireAdmin(c) {
		return
	}
	endpoint, err := h.EndpointSvc.CreateEndpoint(c.Request.Context(), *req)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, api.PostRegistryEndpointResponse{ID: string(endpoint.ID)})
}

// Update updates a registry endpoint.
//
//	@Summary	Update registry endpoint
//	@Tags		Endpoint
//	@Accept		json
//	@Produce	json
//	@Router		/endpoints/{id} [put]
//	@Param		id		path	string							true	"Upstream ID"
//	@Param		message	body	api.PutRegistryEndpointRequest	true	"Registry endpoint"
//	@Success	204
//	@Failure	400	{object}	errcode.ErrCode
//	@Failure	404	{object}	errcode.ErrCode
func (h *handler) Update(c *gin.Context, req *api.PutRegistryEndpointRequest) {
	if !requireAdmin(c) {
		return
	}
	if err := h.EndpointSvc.UpdateEndpoint(c.Request.Context(), req.ID, *req); err != nil {
		handleError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// Delete deletes a registry endpoint.
//
//	@Summary	Delete registry endpoint
//	@Tags		Endpoint
//	@Router		/endpoints/{id} [delete]
//	@Param		id	path	string	true	"Upstream ID"
//	@Success	204
//	@Failure	404	{object}	errcode.ErrCode
//	@Failure	409	{object}	errcode.ErrCode
func (h *handler) Delete(c *gin.Context, req *api.DeleteRegistryEndpointRequest) {
	if !requireAdmin(c) {
		return
	}
	if err := h.EndpointSvc.DeleteEndpoint(c.Request.Context(), req.ID); err != nil {
		handleError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// Test tests connectivity to a registry endpoint.
//
//	@Summary	Test registry endpoint
//	@Tags		Endpoint
//	@Router		/endpoints/{id}/test [post]
//	@Param		id	path	string	true	"Upstream ID"
//	@Success	204
//	@Failure	400	{object}	errcode.ErrCode
//	@Failure	401	{object}	errcode.ErrCode
//	@Failure	404	{object}	errcode.ErrCode
//	@Failure	502	{object}	errcode.ErrCode
func (h *handler) Test(c *gin.Context, req *api.TestRegistryEndpointRequest) {
	if !requireAdmin(c) {
		return
	}
	if err := h.EndpointSvc.TestEndpoint(c.Request.Context(), req.ID); err != nil {
		handleError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
