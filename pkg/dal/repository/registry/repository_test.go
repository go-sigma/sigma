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

package registry_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	reporegistry "github.com/go-sigma/sigma/pkg/dal/repository/registry"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestNewRepositoryRepository(t *testing.T) {
	require.NotNil(t, reporegistry.NewRepository())
	require.NotNil(t, reporegistry.NewRepository(query.Q))
}

func TestRepositoryFindDeletableWithCursor(t *testing.T) {
	digCon := testkit.InitRepository(t)
	require.NotNil(t, digCon)

	ctx := t.Context()
	namespaceObj := &models.Namespace{ID: ulid.NewString(), Name: "gc-repository"}
	require.NoError(t, query.Q.Namespace.WithContext(ctx).Create(namespaceObj))

	oldUpdatedAt := time.Now().Add(-48 * time.Hour).UnixMilli()
	emptyRepository := &models.Repository{ID: ulid.NewString(), Name: "gc-repository/empty", NamespaceID: namespaceObj.ID, UpdatedAt: oldUpdatedAt}
	taggedRepository := &models.Repository{ID: ulid.NewString(), Name: "gc-repository/tagged", NamespaceID: namespaceObj.ID, UpdatedAt: oldUpdatedAt}
	artifactOnlyRepository := &models.Repository{ID: ulid.NewString(), Name: "gc-repository/artifact-only", NamespaceID: namespaceObj.ID, UpdatedAt: oldUpdatedAt}
	require.NoError(t, query.Q.Repository.WithContext(ctx).Create(emptyRepository))
	require.NoError(t, query.Q.Repository.WithContext(ctx).Create(taggedRepository))
	require.NoError(t, query.Q.Repository.WithContext(ctx).Create(artifactOnlyRepository))

	artifactObj := &models.Artifact{
		ID:           ulid.NewString(),
		NamespaceID:  namespaceObj.ID,
		RepositoryID: taggedRepository.ID,
		Digest:       "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}
	require.NoError(t, query.Q.Artifact.WithContext(ctx).Create(artifactObj))
	require.NoError(t, query.Q.Tag.WithContext(ctx).Create(&models.Tag{
		ID:           ulid.NewString(),
		RepositoryID: taggedRepository.ID,
		ArtifactID:   artifactObj.ID,
		Name:         "latest",
	}))
	require.NoError(t, query.Q.Artifact.WithContext(ctx).Create(&models.Artifact{
		ID:           ulid.NewString(),
		NamespaceID:  namespaceObj.ID,
		RepositoryID: artifactOnlyRepository.ID,
		Digest:       "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
	}))

	repositories, err := reporegistry.NewRepository().
		FindDeletableWithCursor(ctx, string(namespaceObj.ID), time.Now().UnixMilli(), "", 10)
	require.NoError(t, err)
	require.Len(t, repositories, 1)
	require.Equal(t, emptyRepository.ID, repositories[0].ID)

	repositories, err = reporegistry.NewRepository().
		FindDeletableWithCursor(ctx, string(namespaceObj.ID), time.Now().UnixMilli(), string(emptyRepository.ID), 10)
	require.NoError(t, err)
	require.Empty(t, repositories)
}

func TestRepositoryRepository(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()
	repoRepository := fixture.RepositoryRepository
	description := "updated"
	nameFilter := fixture.Repository.Name

	got, err := repoRepository.Get(ctx, string(fixture.Repository.ID))
	require.NoError(t, err)
	require.Equal(t, fixture.Repository.Name, got.Name)

	got, err = repoRepository.GetByName(ctx, fixture.Repository.Name)
	require.NoError(t, err)
	require.Equal(t, fixture.Repository.ID, got.ID)

	count, err := repoRepository.CountRepository(ctx, string(fixture.Namespace.ID), nil)
	require.NoError(t, err)
	require.Equal(t, int64(1), count)

	repositories, total, err := repoRepository.ListRepository(ctx, string(fixture.Namespace.ID), &nameFilter, registryPagination(), registrySort())
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, repositories, 1)
	require.Equal(t, fixture.Repository.ID, repositories[0].ID)

	repositories, err = repoRepository.ListByDtPagination(ctx, 10)
	require.NoError(t, err)
	require.NotEmpty(t, repositories)

	require.NoError(t, repoRepository.UpdateRepository(ctx, string(fixture.Repository.ID), map[string]any{
		query.Repository.Description.ColumnName().String(): description,
		query.Repository.Overview.ColumnName().String():    []byte("overview"),
	}))
	got, err = repoRepository.Get(ctx, string(fixture.Repository.ID))
	require.NoError(t, err)
	require.Equal(t, description, *got.Description)
	require.Equal(t, []byte("overview"), got.Overview)

	countByNamespace, err := repoRepository.CountByNamespace(ctx, []string{string(fixture.Namespace.ID)})
	require.NoError(t, err)
	require.Equal(t, int64(1), countByNamespace[string(fixture.Namespace.ID)])

	countedRepository := &models.Repository{
		ID:          ulid.NewString(),
		NamespaceID: fixture.Namespace.ID,
		Name:        fixture.Namespace.Name + "/counted",
	}
	require.NoError(t, repoRepository.Create(ctx, countedRepository))
	namespaceObj, err := query.Q.Namespace.WithContext(ctx).Where(query.Namespace.ID.Eq(fixture.Namespace.ID)).First()
	require.NoError(t, err)
	require.Equal(t, int64(1), namespaceObj.RepositoryCount)
	require.NoError(t, repoRepository.DeleteByID(ctx, string(countedRepository.ID)))
	namespaceObj, err = query.Q.Namespace.WithContext(ctx).Where(query.Namespace.ID.Eq(fixture.Namespace.ID)).First()
	require.NoError(t, err)
	require.Zero(t, namespaceObj.RepositoryCount)

	require.NoError(t, repoRepository.DeleteByID(ctx, string(fixture.Repository.ID)))
	_, err = repoRepository.Get(ctx, string(fixture.Repository.ID))
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestRepositoryListWithAuthIncludesPublicNamespaces(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()
	repoRepository := fixture.RepositoryRepository

	anonymous := &models.User{ID: ulid.NewString(), Username: "list-auth-anonymous", Role: enums.UserRoleAnonymous}
	normalUser := &models.User{ID: ulid.NewString(), Username: "list-auth-normal", Role: enums.UserRoleUser}
	adminUser := &models.User{ID: ulid.NewString(), Username: "list-auth-admin", Role: enums.UserRoleAdmin}
	require.NoError(t, query.Q.User.WithContext(ctx).Create(anonymous))
	require.NoError(t, query.Q.User.WithContext(ctx).Create(normalUser))
	require.NoError(t, query.Q.User.WithContext(ctx).Create(adminUser))
	require.NoError(t, query.Q.NamespaceMember.WithContext(ctx).Create(&models.NamespaceMember{
		ID:          ulid.NewString(),
		UserID:      normalUser.ID,
		NamespaceID: fixture.Namespace.ID,
		Role:        enums.NamespaceRoleReader,
	}))

	publicNamespace := &models.Namespace{
		ID:         ulid.NewString(),
		Name:       string("list-auth-public-" + ulid.NewString()[:8]),
		Visibility: enums.VisibilityPublic,
	}
	publicRepository := &models.Repository{
		ID:          ulid.NewString(),
		NamespaceID: publicNamespace.ID,
		Name:        publicNamespace.Name + "/repo",
	}
	require.NoError(t, query.Q.Namespace.WithContext(ctx).Create(publicNamespace))
	require.NoError(t, query.Q.Repository.WithContext(ctx).Create(publicRepository))

	repositories, total, err := repoRepository.ListRepositoryWithAuth(
		ctx, string(publicNamespace.ID), string(anonymous.ID), nil, registryPagination(), registrySort(),
	)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, repositories, 1)
	require.Equal(t, publicRepository.ID, repositories[0].ID)

	repositories, total, err = repoRepository.ListRepositoryWithAuth(
		ctx, string(fixture.Namespace.ID), string(anonymous.ID), nil, registryPagination(), registrySort(),
	)
	require.NoError(t, err)
	require.Zero(t, total)
	require.Empty(t, repositories)

	repositories, total, err = repoRepository.ListRepositoryWithAuth(
		ctx, string(fixture.Namespace.ID), string(normalUser.ID), nil, registryPagination(), registrySort(),
	)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, repositories, 1)
	require.Equal(t, fixture.Repository.ID, repositories[0].ID)

	repositories, total, err = repoRepository.ListRepositoryWithAuth(
		ctx, string(fixture.Namespace.ID), string(adminUser.ID), nil, registryPagination(), registrySort(),
	)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, repositories, 1)
	require.Equal(t, fixture.Repository.ID, repositories[0].ID)
}

func TestRepositoryDeleteEmptyMaintainsNamespaceCount(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()
	repoRepository := fixture.RepositoryRepository

	// Keep the fixture repository out of the empty-repository result.
	artifactObj := &models.Artifact{
		ID:           ulid.NewString(),
		NamespaceID:  fixture.Namespace.ID,
		RepositoryID: fixture.Repository.ID,
		Digest:       "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}
	require.NoError(t, query.Q.Artifact.WithContext(ctx).Create(artifactObj))
	require.NoError(t, query.Q.Tag.WithContext(ctx).Create(&models.Tag{
		ID:           ulid.NewString(),
		RepositoryID: fixture.Repository.ID,
		ArtifactID:   artifactObj.ID,
		Name:         "latest",
	}))

	emptyRepository := &models.Repository{
		ID:          ulid.NewString(),
		NamespaceID: fixture.Namespace.ID,
		Name:        fixture.Namespace.Name + "/empty",
	}
	require.NoError(t, repoRepository.Create(ctx, emptyRepository))
	namespaceObj, err := query.Q.Namespace.WithContext(ctx).Where(query.Namespace.ID.Eq(fixture.Namespace.ID)).First()
	require.NoError(t, err)
	require.Equal(t, int64(1), namespaceObj.RepositoryCount)

	deletedNames, err := repoRepository.DeleteEmpty(ctx, ulid.StringPtr(&fixture.Namespace.ID))
	require.NoError(t, err)
	require.Contains(t, deletedNames, emptyRepository.Name)
	namespaceObj, err = query.Q.Namespace.WithContext(ctx).Where(query.Namespace.ID.Eq(fixture.Namespace.ID)).First()
	require.NoError(t, err)
	require.Zero(t, namespaceObj.RepositoryCount)
}

func TestRepositoryRepositorySizeDirty(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()
	repoRepository := fixture.RepositoryRepository

	require.NoError(t, repoRepository.UpdateRepository(ctx, string(fixture.Repository.ID), map[string]any{
		query.Repository.SizeLimit.ColumnName().String(): int64(100),
		query.Repository.Size.ColumnName().String():      int64(10),
	}))

	require.NoError(t, repoRepository.IncrementSize(ctx, string(fixture.Repository.ID), 20))
	got, err := repoRepository.Get(ctx, string(fixture.Repository.ID))
	require.NoError(t, err)
	require.Equal(t, int64(30), got.Size)
	require.True(t, got.SizeDirty)

	err = repoRepository.IncrementSize(ctx, string(fixture.Repository.ID), 100)
	require.Error(t, err)

	dirty, err := repoRepository.FindWithCursorDirty(ctx, 10, "")
	require.NoError(t, err)
	require.Len(t, dirty, 1)
	require.Equal(t, fixture.Repository.ID, dirty[0].ID)

	require.NoError(t, repoRepository.UpdateSizeAndClearDirty(ctx, string(fixture.Repository.ID), 50))
	got, err = repoRepository.Get(ctx, string(fixture.Repository.ID))
	require.NoError(t, err)
	require.Equal(t, int64(50), got.Size)
	require.False(t, got.SizeDirty)

	require.NoError(t, repoRepository.DecrementSize(ctx, string(fixture.Repository.ID), 60))
	got, err = repoRepository.Get(ctx, string(fixture.Repository.ID))
	require.NoError(t, err)
	require.Zero(t, got.Size)
	require.True(t, got.SizeDirty)

	require.NoError(t, repoRepository.ClearSizeDirty(ctx, string(fixture.Repository.ID)))
	got, err = repoRepository.Get(ctx, string(fixture.Repository.ID))
	require.NoError(t, err)
	require.False(t, got.SizeDirty)
}

func TestRepositoryFindDeletableWithCursorSQLiteSQL(t *testing.T) {
	testkit.RequireSQLiteDialect(t)

	digCon := testkit.InitRepository(t)
	require.NotNil(t, digCon)

	sqlLogger := &captureSQLLogger{Interface: logger.Discard}
	dryRunDB := query.Q.UnderlyingDB().Session(&gorm.Session{
		DryRun: true,
		Logger: sqlLogger,
	})
	dryRunQuery := query.Use(dryRunDB)

	const before = int64(1234567890)
	_, err := reporegistry.NewRepository(dryRunQuery).
		FindDeletableWithCursor(t.Context(), "01ARZ3NDEKTSV4RRFFQ69G5FAV", before, "01ARZ3NDEKTSV4RRFFQ69G5FAW", 10)
	require.NoError(t, err)

	require.Equal(t, "SELECT * FROM `repositories` WHERE `repositories`.`id` > \"<binary>\" AND `repositories`.`namespace_id` = \"<binary>\" AND `repositories`.`updated_at` < 1234567890 AND NOT EXISTS (SELECT `tags`.`id` FROM `tags` WHERE `tags`.`repository_id` = `repositories`.`id` AND `tags`.`deleted_at` = 0) AND NOT EXISTS (SELECT `artifacts`.`id` FROM `artifacts` WHERE `artifacts`.`repository_id` = `repositories`.`id` AND `artifacts`.`deleted_at` = 0) AND `repositories`.`deleted_at` = 0 ORDER BY `repositories`.`id` LIMIT 10", sqlLogger.sql)
}

type captureSQLLogger struct {
	logger.Interface
	sql string
}

func (l *captureSQLLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	l.sql, _ = fc()
}

func TestRepositoryListCatalogPagination(t *testing.T) {
	testkit.InitRepository(t)
	ctx := t.Context()
	repoRepository := reporegistry.NewRepository()

	adminUser := &models.User{ID: ulid.NewString(), Username: "catalog-admin-" + string(ulid.NewString()[:8]), Role: enums.UserRoleAdmin}
	normalUser := &models.User{ID: ulid.NewString(), Username: "catalog-user-" + string(ulid.NewString()[:8]), Role: enums.UserRoleUser}
	require.NoError(t, query.Q.User.WithContext(ctx).Create(adminUser))
	require.NoError(t, query.Q.User.WithContext(ctx).Create(normalUser))

	prefix := "catalog-" + string(ulid.NewString()[:8])
	privateNamespace := &models.Namespace{ID: ulid.NewString(), Name: prefix, Visibility: enums.VisibilityPrivate}
	publicNamespace := &models.Namespace{ID: ulid.NewString(), Name: prefix + "z-public", Visibility: enums.VisibilityPublic}
	require.NoError(t, query.Q.Namespace.WithContext(ctx).Create(privateNamespace))
	require.NoError(t, query.Q.Namespace.WithContext(ctx).Create(publicNamespace))

	// Create in an order that differs from lexicographic name order to prove sorting is by name.
	for _, name := range []string{prefix + "/charlie", prefix + "/alpha", prefix + "/bravo"} {
		require.NoError(t, query.Q.Repository.WithContext(ctx).Create(&models.Repository{
			ID:          ulid.NewString(),
			NamespaceID: privateNamespace.ID,
			Name:        name,
		}))
	}
	require.NoError(t, query.Q.Repository.WithContext(ctx).Create(&models.Repository{
		ID:          ulid.NewString(),
		NamespaceID: publicNamespace.ID,
		Name:        publicNamespace.Name + "/public",
	}))

	repositories, err := repoRepository.ListCatalog(ctx, string(adminUser.ID), "", 2)
	require.NoError(t, err)
	require.Len(t, repositories, 2)
	require.Equal(t, prefix+"/alpha", repositories[0].Name)
	require.Equal(t, prefix+"/bravo", repositories[1].Name)

	repositories, err = repoRepository.ListCatalog(ctx, string(adminUser.ID), prefix+"/bravo", 2)
	require.NoError(t, err)
	require.Len(t, repositories, 2)
	require.Equal(t, prefix+"/charlie", repositories[0].Name)
	require.Equal(t, publicNamespace.Name+"/public", repositories[1].Name)

	repositories, err = repoRepository.ListCatalog(ctx, string(adminUser.ID), publicNamespace.Name+"/public", 2)
	require.NoError(t, err)
	require.Empty(t, repositories)

	repositories, err = repoRepository.ListCatalog(ctx, string(normalUser.ID), "", 10)
	require.NoError(t, err)
	require.Len(t, repositories, 1)
	require.Equal(t, publicNamespace.Name+"/public", repositories[0].Name)
}
