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

package replication

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	"github.com/go-sigma/sigma/pkg/utils"
	"github.com/go-sigma/sigma/pkg/utils/ptr"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

//go:generate go tool mockgen -destination=mocks/replication_mocks.go -package=mocks github.com/go-sigma/sigma/pkg/dal/repository/replication Repository

// Repository defines replication data access.
type Repository interface {
	ListRules(ctx context.Context, name *string, pagination api.Pagination, sort api.Sortable) ([]*models.ReplicationRule, int64, error)
	ListEnabledRules(ctx context.Context, triggerMode *enums.ReplicationTriggerMode) ([]*models.ReplicationRule, error)
	ListEnabledEventRules(ctx context.Context, namespaceID string) ([]*models.ReplicationRule, error)
	GetRule(ctx context.Context, id string) (*models.ReplicationRule, error)
	GetRuleByName(ctx context.Context, name string) (*models.ReplicationRule, error)
	CreateRule(ctx context.Context, rule *models.ReplicationRule) error
	UpdateRule(ctx context.Context, id string, updates map[string]any) error
	DeleteRule(ctx context.Context, id string) error
	UpdateRuleLastRun(ctx context.Context, id, runID string) error

	CreateRun(ctx context.Context, run *models.ReplicationRun) error
	GetRun(ctx context.Context, id string) (*models.ReplicationRun, error)
	ListRuns(ctx context.Context, ruleID *string, pagination api.Pagination, sort api.Sortable) ([]*models.ReplicationRun, int64, error)
	UpdateRun(ctx context.Context, id string, updates map[string]any) error

	CreateTask(ctx context.Context, task *models.ReplicationTask) error
	CreateTasks(ctx context.Context, tasks []*models.ReplicationTask) error
	GetTask(ctx context.Context, id string) (*models.ReplicationTask, error)
	ListTasks(ctx context.Context, runID string, pagination api.Pagination, sort api.Sortable) ([]*models.ReplicationTask, int64, error)
	UpdateTask(ctx context.Context, id string, updates map[string]any) error
	ListPendingTasksByRun(ctx context.Context, runID string) ([]*models.ReplicationTask, error)
	CountTasksByRun(ctx context.Context, runID string) (map[enums.TaskCommonStatus]int64, error)
}

type replicationRepository struct {
	tx *query.Query
}

// NewReplication creates a new replication repository.
func NewReplication(txs ...*query.Query) Repository {
	tx := query.Q
	if len(txs) > 0 {
		tx = txs[0]
	}
	return &replicationRepository{tx: tx}
}

func (s *replicationRepository) ListRules(ctx context.Context, name *string, pagination api.Pagination, sort api.Sortable) ([]*models.ReplicationRule, int64, error) {
	pagination = utils.NormalizePagination(pagination)
	q := s.tx.ReplicationRule.WithContext(ctx)
	if name != nil && *name != "" {
		q = q.Where(s.tx.ReplicationRule.Name.Like("%" + *name + "%"))
	}
	field, ok := s.tx.ReplicationRule.GetFieldByName(ptr.To(sort.Sort))
	if ok {
		switch ptr.To(sort.Method) {
		case enums.SortMethodDesc:
			q = q.Order(field.Desc())
		case enums.SortMethodAsc:
			q = q.Order(field)
		default:
			q = q.Order(s.tx.ReplicationRule.CreatedAt.Desc())
		}
	} else {
		q = q.Order(s.tx.ReplicationRule.CreatedAt.Desc())
	}
	return q.FindByPage(ptr.To(pagination.Limit)*(ptr.To(pagination.Page)-1), ptr.To(pagination.Limit))
}

func (s *replicationRepository) ListEnabledRules(ctx context.Context, triggerMode *enums.ReplicationTriggerMode) ([]*models.ReplicationRule, error) {
	q := s.tx.ReplicationRule.WithContext(ctx).Where(s.tx.ReplicationRule.Enabled.Is(true))
	if triggerMode != nil {
		q = q.Where(s.tx.ReplicationRule.TriggerMode.Eq(*triggerMode))
	}
	return q.Order(s.tx.ReplicationRule.CreatedAt).Find()
}

func (s *replicationRepository) ListEnabledEventRules(ctx context.Context, namespaceID string) ([]*models.ReplicationRule, error) {
	return s.tx.ReplicationRule.WithContext(ctx).
		Where(
			s.tx.ReplicationRule.Enabled.Is(true),
			s.tx.ReplicationRule.TriggerMode.Eq(enums.ReplicationTriggerModeEvent),
			s.tx.ReplicationRule.NamespaceID.Eq(ulid.ID(namespaceID)),
		).
		Order(s.tx.ReplicationRule.CreatedAt).
		Find()
}

func (s *replicationRepository) GetRule(ctx context.Context, id string) (*models.ReplicationRule, error) {
	return s.tx.ReplicationRule.WithContext(ctx).Where(s.tx.ReplicationRule.ID.Eq(ulid.ID(id))).First()
}

func (s *replicationRepository) GetRuleByName(ctx context.Context, name string) (*models.ReplicationRule, error) {
	return s.tx.ReplicationRule.WithContext(ctx).Where(s.tx.ReplicationRule.Name.Eq(name)).First()
}

func (s *replicationRepository) CreateRule(ctx context.Context, rule *models.ReplicationRule) error {
	return s.tx.ReplicationRule.WithContext(ctx).Create(rule)
}

func (s *replicationRepository) UpdateRule(ctx context.Context, id string, updates map[string]any) error {
	if len(updates) == 0 {
		return nil
	}
	matched, err := s.tx.ReplicationRule.WithContext(ctx).Where(s.tx.ReplicationRule.ID.Eq(ulid.ID(id))).Updates(updates)
	if err != nil {
		return err
	}
	if matched.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (s *replicationRepository) DeleteRule(ctx context.Context, id string) error {
	matched, err := s.tx.ReplicationRule.WithContext(ctx).Where(s.tx.ReplicationRule.ID.Eq(ulid.ID(id))).Delete()
	if err != nil {
		return err
	}
	if matched.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (s *replicationRepository) UpdateRuleLastRun(ctx context.Context, id, runID string) error {
	_, err := s.tx.ReplicationRule.WithContext(ctx).
		Where(s.tx.ReplicationRule.ID.Eq(ulid.ID(id))).
		Updates(map[string]any{
			s.tx.ReplicationRule.LastRunID.ColumnName().String(): ulid.ID(runID),
			s.tx.ReplicationRule.LastRunAt.ColumnName().String(): time.Now().UnixMilli(),
		})
	return err
}

func (s *replicationRepository) CreateRun(ctx context.Context, run *models.ReplicationRun) error {
	return s.tx.ReplicationRun.WithContext(ctx).Create(run)
}

func (s *replicationRepository) GetRun(ctx context.Context, id string) (*models.ReplicationRun, error) {
	return s.tx.ReplicationRun.WithContext(ctx).Where(s.tx.ReplicationRun.ID.Eq(ulid.ID(id))).First()
}

func (s *replicationRepository) ListRuns(ctx context.Context, ruleID *string, pagination api.Pagination, sort api.Sortable) ([]*models.ReplicationRun, int64, error) {
	pagination = utils.NormalizePagination(pagination)
	q := s.tx.ReplicationRun.WithContext(ctx)
	if ruleID != nil && *ruleID != "" {
		q = q.Where(s.tx.ReplicationRun.RuleID.Eq(ulid.ID(*ruleID)))
	}
	field, ok := s.tx.ReplicationRun.GetFieldByName(ptr.To(sort.Sort))
	if ok {
		switch ptr.To(sort.Method) {
		case enums.SortMethodAsc:
			q = q.Order(field)
		default:
			q = q.Order(field.Desc())
		}
	} else {
		q = q.Order(s.tx.ReplicationRun.CreatedAt.Desc())
	}
	return q.FindByPage(ptr.To(pagination.Limit)*(ptr.To(pagination.Page)-1), ptr.To(pagination.Limit))
}

func (s *replicationRepository) UpdateRun(ctx context.Context, id string, updates map[string]any) error {
	if len(updates) == 0 {
		return nil
	}
	matched, err := s.tx.ReplicationRun.WithContext(ctx).Where(s.tx.ReplicationRun.ID.Eq(ulid.ID(id))).Updates(updates)
	if err != nil {
		return err
	}
	if matched.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (s *replicationRepository) CreateTask(ctx context.Context, task *models.ReplicationTask) error {
	return s.tx.ReplicationTask.WithContext(ctx).Create(task)
}

func (s *replicationRepository) CreateTasks(ctx context.Context, tasks []*models.ReplicationTask) error {
	if len(tasks) == 0 {
		return nil
	}
	return s.tx.ReplicationTask.WithContext(ctx).Create(tasks...)
}

func (s *replicationRepository) GetTask(ctx context.Context, id string) (*models.ReplicationTask, error) {
	return s.tx.ReplicationTask.WithContext(ctx).Where(s.tx.ReplicationTask.ID.Eq(ulid.ID(id))).First()
}

func (s *replicationRepository) ListTasks(ctx context.Context, runID string, pagination api.Pagination, sort api.Sortable) ([]*models.ReplicationTask, int64, error) {
	pagination = utils.NormalizePagination(pagination)
	q := s.tx.ReplicationTask.WithContext(ctx).Where(s.tx.ReplicationTask.RunID.Eq(ulid.ID(runID)))
	q = q.Order(s.tx.ReplicationTask.CreatedAt)
	return q.FindByPage(ptr.To(pagination.Limit)*(ptr.To(pagination.Page)-1), ptr.To(pagination.Limit))
}

func (s *replicationRepository) UpdateTask(ctx context.Context, id string, updates map[string]any) error {
	if len(updates) == 0 {
		return nil
	}
	matched, err := s.tx.ReplicationTask.WithContext(ctx).Where(s.tx.ReplicationTask.ID.Eq(ulid.ID(id))).Updates(updates)
	if err != nil {
		return err
	}
	if matched.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (s *replicationRepository) ListPendingTasksByRun(ctx context.Context, runID string) ([]*models.ReplicationTask, error) {
	return s.tx.ReplicationTask.WithContext(ctx).
		Where(s.tx.ReplicationTask.RunID.Eq(ulid.ID(runID)), s.tx.ReplicationTask.Status.Eq(enums.TaskCommonStatusPending)).
		Find()
}

func (s *replicationRepository) CountTasksByRun(ctx context.Context, runID string) (map[enums.TaskCommonStatus]int64, error) {
	type row struct {
		Status enums.TaskCommonStatus
		Count  int64
	}
	var rows []row
	err := s.tx.ReplicationTask.WithContext(ctx).
		Select(s.tx.ReplicationTask.Status, s.tx.ReplicationTask.ID.Count().As("count")).
		Where(s.tx.ReplicationTask.RunID.Eq(ulid.ID(runID))).
		Group(s.tx.ReplicationTask.Status).
		Scan(&rows)
	if err != nil {
		return nil, err
	}
	result := make(map[enums.TaskCommonStatus]int64, len(rows))
	for _, r := range rows {
		result[r.Status] = r.Count
	}
	return result, nil
}
