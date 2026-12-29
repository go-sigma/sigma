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

package blob

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/opencontainers/go-digest"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	reponamespacemocks "github.com/go-sigma/sigma/pkg/dal/repository/namespace/mocks"
	reporegistry "github.com/go-sigma/sigma/pkg/dal/repository/registry"
	reporegistrymocks "github.com/go-sigma/sigma/pkg/dal/repository/registry/mocks"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	storagemocks "github.com/go-sigma/sigma/pkg/storage/mocks"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestGetNamespaceByName(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoNamespace := reponamespacemocks.NewMockNamespace(ctrl)
	repoNamespace.EXPECT().
		GetByName(gomock.Any(), "sigma").
		Return(&models.Namespace{ID: "namespace-1", Name: "sigma"}, nil)

	namespace, err := (&service{RepoNs: repoNamespace}).
		GetNamespaceByName(t.Context(), "sigma")
	require.NoError(t, err)
	require.Equal(t, "namespace-1", string(namespace.ID))
}

func TestDeleteBlob(t *testing.T) {
	ctrl := gomock.NewController(t)
	testkit.InitRepository(t)
	repoBlob := reporegistry.NewBlob()
	storageDriver := storagemocks.NewMockStorageDriver(ctrl)
	service := &service{RepoBlob: repoBlob, Storage: storageDriver}
	validDigest := digest.FromString("blob").String()
	require.NoError(t, repoBlob.Create(t.Context(), &models.Blob{
		ID:          ulid.NewString(),
		Digest:      validDigest,
		Size:        10,
		ContentType: "application/octet-stream",
	}))
	storageDriver.EXPECT().Delete(gomock.Any(), gomock.Any()).Return(nil)

	require.NoError(t, service.DeleteBlob(t.Context(), "namespace-1", validDigest, "user-1"))
	_, err := repoBlob.FindByDigest(t.Context(), validDigest)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	require.Error(t, service.DeleteBlob(t.Context(), "namespace-1", "sha256:failed", "user-1"))
}

func TestProxyReadCloser(t *testing.T) {
	body := &trackingReadCloser{Reader: strings.NewReader("content")}
	pipeReader, pipeWriter := io.Pipe()
	uploaded := make(chan []byte, 1)
	go func() {
		data, err := io.ReadAll(pipeReader)
		require.NoError(t, err)
		uploaded <- data
	}()
	reader := &proxyReadCloser{
		Reader:     io.TeeReader(body, pipeWriter),
		body:       body,
		pipeWriter: pipeWriter,
		size:       int64(len("content")),
	}

	data, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.Equal(t, "content", string(data))
	require.NoError(t, reader.Close())
	require.True(t, body.closed)
	require.Equal(t, "content", string(<-uploaded))
}

func TestProxyReadCloserAbortStopsUpload(t *testing.T) {
	body := &trackingReadCloser{Reader: strings.NewReader("content")}
	pipeReader, pipeWriter := io.Pipe()
	uploaded := make(chan error, 1)
	go func() {
		_, err := io.ReadAll(pipeReader)
		uploaded <- err
	}()
	canceled := false
	reader := &proxyReadCloser{
		Reader:     io.TeeReader(body, pipeWriter),
		body:       body,
		pipeWriter: pipeWriter,
		cancel:     func() { canceled = true },
		size:       int64(len("content")),
	}

	buf := make([]byte, 1)
	_, err := reader.Read(buf)
	require.NoError(t, err)
	require.NoError(t, reader.Close())
	require.True(t, canceled)
	require.True(t, body.closed)
	require.ErrorIs(t, <-uploaded, context.Canceled)
}

type trackingReadCloser struct {
	*strings.Reader
	closed bool
}

func (r *trackingReadCloser) Close() error {
	r.closed = true
	return nil
}

func TestDeleteBlobNotFound(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoBlob := reporegistrymocks.NewMockBlob(ctrl)
	svc := &service{RepoBlob: repoBlob}

	repoBlob.EXPECT().FindByDigest(gomock.Any(), "sha256:missing").Return(nil, gorm.ErrRecordNotFound)

	err := svc.DeleteBlob(t.Context(), "namespace-1", "sha256:missing", "user-1")
	require.Equal(t, errcode.DSErrCodeBlobUnknown, err)
}

func TestDeleteBlobAssociated(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoBlob := reporegistrymocks.NewMockBlob(ctrl)
	svc := &service{RepoBlob: repoBlob}

	repoBlob.EXPECT().FindByDigest(gomock.Any(), "sha256:digest").Return(&models.Blob{ID: "blob-1"}, nil)
	repoBlob.EXPECT().FindAssociateWithArtifact(gomock.Any(), []string{"blob-1"}).Return([]string{"artifact-1"}, nil)

	err := svc.DeleteBlob(t.Context(), "namespace-1", "sha256:digest", "user-1")
	require.Equal(t, errcode.DSErrCodeBlobAssociated, err)
}

func TestHeadBlobFound(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoBlob := reporegistrymocks.NewMockBlob(ctrl)
	svc := &service{Config: &config.Configuration{}, RepoBlob: repoBlob}

	repoBlob.EXPECT().FindByDigest(gomock.Any(), "sha256:digest").Return(&models.Blob{ID: "blob-1"}, nil)

	blob, err := svc.HeadBlob(t.Context(), "namespace-1", "sha256:digest", "HEAD", "/v2/library/alpine/blobs/sha256:digest")
	require.NoError(t, err)
	require.Equal(t, "blob-1", string(blob.ID))
}

func TestHeadBlobNotFound(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoBlob := reporegistrymocks.NewMockBlob(ctrl)
	svc := &service{Config: &config.Configuration{}, RepoBlob: repoBlob}

	repoBlob.EXPECT().FindByDigest(gomock.Any(), "sha256:missing").Return(nil, gorm.ErrRecordNotFound)

	blob, err := svc.HeadBlob(t.Context(), "namespace-1", "sha256:missing", "HEAD", "/v2/library/alpine/blobs/sha256:missing")
	require.Nil(t, blob)
	require.Equal(t, errcode.DSErrCodeBlobUnknown, err)
}

func TestGetBlobInvalidDigest(t *testing.T) {
	svc := &service{Config: &config.Configuration{}}

	reader, blob, redirect, err := svc.GetBlob(t.Context(), "namespace-1", "not-a-digest", "GET", "/v2/library/alpine/blobs/not-a-digest")
	require.Nil(t, reader)
	require.Nil(t, blob)
	require.Empty(t, redirect)
	require.Equal(t, errcode.DSErrCodeDigestInvalid, err)
}

func TestGetBlobNotFound(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoBlob := reporegistrymocks.NewMockBlob(ctrl)
	svc := &service{Config: &config.Configuration{}, RepoBlob: repoBlob}

	dgest := digest.FromBytes([]byte("content")).String()
	repoBlob.EXPECT().FindByDigest(gomock.Any(), dgest).Return(nil, gorm.ErrRecordNotFound)

	reader, blob, redirect, err := svc.GetBlob(t.Context(), "namespace-1", dgest, "GET", "/v2/library/alpine/blobs/"+dgest)
	require.Nil(t, reader)
	require.Nil(t, blob)
	require.Empty(t, redirect)
	require.Equal(t, errcode.DSErrCodeBlobUnknown, err)
}

func TestGetBlobRedirect(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoBlob := reporegistrymocks.NewMockBlob(ctrl)
	storageDriver := storagemocks.NewMockStorageDriver(ctrl)
	svc := &service{
		Config: &config.Configuration{
			Storage: config.ConfigurationStorage{Redirect: true, Type: enums.StorageTypeS3},
		},
		RepoBlob: repoBlob,
		Storage:  storageDriver,
	}

	dgest := digest.FromBytes([]byte("content")).String()
	repoBlob.EXPECT().FindByDigest(gomock.Any(), dgest).Return(&models.Blob{ID: "blob-1", Digest: dgest}, nil)
	storageDriver.EXPECT().Redirect(gomock.Any(), gomock.Any()).Return("https://example.com/blob", nil)

	reader, blob, redirect, err := svc.GetBlob(t.Context(), "namespace-1", dgest, "GET", "/v2/library/alpine/blobs/"+dgest)
	require.NoError(t, err)
	require.Nil(t, reader)
	require.Equal(t, "blob-1", string(blob.ID))
	require.Equal(t, "https://example.com/blob", redirect)
}

func TestGetBlobSuccess(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoBlob := reporegistrymocks.NewMockBlob(ctrl)
	storageDriver := storagemocks.NewMockStorageDriver(ctrl)
	svc := &service{Config: &config.Configuration{}, RepoBlob: repoBlob, Storage: storageDriver}

	content := []byte("blob content")
	dgest := digest.FromBytes(content).String()
	repoBlob.EXPECT().FindByDigest(gomock.Any(), dgest).Return(&models.Blob{ID: "blob-1", Digest: dgest}, nil)
	storageDriver.EXPECT().Reader(gomock.Any(), gomock.Any()).Return(io.NopCloser(bytes.NewReader(content)), nil)

	reader, blob, redirect, err := svc.GetBlob(t.Context(), "namespace-1", dgest, "GET", "/v2/library/alpine/blobs/"+dgest)
	require.NoError(t, err)
	require.NotNil(t, reader)
	require.Equal(t, "blob-1", string(blob.ID))
	require.Empty(t, redirect)
}

func TestGetBlobReaderError(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoBlob := reporegistrymocks.NewMockBlob(ctrl)
	storageDriver := storagemocks.NewMockStorageDriver(ctrl)
	svc := &service{Config: &config.Configuration{}, RepoBlob: repoBlob, Storage: storageDriver}

	dgest := digest.FromBytes([]byte("content")).String()
	repoBlob.EXPECT().FindByDigest(gomock.Any(), dgest).Return(&models.Blob{ID: "blob-1", Digest: dgest}, nil)
	storageDriver.EXPECT().Reader(gomock.Any(), gomock.Any()).Return(nil, errors.New("read failed"))

	reader, blob, redirect, err := svc.GetBlob(t.Context(), "namespace-1", dgest, "GET", "/v2/library/alpine/blobs/"+dgest)
	require.Nil(t, reader)
	require.Nil(t, blob)
	require.Empty(t, redirect)
	require.Equal(t, errcode.DSErrCodeUnknown, err)
}

func TestValidateProxyResponseDigest(t *testing.T) {
	dgest := digest.FromString("expected")
	header := http.Header{}
	require.NoError(t, validateProxyResponseDigest(header, dgest))

	header.Set(consts.ContentDigest, dgest.String())
	require.NoError(t, validateProxyResponseDigest(header, dgest))

	header.Set(consts.ContentDigest, digest.FromString("other").String())
	require.Equal(t, errcode.DSErrCodeDigestInvalid, validateProxyResponseDigest(header, dgest))

	header.Set(consts.ContentDigest, "not-a-digest")
	require.Equal(t, errcode.DSErrCodeDigestInvalid, validateProxyResponseDigest(header, dgest))
}

func TestCacheProxyBlobDigestMismatch(t *testing.T) {
	ctrl := gomock.NewController(t)
	storageDriver := storagemocks.NewMockStorageDriver(ctrl)
	svc := &service{Storage: storageDriver}

	requested := digest.FromString("expected")
	content := []byte("malicious content")
	blobPath := utils.GenBlobPathByDigest(requested)
	storageDriver.EXPECT().Upload(gomock.Any(), blobPath, gomock.Any()).DoAndReturn(
		func(_ context.Context, _ string, body io.Reader) error {
			_, err := io.ReadAll(body)
			return err
		})
	storageDriver.EXPECT().Delete(gomock.Any(), blobPath).Return(nil)

	svc.cacheProxyBlob(t.Context(), requested, requested.String(), int64(len(content)), "application/octet-stream", bytes.NewReader(content))
}

func TestCacheProxyBlobSuccess(t *testing.T) {
	ctrl := gomock.NewController(t)
	testkit.InitRepository(t)
	repoBlob := reporegistry.NewBlob()
	storageDriver := storagemocks.NewMockStorageDriver(ctrl)
	svc := &service{
		Config:   &config.Configuration{},
		RepoBlob: repoBlob,
		Storage:  storageDriver,
	}

	content := []byte("verified proxied blob")
	dgest := digest.FromBytes(content)
	blobPath := utils.GenBlobPathByDigest(dgest)
	storageDriver.EXPECT().Upload(gomock.Any(), blobPath, gomock.Any()).DoAndReturn(
		func(_ context.Context, _ string, body io.Reader) error {
			data, err := io.ReadAll(body)
			require.Equal(t, content, data)
			return err
		})

	svc.cacheProxyBlob(t.Context(), dgest, dgest.String(), int64(len(content)), "application/octet-stream", bytes.NewReader(content))

	blobObj, err := repoBlob.FindByDigest(t.Context(), dgest.String())
	require.NoError(t, err)
	require.Equal(t, dgest.String(), blobObj.Digest)
	require.Equal(t, int64(len(content)), blobObj.Size)
	require.Equal(t, "application/octet-stream", blobObj.ContentType)
}
