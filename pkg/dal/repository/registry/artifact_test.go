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
	"github.com/go-sigma/sigma/pkg/utils/ulid"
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
	namespaceObj := &models.Namespace{ID: ulid.NewString(), Name: "claim-vulnerability"}
	require.NoError(t, query.Q.Namespace.WithContext(ctx).Create(namespaceObj))
	repositoryObj := &models.Repository{ID: ulid.NewString(), Name: "claim-vulnerability/repo", NamespaceID: namespaceObj.ID}
	require.NoError(t, query.Q.Repository.WithContext(ctx).Create(repositoryObj))

	pendingArtifact := &models.Artifact{
		ID:           ulid.NewString(),
		NamespaceID:  namespaceObj.ID,
		RepositoryID: repositoryObj.ID,
		Digest:       "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}
	require.NoError(t, query.Q.Artifact.WithContext(ctx).Create(pendingArtifact))
	pendingVulnerability := &models.ArtifactVulnerability{
		ID:         ulid.NewString(),
		ArtifactID: pendingArtifact.ID,
		Status:     enums.TaskCommonStatusPending,
	}
	require.NoError(t, query.Q.ArtifactVulnerability.WithContext(ctx).Create(pendingVulnerability))

	repoArtifact := reporegistry.NewArtifact()
	claimed, err := repoArtifact.ClaimVulnerability(ctx, staleBefore)
	require.NoError(t, err)
	require.Equal(t, pendingVulnerability.ID, claimed.ID)
	require.NotNil(t, claimed.Artifact)
	require.NotNil(t, claimed.Artifact.Repository)

	claimedObj, err := query.Q.ArtifactVulnerability.WithContext(ctx).Where(
		query.ArtifactVulnerability.ID.Eq(pendingVulnerability.ID),
	).First()
	require.NoError(t, err)
	require.Equal(t, enums.TaskCommonStatusDoing, claimedObj.Status)

	_, err = repoArtifact.ClaimVulnerability(ctx, staleBefore)
	require.True(t, errors.Is(err, gorm.ErrRecordNotFound))

	staleArtifact := &models.Artifact{
		ID:           ulid.NewString(),
		NamespaceID:  namespaceObj.ID,
		RepositoryID: repositoryObj.ID,
		Digest:       "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
	}
	require.NoError(t, query.Q.Artifact.WithContext(ctx).Create(staleArtifact))
	staleVulnerability := &models.ArtifactVulnerability{
		ID:         ulid.NewString(),
		ArtifactID: staleArtifact.ID,
		Status:     enums.TaskCommonStatusDoing,
	}
	require.NoError(t, query.Q.ArtifactVulnerability.WithContext(ctx).Create(staleVulnerability))
	oldUpdatedAt := time.Now().Add(-7 * time.Hour).UnixMilli()
	_, err = query.Q.ArtifactVulnerability.WithContext(ctx).
		Where(query.ArtifactVulnerability.ID.Eq(staleVulnerability.ID)).
		UpdateColumn(query.ArtifactVulnerability.UpdatedAt, oldUpdatedAt)
	require.NoError(t, err)

	claimed, err = repoArtifact.ClaimVulnerability(ctx, staleBefore)
	require.NoError(t, err)
	require.Equal(t, staleVulnerability.ID, claimed.ID)

	refreshed, err := query.Q.ArtifactVulnerability.WithContext(ctx).
		Where(query.Q.ArtifactVulnerability.ID.Eq(staleVulnerability.ID)).
		First()
	require.NoError(t, err)
	require.Greater(t, refreshed.UpdatedAt, staleBefore)

	_, err = repoArtifact.ClaimVulnerability(ctx, staleBefore)
	require.True(t, errors.Is(err, gorm.ErrRecordNotFound))
}

func TestArtifactRepositoryAssociateArtifact(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()
	parent := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), "sha256:parent")
	child := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), "sha256:child")
	referrer := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), "sha256:referrer")
	referrer.ReferrerID = &parent.ID
	referrer.ReferrerDigest = &parent.Digest
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, parent))
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, child))
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, referrer))

	require.NoError(t, fixture.ArtifactRepository.AssociateArtifact(ctx, parent, []*models.Artifact{child}))
	require.NoError(t, fixture.ArtifactRepository.IsArtifactAssociatedWithArtifact(ctx, string(child.ID)))

	referrers, err := fixture.ArtifactRepository.GetReferrers(ctx, string(fixture.Repository.ID), parent.Digest, nil)
	require.NoError(t, err)
	require.Len(t, referrers, 1)
	require.Equal(t, referrer.ID, referrers[0].ID)
}

func TestArtifactRepository(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()
	repoArtifact := fixture.ArtifactRepository
	repoTag := fixture.TagRepository
	artifactObj := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), "sha256:artifact-main")
	require.NoError(t, repoArtifact.Create(ctx, artifactObj))

	tagObj := &models.Tag{
		ID:           ulid.NewString(),
		RepositoryID: fixture.Repository.ID,
		ArtifactID:   artifactObj.ID,
		Name:         "latest",
	}
	require.NoError(t, repoTag.Create(ctx, tagObj))

	got, err := repoArtifact.Get(ctx, string(artifactObj.ID))
	require.NoError(t, err)
	require.Equal(t, fixture.Repository.ID, got.Repository.ID)

	got, err = repoArtifact.GetByDigest(ctx, string(fixture.Repository.ID), artifactObj.Digest)
	require.NoError(t, err)
	require.Equal(t, artifactObj.ID, got.ID)

	artifacts, err := repoArtifact.GetByDigests(ctx, fixture.Repository.Name, []string{artifactObj.Digest})
	require.NoError(t, err)
	require.Len(t, artifacts, 1)
	require.Equal(t, artifactObj.ID, artifacts[0].ID)

	require.NoError(t, repoArtifact.Incr(ctx, string(artifactObj.ID)))
	got, err = repoArtifact.Get(ctx, string(artifactObj.ID))
	require.NoError(t, err)
	require.Equal(t, int64(1), got.PullTimes)

	countByNamespace, err := repoArtifact.CountByNamespace(ctx, []string{string(fixture.Namespace.ID)})
	require.NoError(t, err)
	require.Equal(t, int64(1), countByNamespace[string(fixture.Namespace.ID)])

	countByRepository, err := repoArtifact.CountByRepository(ctx, []string{string(fixture.Repository.ID)})
	require.NoError(t, err)
	require.Equal(t, int64(1), countByRepository[string(fixture.Repository.ID)])

	limit := 10
	listed, err := repoArtifact.ListArtifact(ctx, string(fixture.Repository.ID), api.Pagination{Limit: &limit})
	require.NoError(t, err)
	require.NotEmpty(t, listed)

	total, err := repoArtifact.CountArtifact(ctx, string(fixture.Repository.ID))
	require.NoError(t, err)
	require.NotZero(t, total)

	blobObj := &models.Blob{
		ID:          ulid.NewString(),
		Digest:      "sha256:artifact-blob",
		Size:        123,
		ContentType: "application/octet-stream",
	}
	require.NoError(t, fixture.BlobRepository.Create(ctx, blobObj))
	require.NoError(t, repoArtifact.AssociateBlobs(ctx, artifactObj, []*models.Blob{blobObj}))

	sbom := &models.ArtifactSbom{
		ID:         ulid.NewString(),
		ArtifactID: artifactObj.ID,
		RawPath:    "sbom",
		Status:     enums.TaskCommonStatusPending,
	}
	require.NoError(t, repoArtifact.CreateSbom(ctx, sbom))
	gotSbom, err := repoArtifact.GetSbom(ctx)
	require.NoError(t, err)
	require.Equal(t, sbom.ID, gotSbom.ID)
	require.NoError(t, repoArtifact.UpdateSbom(ctx, string(artifactObj.ID), map[string]any{
		query.ArtifactSbom.Status.ColumnName().String(): enums.TaskCommonStatusSuccess,
	}))

	vulnerability := &models.ArtifactVulnerability{
		ID:         ulid.NewString(),
		ArtifactID: artifactObj.ID,
		RawPath:    "vulnerability",
		Status:     enums.TaskCommonStatusPending,
	}
	require.NoError(t, repoArtifact.CreateVulnerability(ctx, vulnerability))
	require.NoError(t, repoArtifact.UpdateVulnerability(ctx, string(artifactObj.ID), map[string]any{
		query.ArtifactVulnerability.Status.ColumnName().String(): enums.TaskCommonStatusSuccess,
	}))

	deleteByIDsArtifact := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), "sha256:delete-by-ids")
	require.NoError(t, repoArtifact.Create(ctx, deleteByIDsArtifact))
	require.NoError(t, repoArtifact.DeleteByIDs(ctx, []string{string(deleteByIDsArtifact.ID)}))

	require.NoError(t, repoArtifact.DeleteByDigest(ctx, string(fixture.Repository.ID), artifactObj.Digest))
	err = repoArtifact.DeleteByID(ctx, string(ulid.NewString()))
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestArtifactRepositoryDeleteByDigestScopedToRepository(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()

	otherRepo := &models.Repository{
		ID:          ulid.NewString(),
		NamespaceID: fixture.Namespace.ID,
		Name:        fixture.Namespace.Name + "/other",
	}
	require.NoError(t, query.Q.Repository.WithContext(ctx).Create(otherRepo))

	digest := "sha256:scoped-delete"
	first := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), digest)
	second := newRegistryArtifact(string(fixture.Namespace.ID), string(otherRepo.ID), digest)
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, first))
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, second))

	require.NoError(t, fixture.ArtifactRepository.DeleteByDigest(ctx, string(fixture.Repository.ID), digest))

	_, err := fixture.ArtifactRepository.GetByDigest(ctx, string(fixture.Repository.ID), digest)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	got, err := fixture.ArtifactRepository.GetByDigest(ctx, string(otherRepo.ID), digest)
	require.NoError(t, err)
	require.Equal(t, second.ID, got.ID)
}

func TestArtifactRepositoryGetNamespaceSize(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()
	artifactObj := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), "sha256:size")
	artifactObj.BlobsSize = 321
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, artifactObj))

	blobObj := &models.Blob{
		ID:          ulid.NewString(),
		Digest:      "sha256:size-blob",
		Size:        321,
		ContentType: "application/octet-stream",
	}
	require.NoError(t, fixture.BlobRepository.Create(ctx, blobObj))
	require.NoError(t, fixture.ArtifactRepository.AssociateBlobs(ctx, artifactObj, []*models.Blob{blobObj}))

	repoAttribution := reporegistry.NewBlobAttribution()
	_, err := repoAttribution.SyncAndSum(ctx, reporegistry.ScopeTypeNamespace, string(fixture.Namespace.ID))
	require.NoError(t, err)
	_, err = repoAttribution.SyncAndSum(ctx, reporegistry.ScopeTypeRepository, string(fixture.Repository.ID))
	require.NoError(t, err)

	namespaceSize, err := fixture.ArtifactRepository.GetNamespaceSize(ctx, string(fixture.Namespace.ID))
	require.NoError(t, err)
	require.Equal(t, int64(321), namespaceSize)

	repositorySize, err := fixture.ArtifactRepository.GetRepositorySize(ctx, string(fixture.Repository.ID))
	require.NoError(t, err)
	require.Equal(t, int64(321), repositorySize)
}

func TestArtifactRepositoryGetByDigestWithReports(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()
	artifactObj := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), "sha256:with-reports")
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, artifactObj))
	require.NoError(t, fixture.ArtifactRepository.CreateSbom(ctx, &models.ArtifactSbom{
		ID:         ulid.NewString(),
		ArtifactID: artifactObj.ID,
		Result:     []byte("sbom"),
		Status:     enums.TaskCommonStatusSuccess,
	}))
	require.NoError(t, fixture.ArtifactRepository.CreateVulnerability(ctx, &models.ArtifactVulnerability{
		ID:         ulid.NewString(),
		ArtifactID: artifactObj.ID,
		RawPath:    "sigma/vulnerabilities/report.json.gz",
		Status:     enums.TaskCommonStatusSuccess,
	}))

	got, err := fixture.ArtifactRepository.GetByDigestWithReports(ctx, string(fixture.Repository.ID), artifactObj.Digest)
	require.NoError(t, err)
	require.Equal(t, artifactObj.ID, got.ID)
	require.Equal(t, []byte("sbom"), got.Sbom.Result)
	require.Equal(t, "sigma/vulnerabilities/report.json.gz", got.Vulnerability.RawPath)
	require.Equal(t, enums.TaskCommonStatusSuccess, got.Vulnerability.Status)

	_, err = fixture.ArtifactRepository.GetByDigestWithReports(ctx, string(fixture.Repository.ID), "sha256:missing")
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestArtifactRepositoryReferrersPushedBeforeSubject(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()

	subjectDigest := "sha256:referrers-subject"
	referrerDigest := "sha256:referrers-attestation"

	// The client pushes the referrer first: the subject digest is known, but the
	// subject artifact does not exist yet.
	referrerObj := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), referrerDigest)
	referrerObj.ReferrerDigest = &subjectDigest
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, referrerObj))

	got, err := fixture.ArtifactRepository.GetReferrers(ctx, string(fixture.Repository.ID), subjectDigest, nil)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, referrerObj.ID, got[0].ID)
	require.Nil(t, got[0].ReferrerID)

	got, err = fixture.ArtifactRepository.GetReferrers(ctx, string(fixture.Repository.ID), subjectDigest, nil)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, referrerObj.ID, got[0].ID)

	// The subject is pushed afterwards and links the pending referrer.
	subjectObj := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), subjectDigest)
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, subjectObj))
	require.NoError(t, fixture.ArtifactRepository.ResolveReferrers(ctx, string(fixture.Repository.ID), subjectDigest, string(subjectObj.ID)))

	referrerRow, err := fixture.ArtifactRepository.GetByDigest(ctx, string(fixture.Repository.ID), referrerDigest)
	require.NoError(t, err)
	require.NotNil(t, referrerRow.ReferrerID)
	require.Equal(t, subjectObj.ID, *referrerRow.ReferrerID)
}
func TestArtifactRepositoryFindDeletableWithCursor(t *testing.T) {
	fixture := newRegistryFixture(t)
	ctx := t.Context()
	before := time.Now().Add(time.Hour).UnixMilli()

	// A regular artifact without tags is collectable.
	plain := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), "sha256:plain")
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, plain))

	// A tagged artifact is protected.
	tagged := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), "sha256:tagged")
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, tagged))
	require.NoError(t, fixture.TagRepository.Create(ctx, &models.Tag{
		ID:           ulid.NewString(),
		RepositoryID: fixture.Repository.ID,
		ArtifactID:   tagged.ID,
		Name:         "keep",
	}))

	// A referrer whose subject is still stored is protected.
	liveSubjectDigest := "sha256:live-subject"
	subject := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), liveSubjectDigest)
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, subject))
	linked := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), "sha256:linked-attestation")
	linked.ReferrerDigest = &liveSubjectDigest
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, linked))

	// A referrer whose subject was deleted is collected even when it is tagged:
	// a referrer without a subject is meaningless, and so is its tag.
	deletedSubjectDigest := "sha256:deleted-subject"
	deletedSubject := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), deletedSubjectDigest)
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, deletedSubject))
	orphan := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), "sha256:orphan-attestation")
	orphan.ReferrerDigest = &deletedSubjectDigest
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, orphan))
	require.NoError(t, fixture.TagRepository.Create(ctx, &models.Tag{
		ID:           ulid.NewString(),
		RepositoryID: fixture.Repository.ID,
		ArtifactID:   orphan.ID,
		Name:         "orphan",
	}))
	require.NoError(t, fixture.ArtifactRepository.DeleteByID(ctx, string(deletedSubject.ID)))

	// A referrer that is still a child of a live index is protected even when
	// its subject is missing: buildkit stores attestations in both relations.
	missingSubjectDigest := "sha256:missing-index-subject"
	component := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), "sha256:component-attestation")
	component.ReferrerDigest = &missingSubjectDigest
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, component))
	index := newRegistryArtifact(string(fixture.Namespace.ID), string(fixture.Repository.ID), "sha256:index")
	require.NoError(t, fixture.ArtifactRepository.Create(ctx, index))
	require.NoError(t, fixture.ArtifactRepository.AssociateArtifact(ctx, index, []*models.Artifact{component}))

	deletable, err := fixture.ArtifactRepository.FindDeletableWithCursor(ctx, string(fixture.Repository.ID), before, "", 10)
	require.NoError(t, err)
	ids := make([]ulid.ID, 0, len(deletable))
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
