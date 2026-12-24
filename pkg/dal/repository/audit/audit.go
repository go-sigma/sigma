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

package audit

import (
	"context"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	"github.com/go-sigma/sigma/pkg/utils"
	"github.com/go-sigma/sigma/pkg/utils/ptr"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

//go:generate go tool mockgen -destination=mocks/audit_mocks.go -package=mocks github.com/go-sigma/sigma/pkg/dal/repository/audit Audit

// Audit defines audit repository operations
type Audit interface {
	// Create creates a new audit record
	Create(ctx context.Context, audit *models.Audit) error
	// SoftDeleteBefore soft deletes audit records created before the cutoff
	SoftDeleteBefore(ctx context.Context, createdBefore int64, limit int) (int64, error)
	// HardDeleteBefore hard deletes audit records created before the cutoff
	HardDeleteBefore(ctx context.Context, createdBefore int64, limit int) (int64, error)
	// List lists audit records matching the filter with pagination and sorting
	List(ctx context.Context, filter api.AuditFilter, namespaceID *string, pagination api.Pagination, sort api.Sortable) ([]*models.Audit, int64, error)
	// ListAll lists audit records matching the filter for export
	ListAll(ctx context.Context, filter api.AuditFilter, namespaceID *string) ([]*models.Audit, error)
}

type auditRepository struct {
	tx *query.Query
}

// NewAudit creates a new audit repository with the optional query transaction
func NewAudit(txs ...*query.Query) Audit {
	tx := query.Q
	if len(txs) > 0 {
		tx = txs[0]
	}
	return &auditRepository{
		tx: tx,
	}
}

// Create creates a new audit record
func (s *auditRepository) Create(ctx context.Context, audit *models.Audit) error {
	return s.tx.Audit.WithContext(ctx).Create(audit)
}

// SoftDeleteBefore soft deletes audit records created before the cutoff
func (s *auditRepository) SoftDeleteBefore(ctx context.Context, createdBefore int64, limit int) (int64, error) {
	if limit <= 0 {
		return 0, nil
	}
	ids, err := s.findIDsForSoftDelete(ctx, createdBefore, limit)
	if err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, nil
	}
	matched, err := s.tx.Audit.WithContext(ctx).Where(s.tx.Audit.ID.In(ulid.Values(ids)...)).Delete()
	if err != nil {
		return 0, err
	}
	return matched.RowsAffected, nil
}

// HardDeleteBefore hard deletes audit records created before the cutoff
func (s *auditRepository) HardDeleteBefore(ctx context.Context, createdBefore int64, limit int) (int64, error) {
	if limit <= 0 {
		return 0, nil
	}
	ids, err := s.findIDsForHardDelete(ctx, createdBefore, limit)
	if err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, nil
	}
	matched, err := s.tx.Audit.WithContext(ctx).Unscoped().Where(s.tx.Audit.ID.In(ulid.Values(ids)...)).Delete()
	if err != nil {
		return 0, err
	}
	return matched.RowsAffected, nil
}

func (s *auditRepository) findIDsForSoftDelete(ctx context.Context, createdBefore int64, limit int) ([]string, error) {
	auditObjs, err := s.tx.Audit.WithContext(ctx).
		Select(s.tx.Audit.ID).
		Where(s.tx.Audit.CreatedAt.Lt(createdBefore), s.tx.Audit.DeletedAt.Eq(0)).
		Order(s.tx.Audit.CreatedAt).
		Limit(limit).
		Find()
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(auditObjs))
	for _, auditObj := range auditObjs {
		ids = append(ids, string(auditObj.ID))
	}
	return ids, nil
}

func (s *auditRepository) findIDsForHardDelete(ctx context.Context, createdBefore int64, limit int) ([]string, error) {
	auditObjs, err := s.tx.Audit.WithContext(ctx).
		Unscoped().
		Select(s.tx.Audit.ID).
		Where(s.tx.Audit.CreatedAt.Lt(createdBefore)).
		Order(s.tx.Audit.CreatedAt).
		Limit(limit).
		Find()
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(auditObjs))
	for _, auditObj := range auditObjs {
		ids = append(ids, string(auditObj.ID))
	}
	return ids, nil
}

// List lists audit records matching the filter with pagination and sorting.
func (s *auditRepository) List(ctx context.Context, filter api.AuditFilter, namespaceID *string, pagination api.Pagination, sort api.Sortable) ([]*models.Audit, int64, error) {
	pagination = utils.NormalizePagination(pagination)
	q := s.tx.Audit.WithContext(ctx)
	if namespaceID != nil && *namespaceID != "" {
		q = q.Where(s.tx.Audit.NamespaceID.Eq(ulid.ID(*namespaceID)))
	}
	if filter.Username != nil && *filter.Username != "" {
		q = q.Where(s.tx.Audit.Username.Like("%" + *filter.Username + "%"))
	}
	if filter.HTTPMethod != nil && *filter.HTTPMethod != "" {
		q = q.Where(s.tx.Audit.Method.Eq(*filter.HTTPMethod))
	}
	if filter.StatusCode != nil {
		q = q.Where(s.tx.Audit.StatusCode.Eq(*filter.StatusCode))
	}
	if filter.StartAt != nil {
		q = q.Where(s.tx.Audit.CreatedAt.Gte(*filter.StartAt))
	}
	if filter.EndAt != nil {
		q = q.Where(s.tx.Audit.CreatedAt.Lte(*filter.EndAt))
	}
	field, ok := s.tx.Audit.GetFieldByName(ptr.To(sort.Sort))
	if ok {
		switch ptr.To(sort.Method) {
		case enums.SortMethodAsc:
			q = q.Order(field)
		case enums.SortMethodDesc:
			q = q.Order(field.Desc())
		default:
			q = q.Order(s.tx.Audit.CreatedAt.Desc())
		}
	} else {
		q = q.Order(s.tx.Audit.CreatedAt.Desc())
	}
	return q.FindByPage(ptr.To(pagination.Limit)*(ptr.To(pagination.Page)-1), ptr.To(pagination.Limit))
}

// ListAll lists audit records matching the filter for export.
func (s *auditRepository) ListAll(ctx context.Context, filter api.AuditFilter, namespaceID *string) ([]*models.Audit, error) {
	q := s.tx.Audit.WithContext(ctx)
	if namespaceID != nil && *namespaceID != "" {
		q = q.Where(s.tx.Audit.NamespaceID.Eq(ulid.ID(*namespaceID)))
	}
	if filter.Username != nil && *filter.Username != "" {
		q = q.Where(s.tx.Audit.Username.Like("%" + *filter.Username + "%"))
	}
	if filter.HTTPMethod != nil && *filter.HTTPMethod != "" {
		q = q.Where(s.tx.Audit.Method.Eq(*filter.HTTPMethod))
	}
	if filter.StatusCode != nil {
		q = q.Where(s.tx.Audit.StatusCode.Eq(*filter.StatusCode))
	}
	if filter.StartAt != nil {
		q = q.Where(s.tx.Audit.CreatedAt.Gte(*filter.StartAt))
	}
	if filter.EndAt != nil {
		q = q.Where(s.tx.Audit.CreatedAt.Lte(*filter.EndAt))
	}
	return q.Order(s.tx.Audit.CreatedAt.Desc()).Limit(10000).Find()
}
