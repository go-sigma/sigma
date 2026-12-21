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

package proxy_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	reponamespace "github.com/go-sigma/sigma/pkg/dal/repository/namespace"
	repoproxy "github.com/go-sigma/sigma/pkg/dal/repository/proxy"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestProxyRepository(t *testing.T) {
	testkit.InitRepository(t)
	ctx := t.Context()
	repo := repoproxy.NewProxy()

	upstream := &models.ProxyUpstream{
		ID:         ulid.NewString(),
		Name:       "dockerhub",
		Endpoint:   "https://registry-1.docker.io",
		TLSVerify:  true,
		RetryCount: 3,
		Enabled:    true,
	}
	require.NoError(t, repo.Create(ctx, upstream))

	got, err := repo.Get(ctx, string(upstream.ID))
	require.NoError(t, err)
	require.Equal(t, upstream.Name, got.Name)

	got, err = repo.GetByName(ctx, upstream.Name)
	require.NoError(t, err)
	require.Equal(t, upstream.ID, got.ID)

	limit, page := 10, 1
	items, total, err := repo.List(ctx, new("docker"), api.Pagination{Limit: &limit, Page: &page}, api.Sortable{})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, items, 1)

	enabled, err := repo.ListEnabled(ctx)
	require.NoError(t, err)
	require.Len(t, enabled, 1)

	require.NoError(t, repo.UpdateByID(ctx, string(upstream.ID), map[string]any{
		query.ProxyUpstream.Enabled.ColumnName().String(): false,
	}))
	enabled, err = repo.ListEnabled(ctx)
	require.NoError(t, err)
	require.Empty(t, enabled)

	ns := &models.Namespace{
		ID:           ulid.NewString(),
		Name:         "dockerhub-proxy",
		Visibility:   enums.VisibilityPrivate,
		ProxyEnabled: true,
	}
	require.NoError(t, reponamespace.NewNamespace().Create(ctx, ns))
	require.NoError(t, repo.CreateNamespaceUpstreams(ctx, []*models.NamespaceProxyUpstream{{
		ID:          ulid.NewString(),
		NamespaceID: ns.ID,
		UpstreamID:  upstream.ID,
		Prefix:      "",
	}}))
	routes, err := repo.ListNamespaceUpstreams(ctx, string(ns.ID))
	require.NoError(t, err)
	require.Len(t, routes, 1)
	refs, err := repo.CountNamespaceReferences(ctx, string(upstream.ID))
	require.NoError(t, err)
	require.Equal(t, int64(1), refs)

	require.NoError(t, repo.DeleteByID(ctx, string(upstream.ID)))
	_, err = repo.Get(ctx, string(upstream.ID))
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}
