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
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/dal/models"
	repoendpoint "github.com/go-sigma/sigma/pkg/dal/repository/endpoint"
	reponamespace "github.com/go-sigma/sigma/pkg/dal/repository/namespace"
	svcendpointmocks "github.com/go-sigma/sigma/pkg/service/endpoint/mocks"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestProxyServiceResolve(t *testing.T) {
	testkit.InitRepository(t)
	ctrl := gomock.NewController(t)
	endpointSvc := svcendpointmocks.NewMockEndpointService(ctrl)
	svc := &service{
		RepoEndpoint: repoendpoint.NewEndpoint(),
		RepoNs:       reponamespace.NewNamespace(),
		EndpointSvc:  endpointSvc,
	}
	ctx := t.Context()
	ns := &models.Namespace{ID: ulid.NewString(), Name: "mirror", Visibility: enums.VisibilityPrivate, ProxyEnabled: true}
	require.NoError(t, reponamespace.NewNamespace().Create(ctx, ns))

	endpoint := &models.RegistryEndpoint{ID: ulid.NewString(), Name: "dockerhub", Endpoint: "https://registry-1.docker.io", TLSVerify: true, RetryCount: 3}
	otherEndpoint := &models.RegistryEndpoint{ID: ulid.NewString(), Name: "ghcr", Endpoint: "https://ghcr.io", TLSVerify: true, RetryCount: 3}
	require.NoError(t, repoendpoint.NewEndpoint().Create(ctx, endpoint))
	require.NoError(t, repoendpoint.NewEndpoint().Create(ctx, otherEndpoint))
	require.NoError(t, repoendpoint.NewEndpoint().CreateNamespaceEndpoints(ctx, []*models.NamespaceRegistryEndpoint{
		{ID: ulid.NewString(), NamespaceID: ns.ID, EndpointID: endpoint.ID, Prefix: "dockerhub"},
		{ID: ulid.NewString(), NamespaceID: ns.ID, EndpointID: otherEndpoint.ID, Prefix: "ghcr"},
	}))

	endpointSvc.EXPECT().ToConfig(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, ep *models.RegistryEndpoint) (*config.ConfigurationProxy, error) {
		return &config.ConfigurationProxy{Enabled: true, Endpoint: ep.Endpoint}, nil
	}).Times(2)

	resolved, err := svc.Resolve(ctx, string(ns.ID), "mirror/dockerhub/library/alpine")
	require.NoError(t, err)
	require.NotNil(t, resolved)
	require.Equal(t, endpoint.ID, resolved.Endpoint.ID)
	require.Equal(t, "library/alpine", resolved.RemoteRepository)
	require.Equal(t, "https://registry-1.docker.io", resolved.Config.Endpoint)

	resolved, err = svc.Resolve(ctx, string(ns.ID), "mirror/ghcr/tosone/demo")
	require.NoError(t, err)
	require.NotNil(t, resolved)
	require.Equal(t, otherEndpoint.ID, resolved.Endpoint.ID)
	require.Equal(t, "tosone/demo", resolved.RemoteRepository)

	resolved, err = svc.Resolve(ctx, string(ns.ID), "mirror/unknown/image")
	require.NoError(t, err)
	require.Nil(t, resolved)
}
