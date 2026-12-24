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

package endpoint_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	repoendpoint "github.com/go-sigma/sigma/pkg/dal/repository/endpoint"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestEndpointRepositoryCRUD(t *testing.T) {
	testkit.InitRepository(t)
	ctx := t.Context()
	repo := repoendpoint.NewEndpoint()
	require.NotNil(t, repoendpoint.NewEndpoint(query.Q))

	e1 := &models.RegistryEndpoint{ID: ulid.NewString(), Name: "dockerhub", Endpoint: "https://registry-1.docker.io", TLSVerify: true, RetryCount: 3}
	e2 := &models.RegistryEndpoint{ID: ulid.NewString(), Name: "ghcr", Endpoint: "https://ghcr.io", TLSVerify: true, RetryCount: 2}
	require.NoError(t, repo.Create(ctx, e1))
	require.NoError(t, repo.Create(ctx, e2))

	got, err := repo.Get(ctx, string(e1.ID))
	require.NoError(t, err)
	require.Equal(t, e1.Name, got.Name)
	_, err = repo.GetByName(ctx, "ghcr")
	require.NoError(t, err)
	_, err = repo.Get(ctx, string(ulid.NewString()))
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	items, total, err := repo.List(ctx, new("docker"), api.Pagination{Page: new(1), Limit: new(10)}, api.Sortable{Sort: new("name"), Method: new(enums.SortMethodAsc)})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, items, 1)
	items, total, err = repo.List(ctx, nil, api.Pagination{Page: new(1), Limit: new(10)}, api.Sortable{Sort: new("name"), Method: new(enums.SortMethodDesc)})
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, items, 2)
	_, _, err = repo.List(ctx, nil, api.Pagination{}, api.Sortable{Sort: new("unknown")})
	require.NoError(t, err)
	all, err := repo.ListAll(ctx)
	require.NoError(t, err)
	require.Len(t, all, 2)

	require.NoError(t, repo.UpdateByID(ctx, string(e1.ID), map[string]any{query.RegistryEndpoint.RetryCount.ColumnName().String(): 5}))
	require.NoError(t, repo.UpdateByID(ctx, string(e1.ID), nil))
	got, err = repo.Get(ctx, string(e1.ID))
	require.NoError(t, err)
	require.Equal(t, 5, got.RetryCount)
	require.ErrorIs(t, repo.UpdateByID(ctx, string(ulid.NewString()), map[string]any{"retry_count": 1}), gorm.ErrRecordNotFound)

	ns := &models.Namespace{ID: ulid.NewString(), Name: "mirror", Visibility: enums.VisibilityPrivate}
	require.NoError(t, query.Q.Namespace.WithContext(ctx).Create(ns))
	count, err := repo.CountNamespaceReferences(ctx, string(e1.ID))
	require.NoError(t, err)
	require.Zero(t, count)
	require.NoError(t, repo.CreateNamespaceEndpoints(ctx, []*models.NamespaceRegistryEndpoint{
		{ID: ulid.NewString(), NamespaceID: ns.ID, EndpointID: e1.ID, Prefix: "dockerhub"},
	}))
	require.NoError(t, repo.CreateNamespaceEndpoints(ctx, nil))
	count, err = repo.CountNamespaceReferences(ctx, string(e1.ID))
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	routes, err := repo.ListNamespaceEndpoints(ctx, string(ns.ID))
	require.NoError(t, err)
	require.Len(t, routes, 1)
	grouped, err := repo.ListNamespaceEndpointsByNamespaceIDs(ctx, []string{string(ns.ID)})
	require.NoError(t, err)
	require.Len(t, grouped[string(ns.ID)], 1)
	grouped, err = repo.ListNamespaceEndpointsByNamespaceIDs(ctx, nil)
	require.NoError(t, err)
	require.Empty(t, grouped)
	require.NoError(t, repo.DeleteNamespaceEndpoints(ctx, string(ns.ID)))

	rule := &models.ReplicationRule{
		ID: ulid.NewString(), Name: "r1", NamespaceID: ns.ID,
		SourceEndpointID: &e1.ID, DestEndpointID: e2.ID,
		TriggerMode: enums.ReplicationTriggerModeManual, Enabled: true,
	}
	require.NoError(t, query.Q.ReplicationRule.WithContext(ctx).Create(rule))
	count, err = repo.CountReplicationReferences(ctx, string(e1.ID))
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	count, err = repo.CountReplicationReferences(ctx, string(e2.ID))
	require.NoError(t, err)
	require.EqualValues(t, 1, count)

	require.NoError(t, repo.DeleteByID(ctx, string(e1.ID)))
	require.ErrorIs(t, repo.DeleteByID(ctx, string(e1.ID)), gorm.ErrRecordNotFound)
}

func TestEndpointRepositoryQueryOrdering(t *testing.T) {
	testkit.InitRepository(t)
	ctx := t.Context()
	repo := repoendpoint.NewEndpoint()
	e := &models.RegistryEndpoint{ID: ulid.NewString(), Name: "zeta", Endpoint: "https://zeta.example.com", TLSVerify: true, RetryCount: 1}
	require.NoError(t, repo.Create(ctx, e))
	items, total, err := repo.List(ctx, new(""), api.Pagination{}, api.Sortable{})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, "zeta", items[0].Name)
}
