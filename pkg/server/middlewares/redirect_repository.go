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

package middlewares

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/go-sigma/sigma/pkg/api/enums"
	authzsvc "github.com/go-sigma/sigma/pkg/authz"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	reponamespace "github.com/go-sigma/sigma/pkg/dal/repository/namespace"
	reporegistry "github.com/go-sigma/sigma/pkg/dal/repository/registry"
	repouser "github.com/go-sigma/sigma/pkg/dal/repository/user"
	"github.com/go-sigma/sigma/pkg/infra/ratelimit"
	"github.com/go-sigma/sigma/pkg/server/middlewares/authn"
	"github.com/go-sigma/sigma/pkg/service/password"
	"github.com/go-sigma/sigma/pkg/service/token"
)

// RedirectRepositoryConfig carries the authentication and authorization dependencies used
// to decide whether a repository redirect is allowed.
type RedirectRepositoryConfig struct {
	Config         *config.Configuration
	TokenSvc       token.Service
	PasswordSvc    password.Service
	UserRepository repouser.User
	Authorizer     authzsvc.Authorizer
	RateLimiter    ratelimit.Limiter
}

// RedirectRepository redirect to frontend repository when request path is a docker pull path
// Note: namespace MUST be not 'api' or 'v2'
func RedirectRepository(params RedirectRepositoryConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()

		reqPath := strings.TrimPrefix(c.Request.URL.Path, "/")
		if !strings.Contains(reqPath, "/") || skipRedirect(c) {
			c.Next()
			return
		}
		user := authenticateRedirectRequest(ctx, c.Request, params)
		if user == nil {
			c.Next()
			return
		}
		namespace, _, _ := strings.Cut(reqPath, "/")
		if params.Authorizer == nil {
			c.Next()
			return
		}
		namespaceObj, err := reponamespace.NewNamespace().GetByName(ctx, namespace)
		if err != nil {
			c.Next()
			return
		}
		authChecked, err := params.Authorizer.Namespace(ctx, *user, string(namespaceObj.ID), enums.AuthRead)
		if err != nil || !authChecked {
			c.Next()
			return
		}
		repoName := reqPath
		if strings.Contains(repoName, ":") {
			repoName = strings.SplitN(repoName, ":", 2)[0]
		}
		repositoryObj, err := reporegistry.NewRepository().GetByName(ctx, repoName)
		if err != nil {
			slog.Error("get repository by name failed", "err", err, "repository", repoName)
			c.Next()
			return
		}
		if repositoryObj.NamespaceID != namespaceObj.ID {
			c.Next()
			return
		}
		c.Redirect(http.StatusTemporaryRedirect,
			fmt.Sprintf("%s/#/namespaces/%s/repository/tags?repository_name=%s&repository_id=%s", params.Config.HTTP.Endpoint, namespace, repoName, repositoryObj.ID))
		c.Abort()
	}
}

func authenticateRedirectRequest(ctx context.Context, req *http.Request, params RedirectRepositoryConfig) *models.User {
	if params.TokenSvc == nil || params.PasswordSvc == nil || params.UserRepository == nil {
		return nil
	}
	authorization := req.Header.Get(consts.HeaderAuthorization)
	switch {
	case strings.HasPrefix(authorization, "Bearer "):
		_, uid, _, err := params.TokenSvc.Validate(ctx, strings.TrimSpace(strings.TrimPrefix(authorization, "Bearer ")))
		if err != nil {
			return nil
		}
		user, err := params.UserRepository.Get(ctx, uid)
		if err != nil || user.Status == enums.UserStatusInactive {
			return nil
		}
		return user
	case strings.HasPrefix(authorization, "Basic "):
		username, pwd, ok := req.BasicAuth()
		if !ok {
			return nil
		}
		authn.DelayLoginAttempt(ctx, params.RateLimiter, params.Config, username)
		user, err := params.UserRepository.GetByUsername(ctx, username)
		if err != nil || user.Password == nil {
			authn.RecordLoginFailure(ctx, params.RateLimiter, username)
			return nil
		}
		if !params.PasswordSvc.Verify(pwd, *user.Password) {
			authn.RecordLoginFailure(ctx, params.RateLimiter, username)
			return nil
		}
		authn.ResetLoginFailure(ctx, params.RateLimiter, username)
		if user.Status == enums.UserStatusInactive {
			return nil
		}
		return user
	default:
		return nil
	}
}

func skipRedirect(c *gin.Context) bool {
	if c.Request.Method != http.MethodGet {
		return true
	}
	reqPath := c.Request.URL.Path
	if strings.HasPrefix(reqPath, "/api/v1/") {
		return true
	}
	if strings.HasPrefix(reqPath, "/v2/") {
		return true
	}
	if strings.HasPrefix(reqPath, "/assets") && (strings.HasSuffix(reqPath, ".ttf") ||
		strings.HasSuffix(reqPath, ".css") ||
		strings.HasSuffix(reqPath, ".js")) {
		return true
	}
	if strings.HasPrefix(reqPath, "/swagger") {
		return true
	}
	if strings.HasPrefix(reqPath, "/distros") &&
		(strings.HasSuffix(reqPath, ".png") ||
			strings.HasSuffix(reqPath, ".jpg") ||
			strings.HasSuffix(reqPath, ".svg")) {
		return true
	}
	if strings.HasPrefix(reqPath, "/__debug") {
		return true
	}
	return false
}
