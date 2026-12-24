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

package clients

import (
	"context"
	"crypto/tls"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/distribution/distribution/v3"
	"github.com/opencontainers/go-digest"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"resty.dev/v3"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/utils/challenge"

	_ "github.com/distribution/distribution/v3/manifest/manifestlist"
	_ "github.com/distribution/distribution/v3/manifest/ocischema"
	_ "github.com/distribution/distribution/v3/manifest/schema2"
)

//go:generate go tool mockgen -destination=clients_mocks.go -package=clients github.com/go-sigma/sigma/pkg/distribution/clients Clients,ClientsFactory

// ErrAuth indicates that upstream authentication or credential validation failed.
var ErrAuth = errors.New("upstream authentication failed")

// Clients is the interface of clients
type Clients interface {
	// AuthToken auth the clients
	AuthToken(ctx context.Context) error
	// DoRequest request the target with auth
	DoRequest(ctx context.Context, method, path string, headers http.Header, bodyReaders ...io.Reader) (int, http.Header, io.ReadCloser, error)
	// GetBlob get blob from target
	GetBlob(ctx context.Context, repository string, digest digest.Digest) (distribution.Descriptor, io.ReadCloser, error)
	// HeadBlob get blob metadata from target
	HeadBlob(ctx context.Context, repository string, digest digest.Digest) (distribution.Descriptor, error)
	// PutBlob upload blob to target
	PutBlob(ctx context.Context, repository string, digest digest.Digest, content io.Reader) error
	// GetManifest fetches and unmarshals the manifest for reference and returns it with its descriptor.
	GetManifest(ctx context.Context, repository, reference string) (distribution.Manifest, distribution.Descriptor, error)
	// GetManifestRaw fetches the raw manifest bytes and content type for reference.
	GetManifestRaw(ctx context.Context, repository, reference string) ([]byte, string, error)
	// HeadManifest reports whether a manifest exists for reference, returning false without error on a 404 response.
	HeadManifest(ctx context.Context, repository, reference string) (bool, error)
	// PutManifest pushes a manifest by reference.
	PutManifest(ctx context.Context, repository, reference, mediaType string, raw []byte, headers http.Header) error
	// DeleteManifest deletes a tag or digest by reference.
	DeleteManifest(ctx context.Context, repository, reference string, headers http.Header) error
	// GetReferrers fetches the OCI referrers index for a digest.
	GetReferrers(ctx context.Context, repository, digest string) ([]distribution.Descriptor, error)
}

// clients is the implementation of Clients
type clients struct {
	config   *config.Configuration
	cli      *resty.Client
	endpoint string
}

// ClientsFactory creates a Clients bound to the upstream registry described by the supplied configuration.
type ClientsFactory interface {
	New(ctx context.Context, config *config.Configuration) (Clients, error)
}

type clientsFactory struct{}

// NewClientsFactory returns a stateless ClientsFactory that builds a new registry client for each configuration passed to New.
func NewClientsFactory() ClientsFactory {
	return &clientsFactory{}
}

// New returns a new Clients
func (c clientsFactory) New(ctx context.Context, config *config.Configuration) (Clients, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if !config.Proxy.TlsVerify {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} // nolint: gosec
	}
	httpClient := &http.Client{
		Transport: otelhttp.NewTransport(transport),
	}
	client := resty.NewWithClient(httpClient)
	if config.Log.ProxyLevel.String() == "debug" {
		client.SetDebug(true)
	}
	client.SetHeader(consts.HeaderUserAgent, consts.UserAgent)
	client.SetRetryCount(config.Proxy.RetryCount)
	client.AddRetryConditions(func(r *resty.Response, err error) bool {
		return err != nil || r.StatusCode() >= http.StatusInternalServerError || r.StatusCode() == http.StatusTooManyRequests
	})

	clients := &clients{
		config:   config,
		cli:      client,
		endpoint: strings.TrimSuffix(config.Proxy.Endpoint, "/"),
	}

	err := clients.AuthToken(ctx)
	if err != nil {
		return nil, err
	}

	return clients, nil
}

// AuthToken returns the auth token and verifies the configured credentials
// against the upstream registry /v2/ endpoint.
func (c *clients) AuthToken(ctx context.Context) error {
	var (
		cha *challenge.Challenge
		err error
	)
	if c.config.Proxy.Username == "" && c.config.Proxy.Password == "" && c.config.Proxy.Token != "" {
		cha, err = c.ping(ctx, map[string]string{consts.HeaderAuthorization: fmt.Sprintf("Bearer %s", c.config.Proxy.Token)})
	} else {
		cha, err = c.ping(ctx)
	}
	if err != nil {
		return err
	}
	if cha == nil {
		return nil
	}
	if cha.Scheme == "basic" {
		if c.config.Proxy.Username == "" || c.config.Proxy.Password == "" {
			return fmt.Errorf("%w: no username or password", ErrAuth)
		}
		c.cli.SetBasicAuth(c.config.Proxy.Username, c.config.Proxy.Password)
		cha, err = c.ping(ctx)
		if err != nil {
			return err
		}
		if cha != nil {
			return fmt.Errorf("%w: invalid username or password", ErrAuth)
		}
		return nil
	}
	if cha.Scheme == "bearer" {
		realm := cha.Parameters["realm"]
		if realm == "" {
			return fmt.Errorf("no realm parameter")
		}
		token, err := c.token(ctx, *cha)
		if err != nil {
			return err
		}
		if token == "" {
			return fmt.Errorf("%w: no token returned", ErrAuth)
		}
		c.cli.SetHeader(consts.HeaderAuthorization, fmt.Sprintf("Bearer %s", token))
		cha, err = c.ping(ctx)
		if err != nil {
			return err
		}
		if cha != nil {
			return fmt.Errorf("%w: invalid bearer token", ErrAuth)
		}
		return nil
	}
	return fmt.Errorf("unsupported schema: %s", cha.Scheme)
}

// ping returns the ping
func (c *clients) ping(ctx context.Context, headers ...map[string]string) (*challenge.Challenge, error) {
	req := c.cli.R()
	if len(headers) > 0 {
		req.SetHeaders(headers[0])
	}
	req.SetContext(ctx)
	resp, err := req.Get(fmt.Sprintf("%s/v2/", c.endpoint))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() == http.StatusOK {
		return nil, nil
	}
	if resp.StatusCode() != http.StatusUnauthorized {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode())
	}
	authServerStr := resp.Header().Get(consts.HeaderWWWAuthenticate)
	if authServerStr == "" {
		return nil, fmt.Errorf("no auth server header")
	}
	challenges := challenge.ResponseChallenges(resp.RawResponse)
	if len(challenges) != 1 {
		return nil, fmt.Errorf("unexpected number of challenges: %d", len(challenges))
	}
	cha := challenges[0]
	return &cha, nil
}

// token returns the token
func (c *clients) token(ctx context.Context, cha challenge.Challenge) (string, error) {
	c.cli.Header().Del(consts.HeaderAuthorization) // clear the authorization header
	req := c.cli.R()
	req.SetContext(ctx)
	req.SetHeader(consts.HeaderContentType, "application/json")
	if cha.Parameters["service"] != "" {
		req.SetQueryParam("service", cha.Parameters["service"])
	}
	if cha.Parameters["scope"] != "" {
		req.SetQueryParam("scope", cha.Parameters["scope"])
	}
	if c.config.Proxy.Username != "" && c.config.Proxy.Password != "" {
		req.SetBasicAuth(c.config.Proxy.Username, c.config.Proxy.Password)
	}
	if c.config.Proxy.Token != "" {
		req.SetHeader(consts.HeaderAuthorization, "Bearer "+c.config.Proxy.Token)
	}
	resp, err := req.Get(cha.Parameters["realm"])
	if err != nil {
		return "", err
	}
	if resp.StatusCode() != http.StatusOK {
		if resp.StatusCode() == http.StatusUnauthorized || resp.StatusCode() == http.StatusForbidden {
			return "", fmt.Errorf("%w: token endpoint returned status code: %d", ErrAuth, resp.StatusCode())
		}
		return "", fmt.Errorf("unexpected status code: %d", resp.StatusCode())
	}
	var body api.PostUserTokenResponse
	err = json.Unmarshal(resp.Bytes(), &body)
	if err != nil {
		return "", err
	}
	return body.Token, nil
}

// DoRequest returns the response
func (c *clients) DoRequest(ctx context.Context, method, path string, headers http.Header, bodyReaders ...io.Reader) (int, http.Header, io.ReadCloser, error) {
	req := c.cli.R()
	if headers != nil {
		for k, vals := range headers {
			for _, val := range vals {
				req.Header.Add(k, val)
			}
		}
	} else {
		req.SetHeader(consts.HeaderContentType, "application/json")
		req.Header.Add(consts.HeaderAccept, "application/vnd.docker.distribution.manifest.v2+json")
		req.Header.Add(consts.HeaderAccept, "application/vnd.docker.distribution.manifest.list.v2+json")
		req.Header.Add(consts.HeaderAccept, "application/vnd.oci.image.index.v1+json")
		req.Header.Add(consts.HeaderAccept, "application/vnd.oci.image.manifest.v1+json")
		req.Header.Add(consts.HeaderAccept, "application/json")
		req.Header.Add(consts.HeaderAccept, "application/octet-stream")
	}
	req.SetResponseDoNotParse(true)
	if len(bodyReaders) != 0 {
		req.SetBody(bodyReaders[0])
	}
	req.SetContext(ctx)
	url := fmt.Sprintf("%s/%s", c.endpoint, strings.TrimPrefix(path, "/"))
	slog.Info("clients do request", "url", url, "method", method, "header", req.Header)
	if strings.HasPrefix(path, "http") {
		url = path
	}
	resp, err := req.Execute(method, url)
	if err != nil {
		return 0, nil, nil, err
	}
	if resp.StatusCode() == http.StatusUnauthorized {
		challenges := challenge.ResponseChallenges(resp.RawResponse)
		if len(challenges) != 1 {
			return 0, nil, nil, fmt.Errorf("unexpected number of challenges: %d", len(challenges))
		}
		cha := challenges[0]
		if cha.Scheme == "bearer" {
			token, err := c.token(ctx, cha)
			if err != nil {
				return 0, nil, nil, err
			}
			if token == "" {
				return 0, nil, nil, fmt.Errorf("no token")
			}
			c.cli.SetHeader(consts.HeaderAuthorization, fmt.Sprintf("Bearer %s", token))
			return c.DoRequest(ctx, method, path, headers)
		}
		return 0, nil, nil, fmt.Errorf("unsupported schema: %s", cha.Scheme)
	}

	return resp.StatusCode(), resp.RawResponse.Header, resp.Body, nil
}
