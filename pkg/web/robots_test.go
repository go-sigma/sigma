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

package web

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/testkit"
)

func TestStaticServesDefaultRobots(t *testing.T) {
	e := newStaticTestEngine(t)

	rec := serveStaticRequest(e, httptest.NewRequest(http.MethodGet, "/robots.txt", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "User-agent: *\nDisallow: /\n", rec.Body.String())
	require.Equal(t, "text/plain; charset=utf-8", rec.Header().Get("Content-Type"))
	require.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))

	rec = serveStaticRequest(e, httptest.NewRequest(http.MethodHead, "/robots.txt", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Empty(t, rec.Body.String())
	require.Equal(t, strconv.Itoa(len("User-agent: *\nDisallow: /\n")), rec.Header().Get("Content-Length"))
}

func TestRobotsHandler(t *testing.T) {
	cfg := config.ConfigurationHTTP{
		Robots: config.ConfigurationHTTPRobots{Content: "User-agent: *\nDisallow: /api/"},
	}
	cfg.WithDefaults()

	e := testkit.NewGin()
	e.Match([]string{http.MethodGet, http.MethodHead}, "/robots.txt", RobotsHandler(cfg.Robots))

	rec := serveStaticRequest(e, httptest.NewRequest(http.MethodGet, "/robots.txt", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "User-agent: *\nDisallow: /api/\n", rec.Body.String())

	rec = serveStaticRequest(e, httptest.NewRequest(http.MethodPost, "/robots.txt", nil))
	require.Equal(t, http.StatusNotFound, rec.Code)
}

func TestRobotsHandlerDisabled(t *testing.T) {
	disabled := false
	cfg := config.ConfigurationHTTP{
		Robots: config.ConfigurationHTTPRobots{Enabled: &disabled},
	}
	cfg.WithDefaults()

	e := testkit.NewGin()
	e.Match([]string{http.MethodGet, http.MethodHead}, "/robots.txt", RobotsHandler(cfg.Robots))

	rec := serveStaticRequest(e, httptest.NewRequest(http.MethodGet, "/robots.txt", nil))
	require.Equal(t, http.StatusNotFound, rec.Code)
}
