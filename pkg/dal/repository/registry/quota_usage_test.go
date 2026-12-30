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

package registry_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-sigma/sigma/pkg/dal/models"
	reporegistry "github.com/go-sigma/sigma/pkg/dal/repository/registry"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestQuotaUsageRepositoryReserveAndRelease(t *testing.T) {
	_ = newRegistryFixture(t)
	ctx := t.Context()
	repoQuotaUsage := reporegistry.NewQuotaUsage()

	require.NoError(t, repoQuotaUsage.ReserveGlobal(ctx, 60, 100))
	used, err := repoQuotaUsage.GetGlobal(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(60), used)

	// 60 + 50 > 100: the reservation must be rejected with 507.
	err = repoQuotaUsage.ReserveGlobal(ctx, 50, 100)
	require.Error(t, err)
	code, ok := errcode.AsType[errcode.ErrCode](err)
	require.True(t, ok)
	require.Equal(t, http.StatusInsufficientStorage, code.HTTPStatusCode)

	used, err = repoQuotaUsage.GetGlobal(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(60), used)

	require.NoError(t, repoQuotaUsage.ReleaseGlobal(ctx, 60))
	used, err = repoQuotaUsage.GetGlobal(ctx)
	require.NoError(t, err)
	require.Zero(t, used)
}

func TestQuotaUsageRepositorySyncGlobal(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()
	repoQuotaUsage := reporegistry.NewQuotaUsage()

	blobOne := &models.Blob{
		ID:          ulid.NewString(),
		Digest:      "sha256:quota-usage-one",
		Size:        120,
		ContentType: "application/octet-stream",
	}
	blobTwo := &models.Blob{
		ID:          ulid.NewString(),
		Digest:      "sha256:quota-usage-two",
		Size:        30,
		ContentType: "application/octet-stream",
	}
	require.NoError(t, fixture.BlobRepository.Create(ctx, blobOne))
	require.NoError(t, fixture.BlobRepository.Create(ctx, blobTwo))
	require.NoError(t, fixture.BlobRepository.UploadCreate(ctx, &models.BlobUpload{
		ID:         ulid.NewString(),
		UploadID:   "sync-upload",
		PartNumber: 1,
		Etag:       "etag",
		Repository: "library/alpine",
		FileID:     "file",
		Size:       40,
	}))

	used, err := repoQuotaUsage.SyncGlobal(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(190), used)

	got, err := repoQuotaUsage.GetGlobal(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(190), got)
}
