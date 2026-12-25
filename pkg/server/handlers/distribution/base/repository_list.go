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

package distribution

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	dtspecv1 "github.com/opencontainers/distribution-spec/specs-go/v1"

	"github.com/go-sigma/sigma/pkg/server/errcode"
	"github.com/go-sigma/sigma/pkg/utils"
)

// scheme returns the request URL scheme, honoring the X-Forwarded-Proto header.
func scheme(c *gin.Context) string { return utils.Scheme(c) }

// ListRepositories handles the list repositories request
func (h *handler) ListRepositories(c *gin.Context) {
	user, needRet := utils.GetUserFromCtx(c, utils.UserCtxErrorDistribution)
	if needRet {
		return
	}

	n, last, ok := parseDSPagination(c)
	if !ok {
		return
	}

	ctx := c.Request.Context()
	names := []string{}
	if n > 0 {
		repositories, err := h.RepoSvc.ListCatalog(ctx, string(user.ID), last, n+1)
		if err != nil {
			slog.Error("list repository failed", "err", err)
			errcode.NewDSError(c, errcode.DSErrCodeUnknown)
			return
		}

		hasMore := len(repositories) > n
		if hasMore {
			repositories = repositories[:n]
		}
		names = make([]string, 0, len(repositories))
		for _, repository := range repositories {
			names = append(names, repository.Name)
		}
		if hasMore && len(names) > 0 {
			location := fmt.Sprintf("%s://%s%s", scheme(c), c.Request.Host, c.Request.URL.Path)
			setNextLink(c, location, n, names[len(names)-1])
		}
	}

	c.JSON(http.StatusOK, dtspecv1.RepositoryList{Repositories: names})
}
