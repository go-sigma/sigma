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

	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	reporegistry "github.com/go-sigma/sigma/pkg/dal/repository/registry"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestNewBlobRepository(t *testing.T) {
	require.NotNil(t, reporegistry.NewBlob())
	require.NotNil(t, reporegistry.NewBlob(query.Q))
}

func TestBlobFindDeletableWithCursorSQLiteSQL(t *testing.T) {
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
	_, err := reporegistry.NewBlob(dryRunQuery).
		FindDeletableWithCursor(t.Context(), before, "01ARZ3NDEKTSV4RRFFQ69G5FAV", 10)
	require.NoError(t, err)

	require.Equal(t, "SELECT * FROM `blobs` WHERE `blobs`.`id` > \"<binary>\" AND (`blobs`.`last_pull` < 1234567890 OR (`blobs`.`last_pull` IS NULL AND `blobs`.`updated_at` < 1234567890)) AND NOT EXISTS (SELECT `artifacts`.`id` FROM `artifacts` INNER JOIN `artifact_blobs` ON `artifacts`.`id` = `artifact_blobs`.`artifact_id` WHERE `artifact_blobs`.`blob_id` = `blobs`.`id` AND `artifacts`.`deleted_at` = 0) AND `blobs`.`deleted_at` = 0 ORDER BY `blobs`.`id` LIMIT 10", sqlLogger.sql)
}

func TestBlobFindAssociateWithArtifactSQLiteSQL(t *testing.T) {
	testkit.RequireSQLiteDialect(t)

	digCon := testkit.InitRepository(t)
	require.NotNil(t, digCon)

	sqlLogger := &captureSQLLogger{Interface: logger.Discard}
	dryRunDB := query.Q.UnderlyingDB().Session(&gorm.Session{
		DryRun: true,
		Logger: sqlLogger,
	})
	dryRunQuery := query.Use(dryRunDB)

	_, err := reporegistry.NewBlob(dryRunQuery).
		FindAssociateWithArtifact(t.Context(), []string{"01ARZ3NDEKTSV4RRFFQ69G5FAV", "01ARZ3NDEKTSV4RRFFQ69G5FAW", "01ARZ3NDEKTSV4RRFFQ69G5FAX"})
	require.NoError(t, err)

	require.Equal(t, "SELECT * FROM `blobs` WHERE `blobs`.`id` IN (\"<binary>\",\"<binary>\",\"<binary>\") AND EXISTS (SELECT `artifacts`.`id` FROM `artifacts` INNER JOIN `artifact_blobs` ON `artifacts`.`id` = `artifact_blobs`.`artifact_id` WHERE `artifact_blobs`.`blob_id` = `blobs`.`id` AND `artifacts`.`deleted_at` = 0) AND `blobs`.`deleted_at` = 0", sqlLogger.sql)
}

func TestBlobRepository(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()
	repoBlob := fixture.BlobRepository
	repoArtifact := fixture.ArtifactRepository
	oldUpdatedAt := time.Now().Add(-2 * time.Hour).UnixMilli()
	blobOne := &models.Blob{
		ID:          ulid.NewString(),
		Digest:      "sha256:blob-one",
		Size:        123,
		ContentType: "application/octet-stream",
		UpdatedAt:   oldUpdatedAt,
	}
	blobTwo := &models.Blob{
		ID:          ulid.NewString(),
		Digest:      "sha256:blob-two",
		Size:        234,
		ContentType: "application/octet-stream",
		UpdatedAt:   oldUpdatedAt,
	}
	require.NoError(t, repoBlob.Create(ctx, blobOne))
	require.NoError(t, repoBlob.Create(ctx, blobTwo))

	got, err := repoBlob.FindByDigest(ctx, blobOne.Digest)
	require.NoError(t, err)
	require.Equal(t, blobOne.Size, got.Size)

	blobs, err := repoBlob.FindByDigests(ctx, []string{blobOne.Digest, blobTwo.Digest})
	require.NoError(t, err)
	require.Len(t, blobs, 2)

	exists, err := repoBlob.Exists(ctx, blobOne.Digest)
	require.NoError(t, err)
	require.True(t, exists)
	exists, err = repoBlob.Exists(ctx, "sha256:missing")
	require.NoError(t, err)
	require.False(t, exists)

	oldBlobs, err := repoBlob.FindWithLastPull(ctx, time.Now().UnixMilli(), "", 10)
	require.NoError(t, err)
	require.Len(t, oldBlobs, 2)

	artifactObj := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), "sha256:artifact-with-blob")
	require.NoError(t, repoArtifact.Create(ctx, artifactObj))
	require.NoError(t, repoArtifact.AssociateBlobs(ctx, artifactObj, []*models.Blob{blobOne}))
	associatedIDs, err := repoBlob.FindAssociateWithArtifact(ctx, []string{string(blobOne.ID), string(blobTwo.ID)})
	require.NoError(t, err)
	require.Equal(t, []string{string(blobOne.ID)}, associatedIDs)

	exists, err = repoBlob.ExistsInRepository(ctx, string(fixture.Repository.ID), blobOne.Digest)
	require.NoError(t, err)
	require.True(t, exists)
	exists, err = repoBlob.ExistsInRepository(ctx, string(fixture.Repository.ID), blobTwo.Digest)
	require.NoError(t, err)
	require.False(t, exists)
	exists, err = repoBlob.ExistsInRepository(ctx, string(ulid.NewString()), blobOne.Digest)
	require.NoError(t, err)
	require.False(t, exists)

	require.NoError(t, repoBlob.Incr(ctx, string(blobOne.ID)))
	got, err = repoBlob.FindByDigest(ctx, blobOne.Digest)
	require.NoError(t, err)
	require.Equal(t, uint(1), got.PullTimes)
	require.NotZero(t, got.LastPull)

	require.NoError(t, repoBlob.DeleteByID(ctx, string(blobTwo.ID)))
	err = repoBlob.DeleteByID(ctx, string(ulid.NewString()))
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestBlobRepositoryUpload(t *testing.T) {
	testkit.InitRepository(t)

	ctx := t.Context()
	repoBlob := reporegistry.NewBlob()
	uploadID := ulid.NewString()
	partOne := &models.BlobUpload{
		ID:         ulid.NewString(),
		UploadID:   string(uploadID),
		PartNumber: 1,
		Etag:       "etag-1",
		Repository: "library/alpine",
		FileID:     "file-1",
		Size:       10,
	}
	partTwo := &models.BlobUpload{
		ID:         ulid.NewString(),
		UploadID:   string(uploadID),
		PartNumber: 2,
		Etag:       "etag-2",
		Repository: "library/alpine",
		FileID:     "file-2",
		Size:       20,
	}
	require.NoError(t, repoBlob.UploadCreate(ctx, partOne))
	require.NoError(t, repoBlob.UploadCreate(ctx, partTwo))

	lastPart, err := repoBlob.UploadGetLastPart(ctx, string(uploadID))
	require.NoError(t, err)
	require.Equal(t, partTwo.ID, lastPart.ID)

	parts, err := repoBlob.UploadFindAllByUploadID(ctx, string(uploadID))
	require.NoError(t, err)
	require.Equal(t, []int32{1, 2}, []int32{parts[0].PartNumber, parts[1].PartNumber})

	totalSize, err := repoBlob.UploadTotalSizeByUploadID(ctx, string(uploadID))
	require.NoError(t, err)
	require.Equal(t, int64(30), totalSize)

	etags, err := repoBlob.UploadTotalEtagsByUploadID(ctx, string(uploadID))
	require.NoError(t, err)
	require.Equal(t, []string{"etag-2"}, etags)

	require.NoError(t, repoBlob.UploadDeleteByUploadID(ctx, string(uploadID)))
	parts, err = repoBlob.UploadFindAllByUploadID(ctx, string(uploadID))
	require.NoError(t, err)
	require.Empty(t, parts)
}
