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

package authn

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/consts"
	repouser "github.com/go-sigma/sigma/pkg/dal/repository/user"
	"github.com/go-sigma/sigma/pkg/infra/ratelimit"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	"github.com/go-sigma/sigma/pkg/service/password"
	"github.com/go-sigma/sigma/pkg/service/token"
	"github.com/go-sigma/sigma/pkg/utils/ptr"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

// maxLoginRateLimitDelay caps the delay applied to throttled login attempts.
const maxLoginRateLimitDelay = 5 * time.Second

// Skipper defines a function to skip middleware.
type Skipper func(c *gin.Context) bool

// Config is the configuration for the Auth middleware
type Config struct {
	// Skipper defines a function to skip middleware
	Skipper Skipper
	// Config is the application configuration.
	Config *config.Configuration
	// TokenSvc validates bearer tokens.
	TokenSvc token.Service
	// PasswordSvc verifies basic auth passwords.
	PasswordSvc password.Service
	// UserRepository creates user repositories.
	UserRepository repouser.User
	// LoginRateLimiter limits failed login attempts per username. Nil disables.
	LoginRateLimiter ratelimit.Limiter
}

// AuthnConfig holds options for the authentication middleware; Skip disables authentication entirely when true.
type AuthnConfig struct {
	Skip bool
}

// scheme returns the request scheme (http or https), honoring
// X-Forwarded-Proto like echo's c.Scheme() did.
func scheme(c *gin.Context) string {
	if proto := c.GetHeader("X-Forwarded-Proto"); proto != "" {
		return proto
	}
	if c.Request.TLS != nil {
		return "https"
	}
	return "http"
}

// requestAuthorization returns the request's Authorization header. Browsers cannot set headers
// on WebSocket connections, so websocket upgrades may also pass the bearer token as ?token=.
func requestAuthorization(req *http.Request) string {
	authorization := req.Header.Get(consts.HeaderAuthorization)
	if authorization == "" && strings.EqualFold(req.Header.Get("Upgrade"), "websocket") {
		if token := strings.TrimSpace(req.URL.Query().Get("token")); token != "" {
			return "Bearer " + token
		}
	}
	return authorization
}

// AuthnWithConfig returns a middleware which authenticates requests.
func AuthnWithConfig(config Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		if config.Skipper != nil && config.Skipper(c) {
			slog.Debug("skipping auth middleware, allowing request")
			c.Next()
			return
		}

		requestPath := c.Request.URL.Path

		var isDistribution bool
		if strings.HasPrefix(requestPath, "/v2/") {
			isDistribution = true
		}

		req := c.Request
		ctx := req.Context()
		authorization := requestAuthorization(req)

		var uid string
		var jti = ulid.NewString().String()
		var tokenExp time.Time
		var err error

		repoUser := config.UserRepository

		switch {
		case strings.HasPrefix(authorization, "Basic"):
			username, pwd, ok := req.BasicAuth()
			if !ok {
				slog.Error("basic auth failed")
				c.Header(consts.HeaderWWWAuthenticate, genWwwAuthenticate(config.Config, req.Host, scheme(c)))
				if isDistribution {
					errcode.NewDSError(c, errcode.DSErrCodeUnauthorized)
				} else {
					errcode.NewHTTPError(c, errcode.HTTPErrCodeUnauthorized, "Basic auth failed")
				}
				c.Abort()
				return
			}

			config.loginRateLimitDelay(ctx, username)

			user, err := repoUser.GetByUsername(ctx, username)
			if err != nil {
				slog.Error("get user by username failed", "err", err)
				config.recordLoginFailure(ctx, username)
				c.Header(consts.HeaderWWWAuthenticate, genWwwAuthenticate(config.Config, req.Host, scheme(c)))
				if isDistribution {
					errcode.NewDSError(c, errcode.DSErrCodeUnauthorized)
				} else {
					errcode.NewHTTPError(c, errcode.HTTPErrCodeUnauthorized, "Username or password is not correct")
				}
				c.Abort()
				return
			}
			uid = string(user.ID)

			verify := config.PasswordSvc.Verify(pwd, ptr.To(user.Password))
			if !verify {
				slog.Error("verify password failed", "err", err)
				config.recordLoginFailure(ctx, username)
				c.Header(consts.HeaderWWWAuthenticate, genWwwAuthenticate(config.Config, req.Host, scheme(c)))
				if isDistribution {
					errcode.NewDSError(c, errcode.DSErrCodeUnauthorized)
				} else {
					errcode.NewHTTPError(c, errcode.HTTPErrCodeUnauthorized, "Username or password is not correct")
				}
				c.Abort()
				return
			}
			config.resetLoginFailure(ctx, username)
		case strings.HasPrefix(authorization, "Bearer"):
			jti, uid, tokenExp, err = config.TokenSvc.Validate(ctx, strings.TrimSpace(strings.TrimPrefix(authorization, "Bearer")))
			if err != nil {
				slog.Error("validate token failed", "err", err)
				c.Header(consts.HeaderWWWAuthenticate, genWwwAuthenticate(config.Config, req.Host, scheme(c)))
				if isDistribution {
					errcode.NewDSError(c, errcode.DSErrCodeUnauthorized)
				} else {
					errcode.NewHTTPError(c, errcode.HTTPErrCodeUnauthorized, err.Error())
				}
				c.Abort()
				return
			}
		default:
			if config.Config == nil || !config.Config.Auth.Anonymous.Enabled {
				c.Header(consts.HeaderWWWAuthenticate, genWwwAuthenticate(config.Config, req.Host, scheme(c)))
				if isDistribution {
					errcode.NewDSError(c, errcode.DSErrCodeUnauthorized)
				} else {
					errcode.NewHTTPError(c, errcode.HTTPErrCodeUnauthorized)
				}
				c.Abort()
				return
			}
			uri := req.URL.Path
			if strings.HasPrefix(uri, "/v2") || strings.HasPrefix(uri, consts.APIV1+"/users/self") {
				c.Header(consts.HeaderWWWAuthenticate, genWwwAuthenticate(config.Config, req.Host, scheme(c)))
				if isDistribution {
					errcode.NewDSError(c, errcode.DSErrCodeUnauthorized)
				} else {
					errcode.NewHTTPError(c, errcode.HTTPErrCodeUnauthorized)
				}
				c.Abort()
				return
			}
			userObj, err := repoUser.GetByUsername(ctx, consts.UserAnonymous)
			if err != nil {
				slog.Error("get anonymous user failed", "err", err)
				c.Header(consts.HeaderWWWAuthenticate, genWwwAuthenticate(config.Config, req.Host, scheme(c)))
				if isDistribution {
					errcode.NewDSError(c, errcode.DSErrCodeUnauthorized)
				} else {
					errcode.NewHTTPError(c, errcode.HTTPErrCodeUnauthorized)
				}
				c.Abort()
				return
			}
			uid = string(userObj.ID)
		}

		userObj, err := repoUser.Get(ctx, uid)
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				slog.Error("user not found", "err", err)
				if isDistribution {
					errcode.NewDSError(c, errcode.DSErrCodeUnknown)
				} else {
					errcode.NewHTTPError(c, errcode.HTTPErrCodeUnauthorized, err.Error())
				}
				c.Abort()
				return
			}
			slog.Error("get user failed", "err", err)
			if isDistribution {
				errcode.NewDSError(c, errcode.DSErrCodeUnknown)
			} else {
				errcode.NewHTTPError(c, errcode.HTTPErrCodeInternalError, err.Error())
			}
			c.Abort()
			return
		}

		if userObj.Status == enums.UserStatusInactive {
			slog.Warn("user is inactive", "userID", userObj.ID)
			c.Header(consts.HeaderWWWAuthenticate, genWwwAuthenticate(config.Config, req.Host, scheme(c)))
			if isDistribution {
				errcode.NewDSError(c, errcode.DSErrCodeUnauthorized)
			} else {
				errcode.NewHTTPError(c, errcode.HTTPErrCodeUnauthorized, "User is inactive")
			}
			c.Abort()
			return
		}

		c.Set(consts.ContextUser, userObj)
		c.Set(consts.ContextJti, jti)
		c.Set(consts.ContextTokenExp, tokenExp)

		c.Next()
	}
}

// loginRateLimitDelay slows down authentication attempts once the username has
// reached the configured failure threshold. It never rejects the request, and
// the wait honors context cancellation so a disconnected client returns early.
func (c *Config) loginRateLimitDelay(ctx context.Context, username string) {
	if c.LoginRateLimiter == nil || c.Config == nil {
		return
	}
	cfg := c.Config.Auth.LoginRateLimit
	if cfg.MaxFailures <= 0 || cfg.Delay <= 0 {
		return
	}
	count, err := c.LoginRateLimiter.Count(ctx, username)
	if err != nil {
		slog.Warn("login rate limit count failed", "err", err)
		return
	}
	if count < int64(cfg.MaxFailures) {
		return
	}
	delay := min(cfg.Delay, maxLoginRateLimitDelay)
	ratelimit.RecordDelayed()
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

// recordLoginFailure increments the failure count for username. Backend errors
// are tolerated so a store outage never breaks authentication.
func (c *Config) recordLoginFailure(ctx context.Context, username string) {
	if c.LoginRateLimiter == nil {
		return
	}
	if err := c.LoginRateLimiter.Incr(ctx, username); err != nil {
		slog.Warn("record login failure failed", "err", err)
	}
}

// resetLoginFailure clears the failure count for username after a successful login.
func (c *Config) resetLoginFailure(ctx context.Context, username string) {
	if c.LoginRateLimiter == nil {
		return
	}
	if err := c.LoginRateLimiter.Reset(ctx, username); err != nil {
		slog.Warn("reset login failure failed", "err", err)
	}
}

func genWwwAuthenticate(config *config.Configuration, host, schema string) string {
	realm := fmt.Sprintf("%s://%s%s/tokens", schema, host, consts.APIV1)
	service := consts.AppName
	if config != nil {
		if config.Auth.Token.Realm != "" {
			realm = config.Auth.Token.Realm
		}
		if config.Auth.Token.Service != "" {
			service = config.Auth.Token.Service
		}
	}
	return fmt.Sprintf("Bearer realm=\"%s\",service=\"%s\"", realm, service)
}
