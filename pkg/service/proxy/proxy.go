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

package proxy

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"

	"go.uber.org/dig"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	reponamespace "github.com/go-sigma/sigma/pkg/dal/repository/namespace"
	repoproxy "github.com/go-sigma/sigma/pkg/dal/repository/proxy"
	"github.com/go-sigma/sigma/pkg/distribution/clients"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	"github.com/go-sigma/sigma/pkg/service/credential"
	"github.com/go-sigma/sigma/pkg/utils/ptr"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

//go:generate go tool mockgen -mock_names Service=MockProxyService -destination=mocks/proxy_mocks.go -package=mocks github.com/go-sigma/sigma/pkg/service/proxy Service

// Resolved is the resolved proxy target for a namespace request.
type Resolved struct {
	Upstream         *models.ProxyUpstream
	Config           *config.ConfigurationProxy
	RemoteRepository string
}

// Service manages proxy upstreams and resolves namespace proxy configuration.
type Service interface {
	ListUpstreams(ctx context.Context, name *string, pagination api.Pagination, sort api.Sortable) ([]*models.ProxyUpstream, int64, error)
	ListAvailableUpstreams(ctx context.Context) ([]*models.ProxyUpstream, error)
	GetUpstream(ctx context.Context, id string) (*models.ProxyUpstream, error)
	CreateUpstream(ctx context.Context, req api.PostProxyUpstreamRequest) (*models.ProxyUpstream, error)
	UpdateUpstream(ctx context.Context, id string, req api.PutProxyUpstreamRequest) error
	DeleteUpstream(ctx context.Context, id string) error
	TestUpstream(ctx context.Context, id string) error
	ValidateUpstream(ctx context.Context, id string) error
	Resolve(ctx context.Context, namespaceID string, repository string) (*Resolved, error)
}

type service struct {
	dig.In

	Config        *config.Configuration
	RepoProxy     repoproxy.Proxy
	RepoNs        reponamespace.Namespace
	SvcCredential credential.Service
}

// NewService creates a proxy service.
func NewService(params service) Service {
	return &params
}

// ListUpstreams lists proxy upstreams.
func (s *service) ListUpstreams(ctx context.Context, name *string, pagination api.Pagination, sort api.Sortable) ([]*models.ProxyUpstream, int64, error) {
	return s.RepoProxy.List(ctx, name, pagination, sort)
}

// ListAvailableUpstreams lists enabled proxy upstreams.
func (s *service) ListAvailableUpstreams(ctx context.Context) ([]*models.ProxyUpstream, error) {
	return s.RepoProxy.ListEnabled(ctx)
}

// GetUpstream gets a proxy upstream.
func (s *service) GetUpstream(ctx context.Context, id string) (*models.ProxyUpstream, error) {
	upstream, err := s.RepoProxy.Get(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.HTTPErrCodeNotFound.Detail("proxy upstream not found")
		}
		return nil, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("get proxy upstream failed: %v", err))
	}
	return upstream, nil
}

func validateEndpoint(endpoint string) error {
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errcode.HTTPErrCodeBadRequest.Detail("endpoint must be a valid http(s) URL")
	}
	return nil
}

func (s *service) sealSecret(value string) (*string, error) {
	if value == "" {
		return nil, nil
	}
	sealed, err := s.SvcCredential.Seal(value)
	if err != nil {
		return nil, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("seal credential failed: %v", err))
	}
	return &sealed, nil
}

// CreateUpstream creates a proxy upstream.
func (s *service) CreateUpstream(ctx context.Context, req api.PostProxyUpstreamRequest) (*models.ProxyUpstream, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.Endpoint = strings.TrimSpace(req.Endpoint)
	if err := validateEndpoint(req.Endpoint); err != nil {
		return nil, err
	}
	if existing, err := s.RepoProxy.GetByName(ctx, req.Name); err == nil && existing != nil {
		return nil, errcode.HTTPErrCodeConflict.Detail("proxy upstream already exists")
	} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errcode.HTTPErrCodeInternalError.Detail(err.Error())
	}
	password, err := s.sealSecret(ptr.To(req.Password))
	if err != nil {
		return nil, err
	}
	token, err := s.sealSecret(ptr.To(req.Token))
	if err != nil {
		return nil, err
	}
	upstream := &models.ProxyUpstream{
		ID:         ulid.NewString(),
		Name:       req.Name,
		Endpoint:   strings.TrimSuffix(req.Endpoint, "/"),
		Username:   req.Username,
		Password:   password,
		Token:      token,
		TLSVerify:  true,
		RetryCount: 3,
		Enabled:    true,
	}
	if req.TLSVerify != nil {
		upstream.TLSVerify = *req.TLSVerify
	}
	if req.RetryCount != nil {
		upstream.RetryCount = *req.RetryCount
	}
	if req.Enabled != nil {
		upstream.Enabled = *req.Enabled
	}
	if err := s.RepoProxy.Create(ctx, upstream); err != nil {
		return nil, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("create proxy upstream failed: %v", err))
	}
	return upstream, nil
}

// UpdateUpstream updates a proxy upstream.
func (s *service) UpdateUpstream(ctx context.Context, id string, req api.PutProxyUpstreamRequest) error {
	existing, err := s.GetUpstream(ctx, id)
	if err != nil {
		return err
	}
	updates := map[string]any{}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name != existing.Name {
			if other, err := s.RepoProxy.GetByName(ctx, name); err == nil && other != nil && other.ID != existing.ID {
				return errcode.HTTPErrCodeConflict.Detail("proxy upstream already exists")
			} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return errcode.HTTPErrCodeInternalError.Detail(err.Error())
			}
		}
		updates[query.ProxyUpstream.Name.ColumnName().String()] = name
	}
	if req.Endpoint != nil {
		endpoint := strings.TrimSuffix(strings.TrimSpace(*req.Endpoint), "/")
		if err := validateEndpoint(endpoint); err != nil {
			return err
		}
		updates[query.ProxyUpstream.Endpoint.ColumnName().String()] = endpoint
	}
	if req.Username != nil {
		if *req.Username == "" {
			updates[query.ProxyUpstream.Username.ColumnName().String()] = nil
		} else {
			updates[query.ProxyUpstream.Username.ColumnName().String()] = *req.Username
		}
	}
	if req.Password != nil {
		sealed, err := s.sealSecret(*req.Password)
		if err != nil {
			return err
		}
		if sealed == nil {
			updates[query.ProxyUpstream.Password.ColumnName().String()] = nil
		} else {
			updates[query.ProxyUpstream.Password.ColumnName().String()] = *sealed
		}
	}
	if req.Token != nil {
		sealed, err := s.sealSecret(*req.Token)
		if err != nil {
			return err
		}
		if sealed == nil {
			updates[query.ProxyUpstream.Token.ColumnName().String()] = nil
		} else {
			updates[query.ProxyUpstream.Token.ColumnName().String()] = *sealed
		}
	}
	if req.TLSVerify != nil {
		updates[query.ProxyUpstream.TLSVerify.ColumnName().String()] = *req.TLSVerify
	}
	if req.RetryCount != nil {
		updates[query.ProxyUpstream.RetryCount.ColumnName().String()] = *req.RetryCount
	}
	if req.Enabled != nil {
		updates[query.ProxyUpstream.Enabled.ColumnName().String()] = *req.Enabled
	}
	if err := s.RepoProxy.UpdateByID(ctx, id, updates); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errcode.HTTPErrCodeNotFound.Detail("proxy upstream not found")
		}
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("update proxy upstream failed: %v", err))
	}
	return nil
}

// DeleteUpstream deletes a proxy upstream.
func (s *service) DeleteUpstream(ctx context.Context, id string) error {
	if _, err := s.GetUpstream(ctx, id); err != nil {
		return err
	}
	count, err := s.RepoProxy.CountNamespaceReferences(ctx, id)
	if err != nil {
		return errcode.HTTPErrCodeInternalError.Detail(err.Error())
	}
	if count > 0 {
		return errcode.HTTPErrCodeConflict.Detail("proxy upstream is still referenced by one or more namespaces")
	}
	if err := s.RepoProxy.DeleteByID(ctx, id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errcode.HTTPErrCodeNotFound.Detail("proxy upstream not found")
		}
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("delete proxy upstream failed: %v", err))
	}
	return nil
}

// ValidateUpstream verifies the upstream exists and is enabled.
func (s *service) ValidateUpstream(ctx context.Context, id string) error {
	upstream, err := s.GetUpstream(ctx, id)
	if err != nil {
		return err
	}
	if !upstream.Enabled {
		return errcode.HTTPErrCodeBadRequest.Detail("proxy upstream is disabled")
	}
	return nil
}

func (s *service) toProxyConfig(upstream *models.ProxyUpstream) (*config.ConfigurationProxy, error) {
	cfg := &config.ConfigurationProxy{
		Enabled:    true,
		Endpoint:   upstream.Endpoint,
		RetryCount: upstream.RetryCount,
		TlsVerify:  upstream.TLSVerify,
	}
	if upstream.Username != nil {
		cfg.Username = *upstream.Username
	}
	if upstream.Password != nil && *upstream.Password != "" {
		password, err := s.SvcCredential.Open(*upstream.Password)
		if err != nil {
			return nil, err
		}
		cfg.Password = password
	}
	if upstream.Token != nil && *upstream.Token != "" {
		token, err := s.SvcCredential.Open(*upstream.Token)
		if err != nil {
			return nil, err
		}
		cfg.Token = token
	}
	return cfg, nil
}

// TestUpstream tests connectivity and authentication against the upstream registry.
func (s *service) TestUpstream(ctx context.Context, id string) error {
	upstream, err := s.GetUpstream(ctx, id)
	if err != nil {
		return err
	}
	cfg, err := s.toProxyConfig(upstream)
	if err != nil {
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("decrypt proxy credential failed: %v", err))
	}
	cfgCopy := *s.Config
	cfgCopy.Proxy = *cfg
	if _, err := clients.NewClientsFactory().New(ctx, &cfgCopy); err != nil {
		return errcode.HTTPErrCodeBadRequest.Detail(fmt.Sprintf("test proxy upstream failed: %v", err))
	}
	return nil
}

// Resolve returns the proxy upstream config for a namespace and the remote repository path.
func (s *service) Resolve(ctx context.Context, namespaceID string, repository string) (*Resolved, error) {
	namespaceObj, err := s.RepoNs.Get(ctx, namespaceID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if !namespaceObj.ProxyEnabled {
		return nil, nil
	}
	localRepo := strings.TrimPrefix(repository, namespaceObj.Name+"/")
	if localRepo == "" || localRepo == repository {
		localRepo = repository
	}
	if localRepo == namespaceObj.Name || localRepo == "" {
		return nil, errcode.HTTPErrCodeBadRequest.Detail("invalid proxy repository path")
	}
	routes, err := s.RepoProxy.ListNamespaceUpstreams(ctx, string(namespaceObj.ID))
	if err != nil {
		return nil, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("list namespace proxy routes failed: %v", err))
	}
	var matched *models.NamespaceProxyUpstream
	for _, route := range routes {
		if route.Prefix != "" && localRepo != route.Prefix && !strings.HasPrefix(localRepo, route.Prefix+"/") {
			continue
		}
		if matched == nil || len(route.Prefix) > len(matched.Prefix) {
			matched = route
		}
	}
	if matched == nil {
		return nil, nil
	}
	remoteRepo := localRepo
	if matched.Prefix != "" {
		remoteRepo = strings.TrimPrefix(strings.TrimPrefix(localRepo, matched.Prefix), "/")
	}
	if remoteRepo == "" {
		return nil, errcode.HTTPErrCodeBadRequest.Detail("invalid proxy repository path")
	}
	upstream, err := s.RepoProxy.Get(ctx, string(matched.UpstreamID))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.HTTPErrCodeBadRequest.Detail("namespace proxy upstream not found")
		}
		return nil, err
	}
	if !upstream.Enabled {
		return nil, errcode.HTTPErrCodeBadRequest.Detail("namespace proxy upstream is disabled")
	}
	cfg, err := s.toProxyConfig(upstream)
	if err != nil {
		slog.Error("decrypt proxy upstream credential failed", "err", err, "upstream_id", upstream.ID)
		return nil, errcode.HTTPErrCodeInternalError.Detail("decrypt proxy upstream credential failed")
	}
	return &Resolved{Upstream: upstream, Config: cfg, RemoteRepository: remoteRepo}, nil
}
