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

func TestNewTagRepository(t *testing.T) {
	require.NotNil(t, reporegistry.NewTag())
	require.NotNil(t, reporegistry.NewTag(query.Q))
}

func TestTagFindWithQuantityCursorSQLiteSQL(t *testing.T) {
	testkit.RequireSQLiteDialect(t)

	digCon := testkit.InitRepository(t)
	require.NotNil(t, digCon)

	sqlLogger := &captureSQLLogger{Interface: logger.Discard}
	dryRunDB := query.Q.UnderlyingDB().Session(&gorm.Session{
		DryRun: true,
		Logger: sqlLogger,
	})
	dryRunQuery := query.Use(dryRunDB)

	_, err := reporegistry.NewTag(dryRunQuery).
		FindWithQuantityCursor(t.Context(), "01ARZ3NDEKTSV4RRFFQ69G5FAV", 3, 10, "01ARZ3NDEKTSV4RRFFQ69G5FAW")
	require.NoError(t, err)

	require.Equal(t, "SELECT * FROM `tags` WHERE `tags`.`repository_id` = \"<binary>\" AND `tags`.`id` > \"<binary>\" AND NOT `tags`.`id` IN (SELECT `tags`.`id` FROM `tags` WHERE `tags`.`repository_id` = \"<binary>\" AND `tags`.`deleted_at` = 0 ORDER BY `tags`.`updated_at` DESC,`tags`.`id` DESC LIMIT 3) AND `tags`.`deleted_at` = 0 ORDER BY `tags`.`id` LIMIT 10", sqlLogger.sql)
}

func TestTagRepository(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()
	repoTag := fixture.TagRepository
	repoArtifact := fixture.ArtifactRepository
	artifactOne := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), "sha256:tag-one")
	artifactTwo := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), "sha256:tag-two")
	require.NoError(t, repoArtifact.Create(ctx, artifactOne))
	require.NoError(t, repoArtifact.Create(ctx, artifactTwo))

	tagObj := &models.Tag{
		ID:           ulid.NewString(),
		RepositoryID: fixture.Repository.ID,
		ArtifactID:   artifactOne.ID,
		Name:         "latest",
	}
	require.NoError(t, repoTag.Create(ctx, tagObj))

	namespaceObj, err := query.Q.Namespace.WithContext(ctx).Where(query.Namespace.ID.Eq(fixture.Namespace.ID)).First()
	require.NoError(t, err)
	require.Equal(t, int64(1), namespaceObj.TagCount)
	repositoryObj, err := query.Q.Repository.WithContext(ctx).Where(query.Repository.ID.Eq(fixture.Repository.ID)).First()
	require.NoError(t, err)
	require.Equal(t, int64(1), repositoryObj.TagCount)

	got, err := repoTag.GetByID(ctx, string(tagObj.ID))
	require.NoError(t, err)
	require.Equal(t, tagObj.ID, got.ID)

	got, err = repoTag.GetByName(ctx, string(fixture.Repository.ID), tagObj.Name)
	require.NoError(t, err)
	require.Equal(t, tagObj.ID, got.ID)
	require.Equal(t, artifactOne.ID, got.Artifact.ID)

	got, err = repoTag.GetByArtifactID(ctx, string(fixture.Repository.ID), string(artifactOne.ID))
	require.NoError(t, err)
	require.Equal(t, tagObj.ID, got.ID)

	require.NoError(t, repoTag.Incr(ctx, string(tagObj.ID)))
	got, err = repoTag.GetByID(ctx, string(tagObj.ID))
	require.NoError(t, err)
	require.Equal(t, int64(1), got.PullTimes)

	nameFilter := "late"
	tags, total, err := repoTag.ListTag(ctx, string(fixture.Repository.ID), &nameFilter, []enums.ArtifactType{enums.ArtifactTypeImage}, registryPagination(), registrySort())
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, tags, 1)
	require.Equal(t, tagObj.ID, tags[0].ID)

	tags, err = repoTag.ListByDtPagination(ctx, fixture.Repository.Name, 10)
	require.NoError(t, err)
	require.Len(t, tags, 1)

	countByArtifact, err := repoTag.CountByArtifact(ctx, []string{string(artifactOne.ID)})
	require.NoError(t, err)
	require.Equal(t, int64(1), countByArtifact[string(artifactOne.ID)])

	countByNamespace, err := repoTag.CountByNamespace(ctx, []string{string(fixture.Namespace.ID)})
	require.NoError(t, err)
	require.Equal(t, int64(1), countByNamespace[string(fixture.Namespace.ID)])

	countByRepositories, err := repoTag.CountByRepositories(ctx, []string{string(fixture.Repository.ID)})
	require.NoError(t, err)
	require.Equal(t, int64(1), countByRepositories[string(fixture.Repository.ID)])

	countByRepository, err := repoTag.CountByRepository(ctx, string(fixture.Repository.ID))
	require.NoError(t, err)
	require.Equal(t, int64(1), countByRepository)

	replacement := &models.Tag{
		ID:           ulid.NewString(),
		RepositoryID: fixture.Repository.ID,
		ArtifactID:   artifactTwo.ID,
		Name:         "latest",
	}
	require.NoError(t, repoTag.Create(ctx, replacement))
	got, err = repoTag.GetByName(ctx, string(fixture.Repository.ID), "latest")
	require.NoError(t, err)
	require.Equal(t, artifactTwo.ID, got.ArtifactID)
	repositoryObj, err = query.Q.Repository.WithContext(ctx).Where(query.Repository.ID.Eq(fixture.Repository.ID)).First()
	require.NoError(t, err)
	require.Equal(t, int64(1), repositoryObj.TagCount)

	require.NoError(t, repoTag.DeleteByArtifactID(ctx, string(artifactTwo.ID)))
	_, err = repoTag.GetByName(ctx, string(fixture.Repository.ID), "latest")
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	repositoryObj, err = query.Q.Repository.WithContext(ctx).Where(query.Repository.ID.Eq(fixture.Repository.ID)).First()
	require.NoError(t, err)
	require.Zero(t, repositoryObj.TagCount)
	namespaceObj, err = query.Q.Namespace.WithContext(ctx).Where(query.Namespace.ID.Eq(fixture.Namespace.ID)).First()
	require.NoError(t, err)
	require.Zero(t, namespaceObj.TagCount)

	tagByID := &models.Tag{
		ID:           ulid.NewString(),
		RepositoryID: fixture.Repository.ID,
		ArtifactID:   artifactOne.ID,
		Name:         "delete-by-id",
	}
	require.NoError(t, repoTag.Create(ctx, tagByID))
	require.NoError(t, repoTag.DeleteByID(ctx, string(tagByID.ID)))
	err = repoTag.DeleteByID(ctx, string(ulid.NewString()))
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	repositoryObj, err = query.Q.Repository.WithContext(ctx).Where(query.Repository.ID.Eq(fixture.Repository.ID)).First()
	require.NoError(t, err)
	require.Zero(t, repositoryObj.TagCount)
	namespaceObj, err = query.Q.Namespace.WithContext(ctx).Where(query.Namespace.ID.Eq(fixture.Namespace.ID)).First()
	require.NoError(t, err)
	require.Zero(t, namespaceObj.TagCount)
}

func TestTagRepositoryFindWithDayCursor(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()
	artifactObj := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), "sha256:old-tag")
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, artifactObj))
	oldTag := &models.Tag{
		ID:           ulid.NewString(),
		RepositoryID: fixture.Repository.ID,
		ArtifactID:   artifactObj.ID,
		Name:         "old",
		UpdatedAt:    time.Now().Add(-48 * time.Hour).UnixMilli(),
	}
	require.NoError(t, query.Q.Tag.WithContext(ctx).Create(oldTag))

	tags, err := fixture.TagRepository.FindWithDayCursor(ctx, string(fixture.Repository.ID), 1, 10, "")
	require.NoError(t, err)
	require.Len(t, tags, 1)
	require.Equal(t, oldTag.ID, tags[0].ID)
}

func TestTagRepositoryDeleteByArtifactIDs(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()

	artifactOne := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), "sha256:delete-tags-one")
	artifactTwo := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), "sha256:delete-tags-two")
	artifactKeep := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), "sha256:delete-tags-keep")
	for _, artifactObj := range []*models.Artifact{artifactOne, artifactTwo, artifactKeep} {
		require.NoError(t, fixture.ArtifactRepository.Create(ctx, artifactObj))
	}

	for _, tagObj := range []*models.Tag{
		{ID: ulid.NewString(), RepositoryID: fixture.Repository.ID, ArtifactID: artifactOne.ID, Name: "one"},
		{ID: ulid.NewString(), RepositoryID: fixture.Repository.ID, ArtifactID: artifactTwo.ID, Name: "two"},
		{ID: ulid.NewString(), RepositoryID: fixture.Repository.ID, ArtifactID: artifactKeep.ID, Name: "keep"},
	} {
		require.NoError(t, fixture.TagRepository.Create(ctx, tagObj))
	}

	// An empty list is a no-op.
	require.NoError(t, fixture.TagRepository.DeleteByArtifactIDs(ctx, nil))
	require.NoError(t, fixture.TagRepository.DeleteByArtifactIDs(ctx, []string{}))

	require.NoError(t, fixture.TagRepository.DeleteByArtifactIDs(ctx, []string{string(artifactOne.ID), string(artifactTwo.ID)}))

	_, err := fixture.TagRepository.GetByArtifactID(ctx, string(fixture.Repository.ID), string(artifactOne.ID))
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	_, err = fixture.TagRepository.GetByArtifactID(ctx, string(fixture.Repository.ID), string(artifactTwo.ID))
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	got, err := fixture.TagRepository.GetByArtifactID(ctx, string(fixture.Repository.ID), string(artifactKeep.ID))
	require.NoError(t, err)
	require.Equal(t, "keep", got.Name)

	repositoryObj, err := query.Q.Repository.WithContext(ctx).Where(query.Repository.ID.Eq(fixture.Repository.ID)).First()
	require.NoError(t, err)
	require.Equal(t, int64(1), repositoryObj.TagCount)
	namespaceObj, err := query.Q.Namespace.WithContext(ctx).Where(query.Namespace.ID.Eq(fixture.Namespace.ID)).First()
	require.NoError(t, err)
	require.Equal(t, int64(1), namespaceObj.TagCount)

	// Artifact IDs without tags are ignored.
	require.NoError(t, fixture.TagRepository.DeleteByArtifactIDs(ctx, []string{string(ulid.NewString())}))
}

func TestTagListTagNamesPagination(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()
	artifactObj := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), "sha256:tag-names-pagination")
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, artifactObj))

	for _, name := range []string{"zulu", "alpha", "mike"} {
		require.NoError(t, fixture.TagRepository.Create(ctx, &models.Tag{
			ID:           ulid.NewString(),
			RepositoryID: fixture.Repository.ID,
			ArtifactID:   artifactObj.ID,
			Name:         name,
		}))
	}

	tags, err := fixture.TagRepository.ListTagNames(ctx, string(fixture.Repository.ID), "", 2)
	require.NoError(t, err)
	require.Len(t, tags, 2)
	require.Equal(t, "alpha", tags[0].Name)
	require.Equal(t, "mike", tags[1].Name)

	tags, err = fixture.TagRepository.ListTagNames(ctx, string(fixture.Repository.ID), "mike", 2)
	require.NoError(t, err)
	require.Len(t, tags, 1)
	require.Equal(t, "zulu", tags[0].Name)

	tags, err = fixture.TagRepository.ListTagNames(ctx, string(fixture.Repository.ID), "zulu", 2)
	require.NoError(t, err)
	require.Empty(t, tags)
}
