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
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	reporegistry "github.com/go-sigma/sigma/pkg/dal/repository/registry"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/uuid"
)

func TestNewArtifactRepository(t *testing.T) {
	require.NotNil(t, reporegistry.NewArtifact())
	require.NotNil(t, reporegistry.NewArtifact(query.Q))
}

func TestArtifactRepositoryClaimVulnerability(t *testing.T) {
	digCon := testkit.InitRepository(t)
	require.NotNil(t, digCon)

	ctx := t.Context()
	staleBefore := time.Now().Add(-6 * time.Hour).UnixMilli()
	namespaceObj := &models.Namespace{ID: uuid.NewV7String(), Name: "claim-vulnerability"}
	require.NoError(t, query.Q.Namespace.WithContext(ctx).Create(namespaceObj))
	repositoryObj := &models.Repository{ID: uuid.NewV7String(), Name: "claim-vulnerability/repo", NamespaceID: namespaceObj.ID}
	require.NoError(t, query.Q.Repository.WithContext(ctx).Create(repositoryObj))

	pendingArtifact := &models.Artifact{
		ID:           uuid.NewV7String(),
		NamespaceID:  namespaceObj.ID,
		RepositoryID: repositoryObj.ID,
		Digest:       "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}
	require.NoError(t, query.Q.Artifact.WithContext(ctx).Create(pendingArtifact))
	pendingVulnerability := &models.ArtifactVulnerability{
		ID:         uuid.NewV7String(),
		ArtifactID: pendingArtifact.ID,
		Status:     enums.TaskCommonStatusPending,
	}
	require.NoError(t, query.Q.ArtifactVulnerability.WithContext(ctx).Create(pendingVulnerability))

	artifactRepository := reporegistry.NewArtifact()
	claimed, err := artifactRepository.ClaimVulnerability(ctx, staleBefore)
	require.NoError(t, err)
	require.Equal(t, pendingVulnerability.ID, claimed.ID)
	require.NotNil(t, claimed.Artifact)
	require.NotNil(t, claimed.Artifact.Repository)

	claimedObj, err := query.Q.ArtifactVulnerability.WithContext(ctx).Where(
		query.ArtifactVulnerability.ID.Eq(pendingVulnerability.ID),
	).First()
	require.NoError(t, err)
	require.Equal(t, enums.TaskCommonStatusDoing, claimedObj.Status)

	_, err = artifactRepository.ClaimVulnerability(ctx, staleBefore)
	require.True(t, errors.Is(err, gorm.ErrRecordNotFound))

	staleArtifact := &models.Artifact{
		ID:           uuid.NewV7String(),
		NamespaceID:  namespaceObj.ID,
		RepositoryID: repositoryObj.ID,
		Digest:       "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
	}
	require.NoError(t, query.Q.Artifact.WithContext(ctx).Create(staleArtifact))
	staleVulnerability := &models.ArtifactVulnerability{
		ID:         uuid.NewV7String(),
		ArtifactID: staleArtifact.ID,
		Status:     enums.TaskCommonStatusDoing,
	}
	require.NoError(t, query.Q.ArtifactVulnerability.WithContext(ctx).Create(staleVulnerability))
	oldUpdatedAt := time.Now().Add(-7 * time.Hour).UnixMilli()
	_, err = query.Q.ArtifactVulnerability.WithContext(ctx).
		Where(query.ArtifactVulnerability.ID.Eq(staleVulnerability.ID)).
		UpdateColumn(query.ArtifactVulnerability.UpdatedAt, oldUpdatedAt)
	require.NoError(t, err)

	claimed, err = artifactRepository.ClaimVulnerability(ctx, staleBefore)
	require.NoError(t, err)
	require.Equal(t, staleVulnerability.ID, claimed.ID)

	refreshed, err := query.Q.ArtifactVulnerability.WithContext(ctx).
		Where(query.Q.ArtifactVulnerability.ID.Eq(staleVulnerability.ID)).
		First()
	require.NoError(t, err)
	require.Greater(t, refreshed.UpdatedAt, staleBefore)

	_, err = artifactRepository.ClaimVulnerability(ctx, staleBefore)
	require.True(t, errors.Is(err, gorm.ErrRecordNotFound))
}

func TestArtifactRepositoryAssociateArtifact(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()
	parent := newRegistryArtifact(fixture.Namespace.ID, fixture.Repository.ID, "sha256:parent")
	child := newRegistryArtifact(fixture.Namespace.ID, fixture.Repository.ID, "sha256:child")
	referrer := newRegistryArtifact(fixture.Namespace.ID, fixture.Repository.ID, "sha256:referrer")
	referrer.ReferrerID = &parent.ID
	referrer.ReferrerDigest = &parent.Digest
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, parent))
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, child))
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, referrer))

	require.NoError(t, fixture.ArtifactRepository.AssociateArtifact(ctx, parent, []*models.Artifact{child}))
	require.NoError(t, fixture.ArtifactRepository.IsArtifactAssociatedWithArtifact(ctx, child.ID))

	referrers, err := fixture.ArtifactRepository.GetReferrers(ctx, fixture.Repository.ID, parent.Digest, nil)
	require.NoError(t, err)
	require.Len(t, referrers, 1)
	require.Equal(t, referrer.ID, referrers[0].ID)
}

func TestArtifactRepository(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()
	artifactRepository := fixture.ArtifactRepository
	tagRepository := fixture.TagRepository
	artifactObj := newRegistryArtifact(fixture.Namespace.ID, fixture.Repository.ID, "sha256:artifact-main")
	require.NoError(t, artifactRepository.Create(ctx, artifactObj))

	tagObj := &models.Tag{
		ID:           uuid.NewV7String(),
		RepositoryID: fixture.Repository.ID,
		ArtifactID:   artifactObj.ID,
		Name:         "latest",
	}
	require.NoError(t, tagRepository.Create(ctx, tagObj))

	got, err := artifactRepository.Get(ctx, artifactObj.ID)
	require.NoError(t, err)
	require.Equal(t, fixture.Repository.ID, got.Repository.ID)

	got, err = artifactRepository.GetByDigest(ctx, fixture.Repository.ID, artifactObj.Digest)
	require.NoError(t, err)
	require.Equal(t, artifactObj.ID, got.ID)

	artifacts, err := artifactRepository.GetByDigests(ctx, fixture.Repository.Name, []string{artifactObj.Digest})
	require.NoError(t, err)
	require.Len(t, artifacts, 1)
	require.Equal(t, artifactObj.ID, artifacts[0].ID)

	require.NoError(t, artifactRepository.Incr(ctx, artifactObj.ID))
	got, err = artifactRepository.Get(ctx, artifactObj.ID)
	require.NoError(t, err)
	require.Equal(t, int64(1), got.PullTimes)

	countByNamespace, err := artifactRepository.CountByNamespace(ctx, []string{fixture.Namespace.ID})
	require.NoError(t, err)
	require.Equal(t, int64(1), countByNamespace[fixture.Namespace.ID])

	countByRepository, err := artifactRepository.CountByRepository(ctx, []string{fixture.Repository.ID})
	require.NoError(t, err)
	require.Equal(t, int64(1), countByRepository[fixture.Repository.ID])

	limit := 10
	listed, err := artifactRepository.ListArtifact(ctx, api.ListArtifactRequest{
		Limit:      &limit,
		Namespace:  fixture.Namespace.Name,
		Repository: fixture.Repository.Name,
	})
	require.NoError(t, err)
	require.NotEmpty(t, listed)

	total, err := artifactRepository.CountArtifact(ctx, api.ListArtifactRequest{
		Namespace:  fixture.Namespace.Name,
		Repository: fixture.Repository.Name,
	})
	require.NoError(t, err)
	require.NotZero(t, total)

	blobObj := &models.Blob{
		ID:          uuid.NewV7String(),
		Digest:      "sha256:artifact-blob",
		Size:        123,
		ContentType: "application/octet-stream",
	}
	require.NoError(t, fixture.BlobRepository.Create(ctx, blobObj))
	require.NoError(t, artifactRepository.AssociateBlobs(ctx, artifactObj, []*models.Blob{blobObj}))

	sbom := &models.ArtifactSbom{
		ID:         uuid.NewV7String(),
		ArtifactID: artifactObj.ID,
		Raw:        []byte("sbom"),
		Status:     enums.TaskCommonStatusPending,
	}
	require.NoError(t, artifactRepository.CreateSbom(ctx, sbom))
	gotSbom, err := artifactRepository.GetSbom(ctx)
	require.NoError(t, err)
	require.Equal(t, sbom.ID, gotSbom.ID)
	require.NoError(t, artifactRepository.UpdateSbom(ctx, artifactObj.ID, map[string]any{
		query.ArtifactSbom.Status.ColumnName().String(): enums.TaskCommonStatusSuccess,
	}))

	vulnerability := &models.ArtifactVulnerability{
		ID:         uuid.NewV7String(),
		ArtifactID: artifactObj.ID,
		Raw:        []byte("vulnerability"),
		Status:     enums.TaskCommonStatusPending,
	}
	require.NoError(t, artifactRepository.CreateVulnerability(ctx, vulnerability))
	require.NoError(t, artifactRepository.UpdateVulnerability(ctx, artifactObj.ID, map[string]any{
		query.ArtifactVulnerability.Status.ColumnName().String(): enums.TaskCommonStatusSuccess,
	}))

	deleteByIDsArtifact := newRegistryArtifact(fixture.Namespace.ID, fixture.Repository.ID, "sha256:delete-by-ids")
	require.NoError(t, artifactRepository.Create(ctx, deleteByIDsArtifact))
	require.NoError(t, artifactRepository.DeleteByIDs(ctx, []string{deleteByIDsArtifact.ID}))

	require.NoError(t, artifactRepository.DeleteByDigest(ctx, fixture.Repository.Name, artifactObj.Digest))
	err = artifactRepository.DeleteByID(ctx, uuid.NewV7String())
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestArtifactRepositoryGetNamespaceSize(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()
	artifactObj := newRegistryArtifact(fixture.Namespace.ID, fixture.Repository.ID, "sha256:size")
	artifactObj.BlobsSize = 321
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, artifactObj))

	blobObj := &models.Blob{
		ID:          uuid.NewV7String(),
		Digest:      "sha256:size-blob",
		Size:        321,
		ContentType: "application/octet-stream",
	}
	require.NoError(t, fixture.BlobRepository.Create(ctx, blobObj))
	require.NoError(t, fixture.ArtifactRepository.AssociateBlobs(ctx, artifactObj, []*models.Blob{blobObj}))

	attributionRepository := reporegistry.NewBlobAttribution()
	_, err := attributionRepository.SyncAndSum(ctx, reporegistry.ScopeTypeNamespace, fixture.Namespace.ID)
	require.NoError(t, err)
	_, err = attributionRepository.SyncAndSum(ctx, reporegistry.ScopeTypeRepository, fixture.Repository.ID)
	require.NoError(t, err)

	namespaceSize, err := fixture.ArtifactRepository.GetNamespaceSize(ctx, fixture.Namespace.ID)
	require.NoError(t, err)
	require.Equal(t, int64(321), namespaceSize)

	repositorySize, err := fixture.ArtifactRepository.GetRepositorySize(ctx, fixture.Repository.ID)
	require.NoError(t, err)
	require.Equal(t, int64(321), repositorySize)
}

func TestArtifactRepositoryGetByDigestWithReports(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()
	artifactObj := newRegistryArtifact(fixture.Namespace.ID, fixture.Repository.ID, "sha256:with-reports")
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, artifactObj))
	require.NoError(t, fixture.ArtifactRepository.CreateSbom(ctx, &models.ArtifactSbom{
		ID:         uuid.NewV7String(),
		ArtifactID: artifactObj.ID,
		Result:     []byte("sbom"),
		Status:     enums.TaskCommonStatusSuccess,
	}))
	require.NoError(t, fixture.ArtifactRepository.CreateVulnerability(ctx, &models.ArtifactVulnerability{
		ID:         uuid.NewV7String(),
		ArtifactID: artifactObj.ID,
		Raw:        []byte("sigma/vulnerabilities/report.json.gz"),
		Status:     enums.TaskCommonStatusSuccess,
	}))

	got, err := fixture.ArtifactRepository.GetByDigestWithReports(ctx, fixture.Repository.ID, artifactObj.Digest)
	require.NoError(t, err)
	require.Equal(t, artifactObj.ID, got.ID)
	require.Equal(t, []byte("sbom"), got.Sbom.Result)
	require.Equal(t, []byte("sigma/vulnerabilities/report.json.gz"), got.Vulnerability.Raw)
	require.Equal(t, enums.TaskCommonStatusSuccess, got.Vulnerability.Status)

	_, err = fixture.ArtifactRepository.GetByDigestWithReports(ctx, fixture.Repository.ID, "sha256:missing")
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestArtifactRepositoryReferrersPushedBeforeSubject(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()

	subjectDigest := "sha256:referrers-subject"
	referrerDigest := "sha256:referrers-attestation"

	// The client pushes the referrer first: the subject digest is known, but the
	// subject artifact does not exist yet.
	referrerObj := newRegistryArtifact(fixture.Namespace.ID, fixture.Repository.ID, referrerDigest)
	referrerObj.ReferrerDigest = &subjectDigest
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, referrerObj))

	got, err := fixture.ArtifactRepository.GetReferrers(ctx, fixture.Repository.ID, subjectDigest, nil)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, referrerObj.ID, got[0].ID)
	require.Nil(t, got[0].ReferrerID)

	got, err = fixture.ArtifactRepository.GetReferrers(ctx, fixture.Repository.ID, subjectDigest, nil)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, referrerObj.ID, got[0].ID)

	// The subject is pushed afterwards and links the pending referrer.
	subjectObj := newRegistryArtifact(fixture.Namespace.ID, fixture.Repository.ID, subjectDigest)
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, subjectObj))
	require.NoError(t, fixture.ArtifactRepository.ResolveReferrers(ctx, fixture.Repository.ID, subjectDigest, subjectObj.ID))

	referrerRow, err := fixture.ArtifactRepository.GetByDigest(ctx, fixture.Repository.ID, referrerDigest)
	require.NoError(t, err)
	require.NotNil(t, referrerRow.ReferrerID)
	require.Equal(t, subjectObj.ID, *referrerRow.ReferrerID)
}
func TestArtifactRepositoryFindDeletableWithCursor(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()
	before := time.Now().Add(time.Hour).UnixMilli()

	// A regular artifact without tags is collectable.
	plain := newRegistryArtifact(fixture.Namespace.ID, fixture.Repository.ID, "sha256:plain")
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, plain))

	// A tagged artifact is protected.
	tagged := newRegistryArtifact(fixture.Namespace.ID, fixture.Repository.ID, "sha256:tagged")
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, tagged))
	require.NoError(t, fixture.TagRepository.Create(ctx, &models.Tag{
		ID:           uuid.NewV7String(),
		RepositoryID: fixture.Repository.ID,
		ArtifactID:   tagged.ID,
		Name:         "keep",
	}))

	// A referrer whose subject is still stored is protected.
	liveSubjectDigest := "sha256:live-subject"
	subject := newRegistryArtifact(fixture.Namespace.ID, fixture.Repository.ID, liveSubjectDigest)
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, subject))
	linked := newRegistryArtifact(fixture.Namespace.ID, fixture.Repository.ID, "sha256:linked-attestation")
	linked.ReferrerDigest = &liveSubjectDigest
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, linked))

	// A referrer whose subject was deleted is collected even when it is tagged:
	// a referrer without a subject is meaningless, and so is its tag.
	deletedSubjectDigest := "sha256:deleted-subject"
	deletedSubject := newRegistryArtifact(fixture.Namespace.ID, fixture.Repository.ID, deletedSubjectDigest)
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, deletedSubject))
	orphan := newRegistryArtifact(fixture.Namespace.ID, fixture.Repository.ID, "sha256:orphan-attestation")
	orphan.ReferrerDigest = &deletedSubjectDigest
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, orphan))
	require.NoError(t, fixture.TagRepository.Create(ctx, &models.Tag{
		ID:           uuid.NewV7String(),
		RepositoryID: fixture.Repository.ID,
		ArtifactID:   orphan.ID,
		Name:         "orphan",
	}))
	require.NoError(t, fixture.ArtifactRepository.DeleteByID(ctx, deletedSubject.ID))

	// A referrer that is still a child of a live index is protected even when
	// its subject is missing: buildkit stores attestations in both relations.
	missingSubjectDigest := "sha256:missing-index-subject"
	component := newRegistryArtifact(fixture.Namespace.ID, fixture.Repository.ID, "sha256:component-attestation")
	component.ReferrerDigest = &missingSubjectDigest
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, component))
	index := newRegistryArtifact(fixture.Namespace.ID, fixture.Repository.ID, "sha256:index")
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, index))
	require.NoError(t, fixture.ArtifactRepository.AssociateArtifact(ctx, index, []*models.Artifact{component}))

	deletable, err := fixture.ArtifactRepository.FindDeletableWithCursor(ctx, fixture.Repository.ID, before, "", 10)
	require.NoError(t, err)
	ids := make([]string, 0, len(deletable))
	for _, artifactObj := range deletable {
		ids = append(ids, artifactObj.ID)
	}
	require.Contains(t, ids, plain.ID)
	require.Contains(t, ids, orphan.ID)
	require.NotContains(t, ids, tagged.ID)
	require.NotContains(t, ids, linked.ID)
	require.NotContains(t, ids, component.ID)
	require.NotContains(t, ids, deletedSubject.ID)
}
