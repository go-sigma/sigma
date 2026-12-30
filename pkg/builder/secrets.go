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
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-sigma/sigma/pkg/api"
)

const (
	builderExchangePath   = "/api/v1/builder/secrets"
	builderSecretsLimit   = 4 << 20
	builderSecretsTimeout = 30 * time.Second
)

// fetchSecrets exchanges the runner's one-time token for the secrets needed by the build.
func (f *BuildFlow) fetchSecrets() error {
	token := f.RunnerSecretToken
	f.RunnerSecretToken = ""
	if token == "" {
		return fmt.Errorf("RUNNER_SECRET_TOKEN is required")
	}
	body, err := json.Marshal(api.PostBuilderSecretRequest{RunnerID: f.RunnerID, Token: token})
	if err != nil {
		return fmt.Errorf("marshal builder secret request: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), builderSecretsTimeout)
	defer cancel()
	url := strings.TrimRight(f.Endpoint, "/") + builderExchangePath
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create builder secret request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: !f.EndpointTLSVerify, // nolint: gosec
		},
	}
	httpClient := &http.Client{
		Timeout:   builderSecretsTimeout,
		Transport: transport,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request builder secrets failed: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("request builder secrets failed with status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, builderSecretsLimit+1))
	if err != nil {
		return fmt.Errorf("read builder secrets failed: %w", err)
	}
	if len(data) > builderSecretsLimit {
		return fmt.Errorf("builder secrets response exceeds limit")
	}
	var secrets api.BuilderSecretResponse
	if err = json.Unmarshal(data, &secrets); err != nil {
		return fmt.Errorf("unmarshal builder secrets failed: %w", err)
	}
	f.Authorization = secrets.Authorization
	f.SigningPrivateKey = secrets.SigningPrivateKey
	if secrets.ScmSshKey != nil {
		f.ScmSshKey = secrets.ScmSshKey
	}
	if secrets.ScmToken != nil {
		f.ScmToken = secrets.ScmToken
	}
	if secrets.ScmPassword != nil {
		f.ScmPassword = secrets.ScmPassword
	}
	if secrets.OciRegistryPassword != nil {
		f.OciRegistryPassword = secrets.OciRegistryPassword
	}
	return nil
}
