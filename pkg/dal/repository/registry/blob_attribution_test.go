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
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	reporegistry "github.com/go-sigma/sigma/pkg/dal/repository/registry"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestBlobAttributionRepository(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()
	repoAttribution := reporegistry.NewBlobAttribution()

	blobOne := &models.Blob{
		ID:          ulid.NewString(),
		Digest:      "sha256:attribution-one",
		Size:        100,
		ContentType: "application/octet-stream",
	}
	blobTwo := &models.Blob{
		ID:          ulid.NewString(),
		Digest:      "sha256:attribution-two",
		Size:        50,
		ContentType: "application/octet-stream",
	}
	require.NoError(t, fixture.BlobRepository.Create(ctx, blobOne))
	require.NoError(t, fixture.BlobRepository.Create(ctx, blobTwo))

	artifactObj := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), "sha256:attribution-artifact")
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, artifactObj))
	require.NoError(t, fixture.ArtifactRepository.AssociateBlobs(ctx, artifactObj, []*models.Blob{blobOne, blobTwo}))

	blobs := []*models.Blob{blobOne, blobTwo}

	firstBatch := ulid.NewString()
	require.NoError(t, repoAttribution.UpsertBatch(ctx, reporegistry.ScopeTypeNamespace, string(fixture.Namespace.ID), blobs, string(firstBatch)))
	delta, err := repoAttribution.SumBatch(ctx, reporegistry.ScopeTypeNamespace, string(fixture.Namespace.ID), string(firstBatch))
	require.NoError(t, err)
	require.Equal(t, int64(150), delta)

	// Re-inserting the same scope/blob pairs is idempotent: the old rows keep
	// their batch_id, so the new batch contributes nothing.
	secondBatch := ulid.NewString()
	require.NoError(t, repoAttribution.UpsertBatch(ctx, reporegistry.ScopeTypeNamespace, string(fixture.Namespace.ID), blobs, string(secondBatch)))
	delta, err = repoAttribution.SumBatch(ctx, reporegistry.ScopeTypeNamespace, string(fixture.Namespace.ID), string(secondBatch))
	require.NoError(t, err)
	require.Zero(t, delta)

	repositoryBatch := ulid.NewString()
	require.NoError(t, repoAttribution.UpsertBatch(ctx, reporegistry.ScopeTypeRepository, string(fixture.Repository.ID), blobs, string(repositoryBatch)))
	delta, err = repoAttribution.SumBatch(ctx, reporegistry.ScopeTypeRepository, string(fixture.Repository.ID), string(repositoryBatch))
	require.NoError(t, err)
	require.Equal(t, int64(150), delta)

	namespaceSize, err := repoAttribution.SumByScope(ctx, reporegistry.ScopeTypeNamespace, string(fixture.Namespace.ID))
	require.NoError(t, err)
	require.Equal(t, int64(150), namespaceSize)

	repositorySize, err := repoAttribution.SumByScope(ctx, reporegistry.ScopeTypeRepository, string(fixture.Repository.ID))
	require.NoError(t, err)
	require.Equal(t, int64(150), repositorySize)

	// The artifact is still reachable, so reconciliation keeps the size.
	namespaceSize, err = repoAttribution.SyncAndSum(ctx, reporegistry.ScopeTypeNamespace, string(fixture.Namespace.ID))
	require.NoError(t, err)
	require.Equal(t, int64(150), namespaceSize)

	// Soft-deleting the artifact makes the blobs unreachable; reconciliation
	// removes the attribution rows and the size drops to zero.
	require.NoError(t, fixture.ArtifactRepository.DeleteByID(ctx, string(artifactObj.ID)))
	namespaceSize, err = repoAttribution.SyncAndSum(ctx, reporegistry.ScopeTypeNamespace, string(fixture.Namespace.ID))
	require.NoError(t, err)
	require.Zero(t, namespaceSize)

	repositorySize, err = repoAttribution.SyncAndSum(ctx, reporegistry.ScopeTypeRepository, string(fixture.Repository.ID))
	require.NoError(t, err)
	require.Zero(t, repositorySize)
}

func TestReconcileScopeSize(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()

	blobObj := &models.Blob{
		ID:          ulid.NewString(),
		Digest:      "sha256:reconcile-size",
		Size:        100,
		ContentType: "application/octet-stream",
	}
	require.NoError(t, fixture.BlobRepository.Create(ctx, blobObj))
	artifactObj := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), "sha256:reconcile-size-artifact")
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, artifactObj))
	require.NoError(t, fixture.ArtifactRepository.AssociateBlobs(ctx, artifactObj, []*models.Blob{blobObj}))

	size, err := reporegistry.ReconcileScopeSize(ctx, reporegistry.ScopeTypeNamespace, string(fixture.Namespace.ID))
	require.NoError(t, err)
	require.Equal(t, int64(100), size)

	namespaceObj, err := query.Q.Namespace.WithContext(ctx).Where(query.Q.Namespace.ID.Eq(fixture.Namespace.ID)).First()
	require.NoError(t, err)
	require.Equal(t, int64(100), namespaceObj.Size)
	require.False(t, namespaceObj.SizeDirty)

	size, err = reporegistry.ReconcileScopeSize(ctx, reporegistry.ScopeTypeRepository, string(fixture.Repository.ID))
	require.NoError(t, err)
	require.Equal(t, int64(100), size)

	// After the artifact is soft-deleted, reconciliation removes the stale
	// attribution rows and clears the counter.
	require.NoError(t, fixture.ArtifactRepository.DeleteByID(ctx, string(artifactObj.ID)))
	size, err = reporegistry.ReconcileScopeSize(ctx, reporegistry.ScopeTypeNamespace, string(fixture.Namespace.ID))
	require.NoError(t, err)
	require.Zero(t, size)
}
