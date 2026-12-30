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

package builder

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-sigma/sigma/pkg/api"
)

func TestFetchSecrets(t *testing.T) {
	var got api.PostBuilderSecretRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, builderSecretsPath, r.URL.Path)
		require.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		_ = json.NewEncoder(w).Encode(api.BuilderSecretResponse{
			Authorization:       "auth-token",
			SigningPrivateKey:   "signing-key",
			ScmToken:            new("scm-token"),
			OciRegistryPassword: []string{"password"},
		})
	}))
	t.Cleanup(server.Close)

	flow := &BuildFlow{Config: Config{
		RunnerID:          "runner-1",
		RunnerSecretToken: "one-time-token",
		Endpoint:          server.URL + "/",
		EndpointTLSVerify: true,
	}}
	require.NoError(t, flow.fetchSecrets())
	require.Equal(t, api.PostBuilderSecretRequest{RunnerID: "runner-1", Token: "one-time-token"}, got)
	require.Empty(t, flow.RunnerSecretToken)
	require.Equal(t, "auth-token", flow.Authorization)
	require.Equal(t, "signing-key", flow.SigningPrivateKey)
	require.Equal(t, "scm-token", *flow.ScmToken)
	require.Equal(t, []string{"password"}, flow.OciRegistryPassword)
}

func TestFetchSecretsRejectsFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(server.Close)

	flow := &BuildFlow{Config: Config{
		RunnerID:          "runner-1",
		RunnerSecretToken: "one-time-token",
		Endpoint:          server.URL,
		EndpointTLSVerify: true,
	}}
	err := flow.fetchSecrets()
	require.ErrorContains(t, err, "status 401")
	require.Empty(t, flow.RunnerSecretToken)
}
