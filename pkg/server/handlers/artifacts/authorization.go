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

package artifacts

import (
	"errors"
	"log/slog"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	"github.com/go-sigma/sigma/pkg/utils"
)

// resolveAuthorizedRepository resolves the namespace/repository pair from the
// request and checks that the current user may perform auth on it.
func (h *handler) resolveAuthorizedRepository(c *gin.Context, namespaceName, repositoryName string, auth enums.Auth) (*models.Repository, bool) {
	ctx := c.Request.Context()
	user, needRet := utils.GetUserFromCtx(c, utils.UserCtxErrorHTTP)
	if needRet {
		return nil, false
	}

	repositoryObj, err := h.ArtifactSvc.ResolveRepository(ctx, namespaceName, repositoryName)
	if err != nil {
		if e, ok := errcode.AsType[errcode.ErrCode](err); ok {
			errcode.NewHTTPError(c, e)
			return nil, false
		}
		errcode.NewHTTPError(c, errcode.HTTPErrCodeInternalError, err.Error())
		return nil, false
	}

	authChecked, err := h.Authorizer.Repository(ctx, *user, string(repositoryObj.ID), auth)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("resource not found", "err", err, "repository_id", repositoryObj.ID)
			errcode.NewHTTPError(c, errcode.HTTPErrCodeNotFound, utils.UnwrapJoinedErrors(err))
			return nil, false
		}
		slog.Error("get resource failed", "err", err, "repository_id", repositoryObj.ID)
		errcode.NewHTTPError(c, errcode.HTTPErrCodeInternalError, utils.UnwrapJoinedErrors(err))
		return nil, false
	}
	if !authChecked {
		slog.Error("auth check failed", "user_id", user.ID, "repository_id", repositoryObj.ID)
		errcode.NewHTTPError(c, errcode.HTTPErrCodeUnauthorized, "No permission with this api")
		return nil, false
	}
	return repositoryObj, true
}
