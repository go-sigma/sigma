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
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/dig"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/app/bootstrap"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/dal/models"
	dalredis "github.com/go-sigma/sigma/pkg/dal/redis"
	repouser "github.com/go-sigma/sigma/pkg/dal/repository/user"
	repousermocks "github.com/go-sigma/sigma/pkg/dal/repository/user/mocks"
	"github.com/go-sigma/sigma/pkg/infra/cache"
	"github.com/go-sigma/sigma/pkg/infra/ratelimit"
	"github.com/go-sigma/sigma/pkg/logger"
	"github.com/go-sigma/sigma/pkg/service/password"
	passwordmocks "github.com/go-sigma/sigma/pkg/service/password/mocks"
	"github.com/go-sigma/sigma/pkg/service/token"
	tokenmocks "github.com/go-sigma/sigma/pkg/service/token/mocks"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/ulid"

	_ "github.com/go-sigma/sigma/pkg/infra/lock/inmemory"
)

var privateKeyString = func() string {
	_, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		panic(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		panic(err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	return base64.StdEncoding.EncodeToString(pemBytes)
}()

func TestAuthnRejectsAnonymousOnSelfPrefix(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoUser := repousermocks.NewMockUser(ctrl)
	cfg := &config.Configuration{
		Auth: config.ConfigurationAuth{
			Anonymous: config.ConfigurationAuthAnonymous{Enabled: true},
		},
	}
	middleware := AuthnWithConfig(Config{
		Config:         cfg,
		TokenSvc:       tokenmocks.NewMockService(ctrl),
		PasswordSvc:    passwordmocks.NewMockService(ctrl),
		UserRepository: repoUser,
	})
	router := gin.New()
	router.Use(middleware)
	router.PUT("/api/v1/users/self", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	router.PUT("/api/v1/users/self/reset-password", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	for _, target := range []string{"/api/v1/users/self", "/api/v1/users/self/reset-password"} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPut, target, nil))
		require.Equal(t, http.StatusUnauthorized, recorder.Code)
	}
}

func TestGenWwwAuthenticate(t *testing.T) {
	logger.SetLevel("debug")

	config := config.Configuration{
		Auth: config.ConfigurationAuth{
			Anonymous: config.ConfigurationAuthAnonymous{Enabled: true},
			Admin: config.ConfigurationAuthAdmin{
				Username: "sigma",
				Password: "sigma",
				Email:    "sigma@tosone.cn",
			},
			Jwt: config.ConfigurationAuthJwt{
				PrivateKey: privateKeyString,
			},
			Token: config.ConfigurationAuthToken{
				Realm:   "http://localhost:8080/user/token",
				Service: "sigma-dev",
			},
		},
	}

	type args struct {
		host   string
		schema string
	}
	tests := []struct {
		name string
		args args
		want string
	}{
		{
			name: "Test genWwwAuthenticate",
			args: args{
				host:   "localhost:8080",
				schema: "http",
			},
			want: "Bearer realm=\"http://localhost:8080/user/token\",service=\"sigma-dev\"",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := genWwwAuthenticate(&config, tt.args.host, tt.args.schema); got != tt.want {
				t.Errorf("genWwwAuthenticate() = %v, want %v", got, tt.want)
			}
		})
	}
}

func genAuthConfig(t *testing.T, digCon *dig.Container, skipper Skipper) Config {
	var cfg *config.Configuration
	require.NoError(t, digCon.Invoke(func(c *config.Configuration) { cfg = c }))
	var passwordSvc password.Service
	require.NoError(t, digCon.Invoke(func(s password.Service) { passwordSvc = s }))
	var repoUser repouser.User
	require.NoError(t, digCon.Invoke(func(f repouser.User) { repoUser = f }))
	tokenSvc := genTokenService(t, digCon)
	return Config{
		Skipper:        skipper,
		Config:         cfg,
		TokenSvc:       tokenSvc,
		PasswordSvc:    passwordSvc,
		UserRepository: repoUser,
	}
}

func genTokenService(t *testing.T, digCon *dig.Container) token.Service {
	var cfg *config.Configuration
	require.NoError(t, digCon.Invoke(func(c *config.Configuration) { cfg = c }))
	var redisClientFactory dalredis.ClientFactory
	_ = digCon.Invoke(func(f dalredis.ClientFactory) { redisClientFactory = f })
	tokenSvc, err := token.NewWithConfig(cfg, redisClientFactory)
	require.NoError(t, err)
	return tokenSvc
}

func TestAuthWithConfig(t *testing.T) {
	logger.SetLevel("debug")
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name          string
		genDigCon     func(*testing.T) *dig.Container
		genAuthConfig func(*testing.T, *dig.Container) Config
		afterCheck    func(*testing.T, *dig.Container, gin.HandlerFunc)
	}{
		{
			name: "normal",
			genDigCon: func(t *testing.T) *dig.Container {
				digCon := dig.New()

				err := digCon.Provide(func() *config.Configuration {
					return &config.Configuration{
						Auth: config.ConfigurationAuth{
							Anonymous: config.ConfigurationAuthAnonymous{Enabled: true},
							Admin: config.ConfigurationAuthAdmin{
								Username: "sigma",
								Password: "sigma",
								Email:    "sigma@gmail.com",
							},
							Jwt: config.ConfigurationAuthJwt{
								PrivateKey: privateKeyString,
							},
						},
						Locker: config.ConfigurationLocker{
							Type:   enums.LockerTypeInmemory,
							Prefix: "sigma-locker",
						},
						Redis: config.ConfigurationRedis{},
						Cache: config.ConfigurationCache{
							Type:   enums.CacherTypeInmemory,
							Prefix: "sigma-cache",
							Inmemory: config.ConfigurationCacheInmemory{
								Size: 100,
							},
						},
					}
				})
				require.NoError(t, err)

				err = digCon.Provide(func() password.Service {
					return password.New()
				})
				require.NoError(t, err)

				require.NoError(t, testkit.InitializeIntegration(t, digCon))

				return digCon
			},
			genAuthConfig: func(t *testing.T, c *dig.Container) Config {
				return genAuthConfig(t, c, nil)
			},
			afterCheck: func(t *testing.T, digCon *dig.Container, middleware gin.HandlerFunc) {
				err := bootstrap.Initialize(digCon)
				require.NoError(t, err)

				{ // bad password
					req := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(`{}`))
					req.Header.Set("Content-Type", "application/json")
					req.SetBasicAuth("sigma", "bad_password")
					rec := httptest.NewRecorder()
					router := gin.New()
					router.Use(middleware)
					router.POST("/", func(c *gin.Context) {
						c.String(http.StatusOK, "OK")
					})
					router.ServeHTTP(rec, req)
					assert.Equal(t, http.StatusUnauthorized, rec.Code)
				}

				{ // correct password
					req := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(`{}`))
					req.Header.Set("Content-Type", "application/json")
					req.SetBasicAuth("sigma", "sigma")
					rec := httptest.NewRecorder()
					router := gin.New()
					router.Use(middleware)
					router.POST("/", func(c *gin.Context) {
						c.String(http.StatusOK, "OK")
					})
					router.ServeHTTP(rec, req)
					assert.Equal(t, http.StatusOK, rec.Code)
				}

				{ // use bearer auth
					ctx := t.Context()
					var repoUser repouser.User
					require.NoError(t, digCon.Invoke(func(f repouser.User) { repoUser = f }))
					userObj := &models.User{ID: ulid.NewString(), Username: "new-user", Password: new("test"), Email: new("test@gmail.com")}
					err = repoUser.Create(ctx, userObj)
					require.NoError(t, err)

					tokenSvc := genTokenService(t, digCon)
					tokenStr, err := tokenSvc.New(string(userObj.ID), time.Hour)
					require.NoError(t, err)

					req := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(`{}`))
					req.Header.Set("Content-Type", "application/json")
					req.Header.Set("Authorization", "Bearer "+tokenStr)
					rec := httptest.NewRecorder()
					router := gin.New()
					router.Use(middleware)
					router.POST("/", func(c *gin.Context) {
						c.String(http.StatusOK, "OK")
					})
					router.ServeHTTP(rec, req)
					assert.Equal(t, http.StatusOK, rec.Code)
				}
			},
		},
		{
			name: "skip_auth_check",
			genDigCon: func(t *testing.T) *dig.Container {
				digCon := dig.New()

				err := digCon.Provide(func() *config.Configuration {
					return &config.Configuration{
						Auth: config.ConfigurationAuth{
							Anonymous: config.ConfigurationAuthAnonymous{Enabled: true},
							Admin: config.ConfigurationAuthAdmin{
								Username: "sigma",
								Password: "sigma",
								Email:    "sigma@gmail.com",
							},
							Jwt: config.ConfigurationAuthJwt{
								PrivateKey: privateKeyString,
							},
						},
						Locker: config.ConfigurationLocker{
							Type:   enums.LockerTypeInmemory,
							Prefix: "sigma-locker",
						},
						Redis: config.ConfigurationRedis{},
						Cache: config.ConfigurationCache{
							Type:   enums.CacherTypeInmemory,
							Prefix: "sigma-cache",
							Inmemory: config.ConfigurationCacheInmemory{
								Size: 100,
							},
						},
					}
				})
				require.NoError(t, err)

				err = digCon.Provide(func() password.Service {
					return password.New()
				})
				require.NoError(t, err)

				require.NoError(t, testkit.InitializeIntegration(t, digCon))

				return digCon
			},
			genAuthConfig: func(t *testing.T, c *dig.Container) Config {
				return genAuthConfig(t, c, func(c *gin.Context) bool {
					fmt.Println(c.Request.URL.Path == "/skip", c.Request.URL.Path, "/skip")
					return c.Request.URL.Path == "/skip"
				})
			},
			afterCheck: func(t *testing.T, digCon *dig.Container, middleware gin.HandlerFunc) {
				err := bootstrap.Initialize(digCon)
				require.NoError(t, err)

				{ // skip check
					req := httptest.NewRequest(http.MethodPost, "/skip", bytes.NewBufferString(`{}`))
					req.Header.Set("Content-Type", "application/json")
					rec := httptest.NewRecorder()
					router := gin.New()
					router.Use(middleware)
					router.POST("/skip", func(c *gin.Context) {
						c.String(http.StatusOK, "OK")
					})
					router.ServeHTTP(rec, req)
					assert.Equal(t, http.StatusOK, rec.Code)
				}

				{ // correct password
					req := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(`{}`))
					req.Header.Set("Content-Type", "application/json")
					req.SetBasicAuth("sigma", "sigma")
					rec := httptest.NewRecorder()
					router := gin.New()
					router.Use(middleware)
					router.POST("/", func(c *gin.Context) {
						c.String(http.StatusOK, "OK")
					})
					router.ServeHTTP(rec, req)
					assert.Equal(t, http.StatusOK, rec.Code)
				}

				{ // login with anonymous
					req := httptest.NewRequest(http.MethodPost, "/test", bytes.NewBufferString(`{}`))
					req.Header.Set("Content-Type", "application/json")
					rec := httptest.NewRecorder()
					router := gin.New()
					router.Use(middleware)
					router.POST("/test", func(c *gin.Context) {
						c.String(http.StatusOK, "OK")
					})
					router.ServeHTTP(rec, req)
					assert.Equal(t, http.StatusOK, rec.Code)
				}
			},
		},
		{
			name: "login_rate_limit",
			genDigCon: func(t *testing.T) *dig.Container {
				digCon := dig.New()

				err := digCon.Provide(func() *config.Configuration {
					return &config.Configuration{
						Auth: config.ConfigurationAuth{
							Anonymous: config.ConfigurationAuthAnonymous{Enabled: true},
							Admin: config.ConfigurationAuthAdmin{
								Username: "sigma",
								Password: "sigma",
								Email:    "sigma@gmail.com",
							},
							Jwt: config.ConfigurationAuthJwt{
								PrivateKey: privateKeyString,
							},
							LoginRateLimit: config.ConfigurationAuthLoginRateLimit{
								MaxFailures: 2,
								Window:      time.Minute,
								Delay:       5 * time.Millisecond,
							},
						},
						Locker: config.ConfigurationLocker{
							Type:   enums.LockerTypeInmemory,
							Prefix: "sigma-locker",
						},
						Redis: config.ConfigurationRedis{},
						Cache: config.ConfigurationCache{
							Type:   enums.CacherTypeInmemory,
							Prefix: "sigma-cache",
							Inmemory: config.ConfigurationCacheInmemory{
								Size: 100,
							},
						},
					}
				})
				require.NoError(t, err)

				err = digCon.Provide(func() password.Service {
					return password.New()
				})
				require.NoError(t, err)

				require.NoError(t, testkit.InitializeIntegration(t, digCon))

				return digCon
			},
			genAuthConfig: func(t *testing.T, c *dig.Container) Config {
				cfg := genAuthConfig(t, c, nil)
				limiter, lerr := ratelimit.New(&config.ConfigurationAuthLoginRateLimit{
					MaxFailures: 2,
					Window:      time.Minute,
					Delay:       5 * time.Millisecond,
				}, cache.Params{Config: cfg.Config})
				require.NoError(t, lerr)
				cfg.LoginRateLimiter = limiter
				return cfg
			},
			afterCheck: func(t *testing.T, digCon *dig.Container, middleware gin.HandlerFunc) {
				err := bootstrap.Initialize(digCon)
				require.NoError(t, err)

				request := func(pwd string) int {
					req := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(`{}`))
					req.Header.Set("Content-Type", "application/json")
					req.SetBasicAuth("sigma", pwd)
					rec := httptest.NewRecorder()
					router := gin.New()
					router.Use(middleware)
					router.POST("/", func(c *gin.Context) {
						c.String(http.StatusOK, "OK")
					})
					router.ServeHTTP(rec, req)
					return rec.Code
				}

				// two failures are allowed
				require.Equal(t, http.StatusUnauthorized, request("wrong-1"))
				require.Equal(t, http.StatusUnauthorized, request("wrong-2"))
				// past the threshold a correct password is delayed, not rejected
				require.Equal(t, http.StatusOK, request("sigma"))
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			digCon := tt.genDigCon(t)
			middleware := AuthnWithConfig(tt.genAuthConfig(t, digCon))
			if tt.afterCheck != nil {
				tt.afterCheck(t, digCon, middleware)
			}
		})
	}
}

type stubLoginLimiter struct {
	count int64
}

func (s *stubLoginLimiter) Count(context.Context, string) (int64, error) { return s.count, nil }
func (s *stubLoginLimiter) Incr(context.Context, string) error           { s.count++; return nil }
func (s *stubLoginLimiter) Reset(context.Context, string) error          { s.count = 0; return nil }

func TestLoginRateLimitDelay(t *testing.T) {
	const delay = 40 * time.Millisecond
	cfg := &config.Configuration{
		Auth: config.ConfigurationAuth{
			Anonymous: config.ConfigurationAuthAnonymous{Enabled: true},
			LoginRateLimit: config.ConfigurationAuthLoginRateLimit{
				MaxFailures: 2,
				Delay:       delay,
			},
		},
	}
	limiter := &stubLoginLimiter{}
	c := &Config{Config: cfg, LoginRateLimiter: limiter}

	start := time.Now()
	c.loginRateLimitDelay(t.Context(), "alice")
	require.Less(t, time.Since(start), delay)

	limiter.count = 2
	start = time.Now()
	c.loginRateLimitDelay(t.Context(), "alice")
	require.GreaterOrEqual(t, time.Since(start), delay)

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	start = time.Now()
	c.loginRateLimitDelay(canceled, "alice")
	require.Less(t, time.Since(start), delay)
}

func TestAuthAnonymousDisabled(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for _, cfg := range []*config.Configuration{{}, nil} {
		runner := gin.New()
		runner.Use(AuthnWithConfig(Config{Config: cfg}))
		runner.GET("/api/v1/tokens", func(c *gin.Context) { c.Status(http.StatusOK) })
		runner.POST("/test", func(c *gin.Context) { c.Status(http.StatusOK) })

		for _, req := range []*http.Request{
			httptest.NewRequest(http.MethodGet, "/api/v1/tokens", nil),
			httptest.NewRequest(http.MethodPost, "/test", nil),
		} {
			rec := httptest.NewRecorder()
			runner.ServeHTTP(rec, req)
			require.Equal(t, http.StatusUnauthorized, rec.Code)
		}
	}
}

func TestAuthnEncodedDistributionPath(t *testing.T) {
	gin.SetMode(gin.TestMode)
	runner := gin.New()
	runner.Use(AuthnWithConfig(Config{Config: &config.Configuration{}}))
	runner.GET("/*path", func(c *gin.Context) { c.Status(http.StatusOK) })

	rec := httptest.NewRecorder()
	runner.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/%762/library/alpine/manifests/latest", nil))
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Contains(t, rec.Body.String(), `"errors"`)
}

func TestAuthRejectsInactiveUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	repoUser := repousermocks.NewMockUser(ctrl)
	passwordSvc := passwordmocks.NewMockService(ctrl)
	tokenSvc := tokenmocks.NewMockService(ctrl)
	hashed := "hashed"
	inactiveUser := &models.User{
		ID:       "user-1",
		Username: "sigma",
		Password: &hashed,
		Status:   enums.UserStatusInactive,
	}
	cfg := &config.Configuration{
		Auth: config.ConfigurationAuth{
			Anonymous: config.ConfigurationAuthAnonymous{Enabled: true},
			Jwt: config.ConfigurationAuthJwt{
				PrivateKey: privateKeyString,
			},
		},
	}
	middleware := AuthnWithConfig(Config{
		Config:         cfg,
		TokenSvc:       tokenSvc,
		PasswordSvc:    passwordSvc,
		UserRepository: repoUser,
	})
	router := gin.New()
	router.Use(middleware)
	router.GET("/", func(c *gin.Context) { c.Status(http.StatusOK) })

	// Basic authentication with valid credentials is rejected for an inactive account.
	repoUser.EXPECT().GetByUsername(gomock.Any(), "sigma").Return(inactiveUser, nil)
	passwordSvc.EXPECT().Verify("password", "hashed").Return(true)
	repoUser.EXPECT().Get(gomock.Any(), "user-1").Return(inactiveUser, nil)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.SetBasicAuth("sigma", "password")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusUnauthorized, rec.Code)

	// A valid unexpired bearer token is rejected for an inactive account.
	tokenSvc.EXPECT().Validate(gomock.Any(), "token-1").Return("jti-1", "user-1", time.Now().Add(time.Hour), nil)
	repoUser.EXPECT().Get(gomock.Any(), "user-1").Return(inactiveUser, nil)
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer token-1")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
}
