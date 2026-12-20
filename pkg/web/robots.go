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
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/go-sigma/sigma/pkg/config"
)

// RobotsHandler returns the handler that serves /robots.txt.
func RobotsHandler(cfg config.ConfigurationHTTPRobots) gin.HandlerFunc {
	return func(c *gin.Context) {
		ServeRobots(c, cfg)
	}
}

// ServeRobots writes the configured robots.txt response. Crawlers are
// disallowed by default through the configuration defaults.
func ServeRobots(c *gin.Context, cfg config.ConfigurationHTTPRobots) {
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		http.NotFound(c.Writer, c.Request)
		return
	}
	if !cfg.IsEnabled() {
		http.NotFound(c.Writer, c.Request)
		return
	}
	body := []byte(cfg.Body())
	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.Header("Cache-Control", "no-cache")
	c.Header("Content-Length", strconv.Itoa(len(body)))
	c.Status(http.StatusOK)
	if c.Request.Method == http.MethodHead {
		return
	}
	_, _ = c.Writer.Write(body)
}
