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
	"errors"
	"net/http"
	"net/http/httptest"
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

func TestEndpointServiceListAndValidation(t *testing.T) {
	ctrl := gomock.NewController(t)
	credSvc := credentialmocks.NewMockCredentialService(ctrl)
	svc := newTestService(t, credSvc)
	ctx := t.Context()
	require.NotNil(t, NewService(service{Config: &config.Configuration{}, RepoEndpoint: repoendpoint.NewEndpoint(), SvcCredential: credSvc}))

	// Invalid endpoint URL and missing fields are rejected.
	_, err := svc.CreateEndpoint(ctx, api.PostRegistryEndpointRequest{Name: "bad", Endpoint: "not-a-url"})
	require.Error(t, err)
	e1, err := svc.CreateEndpoint(ctx, api.PostRegistryEndpointRequest{Name: "dockerhub", Endpoint: "https://registry-1.docker.io"})
	require.NoError(t, err)
	_, err = svc.CreateEndpoint(ctx, api.PostRegistryEndpointRequest{Name: "dockerhub", Endpoint: "https://registry-1.docker.io"})
	require.Error(t, err)

	items, total, err := svc.ListEndpoints(ctx, new("docker"), api.Pagination{Page: new(1), Limit: new(10)}, api.Sortable{})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, items, 1)
	all, err := svc.ListAvailableEndpoints(ctx)
	require.NoError(t, err)
	require.Len(t, all, 1)
	require.NoError(t, svc.ValidateEndpoint(ctx, string(e1.ID)))
	require.Error(t, svc.ValidateEndpoint(ctx, string(ulid.NewString())))
	_, err = svc.GetEndpoint(ctx, string(ulid.NewString()))
	require.Error(t, err)
}

func TestEndpointServiceUpdateAllFieldsAndErrors(t *testing.T) {
	ctrl := gomock.NewController(t)
	credSvc := credentialmocks.NewMockCredentialService(ctrl)
	credSvc.EXPECT().Seal("secret").Return("sealed-secret", nil)
	credSvc.EXPECT().Seal("token").Return("sealed-token", nil)
	svc := newTestService(t, credSvc)
	ctx := t.Context()
	e1, err := svc.CreateEndpoint(ctx, api.PostRegistryEndpointRequest{Name: "dockerhub", Endpoint: "https://registry-1.docker.io"})
	require.NoError(t, err)
	e2, err := svc.CreateEndpoint(ctx, api.PostRegistryEndpointRequest{Name: "ghcr", Endpoint: "https://ghcr.io"})
	require.NoError(t, err)

	require.Error(t, svc.UpdateEndpoint(ctx, string(ulid.NewString()), api.PutRegistryEndpointRequest{}))
	require.Error(t, svc.UpdateEndpoint(ctx, string(e1.ID), api.PutRegistryEndpointRequest{Name: new("ghcr")}))
	require.Error(t, svc.UpdateEndpoint(ctx, string(e1.ID), api.PutRegistryEndpointRequest{Endpoint: new("bad-url")}))

	require.NoError(t, svc.UpdateEndpoint(ctx, string(e1.ID), api.PutRegistryEndpointRequest{
		Name: new("renamed"), Endpoint: new("https://new.example.com/"), Username: new("robot"),
		Password: new("secret"), Token: new("token"), TLSVerify: new(false), RetryCount: new(8),
	}))
	updated, err := svc.GetEndpoint(ctx, string(e1.ID))
	require.NoError(t, err)
	require.Equal(t, "renamed", updated.Name)
	require.Equal(t, "https://new.example.com", updated.Endpoint)
	require.Equal(t, "robot", *updated.Username)
	require.Equal(t, "sealed-secret", *updated.Password)
	require.Equal(t, "sealed-token", *updated.Token)
	require.False(t, updated.TLSVerify)
	require.Equal(t, 8, updated.RetryCount)

	require.NoError(t, svc.UpdateEndpoint(ctx, string(e1.ID), api.PutRegistryEndpointRequest{
		Username: new(""), Password: new(""), Token: new(""), TLSVerify: new(true), RetryCount: new(2),
	}))
	updated, err = svc.GetEndpoint(ctx, string(e1.ID))
	require.NoError(t, err)
	require.Nil(t, updated.Username)
	require.Nil(t, updated.Password)
	require.Nil(t, updated.Token)
	require.True(t, updated.TLSVerify)
	require.Equal(t, 2, updated.RetryCount)

	require.NoError(t, svc.DeleteEndpoint(ctx, string(e2.ID)))
	require.Error(t, svc.DeleteEndpoint(ctx, string(e2.ID)))
}

func TestEndpointServiceTestEndpoint(t *testing.T) {
	ctrl := gomock.NewController(t)
	credSvc := credentialmocks.NewMockCredentialService(ctrl)
	svc := newTestService(t, credSvc)
	ctx := t.Context()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	e, err := svc.CreateEndpoint(ctx, api.PostRegistryEndpointRequest{Name: "local", Endpoint: srv.URL})
	require.NoError(t, err)
	require.NoError(t, svc.TestEndpoint(ctx, string(e.ID)))
	require.Error(t, svc.TestEndpoint(ctx, string(ulid.NewString())))
	srv.Close()
	require.Error(t, svc.TestEndpoint(ctx, string(e.ID)))

	// Credential decryption failure is surfaced.
	e2, err := svc.CreateEndpoint(ctx, api.PostRegistryEndpointRequest{Name: "with-pass", Endpoint: srv.URL})
	require.NoError(t, err)
	require.NoError(t, repoendpoint.NewEndpoint().UpdateByID(ctx, string(e2.ID), map[string]any{"password": "sealed"}))
	credSvc.EXPECT().Open("sealed").Return("", errors.New("decrypt failed"))
	require.Error(t, svc.TestEndpoint(ctx, string(e2.ID)))
}
