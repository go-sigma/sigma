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

package upload

import (
	"errors"
	"log/slog"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/distribution/reference"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	"github.com/go-sigma/sigma/pkg/server/validators"
)

// parseUploadPath extracts the repository name and optional upload ID from a
// /v2/<repository>/blobs/uploads[/<uploadID>] request path.
func parseUploadPath(uri string) (repository, uploadID string, ok bool) {
	path := strings.TrimSuffix(uri, "/")
	if !strings.HasPrefix(path, "/v2/") {
		return "", "", false
	}
	rest := strings.TrimPrefix(path, "/v2/")
	if repository, found := strings.CutSuffix(rest, "/blobs/uploads"); found {
		return repository, "", repository != ""
	}
	idx := strings.LastIndex(rest, "/")
	if idx <= 0 || idx == len(rest)-1 {
		return "", "", false
	}
	uploadID = rest[idx+1:]
	repository, found := strings.CutSuffix(rest[:idx], "/blobs/uploads")
	if !found || repository == "" {
		return "", "", false
	}
	return repository, uploadID, true
}

// authorizeUploadRepository validates the repository and requires manage access
// to its namespace.
func (h *handler) authorizeUploadRepository(c *gin.Context, user *models.User, repository string) bool {
	ctx := c.Request.Context()
	_, namespace, _, _, err := reference.Parse(repository)
	if err != nil {
		slog.Error("repository must contain a valid namespace", "err", err, "repository", repository)
		errcode.NewDSError(c, errcode.DSErrCodeManifestWithNamespace)
		return false
	}
	if !(validators.ValidateNamespaceRaw(namespace) && validators.ValidateRepositoryRaw(repository)) { // nolint: staticcheck
		slog.Error("repository must contain a valid namespace", "err", err, "repository", repository)
		errcode.NewDSError(c, errcode.DSErrCodeManifestWithNamespace)
		return false
	}
	namespaceObj, err := h.UploadSvc.GetNamespaceByName(ctx, namespace)
	if err != nil {
		slog.Error("get namespace by name failed", "err", err, "repository", repository)
		errcode.NewDSError(c, errcode.DSErrCodeNameUnknown)
		return false
	}
	c.Set(consts.ContextNamespaceID, string(namespaceObj.ID))
	authChecked, err := h.Authorizer.Namespace(ctx, *user, string(namespaceObj.ID), enums.AuthManage)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("resource not found", "err", err)
			errcode.NewDSError(c, errcode.GenDSErrCodeResourceNotFound(err))
			return false
		}
		errcode.NewDSError(c, errcode.DSErrCodeUnknown)
		return false
	}
	if !authChecked {
		slog.Error("auth check failed", "UserID", user.ID, "NamespaceID", namespaceObj.ID)
		errcode.NewDSError(c, errcode.DSErrCodeDenied)
		return false
	}
	return true
}
