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

package namespace_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	reponamespace "github.com/go-sigma/sigma/pkg/dal/repository/namespace"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestNewNamespaceRepository(t *testing.T) {
	require.NotNil(t, reponamespace.NewNamespace())
	require.NotNil(t, reponamespace.NewNamespace(query.Q))
}

func TestNamespaceRepository(t *testing.T) {
	testkit.InitRepository(t)

	ctx := t.Context()
	repoNamespace := reponamespace.NewNamespace()
	description := "updated"
	nameFilter := "test"
	namespaceObj := &models.Namespace{
		ID:         ulid.NewString(),
		Name:       "test",
		Visibility: enums.VisibilityPrivate,
	}
	require.NoError(t, repoNamespace.Create(ctx, namespaceObj))

	got, err := repoNamespace.Get(ctx, string(namespaceObj.ID))
	require.NoError(t, err)
	require.Equal(t, namespaceObj.Name, got.Name)

	got, err = repoNamespace.GetByName(ctx, namespaceObj.Name)
	require.NoError(t, err)
	require.Equal(t, namespaceObj.ID, got.ID)

	namespaces, total, err := repoNamespace.ListNamespace(ctx, &nameFilter, testPagination(), testSort("name"))
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, namespaces, 1)
	require.Equal(t, namespaceObj.ID, namespaces[0].ID)

	count, err := repoNamespace.CountNamespace(ctx, &nameFilter)
	require.NoError(t, err)
	require.Equal(t, int64(1), count)

	require.NoError(t, repoNamespace.UpdateByID(ctx, string(namespaceObj.ID), map[string]any{
		query.Namespace.Description.ColumnName().String(): description,
	}))
	got, err = repoNamespace.Get(ctx, string(namespaceObj.ID))
	require.NoError(t, err)
	require.Equal(t, description, *got.Description)

	require.NoError(t, repoNamespace.DeleteByID(ctx, string(namespaceObj.ID)))
	err = repoNamespace.DeleteByID(ctx, string(ulid.NewString()))
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestNamespaceRepositoryQuota(t *testing.T) {
	testkit.InitRepository(t)

	ctx := t.Context()
	repoNamespace := reponamespace.NewNamespace()
	namespaceObj := &models.Namespace{
		ID:   ulid.NewString(),
		Name: "quota",
	}
	require.NoError(t, repoNamespace.Create(ctx, namespaceObj))

	require.NoError(t, repoNamespace.UpdateQuota(ctx, string(namespaceObj.ID), 100))
	got, err := repoNamespace.Get(ctx, string(namespaceObj.ID))
	require.NoError(t, err)
	require.Equal(t, int64(100), got.SizeLimit)

	err = repoNamespace.UpdateQuota(ctx, string(ulid.NewString()), 100)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestNamespaceRepositorySizeDirty(t *testing.T) {
	testkit.InitRepository(t)

	ctx := t.Context()
	repoNamespace := reponamespace.NewNamespace()
	namespaceObj := &models.Namespace{
		ID:        ulid.NewString(),
		Name:      "size",
		SizeLimit: 100,
		Size:      10,
	}
	require.NoError(t, repoNamespace.Create(ctx, namespaceObj))

	require.NoError(t, repoNamespace.IncrementSize(ctx, string(namespaceObj.ID), 20))
	got, err := repoNamespace.Get(ctx, string(namespaceObj.ID))
	require.NoError(t, err)
	require.Equal(t, int64(30), got.Size)
	require.True(t, got.SizeDirty)

	err = repoNamespace.IncrementSize(ctx, string(namespaceObj.ID), 100)
	require.Error(t, err)

	dirty, err := repoNamespace.FindWithCursorDirty(ctx, 10, "")
	require.NoError(t, err)
	require.Len(t, dirty, 1)
	require.Equal(t, namespaceObj.ID, dirty[0].ID)

	require.NoError(t, repoNamespace.UpdateSizeAndClearDirty(ctx, string(namespaceObj.ID), 50))
	got, err = repoNamespace.Get(ctx, string(namespaceObj.ID))
	require.NoError(t, err)
	require.Equal(t, int64(50), got.Size)
	require.False(t, got.SizeDirty)

	require.NoError(t, repoNamespace.DecrementSize(ctx, string(namespaceObj.ID), 60))
	got, err = repoNamespace.Get(ctx, string(namespaceObj.ID))
	require.NoError(t, err)
	require.Zero(t, got.Size)
	require.True(t, got.SizeDirty)

	require.NoError(t, repoNamespace.ClearSizeDirty(ctx, string(namespaceObj.ID)))
	got, err = repoNamespace.Get(ctx, string(namespaceObj.ID))
	require.NoError(t, err)
	require.False(t, got.SizeDirty)
}

func TestNamespaceRepositoryListWithAuth(t *testing.T) {
	testkit.InitRepository(t)

	ctx := t.Context()
	repoNamespace := reponamespace.NewNamespace()
	repoMember := reponamespace.NewNamespaceMember()
	normalUser := &models.User{ID: ulid.NewString(), Username: "normal", Role: enums.UserRoleUser}
	adminUser := &models.User{ID: ulid.NewString(), Username: "admin", Role: enums.UserRoleAdmin}
	require.NoError(t, query.Q.User.WithContext(ctx).Create(normalUser))
	require.NoError(t, query.Q.User.WithContext(ctx).Create(adminUser))

	publicNamespace := &models.Namespace{ID: ulid.NewString(), Name: "auth-public", Visibility: enums.VisibilityPublic}
	privateNamespace := &models.Namespace{ID: ulid.NewString(), Name: "auth-private", Visibility: enums.VisibilityPrivate}
	hiddenNamespace := &models.Namespace{ID: ulid.NewString(), Name: "auth-hidden", Visibility: enums.VisibilityPrivate}
	require.NoError(t, repoNamespace.Create(ctx, publicNamespace))
	require.NoError(t, repoNamespace.Create(ctx, privateNamespace))
	require.NoError(t, repoNamespace.Create(ctx, hiddenNamespace))
	_, err := repoMember.AddNamespaceMember(ctx, string(normalUser.ID), *privateNamespace, enums.NamespaceRoleReader)
	require.NoError(t, err)

	nameFilter := "auth-"
	namespaces, total, err := repoNamespace.ListNamespaceWithAuth(ctx, "", &nameFilter, testPagination(), testSort("name"))
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Equal(t, []string{publicNamespace.Name}, namespaceNames(namespaces))

	namespaces, total, err = repoNamespace.ListNamespaceWithAuth(ctx, string(normalUser.ID), &nameFilter, testPagination(), testSort("name"))
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Equal(t, []string{privateNamespace.Name, publicNamespace.Name}, namespaceNames(namespaces))

	namespaces, total, err = repoNamespace.ListNamespaceWithAuth(ctx, string(adminUser.ID), &nameFilter, testPagination(), testSort("name"))
	require.NoError(t, err)
	require.Equal(t, int64(3), total)
	require.Equal(t, []string{hiddenNamespace.Name, privateNamespace.Name, publicNamespace.Name}, namespaceNames(namespaces))
}

func namespaceNames(namespaces []*models.Namespace) []string {
	names := make([]string, 0, len(namespaces))
	for _, namespaceObj := range namespaces {
		names = append(names, namespaceObj.Name)
	}
	return names
}

func testPagination() api.Pagination {
	page := 1
	limit := 10
	return api.Pagination{Page: &page, Limit: &limit}
}

func testSort(column string) api.Sortable {
	method := enums.SortMethodAsc
	return api.Sortable{Sort: &column, Method: &method}
}
