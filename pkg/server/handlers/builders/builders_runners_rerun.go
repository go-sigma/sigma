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
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/server/errcode"
)

// GetRunnerRerun handles GET .../builders/:builder_id/runners/:runner_id/rerun; it starts a new run from the original runner's spec and returns the new runner id with 200, or an error code on failure.
//
//	@Summary	Rerun a builder runner
//	@security	BasicAuth
//	@Tags		Builder
//	@Accept		json
//	@Produce	json
//	@Router		/namespaces/{namespace_id}/repositories/{repository_id}/builders/{builder_id}/runners/{runner_id}/rerun [get]
//	@Param		namespace_id	path		string	true	"Namespace ID"
//	@Param		repository_id	path		string	true	"Repository ID"
//	@Param		builder_id		path		string	true	"Builder ID"
//	@Param		runner_id		path		string	true	"Runner ID"
//	@Success	200				{object}	api.RunOrRerunRunnerResponse
//	@Failure	400				{object}	errcode.ErrCode
//	@Failure	404				{object}	errcode.ErrCode
//	@Failure	500				{object}	errcode.ErrCode
func (h *handler) GetRunnerRerun(c *gin.Context, req *api.GetRunnerStop) {
	ctx := c.Request.Context()

	_, user, ok := h.resolveAuthorizedRepository(c, req.NamespaceID, req.RepositoryID, enums.AuthManage)
	if !ok {
		return
	}

	runnerID, err := h.BuilderSvc.RerunRunner(ctx, string(user.ID), *req)
	if err != nil {
		if e, ok := errcode.AsType[errcode.ErrCode](err); ok {
			errcode.NewHTTPError(c, e)
			return
		}
		errcode.NewHTTPError(c, errcode.HTTPErrCodeInternalError, fmt.Sprintf("Rerun builder runner failed: %v", err))
		return
	}
	c.JSON(http.StatusOK, api.RunOrRerunRunnerResponse{
		RunnerID: runnerID,
	})
}
