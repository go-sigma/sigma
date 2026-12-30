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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/config"
	oauth2mocks "github.com/go-sigma/sigma/pkg/service/oauth2/mocks"
)

func newOAuth2Context(t *testing.T, target string) (*httptest.ResponseRecorder, *gin.Context) {
	t.Helper()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, target, nil)
	return recorder, c
}

func TestClientIDSetsStateCookie(t *testing.T) {
	cfg := &config.Configuration{}
	cfg.Auth.Oauth2.Github.ClientID = "github-client"
	h := &handler{Config: cfg}

	recorder, c := newOAuth2Context(t, "/api/v1/oauth2/github/client_id")
	h.ClientID(c, &api.Oauth2ClientIDRequest{Provider: enums.ProviderGithub})

	require.Equal(t, http.StatusOK, recorder.Code)
	cookies := recorder.Result().Cookies()
	require.Len(t, cookies, 1)
	require.Equal(t, oauth2StateCookieName(enums.ProviderGithub), cookies[0].Name)
	require.True(t, cookies[0].HttpOnly)
	require.True(t, strings.HasPrefix(cookies[0].Value, "github:"))
	require.Contains(t, recorder.Body.String(), `"state":"`)
}

func TestRedirectCallbackRejectsInvalidState(t *testing.T) {
	cfg := &config.Configuration{HTTP: config.ConfigurationHTTP{Endpoint: "https://sigma.example.test"}}
	h := &handler{Config: cfg}
	recorder, c := newOAuth2Context(t, "/api/v1/oauth2/github/redirect_callback")

	h.RedirectCallback(c, &api.Oauth2CallbackRequest{
		Provider: enums.ProviderGithub,
		Code:     "code-1",
		State:    "state-1",
		Endpoint: "https://sigma.example.test",
	})

	require.Equal(t, http.StatusBadRequest, recorder.Code)
}

func TestRedirectCallbackRejectsExternalEndpoint(t *testing.T) {
	cfg := &config.Configuration{HTTP: config.ConfigurationHTTP{Endpoint: "https://sigma.example.test"}}
	h := &handler{Config: cfg}
	recorder, c := newOAuth2Context(t, "/api/v1/oauth2/github/redirect_callback")
	c.Request.AddCookie(&http.Cookie{Name: oauth2StateCookieName(enums.ProviderGithub), Value: "github:state-1", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})

	h.RedirectCallback(c, &api.Oauth2CallbackRequest{
		Provider: enums.ProviderGithub,
		Code:     "code-1",
		State:    "state-1",
		Endpoint: "https://evil.example",
	})

	require.Equal(t, http.StatusBadRequest, recorder.Code)
}

func TestRedirectCallbackRejectsRequestHostOrigin(t *testing.T) {
	cfg := &config.Configuration{HTTP: config.ConfigurationHTTP{Endpoint: "https://sigma.example.test"}}
	h := &handler{Config: cfg}
	recorder, c := newOAuth2Context(t, "/api/v1/oauth2/github/redirect_callback")
	c.Request.Host = "evil.example"
	c.Request.AddCookie(&http.Cookie{Name: oauth2StateCookieName(enums.ProviderGithub), Value: "github:state-1", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})

	h.RedirectCallback(c, &api.Oauth2CallbackRequest{
		Provider: enums.ProviderGithub,
		Code:     "code-1",
		State:    "state-1",
		Endpoint: "https://evil.example",
	})

	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Empty(t, recorder.Header().Get("Location"))
}

func TestRedirectCallbackUsesAllowedEndpointAndEscapesQuery(t *testing.T) {
	cfg := &config.Configuration{HTTP: config.ConfigurationHTTP{Endpoint: "https://sigma.example.test"}}
	h := &handler{Config: cfg}
	recorder, c := newOAuth2Context(t, "/api/v1/oauth2/github/redirect_callback")
	c.Request.AddCookie(&http.Cookie{Name: oauth2StateCookieName(enums.ProviderGithub), Value: "github:state-1", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})

	h.RedirectCallback(c, &api.Oauth2CallbackRequest{
		Provider: enums.ProviderGithub,
		Code:     "code&injected=1",
		State:    "state-1",
		Endpoint: "https://sigma.example.test",
	})

	require.Equal(t, http.StatusFound, recorder.Code)
	location := recorder.Header().Get("Location")
	require.True(t, strings.HasPrefix(location, "https://sigma.example.test/#/login/callback/github?"))
	require.Contains(t, location, "code=code%26injected%3D1")
	require.Contains(t, location, "state=state-1")
	require.NotContains(t, location, "injected=1")
}

func TestCallbackRequiresMatchingState(t *testing.T) {
	ctrl := gomock.NewController(t)
	svc := oauth2mocks.NewMockOAuth2Service(ctrl)
	cfg := &config.Configuration{HTTP: config.ConfigurationHTTP{Endpoint: "https://sigma.example.test"}}
	h := &handler{Config: cfg, OAuth2Svc: svc}

	// Missing cookie: the service must not be called.
	recorder, c := newOAuth2Context(t, "/api/v1/oauth2/github/callback")
	h.Callback(c, &api.Oauth2CallbackRequest{
		Provider: enums.ProviderGithub,
		Code:     "code-1",
		State:    "state-1",
		Endpoint: "https://sigma.example.test",
	})
	require.Equal(t, http.StatusBadRequest, recorder.Code)

	// Valid cookie: state is consumed and the endpoint is passed to the service.
	recorder, c = newOAuth2Context(t, "/api/v1/oauth2/github/callback")
	c.Request.AddCookie(&http.Cookie{Name: oauth2StateCookieName(enums.ProviderGithub), Value: "github:state-1", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
	svc.EXPECT().
		Callback(gomock.Any(), enums.ProviderGithub, "code-1", "https://sigma.example.test", "").
		Return("id-1", "sigma", "sigma@example.test", "access", "refresh", nil)
	h.Callback(c, &api.Oauth2CallbackRequest{
		Provider: enums.ProviderGithub,
		Code:     "code-1",
		State:    "state-1",
		Endpoint: "https://sigma.example.test/",
	})
	require.Equal(t, http.StatusOK, recorder.Code)
	var cleared bool
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == oauth2StateCookieName(enums.ProviderGithub) && cookie.MaxAge < 0 {
			cleared = true
		}
	}
	require.True(t, cleared)
}
