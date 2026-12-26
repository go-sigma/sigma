// Copyright 2025 sigma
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

package app

import (
	"crypto/sha256"
	"fmt"
	"hash"
	"hash/crc32"
	"log/slog"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"

	"github.com/gin-contrib/cors"
	ginpprof "github.com/gin-contrib/pprof"
	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"go.uber.org/dig"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api/enums"
	authzsvc "github.com/go-sigma/sigma/pkg/authz"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/consts"
	dalredis "github.com/go-sigma/sigma/pkg/dal/redis"
	repoaudit "github.com/go-sigma/sigma/pkg/dal/repository/audit"
	reporegistry "github.com/go-sigma/sigma/pkg/dal/repository/registry"
	repouser "github.com/go-sigma/sigma/pkg/dal/repository/user"
	"github.com/go-sigma/sigma/pkg/infra/cache"
	"github.com/go-sigma/sigma/pkg/infra/ratelimit"
	"github.com/go-sigma/sigma/pkg/server/middlewares"
	"github.com/go-sigma/sigma/pkg/server/middlewares/audit"
	"github.com/go-sigma/sigma/pkg/server/middlewares/authn"
	"github.com/go-sigma/sigma/pkg/server/middlewares/authz"
	"github.com/go-sigma/sigma/pkg/server/middlewares/bodylimit"
	"github.com/go-sigma/sigma/pkg/server/middlewares/etag"
	"github.com/go-sigma/sigma/pkg/server/middlewares/healthz"
	"github.com/go-sigma/sigma/pkg/server/middlewares/metrics"
	"github.com/go-sigma/sigma/pkg/service/password"
	"github.com/go-sigma/sigma/pkg/service/token"
	"github.com/go-sigma/sigma/pkg/storage"
	"github.com/go-sigma/sigma/pkg/web"
)

// redactedQuery hides bearer tokens passed in query parameters, such as websocket log
// connections, before the request is logged.
func redactedQuery(rawQuery string) string {
	if rawQuery == "" {
		return ""
	}
	values, err := url.ParseQuery(rawQuery)
	if err != nil {
		return rawQuery
	}
	for key := range values {
		if strings.EqualFold(key, "token") {
			values.Set(key, "***")
		}
	}
	return values.Encode()
}

// GinServerParams declares the dependencies needed to construct the gin engine.
type GinServerParams struct {
	dig.In

	Config               *config.Configuration
	TokenSvc             token.Service
	PasswordSvc          password.Service
	UserRepository       repouser.User
	AuditRepository      repoaudit.Audit
	QuotaUsageRepository reporegistry.QuotaUsage
	Authorizer           authzsvc.Authorizer
	StorageDriver        storage.StorageDriver
	Database             *gorm.DB

	RedisClientFactory dalredis.ClientFactory `optional:"true"`
}

// NewGinServer builds the gin engine in release mode with the full middleware
// chain (recovery, tracing, CORS, ETag, metrics, body limit, health probes,
// authn, authz and optional audit) and returns it ready to serve. The login
// rate limiter and pprof are enabled only when configured; login throttling is
// skipped with a warning if its limiter cannot be created.
func NewGinServer(params GinServerParams) (*gin.Engine, error) {
	gin.SetMode(gin.ReleaseMode)
	e := gin.New()

	// Recovery must run outermost so panics in later middleware are returned as 500.
	e.Use(gin.Recovery())

	// OTel tracing — must be first so all subsequent middleware is inside the span.
	e.Use(otelgin.Middleware(consts.AppName))

	e.Use(func(c *gin.Context) {
		level := slog.LevelDebug
		path := c.Request.URL.Path
		if path == "/healthz" || path == "/readyz" || path == "/metrics" {
			level = slog.LevelDebug - 1 // trace-like
		}
		slog.Default().Log(c.Request.Context(), level, "request debugger",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"query", redactedQuery(c.Request.URL.RawQuery),
		)
		c.Next()
	})
	e.Use(cors.New(cors.Config{
		AllowAllOrigins: true,
		AllowMethods: []string{
			"GET",
			"POST",
			"PUT",
			"PATCH",
			"DELETE",
			"HEAD",
			"OPTIONS",
		},
		AllowHeaders: []string{
			"Authorization",
			"Content-Type",
			"Origin",
			"Accept",
			"X-Requested-With",
			"X-Request-ID",
			"If-Match",
			"If-None-Match",
		},
		ExposeHeaders: []string{
			"Content-Length",
			"Content-Type",
			"ETag",
			"Location",
			"X-Request-ID",
		},
	}))
	e.Use(etag.WithEtagConfig(etag.EtagConfig{
		// Only small GET/HEAD API responses are buffered to compute an ETag.
		// Blob transfers under /v2 must stream, and static files carry an ETag
		// derived from their metadata by the static handler.
		Skipper: etagSkipper,
		Weak:    true,
		HashFn: func(config etag.EtagConfig) hash.Hash {
			if config.Weak {
				return crc32.New(crc32.MakeTable(0xD5828281))
			}
			return sha256.New()
		},
	}))
	e.Use(metrics.Middleware(consts.AppName))
	e.Use(bodylimit.BodyLimit(params.Config.HTTP.BodyLimit))
	metrics.ConfigureBlobStorage(params.QuotaUsageRepository, params.Config.Storage.Type.String(), params.Config.Storage.Capacity.Bytes())
	e.GET("/metrics", gin.WrapH(promhttp.Handler()))
	e.Use(healthz.Healthz(NewReadinessResources(params)...))
	if params.Config.Log.Level == enums.LogLevelDebug || params.Config.Log.Level == enums.LogLevelTrace {
		ginpprof.Register(e, consts.PprofPath)
	}
	e.Use(middlewares.RedirectRepository(params.Config))
	var loginRateLimiter ratelimit.Limiter
	if params.Config.Auth.LoginRateLimit.IsEnabled() {
		l, lerr := ratelimit.New(&params.Config.Auth.LoginRateLimit, cache.Params{
			Config:             params.Config,
			RedisClientFactory: params.RedisClientFactory,
		})
		if lerr != nil {
			slog.Warn("login rate limiter disabled", "err", lerr)
		} else {
			loginRateLimiter = l
		}
	}
	e.Use(authn.AuthnWithConfig(authn.Config{
		Skipper:          genSkipper(),
		Config:           params.Config,
		TokenSvc:         params.TokenSvc,
		PasswordSvc:      params.PasswordSvc,
		UserRepository:   params.UserRepository,
		LoginRateLimiter: loginRateLimiter,
	}))
	e.Use(authz.AuthzWithConfig(authz.Config{
		Skipper:    genAuthzSkipper(),
		Authorizer: params.Authorizer,
	}))
	if params.Config.Audit.IsEnabled() {
		e.Use(audit.AuditWithConfig(audit.Config{
			Skipper:         genAuditSkipper(),
			RecordListGet:   params.Config.Audit.RecordListGet,
			AuditRepository: params.AuditRepository,
		}))
	}

	e.Match([]string{http.MethodGet, http.MethodHead}, "/robots.txt", web.RobotsHandler(params.Config.HTTP.Robots))
	if staticServer := web.NewStatic(params.Config); staticServer != nil {
		e.NoRoute(staticServer.Serve)
	}

	return e, nil
}

// etagSkipper restricts the ETag middleware to GET and HEAD API responses,
// where buffering the body is cheap. Streaming blob transfers and static files,
// which serve themselves with an ETag from the file metadata, are skipped.
func etagSkipper(c *gin.Context) bool {
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		return true
	}
	reqPath := c.Request.URL.Path
	return reqPath != consts.APIV1 && !strings.HasPrefix(reqPath, consts.APIV1+"/")
}

var skipAuthns = []string{"get:/api/v1/users/token", "get:/api/v1/users/signup", "get:/api/v1/users/create"}

func genSkipper() authn.Skipper {
	var oauth2 = reflect.TypeFor[config.ConfigurationAuthOauth2]()
	for field := range oauth2.Fields() {
		skipAuthns = append(skipAuthns, fmt.Sprintf("get:/api/v1/oauth2/%s/client_id", strings.ToLower(field.Name)))
		skipAuthns = append(skipAuthns, fmt.Sprintf("get:/api/v1/oauth2/%s/callback", strings.ToLower(field.Name)))
		skipAuthns = append(skipAuthns, fmt.Sprintf("get:/api/v1/oauth2/%s/redirect_callback", strings.ToLower(field.Name)))
	}
	return func(c *gin.Context) bool {
		requestUri := c.Request.RequestURI
		requestMethod := c.Request.Method
		if !(strings.HasPrefix(requestUri, "/v2/") || strings.HasPrefix(requestUri, consts.APIV1)) { // nolint: staticcheck
			return true
		}
		return slices.Contains(skipAuthns, strings.ToLower(fmt.Sprintf("%s:%s", requestMethod, requestUri)))
	}
}

var skipAuthzs = []string{"post:/api/v1/users/login", "get:/api/v1/users/token", "get:/api/v1/users/signup", "get:/api/v1/users/create"}

func genAuthzSkipper() authz.Skipper {
	var oauth2 = reflect.TypeFor[config.ConfigurationAuthOauth2]()
	for field := range oauth2.Fields() {
		skipAuthzs = append(skipAuthzs, fmt.Sprintf("get:/api/v1/oauth2/%s/client_id", strings.ToLower(field.Name)))
		skipAuthzs = append(skipAuthzs, fmt.Sprintf("get:/api/v1/oauth2/%s/callback", strings.ToLower(field.Name)))
		skipAuthzs = append(skipAuthzs, fmt.Sprintf("get:/api/v1/oauth2/%s/redirect_callback", strings.ToLower(field.Name)))
	}
	return func(c *gin.Context) bool {
		requestUri := c.Request.RequestURI
		requestMethod := c.Request.Method
		if !(strings.HasPrefix(requestUri, "/v2/") || strings.HasPrefix(requestUri, consts.APIV1)) { // nolint: staticcheck
			return true
		}
		return slices.Contains(skipAuthzs, strings.ToLower(fmt.Sprintf("%s:%s", requestMethod, requestUri)))
	}
}

func genAuditSkipper() audit.Skipper {
	return func(c *gin.Context) bool {
		requestPath := c.Request.URL.Path
		return !strings.HasPrefix(requestPath, "/v2/") && requestPath != "/v2" && !strings.HasPrefix(requestPath, consts.APIV1)
	}
}
