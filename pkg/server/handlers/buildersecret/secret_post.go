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

package buildersecret

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	svcbuildersecret "github.com/go-sigma/sigma/pkg/service/buildersecret"
)

// PostBuilderSecret exchanges a builder's one-time token for its runtime secrets.
func (h *handler) PostBuilderSecret(c *gin.Context, req *api.PostBuilderSecretRequest) {
	secrets, err := h.BuilderSecretSvc.Consume(c.Request.Context(), req.RunnerID, req.Token)
	if err != nil {
		if errors.Is(err, svcbuildersecret.ErrInvalidToken) {
			errcode.NewHTTPError(c, errcode.HTTPErrCodeUnauthorized, "builder secret token is invalid or expired")
			return
		}
		slog.Error("consume builder secrets failed", "err", err, "runner_id", req.RunnerID)
		errcode.NewHTTPError(c, errcode.HTTPErrCodeInternalError, "consume builder secrets failed")
		return
	}
	c.JSON(http.StatusOK, secrets)
}
