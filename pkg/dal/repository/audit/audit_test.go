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

package audit_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	repoaudit "github.com/go-sigma/sigma/pkg/dal/repository/audit"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestNewAuditRepository(t *testing.T) {
	require.NotNil(t, repoaudit.NewAudit())
	require.NotNil(t, repoaudit.NewAudit(query.Q))
}

func TestAuditRepositoryDeleteBefore(t *testing.T) {
	testkit.InitRepository(t)

	ctx := t.Context()
	repoAudit := repoaudit.NewAudit()

	oldAuditID := ulid.NewString()
	olderAuditID := ulid.NewString()
	newAuditID := ulid.NewString()

	for _, auditObj := range []*models.Audit{
		{ID: oldAuditID, UserID: ulid.NewString(), Username: "old", Method: "GET", Path: "/old", CreatedAt: 10},
		{ID: olderAuditID, UserID: ulid.NewString(), Username: "older", Method: "GET", Path: "/older", CreatedAt: 20},
		{ID: newAuditID, UserID: ulid.NewString(), Username: "new", Method: "GET", Path: "/new", CreatedAt: 30},
	} {
		require.NoError(t, repoAudit.Create(ctx, auditObj))
	}

	matched, err := repoAudit.SoftDeleteBefore(ctx, 25, 0)
	require.NoError(t, err)
	require.Zero(t, matched)

	matched, err = repoAudit.SoftDeleteBefore(ctx, 25, 1)
	require.NoError(t, err)
	require.Equal(t, int64(1), matched)

	_, err = query.Q.Audit.WithContext(ctx).Where(query.Q.Audit.ID.Eq(oldAuditID)).First()
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	matched, err = repoAudit.SoftDeleteBefore(ctx, 25, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), matched)

	matched, err = repoAudit.SoftDeleteBefore(ctx, 25, 10)
	require.NoError(t, err)
	require.Zero(t, matched)

	matched, err = repoAudit.HardDeleteBefore(ctx, 25, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), matched)

	total, err := query.Q.Audit.WithContext(ctx).Unscoped().Count()
	require.NoError(t, err)
	require.Equal(t, int64(1), total)

	auditObj, err := query.Q.Audit.WithContext(ctx).Unscoped().Where(query.Q.Audit.ID.Eq(newAuditID)).First()
	require.NoError(t, err)
	require.Equal(t, "new", auditObj.Username)
}

func TestAuditRepositoryList(t *testing.T) {
	testkit.InitRepository(t)
	ctx := t.Context()
	repo := repoaudit.NewAudit()
	ns1ID := ulid.NewString()
	ns2ID := ulid.NewString()
	ns1 := string(ns1ID)
	for _, item := range []*models.Audit{
		{ID: ulid.NewString(), UserID: ulid.NewString(), Username: "alice", NamespaceID: &ns1ID, Method: "POST", Path: "/api/v1/namespaces", StatusCode: 201, CreatedAt: 100},
		{ID: ulid.NewString(), UserID: ulid.NewString(), Username: "alice", NamespaceID: &ns2ID, Method: "GET", Path: "/api/v1/audits", StatusCode: 200, CreatedAt: 200},
		{ID: ulid.NewString(), UserID: ulid.NewString(), Username: "bob", NamespaceID: nil, Method: "DELETE", Path: "/api/v1/namespaces/x", StatusCode: 204, CreatedAt: 300},
	} {
		require.NoError(t, repo.Create(ctx, item))
	}
	items, total, err := repo.List(ctx, api.AuditFilter{}, nil, api.Pagination{Page: new(1), Limit: new(2)}, api.Sortable{})
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Len(t, items, 2)
	require.Equal(t, "bob", items[0].Username)

	items, total, err = repo.List(ctx, api.AuditFilter{Username: new("ali")}, nil, api.Pagination{Page: new(1), Limit: new(10)}, api.Sortable{Sort: new("created_at"), Method: new(enums.SortMethodAsc)})
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Equal(t, int64(100), items[0].CreatedAt)
	method := "GET"
	status := 200
	items, total, err = repo.List(ctx, api.AuditFilter{HTTPMethod: &method, StatusCode: &status}, nil, api.Pagination{Page: new(1), Limit: new(10)}, api.Sortable{Sort: new("created_at"), Method: new(enums.SortMethodDesc)})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, "/api/v1/audits", items[0].Path)
	items, total, err = repo.List(ctx, api.AuditFilter{StartAt: new(int64(150)), EndAt: new(int64(250))}, nil, api.Pagination{}, api.Sortable{Sort: new("unknown")})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, "alice", items[0].Username)
	items, total, err = repo.List(ctx, api.AuditFilter{}, &ns1, api.Pagination{}, api.Sortable{})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, "POST", items[0].Method)

	all, err := repo.ListAll(ctx, api.AuditFilter{Username: new("ali")}, &ns1)
	require.NoError(t, err)
	require.Len(t, all, 1)
}
