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

package upload

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/distribution/reference"
	"github.com/opencontainers/go-digest"
	"go.uber.org/dig"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	reponamespace "github.com/go-sigma/sigma/pkg/dal/repository/namespace"
	reporegistry "github.com/go-sigma/sigma/pkg/dal/repository/registry"
	sigmareference "github.com/go-sigma/sigma/pkg/distribution/reference"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	"github.com/go-sigma/sigma/pkg/storage"
	"github.com/go-sigma/sigma/pkg/utils"
	"github.com/go-sigma/sigma/pkg/utils/counter"
	"github.com/go-sigma/sigma/pkg/utils/hash"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

//go:generate go tool mockgen -mock_names Service=MockDistributionUploadService -destination=mocks/upload_mocks.go -package=mocks github.com/go-sigma/sigma/pkg/service/distribution/upload Service

// Service encapsulates distribution blob upload business logic.
type Service interface {
	// GetNamespaceByName gets a namespace by name (used by handler for auth check).
	GetNamespaceByName(ctx context.Context, name string) (*models.Namespace, error)
	// CanMountBlob reports whether the blob is referenced by an artifact in the source
	// repository, so it can be mounted instead of uploaded again.
	CanMountBlob(ctx context.Context, sourceRepository, digestStr string) (bool, error)
	// PostUpload starts a new upload session. If digestStr is non-empty, performs a single-shot upload.
	// Returns the upload ID.
	PostUpload(ctx context.Context, repositoryName string, digestStr string, body io.Reader, contentType string) (string, error)
	// PatchUpload appends data to an upload session. Returns (sizeBefore, sizeUploaded, error).
	PatchUpload(ctx context.Context, uploadID string, body io.Reader, repositoryName string) (int64, int64, error)
	// PutUpload completes an upload session and commits the blob. Returns (sizeBefore, sizeUploaded, error).
	PutUpload(ctx context.Context, uploadID string, digestStr string, body io.Reader, repositoryName string, contentType string, contentLength int64) (int64, int64, error)
	// GetUpload gets upload status for the given repository.
	GetUpload(ctx context.Context, uploadID string, repositoryName string) (*models.BlobUpload, error)
	// DeleteUpload cancels an upload session for the given repository.
	DeleteUpload(ctx context.Context, uploadID string, repositoryName string) error
	// CleanupExpiredUploads aborts and removes upload sessions inactive past the TTL.
	CleanupExpiredUploads(ctx context.Context, limit int) (int, error)
}

type service struct {
	dig.In

	Config       *config.Configuration
	RepoBlob     reporegistry.Blob
	RepoRegistry reporegistry.Repository
	RepoNs       reponamespace.Namespace
	QuotaUsage   reporegistry.QuotaUsage
	Storage      storage.StorageDriver
}

func NewService(params service) Service {
	return &params
}

// globalCapacity returns the configured global physical capacity (0 = unlimited).
func (s *service) globalCapacity() int64 {
	if s.Config == nil {
		return 0
	}
	return s.Config.Storage.Capacity.Bytes()
}

func (s *service) quotaUsage() reporegistry.QuotaUsage {
	if s.QuotaUsage != nil {
		return s.QuotaUsage
	}
	return reporegistry.NewQuotaUsage()
}

func (s *service) releaseGlobal(ctx context.Context, delta int64) {
	if delta <= 0 {
		return
	}
	if err := s.quotaUsage().ReleaseGlobal(ctx, delta); err != nil {
		slog.Error("release global upload reservation failed", "err", err, "delta", delta)
	}
}

func (s *service) uploadMaxSize() int64 {
	if s.Config == nil || s.Config.Upload.MaxSize.Bytes() <= 0 {
		return 0
	}
	return s.Config.Upload.MaxSize.Bytes()
}

func (s *service) uploadSessionTTL() time.Duration {
	if s.Config == nil {
		return 0
	}
	return s.Config.Upload.SessionTTL
}

// uploadQuotaReader enforces the remaining upload session/scope allowance and reserves
// global physical capacity for every chunk read from the request body.
type uploadQuotaReader struct {
	ctx       context.Context
	reader    io.Reader
	quota     reporegistry.QuotaUsage
	capacity  int64
	remaining int64
	read      int64
	reserved  int64
	err       error
}

func (r *uploadQuotaReader) Read(p []byte) (int, error) {
	if r.err != nil {
		return 0, r.err
	}
	if r.read >= r.remaining {
		var probe [1]byte
		n, err := r.reader.Read(probe[:])
		if n > 0 {
			r.err = errcode.HTTPErrCodeBadRequest.Detail("upload session size or quota exceeded")
			return 0, r.err
		}
		return 0, err
	}
	if int64(len(p)) > r.remaining-r.read {
		p = p[:int(r.remaining-r.read)]
	}
	n, err := r.reader.Read(p)
	if n > 0 {
		if reserveErr := r.quota.ReserveGlobal(r.ctx, int64(n), r.capacity); reserveErr != nil {
			r.err = reserveErr
			return 0, reserveErr
		}
		r.reserved += int64(n)
		r.read += int64(n)
	}
	return n, err
}

func (s *service) newUploadQuotaReader(ctx context.Context, body io.Reader, remaining int64) *uploadQuotaReader {
	return &uploadQuotaReader{
		ctx:       ctx,
		reader:    body,
		quota:     s.quotaUsage(),
		capacity:  s.globalCapacity(),
		remaining: remaining,
	}
}

// uploadAdditionalLimit returns the maximum additional bytes the current upload session may
// receive based on the session cap, namespace quota, repository quota and pending uploads.
func (s *service) uploadAdditionalLimit(ctx context.Context, repositoryName string, sizeBefore int64) (int64, error) {
	limit := int64(1<<62 - 1)
	if maxSize := s.uploadMaxSize(); maxSize > 0 {
		remaining := maxSize - sizeBefore
		if remaining <= 0 {
			return 0, errcode.HTTPErrCodeBadRequest.Detail("upload session size limit exceeded")
		}
		limit = min(limit, remaining)
	}
	_, namespaceName, _, _, err := sigmareference.Parse(repositoryName)
	if err == nil && s.RepoNs != nil && s.RepoBlob != nil {
		namespaceObj, getErr := s.RepoNs.GetByName(ctx, namespaceName)
		if getErr == nil && namespaceObj.SizeLimit > 0 {
			pending, pendingErr := s.RepoBlob.UploadTotalSizeByNamespace(ctx, namespaceName)
			if pendingErr != nil {
				return 0, errcode.DSErrCodeUnknown
			}
			remaining := namespaceObj.SizeLimit - namespaceObj.Size - pending
			if remaining <= 0 {
				return 0, errcode.GenDSErrCodeResourceSizeQuotaExceedNamespace(namespaceObj.Name, namespaceObj.Size+pending, namespaceObj.SizeLimit, 1)
			}
			limit = min(limit, remaining)
		}
	}
	if s.RepoRegistry != nil && s.RepoBlob != nil {
		repositoryObj, getErr := s.RepoRegistry.GetByName(ctx, repositoryName)
		if getErr == nil && repositoryObj.SizeLimit > 0 {
			pending, pendingErr := s.RepoBlob.UploadTotalSizeByRepository(ctx, repositoryName)
			if pendingErr != nil {
				return 0, errcode.DSErrCodeUnknown
			}
			remaining := repositoryObj.SizeLimit - repositoryObj.Size - pending
			if remaining <= 0 {
				return 0, errcode.GenDSErrCodeResourceSizeQuotaExceedRepository(repositoryObj.Name, repositoryObj.Size+pending, repositoryObj.SizeLimit, 1)
			}
			limit = min(limit, remaining)
		}
	}
	return limit, nil
}

// abortUploadSession aborts the storage upload, deletes upload rows and releases the
// global capacity reserved by the session's parts.
func (s *service) abortUploadSession(ctx context.Context, uploadObj *models.BlobUpload) error {
	total, err := s.RepoBlob.UploadTotalSizeByUploadID(ctx, uploadObj.UploadID)
	if err != nil {
		return err
	}
	srcPath := fmt.Sprintf("%s/%s", consts.BlobUploads, uploadObj.FileID)
	if err = s.Storage.AbortUpload(ctx, srcPath, uploadObj.UploadID); err != nil {
		return err
	}
	if err = s.RepoBlob.UploadDeleteByUploadID(ctx, uploadObj.UploadID); err != nil {
		return err
	}
	s.releaseGlobal(ctx, total)
	return nil
}

// createBlobAndReserve creates the blob row and reserves its global capacity in
// one transaction. The row exists before the object is moved into place, so
// SUM(blobs.size) always includes reserved bytes and SyncGlobal cannot erase an
// in-flight reservation.
func (s *service) createBlobAndReserve(ctx context.Context, blob *models.Blob) error {
	return query.Q.Transaction(func(tx *query.Query) error {
		if err := reporegistry.NewQuotaUsage(tx).ReserveGlobal(ctx, blob.Size, s.globalCapacity()); err != nil {
			return err
		}
		return reporegistry.NewBlob(tx).Create(ctx, blob)
	})
}

// createBlobFromUpload creates the blob row and removes the reserved upload part rows in
// one transaction. The bytes were already reserved while the upload parts were written, so
// the global counter does not change at commit.
func (s *service) createBlobFromUpload(ctx context.Context, blob *models.Blob, uploadID string) error {
	return query.Q.Transaction(func(tx *query.Query) error {
		if err := reporegistry.NewBlob(tx).Create(ctx, blob); err != nil {
			return err
		}
		return reporegistry.NewBlob(tx).UploadDeleteByUploadID(ctx, uploadID)
	})
}

// discardCommittedUpload removes the temporary object of an already committed multipart
// upload, deletes its rows and releases the reserved global capacity.
func (s *service) discardCommittedUpload(ctx context.Context, uploadObj *models.BlobUpload, srcPath string, totalSize int64) {
	if err := s.Storage.Delete(ctx, srcPath); err != nil {
		slog.Warn("delete discarded upload object failed", "err", err, "path", srcPath)
	}
	if err := s.RepoBlob.UploadDeleteByUploadID(ctx, uploadObj.UploadID); err != nil {
		slog.Error("delete discarded upload rows failed", "err", err, "upload_id", uploadObj.UploadID)
		return
	}
	s.releaseGlobal(ctx, totalSize)
}

// deleteBlobObjectUnlessPresent removes the final object after a failed
// reservation, unless a concurrent upload already committed a row for the same
// digest (in which case the object belongs to that row).
func (s *service) deleteBlobObjectUnlessPresent(ctx context.Context, dgest digest.Digest) {
	cleanupCtx := context.WithoutCancel(ctx)
	exists, err := s.RepoBlob.Exists(cleanupCtx, dgest.String())
	if err != nil {
		slog.Error("check blob before object cleanup failed", "err", err, "digest", dgest.String())
		return
	}
	if exists {
		return
	}
	if err = s.Storage.Delete(cleanupCtx, utils.GenBlobPathByDigest(dgest)); err != nil {
		slog.Error("delete orphan blob object failed", "err", err, "digest", dgest.String())
	}
}

// checkScopeAdmission performs a best-effort per-scope size check before the
// blob is committed. The exact check happens on manifest push.
func (s *service) checkScopeAdmission(ctx context.Context, repositoryName string, delta int64) error {
	if delta <= 0 {
		return nil
	}
	_, namespaceName, _, _, err := sigmareference.Parse(repositoryName)
	if err == nil && s.RepoNs != nil {
		namespaceObj, getErr := s.RepoNs.GetByName(ctx, namespaceName)
		if getErr == nil && namespaceObj.SizeLimit > 0 && namespaceObj.Size+delta > namespaceObj.SizeLimit {
			return errcode.GenDSErrCodeResourceSizeQuotaExceedNamespace(namespaceObj.Name, namespaceObj.Size, namespaceObj.SizeLimit, delta)
		}
	}
	if s.RepoRegistry == nil {
		return nil
	}
	repositoryObj, err := s.RepoRegistry.GetByName(ctx, repositoryName)
	if err == nil && repositoryObj.SizeLimit > 0 && repositoryObj.Size+delta > repositoryObj.SizeLimit {
		return errcode.GenDSErrCodeResourceSizeQuotaExceedRepository(repositoryObj.Name, repositoryObj.Size, repositoryObj.SizeLimit, delta)
	}
	return nil
}

// GetNamespaceByName gets a namespace by name.
func (s *service) GetNamespaceByName(ctx context.Context, name string) (*models.Namespace, error) {
	return s.RepoNs.GetByName(ctx, name)
}

// CanMountBlob reports whether the blob is referenced by an artifact in the source
// repository, so it can be mounted instead of uploaded again.
func (s *service) CanMountBlob(ctx context.Context, sourceRepository, digestStr string) (bool, error) {
	repositoryObj, err := s.RepoRegistry.GetByName(ctx, sourceRepository)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}
	return s.RepoBlob.ExistsInRepository(ctx, string(repositoryObj.ID), digestStr)
}

// PostUpload starts a new upload session. If digestStr is non-empty, performs a single-shot upload.
func (s *service) PostUpload(ctx context.Context, repositoryName string, digestStr string, body io.Reader, contentType string) (string, error) {
	// fileID is the filename that upload to the blob_uploads
	fileID := ulid.NewString()

	// according to the docker registry api, if the digest is provided, the upload is complete
	if digestStr != "" {
		dgest, err := digest.Parse(digestStr)
		if err != nil {
			slog.Error("parse digest failed", "err", err, "digest", digestStr)
			return "", errcode.DSErrCodeBlobUploadInvalid
		}

		verifier := dgest.Verifier()
		countReader := counter.NewCounter(io.TeeReader(body, verifier))

		srcPath := fmt.Sprintf("%s/%s", consts.BlobUploads, fileID)
		err = s.Storage.Upload(ctx, srcPath, countReader)
		if err != nil {
			slog.Error("upload blob failed", "err", err)
			return "", errcode.DSErrCodeBlobUploadInvalid
		}
		if !verifier.Verified() {
			slog.Error("single-shot blob upload digest mismatch", "digest", dgest.String())
			_ = s.Storage.Delete(ctx, srcPath)
			return "", errcode.DSErrCodeBlobUploadDigestMismatch
		}
		size := countReader.Count()

		exists, existErr := s.RepoBlob.Exists(ctx, dgest.String())
		if existErr != nil {
			slog.Error("check blob exist failed", "err", existErr, "digest", dgest.String())
			_ = s.Storage.Delete(ctx, srcPath)
			return "", errcode.DSErrCodeUnknown
		}
		if exists {
			// Dedupe hit: no new physical bytes, only clean up the temp object.
			if err = s.Storage.Delete(ctx, srcPath); err != nil {
				slog.Error("delete blob upload failed", "err", err)
				return "", errcode.DSErrCodeUnknown
			}
		} else {
			if err = s.checkScopeAdmission(ctx, repositoryName, size); err != nil {
				_ = s.Storage.Delete(ctx, srcPath)
				return "", err
			}
			blobObj := &models.Blob{
				ID:          ulid.NewString(),
				Digest:      dgest.String(),
				Size:        size,
				ContentType: contentType,
			}

			destPath := utils.GenBlobPathByDigest(dgest)
			if err = s.Storage.Move(ctx, srcPath, destPath); err != nil {
				slog.Error("move blob failed", "err", err)
				_ = s.Storage.Delete(ctx, srcPath)
				return "", errcode.DSErrCodeUnknown
			}
			// Create the row and reserve capacity only after the object is in
			// place, so an in-flight upload cannot be mistaken for a ready blob
			// by concurrent uploads or manifest pushes.
			if err = s.createBlobAndReserve(ctx, blobObj); err != nil {
				s.deleteBlobObjectUnlessPresent(ctx, dgest)
				return "", err
			}
			if err = s.Storage.Delete(ctx, srcPath); err != nil {
				// The blob is already at its final path and the row exists;
				// only the temporary object cleanup failed.
				slog.Error("delete blob upload failed", "err", err)
				return "", errcode.DSErrCodeUnknown
			}
		}
	}

	uploadID, err := s.Storage.CreateUploadID(ctx, fmt.Sprintf("%s/%s", consts.BlobUploads, fileID))
	if err != nil {
		slog.Error("create blob upload id failed", "err", err)
		return "", errcode.DSErrCodeUnknown
	}

	err = s.RepoBlob.UploadCreate(ctx, &models.BlobUpload{
		ID:         ulid.NewString(),
		PartNumber: 0,
		UploadID:   uploadID,
		Etag:       "fake",
		Repository: repositoryName,
		FileID:     string(fileID),
	})
	if err != nil {
		slog.Error("save blob upload record failed", "err", err)
		return "", errcode.DSErrCodeUnknown
	}

	return uploadID, nil
}

// getUploadForRepository loads the latest upload part and verifies that the
// session belongs to the repository addressed by the request.
func (s *service) getUploadForRepository(ctx context.Context, uploadID, repositoryName string) (*models.BlobUpload, error) {
	uploadObj, err := s.RepoBlob.UploadGetLastPart(ctx, uploadID)
	if err != nil {
		slog.Error("get blob upload record failed", "err", err)
		return nil, errcode.DSErrCodeUnknown
	}
	if uploadObj.Repository != repositoryName {
		slog.Warn("blob upload repository mismatch", "uploadID", uploadID, "repository", repositoryName)
		return nil, errcode.DSErrCodeBlobUploadUnknown
	}
	if ttl := s.uploadSessionTTL(); ttl > 0 {
		lastActivity := max(uploadObj.CreatedAt, uploadObj.UpdatedAt)
		if lastActivity > 0 && time.Now().UnixMilli()-lastActivity > ttl.Milliseconds() {
			slog.Info("blob upload session expired", "uploadID", uploadID)
			if err := s.abortUploadSession(ctx, uploadObj); err != nil {
				slog.Error("cleanup expired blob upload failed", "err", err, "upload_id", uploadID)
			}
			return nil, errcode.DSErrCodeBlobUploadUnknown
		}
	}
	return uploadObj, nil
}

// PatchUpload appends data to an upload session. Returns (sizeBefore, sizeUploaded, error).
func (s *service) PatchUpload(ctx context.Context, uploadID string, body io.Reader, repositoryName string) (int64, int64, error) {
	uploadObj, err := s.getUploadForRepository(ctx, uploadID, repositoryName)
	if err != nil {
		return 0, 0, err
	}

	sizeBefore, err := s.RepoBlob.UploadTotalSizeByUploadID(ctx, uploadID)
	if err != nil {
		slog.Error("get blob upload record failed", "err", err)
		return 0, 0, errcode.DSErrCodeUnknown
	}
	remaining, err := s.uploadAdditionalLimit(ctx, repositoryName, sizeBefore)
	if err != nil {
		return 0, 0, err
	}

	quotaReader := s.newUploadQuotaReader(ctx, body, remaining)

	path := fmt.Sprintf("%s/%s", consts.BlobUploads, uploadObj.FileID)
	etag, err := s.Storage.UploadPart(ctx, path, uploadObj.UploadID, uploadObj.PartNumber+1, quotaReader)
	if err != nil {
		s.releaseGlobal(ctx, quotaReader.reserved)
		if quotaReader.err != nil {
			if e, ok := errcode.AsType[errcode.ErrCode](quotaReader.err); ok {
				return 0, 0, e
			}
			return 0, 0, quotaReader.err
		}
		slog.Error("upload part failed", "err", err)
		return 0, 0, errcode.DSErrCodeUnknown
	}

	size := quotaReader.read
	err = s.RepoBlob.UploadCreate(ctx, &models.BlobUpload{
		ID:         ulid.NewString(),
		PartNumber: uploadObj.PartNumber + 1,
		UploadID:   uploadID,
		Etag:       strings.Trim(etag, "\""),
		Repository: repositoryName,
		FileID:     uploadObj.FileID,
		Size:       size,
	})
	if err != nil {
		s.releaseGlobal(ctx, quotaReader.reserved)
		slog.Error("save blob upload record failed", "err", err)
		return 0, 0, errcode.DSErrCodeUnknown
	}

	return sizeBefore, size, nil
}

// PutUpload completes an upload session and commits the blob. Returns (sizeBefore, sizeUploaded, error).
func (s *service) PutUpload(ctx context.Context, uploadID string, digestStr string, body io.Reader, repositoryName string, contentType string, contentLength int64) (int64, int64, error) {
	dgest, err := digest.Parse(digestStr)
	if err != nil {
		slog.Error("parse digest failed", "err", err, "digest", digestStr)
		return 0, 0, errcode.DSErrCodeDigestInvalid
	}

	uploadObj, err := s.getUploadForRepository(ctx, uploadID, repositoryName)
	if err != nil {
		return 0, 0, err
	}
	srcPath := fmt.Sprintf("%s/%s", consts.BlobUploads, uploadObj.FileID)

	exist, err := s.RepoBlob.Exists(ctx, dgest.String())
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		slog.Error("check blob exist failed", "err", err, "digest", dgest.String())
		return 0, 0, errcode.DSErrCodeUnknown
	}
	if exist {
		if err = s.abortUploadSession(ctx, uploadObj); err != nil {
			slog.Error("abort duplicate upload failed", "err", err)
			return 0, 0, errcode.DSErrCodeUnknown
		}
		return 0, 0, nil
	}

	if !reference.NameRegexp.MatchString(repositoryName) {
		slog.Error("invalid repository name", "repository", repositoryName)
		return 0, 0, errcode.DSErrCodeNameInvalid
	}

	etags, err := s.RepoBlob.UploadTotalEtagsByUploadID(ctx, uploadID)
	if err != nil {
		slog.Error("get blob upload etags failed", "err", err)
		return 0, 0, errcode.DSErrCodeUnknown
	}

	sizeBefore, err := s.RepoBlob.UploadTotalSizeByUploadID(ctx, uploadID)
	if err != nil {
		slog.Error("get blob upload size failed", "err", err)
		return 0, 0, errcode.DSErrCodeUnknown
	}

	var sizeUploaded int64
	if contentLength != 0 {
		remaining, limitErr := s.uploadAdditionalLimit(ctx, repositoryName, sizeBefore)
		if limitErr != nil {
			return 0, 0, limitErr
		}
		quotaReader := s.newUploadQuotaReader(ctx, body, remaining)
		etag, err := s.Storage.UploadPart(ctx, srcPath, uploadObj.UploadID, uploadObj.PartNumber+1, quotaReader)
		if err != nil {
			s.releaseGlobal(ctx, quotaReader.reserved)
			if quotaReader.err != nil {
				if e, ok := errcode.AsType[errcode.ErrCode](quotaReader.err); ok {
					return 0, 0, e
				}
				return 0, 0, quotaReader.err
			}
			slog.Error("upload part failed", "err", err, "uploadID", uploadObj.UploadID)
			return 0, 0, errcode.DSErrCodeUnknown
		}
		size := quotaReader.read
		etags = append(etags, strings.Trim(etag, "\""))
		err = s.RepoBlob.UploadCreate(ctx, &models.BlobUpload{
			ID:         ulid.NewString(),
			PartNumber: uploadObj.PartNumber + 1,
			UploadID:   uploadID,
			Etag:       strings.Trim(etag, "\""),
			Repository: repositoryName,
			FileID:     uploadObj.FileID,
			Size:       size,
		})
		if err != nil {
			s.releaseGlobal(ctx, quotaReader.reserved)
			slog.Error("create blob upload record failed", "err", err)
			return 0, 0, errcode.DSErrCodeUnknown
		}
		sizeUploaded = size
	}

	totalSize := sizeBefore + sizeUploaded
	if totalSize == 0 && contentLength > 0 {
		totalSize = sizeBefore + contentLength
	}

	if err = s.checkScopeAdmission(ctx, repositoryName, totalSize); err != nil {
		_ = s.Storage.AbortUpload(ctx, srcPath, uploadObj.UploadID)
		return 0, 0, err
	}
	blobObj := &models.Blob{
		ID:          ulid.NewString(),
		Digest:      dgest.String(),
		Size:        totalSize,
		ContentType: contentType,
		PushedAt:    time.Now().UnixMilli(),
	}

	slog.Info("committing upload", "uploadID", uploadID, "etags", etags)
	err = s.Storage.CommitUpload(ctx, srcPath, uploadID, etags)
	if err != nil {
		slog.Error("commit upload failed", "err", err, "id", uploadID, "etags", etags)
		return 0, 0, errcode.DSErrCodeUnknown
	}

	srcPathReader, err := s.Storage.Reader(ctx, srcPath)
	if err != nil {
		slog.Error("get blob upload failed", "err", err, "srcPath", srcPath)
		s.discardCommittedUpload(ctx, uploadObj, srcPath, totalSize)
		return 0, 0, errcode.DSErrCodeUnknown
	}
	srcPathHash, err := hash.Reader(srcPathReader, dgest.Algorithm().String())
	if err != nil {
		slog.Error("hash blob upload failed", "err", err, "srcPath", srcPath)
		s.discardCommittedUpload(ctx, uploadObj, srcPath, totalSize)
		return 0, 0, errcode.DSErrCodeUnknown
	}
	if fmt.Sprintf("%s:%s", dgest.Algorithm().String(), srcPathHash) != dgest.String() {
		slog.Error("hash blob upload mismatch", "srcPath", srcPath, "srcPathHash", fmt.Sprintf("%s:%s", dgest.Algorithm().String(), srcPathHash), "targetHash", dgest.String())
		s.discardCommittedUpload(ctx, uploadObj, srcPath, totalSize)
		return 0, 0, errcode.DSErrCodeBlobUploadDigestMismatch
	}

	destPath := utils.GenBlobPathByDigest(dgest)
	err = s.Storage.Move(ctx, srcPath, destPath)
	if err != nil {
		slog.Error("move blob failed", "err", err, "path", srcPath, "digest", dgest.String(), "dest", destPath)
		s.discardCommittedUpload(ctx, uploadObj, srcPath, totalSize)
		return 0, 0, errcode.DSErrCodeUnknown
	}

	// Create the row and remove the upload rows together; the upload bytes were
	// already reserved in the global quota as parts were written.
	if err = s.createBlobFromUpload(ctx, blobObj, uploadID); err != nil {
		s.deleteBlobObjectUnlessPresent(ctx, dgest)
		s.discardCommittedUpload(ctx, uploadObj, srcPath, totalSize)
		slog.Error("create blob from upload failed", "err", err)
		return 0, 0, err
	}

	// The blob is at its final path and its row exists; failures after this
	// point do not invalidate the blob.
	err = s.Storage.Delete(ctx, srcPath)
	if err != nil {
		slog.Error("delete blob upload failed", "err", err)
		return 0, 0, errcode.DSErrCodeUnknown
	}

	return sizeBefore, sizeUploaded, nil
}

// GetUpload gets upload status for the given repository.
func (s *service) GetUpload(ctx context.Context, uploadID string, repositoryName string) (*models.BlobUpload, error) {
	return s.getUploadForRepository(ctx, uploadID, repositoryName)
}

// DeleteUpload cancels an upload session for the given repository.
func (s *service) DeleteUpload(ctx context.Context, uploadID string, repositoryName string) error {
	uploadObj, err := s.getUploadForRepository(ctx, uploadID, repositoryName)
	if err != nil {
		return err
	}
	if err = s.abortUploadSession(ctx, uploadObj); err != nil {
		slog.Error("abort upload failed", "err", err)
		return errcode.DSErrCodeUnknown
	}
	return nil
}

// CleanupExpiredUploads aborts and removes upload sessions inactive past the TTL.
func (s *service) CleanupExpiredUploads(ctx context.Context, limit int) (int, error) {
	ttl := s.uploadSessionTTL()
	if ttl <= 0 {
		return 0, nil
	}
	if limit <= 0 {
		limit = 100
	}
	before := time.Now().Add(-ttl).UnixMilli()
	uploadIDs, err := s.RepoBlob.UploadListExpiredIDs(ctx, before, limit)
	if err != nil {
		return 0, err
	}
	cleaned := 0
	for _, uploadID := range uploadIDs {
		uploadObj, getErr := s.RepoBlob.UploadGetLastPart(ctx, uploadID)
		if getErr != nil {
			if !errors.Is(getErr, gorm.ErrRecordNotFound) {
				slog.Error("get expired blob upload failed", "err", getErr, "upload_id", uploadID)
			}
			continue
		}
		if abortErr := s.abortUploadSession(ctx, uploadObj); abortErr != nil {
			slog.Error("cleanup expired blob upload failed", "err", abortErr, "upload_id", uploadID)
			continue
		}
		cleaned++
	}
	return cleaned, nil
}
