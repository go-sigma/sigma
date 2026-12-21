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

package coderepos

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	"github.com/go-sigma/sigma/pkg/utils"
)

// ListOwner list all of the code repository owner
//
//	@Summary	List code repository owners
//	@security	BasicAuth
//	@Tags		CodeRepository
//	@Accept		json
//	@Produce	json
//	@Router		/coderepos/{provider}/owners [get]
//	@Param		provider	path		string	true	"search code repository with provider"
//	@Param		name		query		string	false	"search code repository with name"
//	@Success	200			{object}	api.CommonList{items=[]api.CodeRepositoryOwnerItem}
//	@Failure	500			{object}	errcode.ErrCode
func (h *handler) ListOwners(c *gin.Context, req *api.ListCodeRepositoryOwnerRequest) {
	ctx := c.Request.Context()

	user, ok := utils.GetFromCtx[*models.User](c, consts.ContextUser)
	if !ok {
		slog.Error("get user from context failed")
		errcode.NewHTTPError(c, errcode.HTTPErrCodeUnauthorized)
		return
	}

	codeRepositoryOwnerObjs, total, err := h.CodeRepoSvc.ListCodeRepositoryOwners(ctx, string(user.ID), req.Provider, req.Name)
	if err != nil {
		if e, ok := errcode.AsType[errcode.ErrCode](err); ok {
			errcode.NewHTTPError(c, e)
			return
		}
		errcode.NewHTTPError(c, errcode.HTTPErrCodeInternalError, err.Error())
		return
	}
	resp := make([]any, 0, len(codeRepositoryOwnerObjs))
	for _, codeRepositoryOwnerObj := range codeRepositoryOwnerObjs {
		resp = append(resp, api.CodeRepositoryOwnerItem{
			ID:        string(codeRepositoryOwnerObj.ID),
			OwnerID:   codeRepositoryOwnerObj.OwnerID,
			Owner:     codeRepositoryOwnerObj.Owner,
			IsOrg:     codeRepositoryOwnerObj.IsOrg,
			CreatedAt: time.Unix(0, int64(time.Millisecond)*codeRepositoryOwnerObj.CreatedAt).UTC().Format(consts.DefaultTimePattern),
			UpdatedAt: time.Unix(0, int64(time.Millisecond)*codeRepositoryOwnerObj.CreatedAt).UTC().Format(consts.DefaultTimePattern),
		})
	}

	c.JSON(http.StatusOK, api.CommonList{Total: total, Items: resp})
}
