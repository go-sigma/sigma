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

// Package buildersecret exposes the internal endpoint used by a builder runner to
// exchange its one-time token for the secrets needed by the build.
package buildersecret

import (
	"github.com/gin-gonic/gin"
	"go.uber.org/dig"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/server"
	svcbuildersecret "github.com/go-sigma/sigma/pkg/service/buildersecret"
)

// Handler is the interface for the builder secret handlers.
type Handler interface {
	// PostBuilderSecret exchanges a builder's one-time token for its runtime secrets.
	PostBuilderSecret(c *gin.Context, req *api.PostBuilderSecretRequest)
}

type handler struct {
	dig.In

	BuilderSecretSvc svcbuildersecret.Service
}

var _ Handler = &handler{}

// Initialize registers the builder secret routes.
func Initialize(e *gin.Engine, h handler) error {
	e.Group(consts.APIV1).POST("/builder/secrets", server.WrapRequest(h.PostBuilderSecret))
	return nil
}
