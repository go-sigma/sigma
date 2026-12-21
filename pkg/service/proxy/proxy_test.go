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

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/dal/models"
	reponamespace "github.com/go-sigma/sigma/pkg/dal/repository/namespace"
	repoproxy "github.com/go-sigma/sigma/pkg/dal/repository/proxy"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	credentialmocks "github.com/go-sigma/sigma/pkg/service/credential/mocks"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/ptr"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func newTestService(t *testing.T, credSvc *credentialmocks.MockCredentialService) Service {
	t.Helper()
	testkit.InitRepository(t)
	return &service{
		Config:        &config.Configuration{},
		RepoProxy:     repoproxy.NewProxy(),
		RepoNs:        reponamespace.NewNamespace(),
		SvcCredential: credSvc,
	}
}

func TestProxyServiceCRUDAndResolve(t *testing.T) {
	ctrl := gomock.NewController(t)
	credSvc := credentialmocks.NewMockCredentialService(ctrl)
	credSvc.EXPECT().Seal("secret-password").Return("sealed-password", nil).Times(1)
	credSvc.EXPECT().Open("sealed-password").Return("secret-password", nil).Times(1)
	svc := newTestService(t, credSvc)
	ctx := t.Context()

	upstream, err := svc.CreateUpstream(ctx, api.PostProxyUpstreamRequest{
		Name:       "dockerhub",
		Endpoint:   "https://registry-1.docker.io/",
		Username:   new("robot"),
		Password:   new("secret-password"),
		TLSVerify:  new(false),
		RetryCount: new(5),
	})
	require.NoError(t, err)
	require.Equal(t, "dockerhub", upstream.Name)
	require.Equal(t, "https://registry-1.docker.io", upstream.Endpoint)
	require.Equal(t, "sealed-password", ptr.To(upstream.Password))
	require.False(t, upstream.TLSVerify)
	require.Equal(t, 5, upstream.RetryCount)

	// Partial update keeps unchanged fields.
	require.NoError(t, svc.UpdateUpstream(ctx, string(upstream.ID), api.PutProxyUpstreamRequest{
		Enabled: new(false),
	}))
	updated, err := svc.GetUpstream(ctx, string(upstream.ID))
	require.NoError(t, err)
	require.False(t, updated.Enabled)
	require.Equal(t, "sealed-password", ptr.To(updated.Password))

	require.NoError(t, svc.UpdateUpstream(ctx, string(upstream.ID), api.PutProxyUpstreamRequest{Enabled: new(true)}))

	ns := &models.Namespace{
		ID:           ulid.NewString(),
		Name:         "mirror",
		Visibility:   enums.VisibilityPrivate,
		ProxyEnabled: true,
	}
	require.NoError(t, reponamespace.NewNamespace().Create(ctx, ns))
	otherUpstream, err := svc.CreateUpstream(ctx, api.PostProxyUpstreamRequest{Name: "ghcr", Endpoint: "https://ghcr.io"})
	require.NoError(t, err)
	require.NoError(t, repoproxy.NewProxy().CreateNamespaceUpstreams(ctx, []*models.NamespaceProxyUpstream{
		{ID: ulid.NewString(), NamespaceID: ns.ID, UpstreamID: upstream.ID, Prefix: "dockerhub"},
		{ID: ulid.NewString(), NamespaceID: ns.ID, UpstreamID: otherUpstream.ID, Prefix: "ghcr"},
	}))

	resolved, err := svc.Resolve(ctx, string(ns.ID), "mirror/dockerhub/library/alpine")
	require.NoError(t, err)
	require.NotNil(t, resolved)
	require.Equal(t, upstream.ID, resolved.Upstream.ID)
	require.Equal(t, "library/alpine", resolved.RemoteRepository)
	require.Equal(t, "https://registry-1.docker.io", resolved.Config.Endpoint)
	require.Equal(t, "secret-password", resolved.Config.Password)

	resolved, err = svc.Resolve(ctx, string(ns.ID), "mirror/ghcr/tosone/demo")
	require.NoError(t, err)
	require.NotNil(t, resolved)
	require.Equal(t, otherUpstream.ID, resolved.Upstream.ID)
	require.Equal(t, "tosone/demo", resolved.RemoteRepository)
	require.Equal(t, "https://ghcr.io", resolved.Config.Endpoint)

	// A repository outside configured routes has no proxy target.
	resolved, err = svc.Resolve(ctx, string(ns.ID), "mirror/unknown/image")
	require.NoError(t, err)
	require.Nil(t, resolved)

	// A referenced upstream cannot be deleted.
	err = svc.DeleteUpstream(ctx, string(upstream.ID))
	require.Error(t, err)
	code, ok := errcode.AsType[errcode.ErrCode](err)
	require.True(t, ok)
	require.Equal(t, errcode.HTTPErrCodeConflict.Code, code.Code)
}

func TestProxyServiceRejectsInvalidEndpointAndDuplicate(t *testing.T) {
	ctrl := gomock.NewController(t)
	credSvc := credentialmocks.NewMockCredentialService(ctrl)
	svc := newTestService(t, credSvc)
	ctx := t.Context()

	_, err := svc.CreateUpstream(ctx, api.PostProxyUpstreamRequest{Name: "bad", Endpoint: "ftp://example.com"})
	require.Error(t, err)

	upstream, err := svc.CreateUpstream(ctx, api.PostProxyUpstreamRequest{Name: "quay", Endpoint: "https://quay.io"})
	require.NoError(t, err)
	require.NotEmpty(t, upstream.ID)

	_, err = svc.CreateUpstream(ctx, api.PostProxyUpstreamRequest{Name: "quay", Endpoint: "https://quay.io"})
	require.Error(t, err)
}
