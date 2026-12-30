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

package registry

import (
	"context"
	"errors"
	"time"

	"gorm.io/gen"
	"gorm.io/gen/field"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

//go:generate go tool mockgen -destination=mocks/blob_mocks.go -package=mocks github.com/go-sigma/sigma/pkg/dal/repository/registry Blob

// Blob defines blob repository operations
type Blob interface {
	// Create creates a new blob
	Create(ctx context.Context, blob *models.Blob) error
	// UploadCreate creates a new blob upload
	UploadCreate(ctx context.Context, blobUpload *models.BlobUpload) error
	// UploadGetLastPart gets the last uploaded part with the specified upload ID
	UploadGetLastPart(ctx context.Context, uploadID string) (*models.BlobUpload, error)
	// UploadFindAllByUploadID finds all blob upload parts with the specified upload ID
	UploadFindAllByUploadID(ctx context.Context, uploadID string) ([]*models.BlobUpload, error)
	// UploadTotalSizeByUploadID gets the total uploaded size with the specified upload ID
	UploadTotalSizeByUploadID(ctx context.Context, uploadID string) (int64, error)
	// UploadTotalEtagsByUploadID gets uploaded part etags with the specified upload ID
	UploadTotalEtagsByUploadID(ctx context.Context, uploadID string) ([]string, error)
	// UploadDeleteByUploadID deletes all blob upload parts with the specified upload ID
	UploadDeleteByUploadID(ctx context.Context, uploadID string) error
	// UploadTotalSizeByRepository gets the total pending upload size for the repository
	UploadTotalSizeByRepository(ctx context.Context, repository string) (int64, error)
	// UploadTotalSizeByNamespace gets the total pending upload size for repositories in the namespace
	UploadTotalSizeByNamespace(ctx context.Context, namespace string) (int64, error)
	// UploadListExpiredIDs lists upload IDs whose latest part was updated before the given time
	UploadListExpiredIDs(ctx context.Context, before int64, limit int) ([]string, error)
	// FindWithLastPull finds blobs older than the given pull or update time with cursor pagination
	FindWithLastPull(ctx context.Context, before int64, last string, limit int64) ([]*models.Blob, error)
	// FindDeletableWithCursor finds blobs that are not referenced by any live artifact with cursor pagination
	FindDeletableWithCursor(ctx context.Context, before int64, last string, limit int64) ([]*models.Blob, error)
	// FindAssociateWithArtifact finds blob IDs that are still associated with live artifacts
	FindAssociateWithArtifact(ctx context.Context, ids []string) ([]string, error)
	// FindByDigest finds the blob with the specified digest
	FindByDigest(ctx context.Context, digest string) (*models.Blob, error)
	// FindByDigests finds blobs with the specified digests
	FindByDigests(ctx context.Context, digests []string) ([]*models.Blob, error)
	// Exists checks whether the blob with the specified digest exists
	Exists(ctx context.Context, digest string) (bool, error)
	// ExistsInRepository checks whether the blob with the specified digest is referenced
	// by an artifact in the repository
	ExistsInRepository(ctx context.Context, repositoryID, digest string) (bool, error)
	// Incr increases the blob pull count
	Incr(ctx context.Context, id string) error
	// DeleteByID deletes the blob with the specified blob ID
	DeleteByID(ctx context.Context, id string) error
}

var _ Blob = &blobRepository{}

type blobRepository struct {
	tx *query.Query
}

// NewBlob creates a new blob repository with the optional query transaction
func NewBlob(txs ...*query.Query) Blob {
	tx := query.Q
	if len(txs) > 0 {
		tx = txs[0]
	}
	return &blobRepository{
		tx: tx,
	}
}

// Create creates a new blob
func (s *blobRepository) Create(ctx context.Context, blob *models.Blob) error {
	return s.tx.Blob.WithContext(ctx).Create(blob)
}

// UploadCreate creates a new blob upload
func (s *blobRepository) UploadCreate(ctx context.Context, blobUpload *models.BlobUpload) error {
	return s.tx.BlobUpload.WithContext(ctx).Create(blobUpload)
}

// UploadGetLastPart gets the last uploaded part with the specified upload ID
func (s *blobRepository) UploadGetLastPart(ctx context.Context, uploadID string) (*models.BlobUpload, error) {
	return s.tx.BlobUpload.WithContext(ctx).
		Where(s.tx.BlobUpload.UploadID.Eq(uploadID)).
		Order(s.tx.BlobUpload.PartNumber.Desc()).First()
}

// UploadFindAllByUploadID finds all blob upload parts with the specified upload ID
func (s *blobRepository) UploadFindAllByUploadID(ctx context.Context, uploadID string) ([]*models.BlobUpload, error) {
	return s.tx.BlobUpload.WithContext(ctx).
		Where(s.tx.BlobUpload.UploadID.Eq(uploadID)).
		Order(s.tx.BlobUpload.PartNumber).Find()
}

// UploadTotalSizeByUploadID gets the total uploaded size with the specified upload ID
func (s *blobRepository) UploadTotalSizeByUploadID(ctx context.Context, uploadID string) (int64, error) {
	blobUploads, err := s.UploadFindAllByUploadID(ctx, uploadID)
	if err != nil {
		return 0, err
	}
	var totalSize int64
	for _, blobUpload := range blobUploads {
		totalSize += blobUpload.Size
	}
	return totalSize, nil
}

// UploadTotalEtagsByUploadID gets uploaded part etags with the specified upload ID
func (s *blobRepository) UploadTotalEtagsByUploadID(ctx context.Context, uploadID string) ([]string, error) {
	blobUploads, err := s.UploadFindAllByUploadID(ctx, uploadID)
	if err != nil {
		return nil, err
	}
	etags := make([]string, 0, len(blobUploads))
	for _, blobUpload := range blobUploads {
		etags = append(etags, blobUpload.Etag)
	}
	if len(etags) == 1 {
		return []string{}, nil
	}
	return etags[1:], nil
}

// UploadDeleteByUploadID deletes all blob upload parts with the specified upload ID
func (s *blobRepository) UploadDeleteByUploadID(ctx context.Context, uploadID string) error {
	_, err := s.tx.BlobUpload.WithContext(ctx).
		Where(s.tx.BlobUpload.UploadID.Eq(uploadID)).
		Delete()
	return err
}

// UploadTotalSizeByRepository gets the total pending upload size for the repository.
func (s *blobRepository) UploadTotalSizeByRepository(ctx context.Context, repository string) (int64, error) {
	var row struct {
		Total int64
	}
	err := s.tx.UnderlyingDB().WithContext(ctx).
		Table("blob_uploads").
		Select("COALESCE(SUM(size), 0) AS total").
		Where("repository = ? AND deleted_at = 0", repository).
		Scan(&row).Error
	return row.Total, err
}

// UploadTotalSizeByNamespace gets the total pending upload size for repositories in the namespace.
func (s *blobRepository) UploadTotalSizeByNamespace(ctx context.Context, namespace string) (int64, error) {
	var row struct {
		Total int64
	}
	err := s.tx.UnderlyingDB().WithContext(ctx).
		Table("blob_uploads").
		Select("COALESCE(SUM(size), 0) AS total").
		Where("repository LIKE ? AND deleted_at = 0", namespace+"/%").
		Scan(&row).Error
	return row.Total, err
}

// UploadListExpiredIDs lists upload IDs whose latest part was updated before the given time.
func (s *blobRepository) UploadListExpiredIDs(ctx context.Context, before int64, limit int) ([]string, error) {
	if limit <= 0 {
		return nil, nil
	}
	var rows []struct {
		UploadID string
	}
	err := s.tx.UnderlyingDB().WithContext(ctx).
		Table("blob_uploads").
		Select("upload_id").
		Where("deleted_at = 0").
		Group("upload_id").
		Having("MAX(updated_at) < ?", before).
		Limit(limit).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.UploadID)
	}
	return ids, nil
}

// FindWithLastPull finds blobs older than the given pull or update time with cursor pagination
func (s *blobRepository) FindWithLastPull(ctx context.Context, before int64, last string, limit int64) ([]*models.Blob, error) {
	return s.tx.Blob.WithContext(ctx).
		Where(s.tx.Blob.ID.Gt(ulid.ID(last))).
		Where(s.tx.Blob.LastPull.Lt(before)).
		Or(s.tx.Blob.LastPull.IsNull(), s.tx.Blob.UpdatedAt.Lt(before)).
		Limit(int(limit)).Order(s.tx.Blob.ID).Find()
}

// FindDeletableWithCursor finds blobs that are not referenced by any live artifact with cursor pagination
func (s *blobRepository) FindDeletableWithCursor(ctx context.Context, before int64, last string, limit int64) ([]*models.Blob, error) {
	artifactBlobs := artifactBlobsJoinTable{}
	artifactID := field.NewString(artifactBlobs.TableName(), "artifact_id")
	blobID := field.NewString(artifactBlobs.TableName(), "blob_id")
	associateSubQuery := s.tx.Artifact.WithContext(ctx).
		Select(s.tx.Artifact.ID).
		Join(artifactBlobs, s.tx.Artifact.ID.EqCol(artifactID)).
		Where(blobID.EqCol(s.tx.Blob.ID))

	return s.tx.Blob.WithContext(ctx).
		Where(s.tx.Blob.ID.Gt(ulid.ID(last))).
		Where(field.Or(
			s.tx.Blob.LastPull.Lt(before),
			field.And(s.tx.Blob.LastPull.IsNull(), s.tx.Blob.UpdatedAt.Lt(before)),
		)).
		Not(gen.Exists(associateSubQuery)).
		Limit(int(limit)).
		Order(s.tx.Blob.ID).
		Find()
}

// FindAssociateWithArtifact finds blob IDs that are still associated with live artifacts
func (s *blobRepository) FindAssociateWithArtifact(ctx context.Context, ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	artifactBlobs := artifactBlobsJoinTable{}
	artifactID := field.NewString(artifactBlobs.TableName(), "artifact_id")
	blobID := field.NewString(artifactBlobs.TableName(), "blob_id")
	associateSubQuery := s.tx.Artifact.WithContext(ctx).
		Select(s.tx.Artifact.ID).
		Join(artifactBlobs, s.tx.Artifact.ID.EqCol(artifactID)).
		Where(blobID.EqCol(s.tx.Blob.ID))

	blobs, err := s.tx.Blob.WithContext(ctx).
		Where(s.tx.Blob.ID.In(ulid.Values(ids)...)).
		Where(gen.Exists(associateSubQuery)).
		Find()
	if err != nil {
		return nil, err
	}
	result := make([]string, 0, len(blobs))
	for _, blob := range blobs {
		result = append(result, string(blob.ID))
	}
	return result, err
}

// FindByDigest finds the blob with the specified digest
func (s *blobRepository) FindByDigest(ctx context.Context, digest string) (*models.Blob, error) {
	return s.tx.Blob.WithContext(ctx).Where(s.tx.Blob.Digest.Eq(digest)).First()
}

// FindByDigests finds blobs with the specified digests
func (s *blobRepository) FindByDigests(ctx context.Context, digests []string) ([]*models.Blob, error) {
	return s.tx.Blob.WithContext(ctx).Where(s.tx.Blob.Digest.In(digests...)).Find()
}

// Exists checks whether the blob with the specified digest exists
func (s *blobRepository) Exists(ctx context.Context, digest string) (bool, error) {
	blob, err := s.tx.Blob.WithContext(ctx).Where(s.tx.Blob.Digest.Eq(digest)).First()
	if err != nil && errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	return blob != nil, err
}

// ExistsInRepository checks whether the blob with the specified digest is referenced by
// an artifact in the repository
func (s *blobRepository) ExistsInRepository(ctx context.Context, repositoryID, digest string) (bool, error) {
	artifactBlobs := artifactBlobsJoinTable{}
	artifactID := field.NewString(artifactBlobs.TableName(), "artifact_id")
	blobID := field.NewString(artifactBlobs.TableName(), "blob_id")
	associateSubQuery := s.tx.Artifact.WithContext(ctx).
		Select(s.tx.Artifact.ID).
		Join(artifactBlobs, s.tx.Artifact.ID.EqCol(artifactID)).
		Where(blobID.EqCol(s.tx.Blob.ID)).
		Where(s.tx.Artifact.RepositoryID.Eq(ulid.ID(repositoryID)))

	count, err := s.tx.Blob.WithContext(ctx).
		Where(s.tx.Blob.Digest.Eq(digest)).
		Where(gen.Exists(associateSubQuery)).
		Count()
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// Incr increases the blob pull count
func (s *blobRepository) Incr(ctx context.Context, id string) error {
	_, err := s.tx.Blob.WithContext(ctx).Where(s.tx.Blob.ID.Eq(ulid.ID(id))).
		UpdateColumns(map[string]any{
			"pull_times": gorm.Expr("pull_times + ?", 1),
			"last_pull":  time.Now().UnixMilli(),
		})
	return err
}

// DeleteByID deletes the blob with the specified blob ID
func (s *blobRepository) DeleteByID(ctx context.Context, id string) error {
	matched, err := s.tx.Blob.WithContext(ctx).Where(s.tx.Blob.ID.Eq(ulid.ID(id))).Delete()
	if err != nil {
		return err
	}
	if matched.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
