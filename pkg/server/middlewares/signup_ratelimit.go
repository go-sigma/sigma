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

package middlewares

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/infra/ratelimit"
	"github.com/go-sigma/sigma/pkg/server/errcode"
)

// SignupRateLimit throttles public self-registration requests using the same
// cache-backed rate limit configuration as failed logins. The limit is keyed by
// client IP and does not reset on successful signup.
func SignupRateLimit(cfg *config.Configuration, limiter ratelimit.Limiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if limiter == nil || cfg == nil || !cfg.Auth.RateLimit.IsEnabled() {
			c.Next()
			return
		}
		path := strings.TrimSuffix(c.Request.URL.Path, "/")
		if c.Request.Method != http.MethodPost ||
			(path != consts.APIV1+"/users/signup" && path != consts.APIV1+"/users/create") {
			c.Next()
			return
		}

		maxFailures := cfg.Auth.RateLimit.MaxFailures
		key := "signup:" + c.ClientIP()
		count, err := limiter.Count(c.Request.Context(), key)
		if err != nil {
			slog.Warn("signup rate limit count failed", "err", err, "key", key)
		} else if maxFailures > 0 && count >= int64(maxFailures) {
			if window := cfg.Auth.RateLimit.Window; window > 0 {
				c.Header("Retry-After", strconv.Itoa(int(window.Seconds())))
			}
			errcode.NewHTTPError(c, errcode.HTTPErrCodeTooManyRequests, "Too many signup attempts")
			c.Abort()
			return
		}
		if err := limiter.Incr(c.Request.Context(), key); err != nil {
			slog.Warn("signup rate limit increment failed", "err", err, "key", key)
		}
		c.Next()
	}
}
