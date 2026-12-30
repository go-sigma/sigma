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
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/testkit"
)

type fakeLimiter struct {
	counts map[string]int64
}

func (f *fakeLimiter) Count(_ context.Context, key string) (int64, error) {
	return f.counts[key], nil
}

func (f *fakeLimiter) Incr(_ context.Context, key string) error {
	f.counts[key]++
	return nil
}

func (f *fakeLimiter) Reset(_ context.Context, key string) error {
	delete(f.counts, key)
	return nil
}

func TestSignupRateLimit(t *testing.T) {
	cfg := &config.Configuration{Auth: config.ConfigurationAuth{
		RateLimit: config.ConfigurationAuthRateLimit{
			MaxFailures: 2,
			Window:      time.Minute,
		},
	}}
	limiter := &fakeLimiter{counts: map[string]int64{}}
	engine := testkit.NewGin()
	engine.Use(SignupRateLimit(cfg, limiter))
	engine.POST("/api/v1/users/signup", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	send := func(remoteAddr string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/users/signup", nil)
		req.RemoteAddr = remoteAddr
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, req)
		return recorder
	}

	require.Equal(t, http.StatusNoContent, send("192.0.2.1:1000").Code)
	require.Equal(t, http.StatusNoContent, send("192.0.2.1:1001").Code)
	third := send("192.0.2.1:1002")
	require.Equal(t, http.StatusTooManyRequests, third.Code)
	require.NotEmpty(t, third.Header().Get("Retry-After"))
	require.Equal(t, http.StatusNoContent, send("192.0.2.2:1000").Code)
}
