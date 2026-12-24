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
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/dal/models"
	repoendpoint "github.com/go-sigma/sigma/pkg/dal/repository/endpoint"
	replicationrepo "github.com/go-sigma/sigma/pkg/dal/repository/replication"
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
		RepoEndpoint:  repoendpoint.NewEndpoint(),
		SvcCredential: credSvc,
	}
}

func TestEndpointServiceCRUD(t *testing.T) {
	ctrl := gomock.NewController(t)
	credSvc := credentialmocks.NewMockCredentialService(ctrl)
	credSvc.EXPECT().Seal("secret-password").Return("sealed-password", nil).Times(1)
	credSvc.EXPECT().Seal("token").Return("sealed-token", nil).Times(1)
	credSvc.EXPECT().Open("sealed-password").Return("secret-password", nil).Times(1)
	credSvc.EXPECT().Open("sealed-token").Return("token", nil).Times(1)
	svc := newTestService(t, credSvc)
	ctx := t.Context()

	endpoint, err := svc.CreateEndpoint(ctx, api.PostRegistryEndpointRequest{
		Name:       "dockerhub",
		Endpoint:   "https://registry-1.docker.io/",
		Username:   new("robot"),
		Password:   new("secret-password"),
		Token:      new("token"),
		TLSVerify:  new(false),
		RetryCount: new(5),
	})
	require.NoError(t, err)
	require.Equal(t, "dockerhub", endpoint.Name)
	require.Equal(t, "https://registry-1.docker.io", endpoint.Endpoint)
	require.Equal(t, "sealed-password", ptr.To(endpoint.Password))
	require.Equal(t, "sealed-token", ptr.To(endpoint.Token))
	require.False(t, endpoint.TLSVerify)
	require.Equal(t, 5, endpoint.RetryCount)

	require.NoError(t, svc.UpdateEndpoint(ctx, string(endpoint.ID), api.PutRegistryEndpointRequest{
		RetryCount: new(7),
	}))
	updated, err := svc.GetEndpoint(ctx, string(endpoint.ID))
	require.NoError(t, err)
	require.Equal(t, 7, updated.RetryCount)
	require.Equal(t, "sealed-password", ptr.To(updated.Password))

	cfg, err := svc.ToConfig(ctx, updated)
	require.NoError(t, err)
	require.Equal(t, "secret-password", cfg.Password)
	require.Equal(t, "token", cfg.Token)

	require.NoError(t, svc.DeleteEndpoint(ctx, string(endpoint.ID)))
	_, err = svc.GetEndpoint(ctx, string(endpoint.ID))
	require.Error(t, err)
}

func TestEndpointServiceDeleteRejectsReferences(t *testing.T) {
	ctrl := gomock.NewController(t)
	credSvc := credentialmocks.NewMockCredentialService(ctrl)
	svc := newTestService(t, credSvc)
	ctx := t.Context()
	endpoint, err := svc.CreateEndpoint(ctx, api.PostRegistryEndpointRequest{Name: "dockerhub", Endpoint: "https://registry-1.docker.io"})
	require.NoError(t, err)

	ns := &models.Namespace{ID: ulid.NewString(), Name: "mirror", Visibility: enums.VisibilityPrivate}
	require.NoError(t, queryNamespaceCreate(ctx, ns))
	require.NoError(t, repoendpoint.NewEndpoint().CreateNamespaceEndpoints(ctx, []*models.NamespaceRegistryEndpoint{
		{ID: ulid.NewString(), NamespaceID: ns.ID, EndpointID: endpoint.ID, Prefix: "dockerhub"},
	}))
	err = svc.DeleteEndpoint(ctx, string(endpoint.ID))
	require.Error(t, err)
	code, ok := errcode.AsType[errcode.ErrCode](err)
	require.True(t, ok)
	require.Equal(t, errcode.HTTPErrCodeConflict.Code, code.Code)
	require.NoError(t, repoendpoint.NewEndpoint().DeleteNamespaceEndpoints(ctx, string(ns.ID)))

	rule := &models.ReplicationRule{
		ID:             ulid.NewString(),
		Name:           "rule",
		NamespaceID:    ns.ID,
		DestEndpointID: endpoint.ID,
		TriggerMode:    enums.ReplicationTriggerModeManual,
		Enabled:        true,
	}
	require.NoError(t, replicationrepo.NewReplication().CreateRule(ctx, rule))
	err = svc.DeleteEndpoint(ctx, string(endpoint.ID))
	require.Error(t, err)
	code, ok = errcode.AsType[errcode.ErrCode](err)
	require.True(t, ok)
	require.Equal(t, errcode.HTTPErrCodeConflict.Code, code.Code)
}
