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

package endpoint

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"go.uber.org/dig"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	repoendpoint "github.com/go-sigma/sigma/pkg/dal/repository/endpoint"
	"github.com/go-sigma/sigma/pkg/distribution/clients"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	"github.com/go-sigma/sigma/pkg/service/credential"
	"github.com/go-sigma/sigma/pkg/utils/ptr"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

//go:generate go tool mockgen -mock_names Service=MockEndpointService -destination=mocks/endpoint_mocks.go -package=mocks github.com/go-sigma/sigma/pkg/service/endpoint Service

// Service manages shared registry endpoints.
type Service interface {
	ListEndpoints(ctx context.Context, name *string, pagination api.Pagination, sort api.Sortable) ([]*models.RegistryEndpoint, int64, error)
	ListAvailableEndpoints(ctx context.Context) ([]*models.RegistryEndpoint, error)
	GetEndpoint(ctx context.Context, id string) (*models.RegistryEndpoint, error)
	CreateEndpoint(ctx context.Context, req api.PostRegistryEndpointRequest) (*models.RegistryEndpoint, error)
	UpdateEndpoint(ctx context.Context, id string, req api.PutRegistryEndpointRequest) error
	DeleteEndpoint(ctx context.Context, id string) error
	TestEndpoint(ctx context.Context, id string) error
	ValidateEndpoint(ctx context.Context, id string) error
	ToConfig(ctx context.Context, endpoint *models.RegistryEndpoint) (*config.ConfigurationProxy, error)
}

type service struct {
	dig.In

	Config        *config.Configuration
	RepoEndpoint  repoendpoint.Endpoint
	SvcCredential credential.Service
}

func NewService(params service) Service {
	return &params
}

func (s *service) ListEndpoints(ctx context.Context, name *string, pagination api.Pagination, sort api.Sortable) ([]*models.RegistryEndpoint, int64, error) {
	return s.RepoEndpoint.List(ctx, name, pagination, sort)
}

func (s *service) ListAvailableEndpoints(ctx context.Context) ([]*models.RegistryEndpoint, error) {
	return s.RepoEndpoint.ListAll(ctx)
}

func (s *service) GetEndpoint(ctx context.Context, id string) (*models.RegistryEndpoint, error) {
	endpoint, err := s.RepoEndpoint.Get(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.HTTPErrCodeNotFound.Detail("registry endpoint not found")
		}
		return nil, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("get registry endpoint failed: %v", err))
	}
	return endpoint, nil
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

func (s *service) CreateEndpoint(ctx context.Context, req api.PostRegistryEndpointRequest) (*models.RegistryEndpoint, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.Endpoint = strings.TrimSpace(req.Endpoint)
	if err := validateEndpoint(req.Endpoint); err != nil {
		return nil, err
	}
	if existing, err := s.RepoEndpoint.GetByName(ctx, req.Name); err == nil && existing != nil {
		return nil, errcode.HTTPErrCodeConflict.Detail("registry endpoint already exists")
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
	endpoint := &models.RegistryEndpoint{
		ID:         ulid.NewString(),
		Name:       req.Name,
		Endpoint:   strings.TrimSuffix(req.Endpoint, "/"),
		Username:   req.Username,
		Password:   password,
		Token:      token,
		TLSVerify:  true,
		RetryCount: 3,
	}
	if req.TLSVerify != nil {
		endpoint.TLSVerify = *req.TLSVerify
	}
	if req.RetryCount != nil {
		endpoint.RetryCount = *req.RetryCount
	}
	if err := s.RepoEndpoint.Create(ctx, endpoint); err != nil {
		return nil, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("create registry endpoint failed: %v", err))
	}
	return endpoint, nil
}

func (s *service) UpdateEndpoint(ctx context.Context, id string, req api.PutRegistryEndpointRequest) error {
	existing, err := s.GetEndpoint(ctx, id)
	if err != nil {
		return err
	}
	updates := map[string]any{}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name != existing.Name {
			if other, err := s.RepoEndpoint.GetByName(ctx, name); err == nil && other != nil && other.ID != existing.ID {
				return errcode.HTTPErrCodeConflict.Detail("registry endpoint already exists")
			} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return errcode.HTTPErrCodeInternalError.Detail(err.Error())
			}
		}
		updates[query.RegistryEndpoint.Name.ColumnName().String()] = name
	}
	if req.Endpoint != nil {
		endpoint := strings.TrimSuffix(strings.TrimSpace(*req.Endpoint), "/")
		if err := validateEndpoint(endpoint); err != nil {
			return err
		}
		updates[query.RegistryEndpoint.Endpoint.ColumnName().String()] = endpoint
	}
	if req.Username != nil {
		if *req.Username == "" {
			updates[query.RegistryEndpoint.Username.ColumnName().String()] = nil
		} else {
			updates[query.RegistryEndpoint.Username.ColumnName().String()] = *req.Username
		}
	}
	if req.Password != nil {
		sealed, err := s.sealSecret(*req.Password)
		if err != nil {
			return err
		}
		if sealed == nil {
			updates[query.RegistryEndpoint.Password.ColumnName().String()] = nil
		} else {
			updates[query.RegistryEndpoint.Password.ColumnName().String()] = *sealed
		}
	}
	if req.Token != nil {
		sealed, err := s.sealSecret(*req.Token)
		if err != nil {
			return err
		}
		if sealed == nil {
			updates[query.RegistryEndpoint.Token.ColumnName().String()] = nil
		} else {
			updates[query.RegistryEndpoint.Token.ColumnName().String()] = *sealed
		}
	}
	if req.TLSVerify != nil {
		updates[query.RegistryEndpoint.TLSVerify.ColumnName().String()] = *req.TLSVerify
	}
	if req.RetryCount != nil {
		updates[query.RegistryEndpoint.RetryCount.ColumnName().String()] = *req.RetryCount
	}
	if err := s.RepoEndpoint.UpdateByID(ctx, id, updates); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errcode.HTTPErrCodeNotFound.Detail("registry endpoint not found")
		}
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("update registry endpoint failed: %v", err))
	}
	return nil
}

func (s *service) DeleteEndpoint(ctx context.Context, id string) error {
	if _, err := s.GetEndpoint(ctx, id); err != nil {
		return err
	}
	count, err := s.RepoEndpoint.CountNamespaceReferences(ctx, id)
	if err != nil {
		return errcode.HTTPErrCodeInternalError.Detail(err.Error())
	}
	if count > 0 {
		return errcode.HTTPErrCodeConflict.Detail("registry endpoint is still referenced by one or more namespaces")
	}
	count, err = s.RepoEndpoint.CountReplicationReferences(ctx, id)
	if err != nil {
		return errcode.HTTPErrCodeInternalError.Detail(err.Error())
	}
	if count > 0 {
		return errcode.HTTPErrCodeConflict.Detail("registry endpoint is still referenced by one or more replication rules")
	}
	if err := s.RepoEndpoint.DeleteByID(ctx, id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errcode.HTTPErrCodeNotFound.Detail("registry endpoint not found")
		}
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("delete registry endpoint failed: %v", err))
	}
	return nil
}

func (s *service) ValidateEndpoint(ctx context.Context, id string) error {
	_, err := s.GetEndpoint(ctx, id)
	return err
}

func (s *service) ToConfig(ctx context.Context, endpoint *models.RegistryEndpoint) (*config.ConfigurationProxy, error) {
	cfg := &config.ConfigurationProxy{
		Enabled:    true,
		Endpoint:   endpoint.Endpoint,
		RetryCount: endpoint.RetryCount,
		TlsVerify:  endpoint.TLSVerify,
	}
	if endpoint.Username != nil {
		cfg.Username = *endpoint.Username
	}
	if endpoint.Password != nil && *endpoint.Password != "" {
		password, err := s.SvcCredential.Open(*endpoint.Password)
		if err != nil {
			return nil, err
		}
		cfg.Password = password
	}
	if endpoint.Token != nil && *endpoint.Token != "" {
		token, err := s.SvcCredential.Open(*endpoint.Token)
		if err != nil {
			return nil, err
		}
		cfg.Token = token
	}
	return cfg, nil
}

func (s *service) TestEndpoint(ctx context.Context, id string) error {
	endpoint, err := s.GetEndpoint(ctx, id)
	if err != nil {
		return err
	}
	cfg, err := s.ToConfig(ctx, endpoint)
	if err != nil {
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("decrypt registry endpoint credential failed: %v", err))
	}
	cfgCopy := *s.Config
	cfgCopy.Proxy = *cfg
	if _, err := clients.NewClientsFactory().New(ctx, &cfgCopy); err != nil {
		if errors.Is(err, clients.ErrAuth) {
			return errcode.HTTPErrCodeUnauthorized.Detail(fmt.Sprintf("test registry endpoint failed: %v", err))
		}
		return errcode.HTTPErrCodeBadGateway.Detail(fmt.Sprintf("test registry endpoint failed: %v", err))
	}
	return nil
}
