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

package upload

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	"github.com/go-sigma/sigma/pkg/utils"
)

// PatchUpload handles the patch upload request
func (h *handler) PatchUpload(c *gin.Context) {
	ctx := c.Request.Context()

	user, needRet := utils.GetUserFromCtx(c, utils.UserCtxErrorDistribution)
	if needRet {
		return
	}

	host := c.Request.Host
	uri := c.Request.URL.Path
	protocol := utils.Scheme(c)

	repository, uploadID, ok := parseUploadPath(uri)
	if !ok {
		errcode.NewDSError(c, errcode.DSErrCodeManifestWithNamespace)
		return
	}
	if !h.authorizeUploadRepository(c, user, repository) {
		return
	}

	c.Writer.Header().Set(consts.UploadUUID, uploadID)
	c.Writer.Header().Set(consts.HeaderLocation, fmt.Sprintf("%s://%s%s", protocol, host, uri))

	sizeBefore, size, err := h.UploadSvc.PatchUpload(ctx, uploadID, c.Request.Body, repository)
	if err != nil {
		if e, ok := errcode.AsType[errcode.ErrCode](err); ok {
			errcode.NewDSError(c, e)
			return
		}
		errcode.NewDSError(c, errcode.DSErrCodeUnknown)
		return
	}

	// Note that the HTTP Range header byte ranges are inclusive and that will be honored, even in non-standard use cases.
	// See: https://docs.docker.com/registry/spec/api/#pushing-a-layer
	c.Writer.Header().Set(consts.HeaderRange, fmt.Sprintf("%d-%d", sizeBefore, sizeBefore+size-1))

	c.Status(http.StatusAccepted)
}
