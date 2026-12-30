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

package upload

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/opencontainers/go-digest"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	reponamespacemocks "github.com/go-sigma/sigma/pkg/dal/repository/namespace/mocks"
	reporegistry "github.com/go-sigma/sigma/pkg/dal/repository/registry"
	reporegistrymocks "github.com/go-sigma/sigma/pkg/dal/repository/registry/mocks"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	storagemocks "github.com/go-sigma/sigma/pkg/storage/mocks"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestUploadQueries(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoNamespace := reponamespacemocks.NewMockNamespace(ctrl)
	repoBlob := reporegistrymocks.NewMockBlob(ctrl)
	service := &service{
		RepoNs:   repoNamespace,
		RepoBlob: repoBlob,
	}

	repoNamespace.EXPECT().
		GetByName(gomock.Any(), "sigma").
		Return(&models.Namespace{ID: "namespace-1"}, nil)
	namespace, err := service.GetNamespaceByName(t.Context(), "sigma")
	require.NoError(t, err)
	require.Equal(t, "namespace-1", string(namespace.ID))

	repoBlob.EXPECT().
		UploadGetLastPart(gomock.Any(), "upload-1").
		Return(&models.BlobUpload{ID: "part-1", Repository: "library/alpine"}, nil)
	upload, err := service.GetUpload(t.Context(), "upload-1", "library/alpine")
	require.NoError(t, err)
	require.Equal(t, "part-1", string(upload.ID))
}

func TestCanMountBlob(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoRepository := reporegistrymocks.NewMockRepository(ctrl)
	repoBlob := reporegistrymocks.NewMockBlob(ctrl)
	service := &service{
		RepoBlob:     repoBlob,
		RepoRegistry: repoRepository,
	}

	blobDigest := "sha256:fac304336cb8d9bcd2cbf47dbd4b6543677ee9c14bbe691621e76a07ad500b40"

	repoRepository.EXPECT().
		GetByName(gomock.Any(), "library/alpine").
		Return(&models.Repository{ID: "repository-1"}, nil)
	repoBlob.EXPECT().
		ExistsInRepository(gomock.Any(), "repository-1", blobDigest).
		Return(true, nil)

	exists, err := service.CanMountBlob(t.Context(), "library/alpine", blobDigest)
	require.NoError(t, err)
	require.True(t, exists)

	repoRepository.EXPECT().
		GetByName(gomock.Any(), "library/missing").
		Return(nil, gorm.ErrRecordNotFound)

	exists, err = service.CanMountBlob(t.Context(), "library/missing", blobDigest)
	require.NoError(t, err)
	require.False(t, exists)
}

func TestDeleteUpload(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoBlob := reporegistrymocks.NewMockBlob(ctrl)
	storageDriver := storagemocks.NewMockStorageDriver(ctrl)
	service := &service{
		RepoBlob: repoBlob,
		Storage:  storageDriver,
	}
	upload := &models.BlobUpload{UploadID: "storage-upload-1", FileID: "file-1", Repository: "library/alpine"}
	repoBlob.EXPECT().
		UploadGetLastPart(gomock.Any(), "upload-1").
		Return(upload, nil)
	repoBlob.EXPECT().
		UploadTotalSizeByUploadID(gomock.Any(), "storage-upload-1").
		Return(int64(0), nil)
	storageDriver.EXPECT().
		AbortUpload(gomock.Any(), "blob_uploads/file-1", "storage-upload-1").
		Return(nil)
	repoBlob.EXPECT().
		UploadDeleteByUploadID(gomock.Any(), "storage-upload-1").
		Return(nil)

	require.NoError(t, service.DeleteUpload(t.Context(), "upload-1", "library/alpine"))

	repoBlob.EXPECT().
		UploadGetLastPart(gomock.Any(), "missing").
		Return(nil, errors.New("missing"))
	require.Error(t, service.DeleteUpload(t.Context(), "missing", "library/alpine"))
}

func TestPostUploadSingleShot(t *testing.T) {
	ctrl := gomock.NewController(t)
	testkit.InitRepository(t)
	repoBlob := reporegistry.NewBlob()
	storageDriver := storagemocks.NewMockStorageDriver(ctrl)
	svc := &service{RepoBlob: repoBlob, Storage: storageDriver}

	content := []byte("hello world")
	dgest := digest.FromBytes(content).String()

	storageDriver.EXPECT().Upload(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, _ string, body io.Reader) error {
			_, _ = io.ReadAll(body)
			return nil
		})
	storageDriver.EXPECT().Move(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
	storageDriver.EXPECT().Delete(gomock.Any(), gomock.Any()).Return(nil)
	storageDriver.EXPECT().CreateUploadID(gomock.Any(), gomock.Any()).Return("upload-id-1", nil)

	uploadID, err := svc.PostUpload(t.Context(), "library/alpine", dgest, bytes.NewReader(content), "application/octet-stream")
	require.NoError(t, err)
	require.Equal(t, "upload-id-1", uploadID)

	blobObj, err := repoBlob.FindByDigest(t.Context(), dgest)
	require.NoError(t, err)
	require.Equal(t, int64(len(content)), blobObj.Size)
}

func TestPostUploadSingleShotDigestMismatch(t *testing.T) {
	ctrl := gomock.NewController(t)
	testkit.InitRepository(t)
	repoBlob := reporegistry.NewBlob()
	storageDriver := storagemocks.NewMockStorageDriver(ctrl)
	svc := &service{RepoBlob: repoBlob, Storage: storageDriver}

	content := []byte("hello world")
	wrongDigest := digest.FromBytes([]byte("different content")).String()

	storageDriver.EXPECT().Upload(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, _ string, body io.Reader) error {
			_, _ = io.ReadAll(body)
			return nil
		})
	storageDriver.EXPECT().Delete(gomock.Any(), gomock.Any()).Return(nil)

	uploadID, err := svc.PostUpload(t.Context(), "library/alpine", wrongDigest, bytes.NewReader(content), "application/octet-stream")
	require.Empty(t, uploadID)
	require.Equal(t, errcode.DSErrCodeBlobUploadDigestMismatch, err)

	_, err = repoBlob.FindByDigest(t.Context(), wrongDigest)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestPostUploadWithoutDigest(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoBlob := reporegistrymocks.NewMockBlob(ctrl)
	storageDriver := storagemocks.NewMockStorageDriver(ctrl)
	svc := &service{RepoBlob: repoBlob, Storage: storageDriver}

	storageDriver.EXPECT().CreateUploadID(gomock.Any(), gomock.Any()).Return("upload-id-1", nil)
	repoBlob.EXPECT().UploadCreate(gomock.Any(), gomock.Any()).Return(nil)

	uploadID, err := svc.PostUpload(t.Context(), "library/alpine", "", nil, "application/octet-stream")
	require.NoError(t, err)
	require.Equal(t, "upload-id-1", uploadID)
}

func TestPostUploadInvalidDigest(t *testing.T) {
	svc := &service{}

	uploadID, err := svc.PostUpload(t.Context(), "library/alpine", "not-a-digest", bytes.NewReader([]byte("x")), "application/octet-stream")
	require.Empty(t, uploadID)
	require.Equal(t, errcode.DSErrCodeBlobUploadInvalid, err)
}

func TestPatchUpload(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoBlob := reporegistrymocks.NewMockBlob(ctrl)
	quotaUsage := reporegistrymocks.NewMockQuotaUsage(ctrl)
	storageDriver := storagemocks.NewMockStorageDriver(ctrl)
	svc := &service{RepoBlob: repoBlob, QuotaUsage: quotaUsage, Storage: storageDriver}

	upload := &models.BlobUpload{UploadID: "storage-upload-1", FileID: "file-1", PartNumber: 0, Repository: "library/alpine"}
	repoBlob.EXPECT().UploadGetLastPart(gomock.Any(), "upload-1").Return(upload, nil)
	repoBlob.EXPECT().UploadTotalSizeByUploadID(gomock.Any(), "upload-1").Return(int64(10), nil)
	quotaUsage.EXPECT().ReserveGlobal(gomock.Any(), int64(4), int64(0)).Return(nil)
	storageDriver.EXPECT().
		UploadPart(gomock.Any(), gomock.Any(), "storage-upload-1", int32(1), gomock.Any()).
		DoAndReturn(func(_ context.Context, _, _ string, _ int32, body io.Reader) (string, error) {
			_, _ = io.ReadAll(body)
			return "etag1", nil
		})
	repoBlob.EXPECT().UploadCreate(gomock.Any(), gomock.Any()).Return(nil)

	sizeBefore, sizeUploaded, err := svc.PatchUpload(t.Context(), "upload-1", bytes.NewReader([]byte("part")), "library/alpine")
	require.NoError(t, err)
	require.Equal(t, int64(10), sizeBefore)
	require.Equal(t, int64(4), sizeUploaded)
}

func TestPatchUploadRejectsSessionSizeLimit(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoBlob := reporegistrymocks.NewMockBlob(ctrl)
	quotaUsage := reporegistrymocks.NewMockQuotaUsage(ctrl)
	storageDriver := storagemocks.NewMockStorageDriver(ctrl)
	svc := &service{
		Config:     &config.Configuration{Upload: config.ConfigurationUpload{MaxSize: config.ByteSize(12)}},
		RepoBlob:   repoBlob,
		QuotaUsage: quotaUsage,
		Storage:    storageDriver,
	}

	upload := &models.BlobUpload{UploadID: "upload-1", FileID: "file-1", PartNumber: 0, Repository: "library/alpine"}
	repoBlob.EXPECT().UploadGetLastPart(gomock.Any(), "upload-1").Return(upload, nil)
	repoBlob.EXPECT().UploadTotalSizeByUploadID(gomock.Any(), "upload-1").Return(int64(10), nil)
	quotaUsage.EXPECT().ReserveGlobal(gomock.Any(), int64(2), int64(0)).Return(nil)
	quotaUsage.EXPECT().ReleaseGlobal(gomock.Any(), int64(2)).Return(nil)
	storageDriver.EXPECT().
		UploadPart(gomock.Any(), gomock.Any(), "upload-1", int32(1), gomock.Any()).
		DoAndReturn(func(_ context.Context, _, _ string, _ int32, body io.Reader) (string, error) {
			_, err := io.ReadAll(body)
			return "", err
		})

	_, _, err := svc.PatchUpload(t.Context(), "upload-1", bytes.NewReader([]byte("part")), "library/alpine")
	require.Error(t, err)
	code, ok := errcode.AsType[errcode.ErrCode](err)
	require.True(t, ok)
	require.Equal(t, errcode.HTTPErrCodeBadRequest.Code, code.Code)
}

func TestPatchUploadRejectsNamespacePendingQuota(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoBlob := reporegistrymocks.NewMockBlob(ctrl)
	repoNamespace := reponamespacemocks.NewMockNamespace(ctrl)
	storageDriver := storagemocks.NewMockStorageDriver(ctrl)
	svc := &service{RepoBlob: repoBlob, RepoNs: repoNamespace, Storage: storageDriver}

	upload := &models.BlobUpload{UploadID: "upload-1", FileID: "file-1", PartNumber: 0, Repository: "library/alpine"}
	repoBlob.EXPECT().UploadGetLastPart(gomock.Any(), "upload-1").Return(upload, nil)
	repoBlob.EXPECT().UploadTotalSizeByUploadID(gomock.Any(), "upload-1").Return(int64(10), nil)
	repoNamespace.EXPECT().GetByName(gomock.Any(), "library").
		Return(&models.Namespace{ID: "ns-1", Name: "library", Size: 90, SizeLimit: 100}, nil)
	repoBlob.EXPECT().UploadTotalSizeByNamespace(gomock.Any(), "library").Return(int64(15), nil)

	_, _, err := svc.PatchUpload(t.Context(), "upload-1", bytes.NewReader([]byte("part")), "library/alpine")
	require.Error(t, err)
	code, ok := errcode.AsType[errcode.ErrCode](err)
	require.True(t, ok)
	require.Equal(t, "DENIED", code.Code)
}

func TestCleanupExpiredUploads(t *testing.T) {
	require.NotNil(t, testkit.InitRepository(t))
	ctx := t.Context()
	ctrl := gomock.NewController(t)
	repoBlob := reporegistry.NewBlob()
	storageDriver := storagemocks.NewMockStorageDriver(ctrl)
	svc := &service{
		Config:   &config.Configuration{Upload: config.ConfigurationUpload{SessionTTL: time.Hour}},
		RepoBlob: repoBlob,
		Storage:  storageDriver,
	}
	require.NoError(t, repoBlob.UploadCreate(ctx, &models.BlobUpload{
		ID:         ulid.NewString(),
		UploadID:   "old-upload",
		PartNumber: 0,
		Etag:       "etag1",
		Repository: "library/alpine",
		FileID:     "file-1",
		Size:       10,
	}))
	old := time.Now().Add(-2 * time.Hour).UnixMilli()
	_, err := query.Q.BlobUpload.WithContext(ctx).
		Where(query.Q.BlobUpload.UploadID.Eq("old-upload")).
		UpdateColumns(map[string]any{"updated_at": old})
	require.NoError(t, err)

	storageDriver.EXPECT().AbortUpload(gomock.Any(), "blob_uploads/file-1", "old-upload").Return(nil)

	cleaned, err := svc.CleanupExpiredUploads(ctx, 10)
	require.NoError(t, err)
	require.Equal(t, 1, cleaned)

	parts, err := repoBlob.UploadFindAllByUploadID(ctx, "old-upload")
	require.NoError(t, err)
	require.Empty(t, parts)
}

func TestPatchUploadGetLastPartError(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoBlob := reporegistrymocks.NewMockBlob(ctrl)
	svc := &service{RepoBlob: repoBlob}

	repoBlob.EXPECT().UploadGetLastPart(gomock.Any(), "upload-1").Return(nil, errors.New("lookup failed"))

	sizeBefore, sizeUploaded, err := svc.PatchUpload(t.Context(), "upload-1", bytes.NewReader([]byte("part")), "library/alpine")
	require.Zero(t, sizeBefore)
	require.Zero(t, sizeUploaded)
	require.Equal(t, errcode.DSErrCodeUnknown, err)
}

func TestPutUploadInvalidDigest(t *testing.T) {
	svc := &service{}

	sizeBefore, sizeUploaded, err := svc.PutUpload(t.Context(), "upload-1", "not-a-digest", nil, "library/alpine", "application/octet-stream", 0)
	require.Zero(t, sizeBefore)
	require.Zero(t, sizeUploaded)
	require.Equal(t, errcode.DSErrCodeDigestInvalid, err)
}

func TestPutUploadBlobExists(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoBlob := reporegistrymocks.NewMockBlob(ctrl)
	storageDriver := storagemocks.NewMockStorageDriver(ctrl)
	svc := &service{RepoBlob: repoBlob, Storage: storageDriver}

	dgest := digest.FromBytes([]byte("content")).String()
	upload := &models.BlobUpload{UploadID: "storage-upload-1", FileID: "file-1", PartNumber: 0, Repository: "library/alpine"}
	repoBlob.EXPECT().UploadGetLastPart(gomock.Any(), "upload-1").Return(upload, nil)
	repoBlob.EXPECT().Exists(gomock.Any(), dgest).Return(true, nil)
	repoBlob.EXPECT().UploadTotalSizeByUploadID(gomock.Any(), "storage-upload-1").Return(int64(0), nil)
	storageDriver.EXPECT().AbortUpload(gomock.Any(), gomock.Any(), "storage-upload-1").Return(nil)
	repoBlob.EXPECT().UploadDeleteByUploadID(gomock.Any(), "storage-upload-1").Return(nil)

	sizeBefore, sizeUploaded, err := svc.PutUpload(t.Context(), "upload-1", dgest, nil, "library/alpine", "application/octet-stream", 0)
	require.NoError(t, err)
	require.Zero(t, sizeBefore)
	require.Zero(t, sizeUploaded)
}

func TestPutUploadInvalidRepositoryName(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoBlob := reporegistrymocks.NewMockBlob(ctrl)
	svc := &service{RepoBlob: repoBlob}

	dgest := digest.FromBytes([]byte("content")).String()
	upload := &models.BlobUpload{UploadID: "storage-upload-1", FileID: "file-1", PartNumber: 0, Repository: "UPPER"}
	repoBlob.EXPECT().UploadGetLastPart(gomock.Any(), "upload-1").Return(upload, nil)
	repoBlob.EXPECT().Exists(gomock.Any(), dgest).Return(false, nil)

	_, _, err := svc.PutUpload(t.Context(), "upload-1", dgest, nil, "UPPER", "application/octet-stream", 0)
	require.Equal(t, errcode.DSErrCodeNameInvalid, err)
}

func TestPutUploadDigestMismatch(t *testing.T) {
	ctrl := gomock.NewController(t)
	testkit.InitRepository(t)
	repoBlob := reporegistry.NewBlob()
	storageDriver := storagemocks.NewMockStorageDriver(ctrl)
	svc := &service{RepoBlob: repoBlob, Storage: storageDriver}

	content := []byte("actual content")
	wrongDigest := digest.FromBytes([]byte("different content")).String()
	require.NoError(t, repoBlob.UploadCreate(t.Context(), &models.BlobUpload{
		ID:         ulid.NewString(),
		UploadID:   "upload-1",
		PartNumber: 0,
		Etag:       "etag1",
		Repository: "library/alpine",
		FileID:     "file-1",
		Size:       10,
	}))
	storageDriver.EXPECT().CommitUpload(gomock.Any(), gomock.Any(), "upload-1", []string{}).Return(nil)
	storageDriver.EXPECT().Reader(gomock.Any(), gomock.Any()).Return(io.NopCloser(bytes.NewReader(content)), nil)
	storageDriver.EXPECT().Delete(gomock.Any(), gomock.Any()).Return(nil)

	_, _, err := svc.PutUpload(t.Context(), "upload-1", wrongDigest, nil, "library/alpine", "application/octet-stream", 0)
	require.Equal(t, errcode.DSErrCodeBlobUploadDigestMismatch, err)

	_, err = repoBlob.FindByDigest(t.Context(), wrongDigest)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestPutUploadSuccess(t *testing.T) {
	ctrl := gomock.NewController(t)
	testkit.InitRepository(t)
	repoBlob := reporegistry.NewBlob()
	storageDriver := storagemocks.NewMockStorageDriver(ctrl)
	svc := &service{RepoBlob: repoBlob, Storage: storageDriver}

	content := []byte("hello world")
	dgest := digest.FromBytes(content).String()
	require.NoError(t, repoBlob.UploadCreate(t.Context(), &models.BlobUpload{
		ID:         ulid.NewString(),
		UploadID:   "upload-1",
		PartNumber: 0,
		Etag:       "etag1",
		Repository: "library/alpine",
		FileID:     "file-1",
		Size:       10,
	}))
	storageDriver.EXPECT().
		UploadPart(gomock.Any(), gomock.Any(), "upload-1", int32(1), gomock.Any()).
		DoAndReturn(func(_ context.Context, _, _ string, _ int32, body io.Reader) (string, error) {
			_, _ = io.ReadAll(body)
			return "etag2", nil
		})
	storageDriver.EXPECT().CommitUpload(gomock.Any(), gomock.Any(), "upload-1", []string{"etag2"}).Return(nil)
	storageDriver.EXPECT().Reader(gomock.Any(), gomock.Any()).Return(io.NopCloser(bytes.NewReader(content)), nil)
	storageDriver.EXPECT().Move(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
	storageDriver.EXPECT().Delete(gomock.Any(), gomock.Any()).Return(nil)

	sizeBefore, sizeUploaded, err := svc.PutUpload(t.Context(), "upload-1", dgest, bytes.NewReader(content), "library/alpine", "application/octet-stream", int64(len(content)))
	require.NoError(t, err)
	require.Equal(t, int64(10), sizeBefore)
	require.Equal(t, int64(len(content)), sizeUploaded)

	blobObj, err := repoBlob.FindByDigest(t.Context(), dgest)
	require.NoError(t, err)
	require.Equal(t, int64(10)+int64(len(content)), blobObj.Size)
}

func TestUploadRepositoryMismatch(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoBlob := reporegistrymocks.NewMockBlob(ctrl)
	svc := &service{RepoBlob: repoBlob}
	upload := &models.BlobUpload{UploadID: "storage-upload-1", FileID: "file-1", Repository: "other/repo"}
	repoBlob.EXPECT().UploadGetLastPart(gomock.Any(), "upload-1").Return(upload, nil).Times(4)

	_, err := svc.GetUpload(t.Context(), "upload-1", "library/alpine")
	require.Equal(t, errcode.DSErrCodeBlobUploadUnknown, err)

	_, _, err = svc.PatchUpload(t.Context(), "upload-1", bytes.NewReader([]byte("part")), "library/alpine")
	require.Equal(t, errcode.DSErrCodeBlobUploadUnknown, err)

	dgest := digest.FromBytes([]byte("content")).String()
	_, _, err = svc.PutUpload(t.Context(), "upload-1", dgest, nil, "library/alpine", "application/octet-stream", 0)
	require.Equal(t, errcode.DSErrCodeBlobUploadUnknown, err)

	err = svc.DeleteUpload(t.Context(), "upload-1", "library/alpine")
	require.Equal(t, errcode.DSErrCodeBlobUploadUnknown, err)
}
