// Copyright 2023 sigma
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

package builders

import (
	"github.com/gin-gonic/gin"
	"go.uber.org/dig"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/authz"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/server"
	"github.com/go-sigma/sigma/pkg/service/builders"
)

// Handler is the interface for the builder handlers
type Handler interface {
	// CreateBuilder handles the create builder request
	CreateBuilder(c *gin.Context, req *api.CreateBuilderRequest)
	// UpdateBuilder handles the update builder request
	UpdateBuilder(c *gin.Context, req *api.UpdateBuilderRequest)
	// ListRunners handles the list builder runners request
	ListRunners(c *gin.Context, req *api.ListBuilderRunnersRequest)
	// PostRunnerRun starts a new builder runner from the request spec and returns the created runner ID.
	PostRunnerRun(c *gin.Context, req *api.PostRunnerRun)
	// GetRunnerRerun starts a fresh run reusing the original runner's build spec and returns the new runner ID.
	GetRunnerRerun(c *gin.Context, req *api.GetRunnerStop)
	// GetRunnerStop cancels the specified running builder runner and responds with no content.
	GetRunnerStop(c *gin.Context, req *api.GetRunnerStop)
	// GetRunnerLog upgrades the request to a websocket and streams the runner's log, repeating while the build is still running.
	GetRunnerLog(c *gin.Context, req *api.GetRunnerLog)
	// GetRunner returns the builder runner identified by the request, including its status, tag and timestamps.
	GetRunner(c *gin.Context, req *api.GetRunner)
}

var _ Handler = &handler{}

type handler struct {
	dig.In

	BuilderSvc builders.Service
	Authorizer authz.Authorizer
	Config     *config.Configuration
}

// Initialize registers the handler routes.
func Initialize(e *gin.Engine, h handler) error {
	if h.Config.Daemon.Builder.Enabled {
		builderGroup := e.Group(consts.APIV1 + "/namespaces/:namespace_id/repositories/:repository_id/builders")
		builderGroup.POST("/", server.WrapRequest(h.CreateBuilder))
		builderGroup.PUT("/:builder_id", server.WrapRequest(h.UpdateBuilder))
		builderGroup.GET("/:builder_id/runners/", server.WrapRequest(h.ListRunners))
		builderGroup.POST("/:builder_id/runners/run", server.WrapRequest(h.PostRunnerRun))
		builderGroup.GET("/:builder_id/runners/:runner_id", server.WrapRequest(h.GetRunner))
		builderGroup.POST("/:builder_id/runners/:runner_id/stop", server.WrapRequest(h.GetRunnerStop))
		builderGroup.POST("/:builder_id/runners/:runner_id/rerun", server.WrapRequest(h.GetRunnerRerun))
		builderGroup.GET("/:builder_id/runners/:runner_id/log", server.WrapRequest(h.GetRunnerLog))
	}
	return nil
}
