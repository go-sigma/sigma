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

package daemons

import (
	"github.com/gin-gonic/gin"
	"go.uber.org/dig"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/server"
	"github.com/go-sigma/sigma/pkg/service/daemons"
)

// Handler is the interface for the gc handlers
type Handler interface {
	// ListGcRules returns the configured daemon gc rules for a namespace, or the global rules when namespace_id is empty.
	ListGcRules(c *gin.Context, req *api.ListGcRulesRequest)

	// UpdateGcTagRule replaces the namespace's gc tag retention rule (cron schedule and retention policy).
	UpdateGcTagRule(c *gin.Context, req *api.UpdateGcTagRuleRequest)
	// CreateGcTagRunner triggers an immediate gc tag run for the namespace.
	CreateGcTagRunner(c *gin.Context, req *api.CreateGcTagRunnerRequest)
	// ListGcTagRunners returns a paginated list of the namespace's gc tag runs.
	ListGcTagRunners(c *gin.Context, req *api.ListGcTagRunnersRequest)
	// ListGcTagRecords returns a paginated list of the per-tag outcomes recorded by one gc tag run.
	ListGcTagRecords(c *gin.Context, req *api.ListGcTagRecordsRequest)

	// UpdateGcRepositoryRule replaces the namespace's gc repository retention rule (cron schedule and retention policy).
	UpdateGcRepositoryRule(c *gin.Context, req *api.UpdateGcRepositoryRuleRequest)
	// CreateGcRepositoryRunner triggers an immediate gc repository run for the namespace.
	CreateGcRepositoryRunner(c *gin.Context, req *api.CreateGcRepositoryRunnerRequest)
	// ListGcRepositoryRunners returns a paginated list of the namespace's gc repository runs.
	ListGcRepositoryRunners(c *gin.Context, req *api.ListGcRepositoryRunnersRequest)
	// ListGcRepositoryRecords returns a paginated list of the per-repository outcomes recorded by one gc repository run.
	ListGcRepositoryRecords(c *gin.Context, req *api.ListGcRepositoryRecordsRequest)

	// UpdateGcArtifactRule replaces the namespace's gc artifact retention rule (cron schedule and retention policy).
	UpdateGcArtifactRule(c *gin.Context, req *api.UpdateGcArtifactRuleRequest)
	// CreateGcArtifactRunner triggers an immediate gc artifact run for the namespace.
	CreateGcArtifactRunner(c *gin.Context, req *api.CreateGcArtifactRunnerRequest)
	// ListGcArtifactRunners returns a paginated list of the namespace's gc artifact runs.
	ListGcArtifactRunners(c *gin.Context, req *api.ListGcArtifactRunnersRequest)
	// ListGcArtifactRecords returns a paginated list of the per-artifact outcomes recorded by one gc artifact run.
	ListGcArtifactRecords(c *gin.Context, req *api.ListGcArtifactRecordsRequest)

	// UpdateGcBlobRule replaces the namespace's gc blob retention rule (cron schedule and retention policy).
	UpdateGcBlobRule(c *gin.Context, req *api.UpdateGcBlobRuleRequest)
	// CreateGcBlobRunner triggers an immediate gc blob run for the namespace.
	CreateGcBlobRunner(c *gin.Context, req *api.CreateGcBlobRunnerRequest)
	// ListGcBlobRunners returns a paginated list of the namespace's gc blob runs.
	ListGcBlobRunners(c *gin.Context, req *api.ListGcBlobRunnersRequest)
	// ListGcBlobRecords returns a paginated list of the per-blob outcomes recorded by one gc blob run.
	ListGcBlobRecords(c *gin.Context, req *api.ListGcBlobRecordsRequest)
}

var _ Handler = &handler{}

type handler struct {
	dig.In

	DaemonSvc daemons.Service
}

// Initialize registers the handler routes.
func Initialize(e *gin.Engine, h handler) error {
	daemonGroup := e.Group(consts.APIV1 + "/daemons")

	daemonGroup.GET("/", server.WrapRequest(h.ListGcRules))

	daemonGroup.PUT("/gc-repository/:namespace_id/", server.WrapRequest(h.UpdateGcRepositoryRule))
	daemonGroup.POST("/gc-repository/:namespace_id/runners/", server.WrapRequest(h.CreateGcRepositoryRunner))
	daemonGroup.GET("/gc-repository/:namespace_id/runners/", server.WrapRequest(h.ListGcRepositoryRunners))
	daemonGroup.GET("/gc-repository/:namespace_id/runners/:runner_id/records/", server.WrapRequest(h.ListGcRepositoryRecords))

	daemonGroup.PUT("/gc-tag/:namespace_id/", server.WrapRequest(h.UpdateGcTagRule))
	daemonGroup.POST("/gc-tag/:namespace_id/runners/", server.WrapRequest(h.CreateGcTagRunner))
	daemonGroup.GET("/gc-tag/:namespace_id/runners/", server.WrapRequest(h.ListGcTagRunners))
	daemonGroup.GET("/gc-tag/:namespace_id/runners/:runner_id/records/", server.WrapRequest(h.ListGcTagRecords))

	daemonGroup.PUT("/gc-artifact/:namespace_id/", server.WrapRequest(h.UpdateGcArtifactRule))
	daemonGroup.POST("/gc-artifact/:namespace_id/runners/", server.WrapRequest(h.CreateGcArtifactRunner))
	daemonGroup.GET("/gc-artifact/:namespace_id/runners/", server.WrapRequest(h.ListGcArtifactRunners))
	daemonGroup.GET("/gc-artifact/:namespace_id/runners/:runner_id/records/", server.WrapRequest(h.ListGcArtifactRecords))

	daemonGroup.PUT("/gc-blob/:namespace_id/", server.WrapRequest(h.UpdateGcBlobRule))
	daemonGroup.POST("/gc-blob/:namespace_id/runners/", server.WrapRequest(h.CreateGcBlobRunner))
	daemonGroup.GET("/gc-blob/:namespace_id/runners/", server.WrapRequest(h.ListGcBlobRunners))
	daemonGroup.GET("/gc-blob/:namespace_id/runners/:runner_id/records/", server.WrapRequest(h.ListGcBlobRecords))

	return nil
}
