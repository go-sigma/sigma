// Copyright 2024 sigma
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

package authz

import (
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/authz"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/logger"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	"github.com/go-sigma/sigma/pkg/utils"
)

// Skipper defines a function to skip middleware.
type Skipper func(c *gin.Context) bool

// Config defines the config for the authorization middleware.
type Config struct {
	// Skipper defines a function to skip middleware
	Skipper Skipper
	// Authorizer checks whether the user can access a resource.
	Authorizer authz.Authorizer
}

// selfScopedPaths are the API paths any signed in user may call: they act on the caller's own
// account, validate input or expose read-only metadata.
var selfScopedPaths = []string{
	"/api/v1/overview",
	"/api/v1/activity/daily",
	"/api/v1/builds/daily",
	"/api/v1/users/logout",
}

// selfScopedPrefixes cover the routes below a self scoped path.
var selfScopedPrefixes = []string{
	"/api/v1/users/self",
	"/api/v1/validators/",
	"/api/v1/systems/",
}

// isSelfScoped reports whether the path is reachable without a namespace permission check.
// The handlers of these routes still authorize the caller themselves when it matters.
func isSelfScoped(path string) bool {
	if slices.Contains(selfScopedPaths, path) {
		return true
	}
	for _, prefix := range selfScopedPrefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	// The activity heatmap authorizes the profile owner (or an administrator) in its handler.
	return strings.HasPrefix(path, "/api/v1/users/") && strings.HasSuffix(path, "/activity/heatmap")
}

// AuthzWithConfig returns an authorization middleware with config.
func AuthzWithConfig(config Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		if config.Skipper != nil && config.Skipper(c) {
			slog.Debug("skipping auth middleware, allowing request")
			c.Next()
			return
		}

		requester := c.Request
		requestPath := strings.TrimSpace(requester.URL.Path)
		requestMethod := requester.Method

		var isDistribution bool
		if strings.HasPrefix(requestPath, "/v2") {
			isDistribution = true
		}

		user, ok := utils.GetFromCtx[*models.User](c, consts.ContextUser)
		if !ok {
			slog.Error("get user from header failed")
			errcode.NewHTTPError(c, errcode.HTTPErrCodeUnauthorized)
			c.Abort()
			return
		}
		if user.Status == enums.UserStatusInactive {
			slog.Warn("user is inactive", "userID", user.ID)
			if isDistribution {
				errcode.NewDSError(c, errcode.DSErrCodeUnauthorized)
			} else {
				errcode.NewHTTPError(c, errcode.HTTPErrCodeUnauthorized, "user is inactive")
			}
			c.Abort()
			return
		}
		// admin or root can access all resources
		if user.Role == enums.UserRoleAdmin || user.Role == enums.UserRoleRoot {
			slog.Log(c.Request.Context(), logger.LevelTrace, "skipping auth middleware, allowing admin and root can access all of resources")
			c.Next()
			return
		}

		// /api/v1/namespaces/ (list endpoint) is allowed for any authenticated
		// user; the handler applies its own visibility-based filtering.
		// Compare the path, not the request URI: the list always carries pagination parameters.
		if isSelfScoped(requester.URL.Path) {
			c.Next()
			return
		}
		if requester.URL.Path == fmt.Sprintf("%s/namespaces/", consts.APIV1) {
			if requestMethod == http.MethodGet || requestMethod == http.MethodHead ||
				(requestMethod == http.MethodPost && user.Role != enums.UserRoleAnonymous) {
				c.Next()
				return
			}
			errcode.NewHTTPError(c, errcode.HTTPErrCodeUnauthorized, "authorization failed")
			c.Abort()
			return
		}

		// Only namespace-scoped /api/v1 and /v2 paths are authorized here.
		// A small set of non-namespaced APIs are allowed explicitly and rely on
		// their handlers or the namespace check below; other /api/v1 paths are
		// denied. Non-/api, non-/v2 paths are allowed.
		isNamespacedAPI := strings.HasPrefix(requestPath, fmt.Sprintf("%s/namespaces/", consts.APIV1))
		if !isDistribution && !isNamespacedAPI {
			if strings.HasPrefix(requestPath, consts.APIV1) {
				passed, err := authorizeNonNamespacedAPI(c, user, config.Authorizer)
				if err != nil {
					slog.Error("authorize failed", "err", err)
					errcode.NewHTTPError(c, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("authorize failed: %v", err)))
					c.Abort()
					return
				}
				if !passed {
					errcode.NewHTTPError(c, errcode.HTTPErrCodeUnauthorized, "authorization failed")
					c.Abort()
					return
				}
				c.Next()
				return
			}
			c.Next()
			return
		}

		isAnonymous := user.Role == enums.UserRoleAnonymous
		passed, err := config.Authorizer.Authorize(c.Request.Context(), string(user.ID), isAnonymous, requestPath, requestMethod)
		if err != nil {
			slog.Error("authorize failed", "err", err)
			if isDistribution {
				errcode.NewDSError(c, errcode.DSErrCodeUnknown)
			} else {
				errcode.NewHTTPError(c, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("authorize failed: %v", err)))
			}
			c.Abort()
			return
		}
		if !passed {
			if isDistribution {
				errcode.NewDSError(c, errcode.DSErrCodeUnauthorized)
			} else {
				errcode.NewHTTPError(c, errcode.HTTPErrCodeUnauthorized, "authorization failed")
			}
			c.Abort()
			return
		}
		c.Next()
	}
}

// authorizeNonNamespacedAPI checks the non-namespaced /api/v1 endpoints that are
// intentionally reachable by signed-in users. Everything not matched stays
// denied, so admin-only handlers keep relying on the middleware.
func authorizeNonNamespacedAPI(c *gin.Context, user *models.User, authorizer authz.Authorizer) (bool, error) {
	path := c.Request.URL.Path
	method := c.Request.Method

	// Anonymous users may only request a token so Docker clients can pull
	// public namespaces. When anonymous access is disabled, authn rejects the
	// request before it reaches this middleware.
	if method == http.MethodGet && path == consts.APIV1+"/tokens" {
		return true, nil
	}
	if user.Role == enums.UserRoleAnonymous {
		return false, nil
	}

	switch {
	case method == http.MethodGet && (path == consts.APIV1+"/endpoints/available" ||
		path == consts.APIV1+"/users/"):
		return true, nil
	case strings.HasPrefix(path, consts.APIV1+"/coderepos/"):
		return true, nil
	case path == consts.APIV1+"/webhooks" || strings.HasPrefix(path, consts.APIV1+"/webhooks/"):
		// The webhook handlers enforce namespace or admin permissions themselves.
		return true, nil
	case method == http.MethodGet && (path == consts.APIV1+"/daemons" || path == consts.APIV1+"/daemons/"):
		namespaceID := c.Query("namespace_id")
		if namespaceID == "" || namespaceID == "0" {
			return false, nil
		}
		return authorizer.Namespace(c.Request.Context(), *user, namespaceID, enums.AuthRead)
	case isDaemonNamespacePath(path):
		namespaceID := daemonNamespaceID(path)
		if namespaceID == "" || namespaceID == "0" {
			return false, nil
		}
		auth := enums.AuthManage
		if method == http.MethodGet || method == http.MethodHead {
			auth = enums.AuthRead
		}
		return authorizer.Namespace(c.Request.Context(), *user, namespaceID, auth)
	default:
		return false, nil
	}
}

// isDaemonNamespacePath reports whether path targets a namespace-scoped GC daemon.
// The global blob GC path and all unknown daemon paths stay admin-only.
func isDaemonNamespacePath(path string) bool {
	return strings.HasPrefix(path, consts.APIV1+"/daemons/gc-repository/") ||
		strings.HasPrefix(path, consts.APIV1+"/daemons/gc-tag/") ||
		strings.HasPrefix(path, consts.APIV1+"/daemons/gc-artifact/")
}

// daemonNamespaceID extracts the namespace id from a namespace-scoped daemon path.
func daemonNamespaceID(path string) string {
	rest := strings.TrimPrefix(path, consts.APIV1+"/daemons/")
	_, rest, _ = strings.Cut(rest, "/")
	namespaceID, _, _ := strings.Cut(rest, "/")
	return namespaceID
}
