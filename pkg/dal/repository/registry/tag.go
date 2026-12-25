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
	"database/sql/driver"
	"errors"
	"fmt"
	"time"

	"github.com/jinzhu/copier"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	"github.com/go-sigma/sigma/pkg/utils"
	"github.com/go-sigma/sigma/pkg/utils/ptr"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

//go:generate go tool mockgen -destination=mocks/tag_mocks.go -package=mocks github.com/go-sigma/sigma/pkg/dal/repository/registry Tag

// Tag defines tag repository operations
type Tag interface {
	// Create creates a tag or updates the existing tag artifact on name conflict
	Create(ctx context.Context, tag *models.Tag) error
	// FindWithQuantityCursor finds tags outside the newest retained quantity with cursor pagination
	FindWithQuantityCursor(ctx context.Context, repositoryID string, quantity, limit int, last string) ([]*models.Tag, error)
	// FindWithDayCursor finds tags older than the given number of days with cursor pagination
	FindWithDayCursor(ctx context.Context, repositoryID string, day, limit int, last string) ([]*models.Tag, error)
	// GetByID gets the tag with the specified tag ID
	GetByID(ctx context.Context, tagID string) (*models.Tag, error)
	// GetByName gets the tag with the specified repository and tag name
	GetByName(ctx context.Context, repositoryID string, tag string) (*models.Tag, error)
	// GetByArtifactID gets the tag with the specified repository and artifact ID
	GetByArtifactID(ctx context.Context, repositoryID, artifactID string) (*models.Tag, error)
	// DeleteByName deletes the tag with the specified repository and tag name
	DeleteByName(ctx context.Context, repositoryID string, tag string) error
	// DeleteByArtifactID deletes tags with the specified artifact ID
	DeleteByArtifactID(ctx context.Context, artifactID string) error
	// DeleteByArtifactIDs deletes tags with the specified artifact IDs
	DeleteByArtifactIDs(ctx context.Context, artifactIDs []string) error
	// Incr increases the tag pull count
	Incr(ctx context.Context, id string) error
	// ListByDtPagination lists tags in the specified repository with cursor pagination
	ListByDtPagination(ctx context.Context, repository string, limit int, lastID ...string) ([]*models.Tag, error)
	// ListTag lists tags in a repository with filtering, pagination, and sorting
	ListTag(ctx context.Context, repositoryID string, name *string, types []enums.ArtifactType, pagination api.Pagination, sort api.Sortable) ([]*models.Tag, int64, error)
	// ListTagNames lists tag names in a repository using name cursor pagination ordered lexicographically
	ListTagNames(ctx context.Context, repositoryID, last string, limit int) ([]*models.Tag, error)
	// CountByNamespace counts tags grouped by namespace ID
	CountByNamespace(ctx context.Context, namespaceIDs []string) (map[string]int64, error)
	// CountByRepositories counts tags grouped by repository ID
	CountByRepositories(ctx context.Context, repositoryIDs []string) (map[string]int64, error)
	// CountByRepository counts tags in the specified repository
	CountByRepository(ctx context.Context, repositoryID string) (int64, error)
	// DeleteByID deletes the tag with the specified tag ID
	DeleteByID(ctx context.Context, id string) error
	// CountByArtifact counts tags grouped by artifact ID
	CountByArtifact(ctx context.Context, artifactIDs []string) (map[string]int64, error)
}

type tagRepository struct {
	tx *query.Query
}

// NewTag creates a new tag repository with the optional query transaction
func NewTag(txs ...*query.Query) Tag {
	tx := query.Q
	if len(txs) > 0 {
		tx = txs[0]
	}
	return &tagRepository{
		tx: tx,
	}
}

// Create creates a tag or updates the existing tag artifact on name conflict
func (s *tagRepository) Create(ctx context.Context, tag *models.Tag) error {
	findTagObj, err := s.tx.Tag.WithContext(ctx).Where(
		s.tx.Tag.RepositoryID.Eq(tag.RepositoryID),
		s.tx.Tag.Name.Eq(tag.Name)).First()
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		err = s.tx.Tag.WithContext(ctx).Create(tag)
		if err != nil {
			return err
		}
		return incrementTagCount(ctx, s.tx, string(tag.RepositoryID), 1)
	}
	_, err = s.tx.Tag.WithContext(ctx).Where(
		s.tx.Tag.RepositoryID.Eq(tag.RepositoryID),
		s.tx.Tag.Name.Eq(tag.Name)).Updates(map[string]any{
		query.Tag.ArtifactID.ColumnName().String(): tag.ArtifactID,
	})
	if err != nil {
		return err
	}
	findTagObj.ArtifactID = tag.ArtifactID
	return copier.Copy(findTagObj, tag)
}

// FindWithQuantityCursor finds tags outside the newest retained quantity with cursor pagination
func (s *tagRepository) FindWithQuantityCursor(ctx context.Context, repositoryID string, quantity, limit int, last string) ([]*models.Tag, error) {
	keptSubQuery := s.tx.Tag.WithContext(ctx).
		Select(s.tx.Tag.ID).
		Where(s.tx.Tag.RepositoryID.Eq(ulid.ID(repositoryID))).
		Order(s.tx.Tag.UpdatedAt.Desc(), s.tx.Tag.ID.Desc()).
		Limit(quantity)
	return s.tx.Tag.WithContext(ctx).
		Where(s.tx.Tag.RepositoryID.Eq(ulid.ID(repositoryID))).
		Where(s.tx.Tag.ID.Gt(ulid.ID(last))).
		Where(s.tx.Tag.Columns(s.tx.Tag.ID).NotIn(keptSubQuery)).
		Order(s.tx.Tag.ID).
		Limit(limit).
		Find()
}

// FindWithDayCursor finds tags older than the given number of days with cursor pagination
func (s *tagRepository) FindWithDayCursor(ctx context.Context, repositoryID string, day, limit int, last string) ([]*models.Tag, error) {
	before := time.Now().Add(-24 * time.Hour * time.Duration(day)).UTC().UnixMilli()
	return s.tx.Tag.WithContext(ctx).
		Where(s.tx.Tag.RepositoryID.Eq(ulid.ID(repositoryID))).
		Where(s.tx.Tag.ID.Gt(ulid.ID(last))).
		Where(s.tx.Tag.UpdatedAt.Lt(before)).
		Limit(limit).Order(s.tx.Tag.ID).Find()
}

// FindDeletableTagForUpdate revalidates and locks a stale GC candidate.
func FindDeletableTagForUpdate(ctx context.Context, tx *query.Query, repositoryID, tagID string, ruleType enums.RetentionRuleType, amount int) (*models.Tag, error) {
	q := tx.Tag.WithContext(ctx).
		Where(tx.Tag.RepositoryID.Eq(ulid.ID(repositoryID)), tx.Tag.ID.Eq(ulid.ID(tagID))).
		Clauses(clause.Locking{Strength: "UPDATE"})

	switch ruleType {
	case enums.RetentionRuleTypeDay:
		q = q.Where(tx.Tag.UpdatedAt.Lt(time.Now().Add(-24 * time.Hour * time.Duration(amount)).UTC().UnixMilli()))
	case enums.RetentionRuleTypeQuantity:
		keptSubQuery := tx.Tag.WithContext(ctx).
			Select(tx.Tag.ID).
			Where(tx.Tag.RepositoryID.Eq(ulid.ID(repositoryID))).
			Order(tx.Tag.UpdatedAt.Desc(), tx.Tag.ID.Desc()).
			Limit(amount)
		q = q.Where(tx.Tag.Columns(tx.Tag.ID).NotIn(keptSubQuery))
	default:
		return nil, fmt.Errorf("unsupported retention rule type %q", ruleType)
	}
	tagObj, err := q.First()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return tagObj, err
}

// GetByID gets the tag with the specified tag ID
func (s *tagRepository) GetByID(ctx context.Context, tagID string) (*models.Tag, error) {
	q := s.tx.Tag.WithContext(ctx).Where(s.tx.Tag.ID.Eq(ulid.ID(tagID)))
	q.UnderlyingDB().Preload("Artifact.ArtifactSubs.Vulnerability")
	q.UnderlyingDB().Preload("Artifact.ArtifactSubs.Sbom")
	q.Preload(s.tx.Tag.Artifact.ArtifactSubs)
	q.Preload(s.tx.Tag.Artifact.Vulnerability)
	q.Preload(s.tx.Tag.Artifact.Sbom)
	return q.First()
}

// GetByName gets the tag with the specified repository and tag name
func (s *tagRepository) GetByName(ctx context.Context, repositoryID string, tag string) (*models.Tag, error) {
	return s.tx.Tag.WithContext(ctx).
		Where(s.tx.Tag.RepositoryID.Eq(ulid.ID(repositoryID)), s.tx.Tag.Name.Eq(tag)).
		Preload(s.tx.Tag.Artifact).
		First()
}

// GetByArtifactID gets the tag with the specified repository and artifact ID
func (s *tagRepository) GetByArtifactID(ctx context.Context, repositoryID, artifactID string) (*models.Tag, error) {
	return s.tx.Tag.WithContext(ctx).Where(s.tx.Tag.RepositoryID.Eq(ulid.ID(repositoryID)), s.tx.Tag.ArtifactID.Eq(ulid.ID(artifactID))).First()
}

// DeleteByName deletes the tag with the specified repository and tag name
func (s *tagRepository) DeleteByName(ctx context.Context, repositoryID string, tag string) error {
	tagObj, err := s.tx.Tag.WithContext(ctx).Where(s.tx.Tag.RepositoryID.Eq(ulid.ID(repositoryID)), s.tx.Tag.Name.Eq(tag)).First()
	if err != nil {
		return err
	}
	delTagObj := &models.Tag{ID: tagObj.ID}
	matched, err := s.tx.Tag.WithContext(ctx).Delete(delTagObj)
	if err != nil {
		return err
	}
	if matched.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return decrementTagCount(ctx, s.tx, string(tagObj.RepositoryID), 1)
}

// DeleteByArtifactID deletes tags with the specified artifact ID
func (s *tagRepository) DeleteByArtifactID(ctx context.Context, artifactID string) error {
	// sql: update tags set deleted_at = now() where artifact_id = ?
	tagObjs, err := s.tx.Tag.WithContext(ctx).Where(s.tx.Tag.ArtifactID.Eq(ulid.ID(artifactID))).Find()
	if err != nil {
		return err
	}
	if len(tagObjs) == 0 {
		return nil
	}
	matched, err := s.tx.Tag.WithContext(ctx).Where(s.tx.Tag.ArtifactID.Eq(ulid.ID(artifactID))).Delete()
	if err != nil {
		return err
	}
	if matched.RowsAffected == 0 {
		return nil
	}
	return decrementTagCount(ctx, s.tx, string(tagObjs[0].RepositoryID), matched.RowsAffected)
}

// DeleteByArtifactIDs deletes tags with the specified artifact IDs
func (s *tagRepository) DeleteByArtifactIDs(ctx context.Context, artifactIDs []string) error {
	if len(artifactIDs) == 0 {
		return nil
	}
	tagObjs, err := s.tx.Tag.WithContext(ctx).Where(s.tx.Tag.ArtifactID.In(ulid.Values(artifactIDs)...)).Find()
	if err != nil {
		return err
	}
	if len(tagObjs) == 0 {
		return nil
	}
	matched, err := s.tx.Tag.WithContext(ctx).Where(s.tx.Tag.ArtifactID.In(ulid.Values(artifactIDs)...)).Delete()
	if err != nil {
		return err
	}
	if matched.RowsAffected == 0 {
		return nil
	}
	counts := make(map[string]int64, 1)
	for _, tagObj := range tagObjs {
		counts[string(tagObj.RepositoryID)]++
	}
	for repositoryID, count := range counts {
		if err := decrementTagCount(ctx, s.tx, repositoryID, count); err != nil {
			return err
		}
	}
	return nil
}

// Incr increases the tag pull count
func (s *tagRepository) Incr(ctx context.Context, id string) error {
	_, err := s.tx.Tag.WithContext(ctx).Where(s.tx.Tag.ID.Eq(ulid.ID(id))).
		UpdateColumns(map[string]any{
			"pull_times": gorm.Expr("pull_times + ?", 1),
			"last_pull":  time.Now().UnixMilli(),
		})
	return err
}

// ListByDtPagination lists tags in the specified repository with cursor pagination
func (s *tagRepository) ListByDtPagination(ctx context.Context, repository string, limit int, lastID ...string) ([]*models.Tag, error) {
	do := s.tx.Tag.WithContext(ctx).
		LeftJoin(s.tx.Repository, s.tx.Tag.RepositoryID.EqCol(s.tx.Repository.ID)).
		Where(s.tx.Repository.Name.Eq(repository))
	if len(lastID) > 0 {
		do = do.Where(s.tx.Tag.ID.Gt(ulid.ID(lastID[0])))
	}
	tags, err := do.Order(s.tx.Tag.ID).Limit(limit).Find()
	return tags, err
}

// ListTagNames lists tag names in a repository using name cursor pagination ordered lexicographically
func (s *tagRepository) ListTagNames(ctx context.Context, repositoryID, last string, limit int) ([]*models.Tag, error) {
	q := s.tx.Tag.WithContext(ctx).
		Where(s.tx.Tag.RepositoryID.Eq(ulid.ID(repositoryID)))
	if last != "" {
		q = q.Where(s.tx.Tag.Name.Gt(last))
	}
	return q.Select(s.tx.Tag.Name).Order(s.tx.Tag.Name).Limit(limit).Find()
}

// ListTag lists tags in a repository with filtering, pagination, and sorting
func (s *tagRepository) ListTag(ctx context.Context, repositoryID string, name *string, types []enums.ArtifactType, pagination api.Pagination, sort api.Sortable) ([]*models.Tag, int64, error) {
	var mTypes []driver.Valuer

	if len(types) > 0 {
		for _, t := range types {
			mTypes = append(mTypes, t)
		}
	}
	pagination = utils.NormalizePagination(pagination)
	q := s.tx.Tag.WithContext(ctx).Where(s.tx.Tag.RepositoryID.Eq(ulid.ID(repositoryID)))
	if len(types) > 0 {
		q = q.RightJoin(s.tx.Artifact, s.tx.Tag.ArtifactID.EqCol(s.tx.Artifact.ID), s.tx.Artifact.Type.In(mTypes...))
	} else {
		q = q.RightJoin(s.tx.Artifact, s.tx.Tag.ArtifactID.EqCol(s.tx.Artifact.ID))
	}
	if name != nil {
		q = q.Where(s.tx.Tag.Name.Like(fmt.Sprintf("%%%s%%", ptr.To(name))))
	}
	field, ok := s.tx.Tag.GetFieldByName(ptr.To(sort.Sort))
	if ok {
		switch ptr.To(sort.Method) {
		case enums.SortMethodDesc:
			q = q.Order(field.Desc())
		case enums.SortMethodAsc:
			q = q.Order(field)
		default:
			q = q.Order(s.tx.Tag.UpdatedAt.Desc())
		}
	} else {
		q = q.Order(s.tx.Tag.UpdatedAt.Desc())
	}
	if len(types) > 0 {
		q = q.Preload(s.tx.Tag.Artifact.ArtifactSubs.On(s.tx.Artifact.Type.In(mTypes...)))
	} else {
		q = q.Preload(s.tx.Tag.Artifact.ArtifactSubs)
	}
	q = q.Preload(s.tx.Tag.Artifact.Vulnerability)
	q = q.Preload(s.tx.Tag.Artifact.Sbom)
	q.UnderlyingDB().Preload("Artifact.ArtifactSubs.Vulnerability")
	q.UnderlyingDB().Preload("Artifact.ArtifactSubs.Sbom")
	return q.FindByPage(ptr.To(pagination.Limit)*(ptr.To(pagination.Page)-1), ptr.To(pagination.Limit))
}

// DeleteByID deletes the tag with the specified tag ID
func (s *tagRepository) DeleteByID(ctx context.Context, id string) error {
	tagObj, err := s.tx.Tag.WithContext(ctx).Where(s.tx.Tag.ID.Eq(ulid.ID(id))).First()
	if err != nil {
		return err
	}
	t := &models.Tag{ID: ulid.ID(id)}
	matched, err := s.tx.Tag.WithContext(ctx).Delete(t)
	if err != nil {
		return err
	}
	if matched.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return decrementTagCount(ctx, s.tx, string(tagObj.RepositoryID), 1)
}

// CountByArtifact counts tags grouped by artifact ID
func (s *tagRepository) CountByArtifact(ctx context.Context, artifactIDs []string) (map[string]int64, error) {
	tagCount := make(map[string]int64)
	var count []struct {
		ArtifactID ulid.ID `gorm:"column:artifact_id"`
		Count      int64   `gorm:"column:count"`
	}
	err := s.tx.Tag.WithContext(ctx).
		LeftJoin(s.tx.Artifact, s.tx.Tag.ArtifactID.EqCol(s.tx.Artifact.ID)).
		Where(s.tx.Artifact.ID.In(ulid.Values(artifactIDs)...)).
		Group(s.tx.Artifact.ID).
		Select(s.tx.Artifact.ID.As("artifact_id"), s.tx.Tag.ID.Count().As("count")).
		Scan(&count)
	if err != nil {
		return nil, err
	}
	for _, c := range count {
		tagCount[string(c.ArtifactID)] = c.Count
	}
	return tagCount, nil
}

// CountByNamespace counts tags grouped by namespace ID
func (s *tagRepository) CountByNamespace(ctx context.Context, namespaceIDs []string) (map[string]int64, error) {
	tagCount := make(map[string]int64)
	var count []struct {
		NamespaceID ulid.ID `gorm:"column:namespace_id"`
		Count       int64   `gorm:"column:count"`
	}
	err := s.tx.Tag.WithContext(ctx).
		LeftJoin(s.tx.Repository, s.tx.Repository.ID.EqCol(s.tx.Tag.RepositoryID)).
		Where(s.tx.Repository.NamespaceID.In(ulid.Values(namespaceIDs)...)).
		Group(s.tx.Repository.NamespaceID).
		Select(s.tx.Repository.NamespaceID, s.tx.Tag.ID.Count().As("count")).
		Scan(&count)
	if err != nil {
		return nil, err
	}
	for _, c := range count {
		tagCount[string(c.NamespaceID)] = c.Count
	}
	return tagCount, nil
}

// CountByRepositories counts tags grouped by repository ID
func (s *tagRepository) CountByRepositories(ctx context.Context, repositoryIDs []string) (map[string]int64, error) {
	tagCount := make(map[string]int64)
	var count []struct {
		RepositoryID ulid.ID `gorm:"column:repository_id"`
		Count        int64   `gorm:"column:count"`
	}
	err := s.tx.Tag.WithContext(ctx).
		Where(s.tx.Tag.RepositoryID.In(ulid.Values(repositoryIDs)...)).
		Group(s.tx.Tag.RepositoryID).
		Select(s.tx.Tag.RepositoryID, s.tx.Tag.ID.Count().As("count")).
		Scan(&count)
	if err != nil {
		return nil, err
	}
	for _, c := range count {
		tagCount[string(c.RepositoryID)] = c.Count
	}
	return tagCount, nil
}

// CountByRepository counts tags in the specified repository
func (s *tagRepository) CountByRepository(ctx context.Context, repositoryID string) (int64, error) {
	return s.tx.Tag.WithContext(ctx).Where(s.tx.Tag.RepositoryID.Eq(ulid.ID(repositoryID))).Count()
}
