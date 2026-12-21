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

package manifest

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/distribution/clients"
)

type proxyTarget struct {
	config *config.ConfigurationProxy
	path   string
}

// resolveProxyTarget returns the proxy upstream and remote manifest path for the request,
// or nil when proxy is not configured for the namespace (and legacy global proxy is disabled).
func (h *handler) resolveProxyTarget(c *gin.Context, namespaceID, repository, ref string) (*proxyTarget, error) {
	if h.ProxySvc != nil {
		resolved, err := h.ProxySvc.Resolve(c.Request.Context(), namespaceID, repository)
		if err != nil {
			return nil, err
		}
		if resolved != nil {
			return &proxyTarget{
				config: resolved.Config,
				path:   "/v2/" + resolved.RemoteRepository + "/manifests/" + ref,
			}, nil
		}
	}
	if h.Config != nil && h.Config.Proxy.Enabled {
		return &proxyTarget{config: &h.Config.Proxy, path: c.Request.URL.Path}, nil
	}
	return nil, nil
}

// fallbackProxy cannot found the manifest, proxy to the origin registry
func (h *handler) fallbackProxy(c *gin.Context) (int, http.Header, []byte, error) {
	return h.fallbackProxyTarget(c, &h.Config.Proxy, c.Request.URL.Path)
}

func (h *handler) fallbackProxyTarget(c *gin.Context, proxyConfig *config.ConfigurationProxy, path string) (int, http.Header, []byte, error) {
	if proxyConfig == nil {
		return 0, nil, nil, fmt.Errorf("proxy config is nil")
	}
	var headers = make(http.Header)
	headers.Add(consts.HeaderAccept, "application/vnd.docker.distribution.manifest.v2+json")
	headers.Add(consts.HeaderAccept, "application/vnd.oci.image.manifest.v1+json")
	headers.Add(consts.HeaderAccept, "application/vnd.docker.distribution.manifest.list.v2+json")
	headers.Add(consts.HeaderAccept, "application/vnd.oci.image.index.v1+json")

	f := clients.NewClientsFactory()
	cfgCopy := *h.Config
	cfgCopy.Proxy = *proxyConfig
	cli, err := f.New(c.Request.Context(), &cfgCopy)
	if err != nil {
		return 0, nil, nil, err
	}
	statusCode, header, reader, err := cli.DoRequest(c.Request.Context(), c.Request.Method, path, headers)
	if err != nil {
		return 0, nil, nil, err
	}
	bodyBytes, err := io.ReadAll(reader)
	if err != nil {
		return 0, nil, nil, err
	}
	slog.Debug("proxy manifest fallback",
		"method", c.Request.Method,
		"path", path,
		"status", statusCode,
		"content_type", header.Get(consts.HeaderContentType),
		"digest", header.Get(consts.ContentDigest),
		"size", len(bodyBytes),
	)
	return statusCode, header, bodyBytes, nil
}
