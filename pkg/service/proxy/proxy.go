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
	"strings"

	"go.uber.org/dig"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/dal/models"
	repoendpoint "github.com/go-sigma/sigma/pkg/dal/repository/endpoint"
	reponamespace "github.com/go-sigma/sigma/pkg/dal/repository/namespace"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	svcendpoint "github.com/go-sigma/sigma/pkg/service/endpoint"
)

//go:generate go tool mockgen -mock_names Service=MockProxyService -destination=mocks/proxy_mocks.go -package=mocks github.com/go-sigma/sigma/pkg/service/proxy Service

// Resolved is the resolved proxy target for a namespace request.
type Resolved struct {
	Endpoint         *models.RegistryEndpoint
	Config           *config.ConfigurationProxy
	RemoteRepository string
}

// Service resolves namespace proxy routes to registry endpoints.
type Service interface {
	Resolve(ctx context.Context, namespaceID string, repository string) (*Resolved, error)
}

type service struct {
	dig.In

	RepoEndpoint repoendpoint.Endpoint
	RepoNs       reponamespace.Namespace
	EndpointSvc  svcendpoint.Service
}

func NewService(params service) Service {
	return &params
}

// Resolve returns the proxy endpoint config for a namespace and the remote repository path.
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
	routes, err := s.RepoEndpoint.ListNamespaceEndpoints(ctx, string(namespaceObj.ID))
	if err != nil {
		return nil, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("list namespace proxy routes failed: %v", err))
	}
	var matched *models.NamespaceRegistryEndpoint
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
	endpoint, err := s.RepoEndpoint.Get(ctx, string(matched.EndpointID))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.HTTPErrCodeBadRequest.Detail("namespace proxy endpoint not found")
		}
		return nil, err
	}
	cfg, err := s.EndpointSvc.ToConfig(ctx, endpoint)
	if err != nil {
		slog.Error("decrypt proxy endpoint credential failed", "err", err, "endpoint_id", endpoint.ID)
		return nil, errcode.HTTPErrCodeInternalError.Detail("decrypt proxy endpoint credential failed")
	}
	return &Resolved{Endpoint: endpoint, Config: cfg, RemoteRepository: remoteRepo}, nil
}
