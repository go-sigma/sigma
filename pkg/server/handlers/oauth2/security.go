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

package oauth2

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/utils"
)

const (
	oauth2StateCookiePrefix = "sigma_oauth2_state_"
	oauth2StateMaxAge       = 600
	oauth2StateTokenBytes   = 32
)

func oauth2StateCookieName(provider enums.Provider) string {
	return oauth2StateCookiePrefix + provider.String()
}

func newOAuthState() (string, error) {
	buf := make([]byte, oauth2StateTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func requestIsHTTPS(c *gin.Context) bool {
	return c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
}

func setOAuthStateCookie(c *gin.Context, provider enums.Provider, state string) {
	http.SetCookie(c.Writer, &http.Cookie{ //nolint:gosec // Secure follows the request scheme so local HTTP logins still work.
		Name:     oauth2StateCookieName(provider),
		Value:    provider.String() + ":" + state,
		Path:     consts.APIV1 + "/oauth2",
		MaxAge:   oauth2StateMaxAge,
		HttpOnly: true,
		Secure:   requestIsHTTPS(c),
		SameSite: http.SameSiteLaxMode,
	})
}

func clearOAuthStateCookie(c *gin.Context, provider enums.Provider) {
	http.SetCookie(c.Writer, &http.Cookie{ //nolint:gosec // Secure follows the request scheme so local HTTP logins still work.
		Name:     oauth2StateCookieName(provider),
		Value:    "",
		Path:     consts.APIV1 + "/oauth2",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   requestIsHTTPS(c),
		SameSite: http.SameSiteLaxMode,
	})
}

func validOAuthState(c *gin.Context, provider enums.Provider, state string) bool {
	if state == "" {
		return false
	}
	cookie, err := c.Request.Cookie(oauth2StateCookieName(provider))
	if err != nil {
		return false
	}
	expected := provider.String() + ":" + state
	return subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(expected)) == 1
}

func consumeOAuthState(c *gin.Context, provider enums.Provider, state string) bool {
	valid := validOAuthState(c, provider, state)
	clearOAuthStateCookie(c, provider)
	return valid
}

func parseOrigin(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.User != nil || u.Host == "" {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	if u.Path != "" && u.Path != "/" {
		return "", false
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", false
	}
	return scheme + "://" + strings.ToLower(u.Host), true
}

func (h *handler) allowedRedirectOrigin(c *gin.Context, raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" && h.Config != nil {
		trimmed = h.Config.HTTP.Endpoint
	}
	origin, ok := parseOrigin(trimmed)
	if !ok {
		return "", false
	}
	if h.Config != nil {
		if configured, valid := parseOrigin(h.Config.HTTP.Endpoint); valid && configured == origin {
			return origin, true
		}
	}
	requestOrigin, valid := parseOrigin(utils.Scheme(c) + "://" + c.Request.Host)
	if valid && requestOrigin == origin {
		return origin, true
	}
	return "", false
}
