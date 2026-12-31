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

package manifest

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/opencontainers/go-digest"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/distribution/reference"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	"github.com/go-sigma/sigma/pkg/server/validators"
	"github.com/go-sigma/sigma/pkg/utils"
)

// HeadManifest handles the head manifest request
func (h *handler) HeadManifest(c *gin.Context) {
	ctx := c.Request.Context()

	user, needRet := utils.GetUserFromCtx(c, utils.UserCtxErrorDistribution)
	if needRet {
		return
	}

	uri := c.Request.URL.Path

	repository := strings.TrimPrefix(strings.TrimSuffix(uri[:strings.LastIndex(uri, "/")], "/manifests"), "/v2/")
	_, namespace, _, _, err := reference.Parse(repository)
	if err != nil {
		slog.Error("repository must container a valid namespace", "err", err, "Repository", repository)
		errcode.NewDSError(c, errcode.DSErrCodeManifestWithNamespace)
		return
	}
	if !(validators.ValidateNamespaceRaw(namespace) && validators.ValidateRepositoryRaw(repository)) { // nolint: staticcheck
		slog.Error("repository must container a valid namespace", "err", err, "Repository", repository)
		errcode.NewDSError(c, errcode.DSErrCodeManifestWithNamespace)
		return
	}
	namespaceObj, err := h.ManifestSvc.GetNamespaceByName(ctx, namespace)
	if err != nil {
		slog.Error("get namespace by name failed", "err", err, "Name", repository)
		errcode.NewDSError(c, errcode.DSErrCodeNameUnknown)
		return
	}
	c.Set(consts.ContextNamespaceID, string(namespaceObj.ID))

	authChecked, err := h.Authorizer.Namespace(ctx, *user, string(namespaceObj.ID), enums.AuthRead)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("resource not found", "err", err)
			errcode.NewDSError(c, errcode.GenDSErrCodeResourceNotFound(err))
			return
		}
		errcode.NewDSError(c, errcode.DSErrCodeDenied)
		return
	}
	if !authChecked {
		slog.Error("auth check failed", "UserID", user.ID, "NamespaceID", namespaceObj.ID)
		errcode.NewDSError(c, errcode.DSErrCodeDenied)
		return
	}

	ref := strings.TrimPrefix(uri[strings.LastIndex(uri, "/"):], "/")
	if _, err := digest.Parse(ref); err != nil && !consts.TagRegexp.MatchString(ref) {
		slog.Error("invalid digest or tag", "err", err, "ref", ref)
		errcode.NewDSError(c, errcode.DSErrCodeTagInvalid)
		return
	}

	refs := h.parseRef(ref)

	body, contentType, tag, err := h.ManifestSvc.HeadManifest(ctx, string(namespaceObj.ID), repository, ref)
	if err != nil {
		if e, ok := errcode.AsType[errcode.ErrCode](err); ok && e.Code == errcode.DSErrCodeManifestUnknown.Code {
			target, targetErr := h.resolveProxyTarget(c, string(namespaceObj.ID), repository, ref)
			if targetErr != nil {
				slog.Error("resolve proxy target failed", "err", targetErr)
				errcode.NewDSError(c, errcode.DSErrCodeUnknown)
				return
			}
			if target != nil {
				h.headManifestFallbackProxy(c, target)
				return
			}
		}
		h.dsError(c, err)
		return
	}

	var dgst string
	if tag != nil {
		dgst = tag.Artifact.Digest
	} else {
		dgst = refs.Digest.String()
	}

	c.Writer.Header().Set(consts.HeaderContentType, contentType)
	c.Writer.Header().Set(consts.HeaderContentLength, strconv.FormatInt(int64(len(body)), 10))
	c.Writer.Header().Set(consts.ContentDigest, dgst)

	c.Status(http.StatusOK)
}

// headManifestFallbackProxy probes the manifest in the upstream registry via the configured proxy, forwarding the upstream content type and its 200/404 status, and reports an unknown distribution error for any other status.
func (h *handler) headManifestFallbackProxy(c *gin.Context, target *proxyTarget) {
	statusCode, header, _, err := h.fallbackProxyTarget(c, target.config, target.path)
	if err != nil {
		slog.Error("fallback proxy failed", "err", err, "status", statusCode)
		errcode.NewDSError(c, errcode.DSErrCodeUnknown)
		return
	}
	c.Writer.Header().Set(consts.HeaderContentType, header.Get(consts.HeaderContentType))
	if statusCode == http.StatusOK || statusCode == http.StatusNotFound {
		c.Status(statusCode)
		return
	}
	slog.Error("fallback proxy failed", "statusCode", statusCode)
	errcode.NewDSError(c, errcode.DSErrCodeUnknown)
}
