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
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/distribution/distribution/v3"
	"github.com/distribution/distribution/v3/manifest/manifestlist"
	"github.com/distribution/distribution/v3/manifest/schema2"
	"github.com/opencontainers/go-digest"
	imgspecv1 "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/robfig/cron/v3"
	"go.uber.org/dig"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	repoendpoint "github.com/go-sigma/sigma/pkg/dal/repository/endpoint"
	reponamespace "github.com/go-sigma/sigma/pkg/dal/repository/namespace"
	reporegistry "github.com/go-sigma/sigma/pkg/dal/repository/registry"
	replicationrepo "github.com/go-sigma/sigma/pkg/dal/repository/replication"
	"github.com/go-sigma/sigma/pkg/distribution/clients"
	"github.com/go-sigma/sigma/pkg/infra/workq"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	svcendpoint "github.com/go-sigma/sigma/pkg/service/endpoint"
	"github.com/go-sigma/sigma/pkg/storage"
	"github.com/go-sigma/sigma/pkg/utils"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

//go:generate go tool mockgen -mock_names Service=MockReplicationService -destination=mocks/replication_mocks.go -package=mocks github.com/go-sigma/sigma/pkg/service/replication Service

// Service manages replication rules, runs, and task execution.
type Service interface {
	ListRules(ctx context.Context, name *string, pagination api.Pagination, sort api.Sortable) ([]*models.ReplicationRule, int64, error)
	GetRule(ctx context.Context, id string) (*models.ReplicationRule, error)
	CreateRule(ctx context.Context, req api.PostReplicationRuleRequest) (*models.ReplicationRule, error)
	UpdateRule(ctx context.Context, id string, req api.PutReplicationRuleRequest) error
	DeleteRule(ctx context.Context, id string) error
	ListRuns(ctx context.Context, ruleID *string, pagination api.Pagination, sort api.Sortable) ([]*models.ReplicationRun, int64, error)
	GetRun(ctx context.Context, id string) (*models.ReplicationRun, error)
	ListTasks(ctx context.Context, runID string, pagination api.Pagination, sort api.Sortable) ([]*models.ReplicationTask, int64, error)
	TriggerRule(ctx context.Context, ruleID, operatorID string) (*models.ReplicationRun, error)
	TriggerScheduledRule(ctx context.Context, ruleID string) error
	RetryTask(ctx context.Context, taskID string) error
	HandleEvent(ctx context.Context, payload api.DaemonReplicationEventPayload) error
	ExecuteTask(ctx context.Context, taskID string) error
}

type service struct {
	dig.In

	Config          *config.Configuration
	RepoReplication replicationrepo.Repository
	RepoEndpoint    repoendpoint.Endpoint
	RepoNs          reponamespace.Namespace
	RepoRegistry    reporegistry.Repository
	RepoArtifact    reporegistry.Artifact
	EndpointSvc     svcendpoint.Service
	Storage         storage.StorageDriver
	Producer        workq.Producer
}

func NewService(params service) Service {
	return &params
}

func (s *service) ListRules(ctx context.Context, name *string, pagination api.Pagination, sort api.Sortable) ([]*models.ReplicationRule, int64, error) {
	return s.RepoReplication.ListRules(ctx, name, pagination, sort)
}

func (s *service) GetRule(ctx context.Context, id string) (*models.ReplicationRule, error) {
	rule, err := s.RepoReplication.GetRule(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.HTTPErrCodeNotFound.Detail("replication rule not found")
		}
		return nil, errcode.HTTPErrCodeInternalError.Detail(err.Error())
	}
	return rule, nil
}

func compileFilter(pattern *string) (*regexp.Regexp, error) {
	if pattern == nil || strings.TrimSpace(*pattern) == "" {
		return nil, nil
	}
	return regexp.Compile(*pattern)
}

func validateRuleFields(ctx context.Context, s *service, namespaceID string, sourceEndpointID *string, destEndpointID string, trigger enums.ReplicationTriggerMode, cronRule, filterRepo, filterTag *string) error {
	if _, err := s.RepoNs.Get(ctx, namespaceID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errcode.HTTPErrCodeBadRequest.Detail("namespace not found")
		}
		return errcode.HTTPErrCodeInternalError.Detail(err.Error())
	}
	if trigger != enums.ReplicationTriggerModeManual && trigger != enums.ReplicationTriggerModeScheduled && trigger != enums.ReplicationTriggerModeEvent {
		return errcode.HTTPErrCodeBadRequest.Detail("invalid replication trigger mode")
	}
	if sourceEndpointID != nil && strings.TrimSpace(*sourceEndpointID) == "" {
		sourceEndpointID = nil
	}
	if trigger == enums.ReplicationTriggerModeEvent && sourceEndpointID != nil {
		return errcode.HTTPErrCodeBadRequest.Detail("event trigger only supports local source")
	}
	if trigger == enums.ReplicationTriggerModeScheduled {
		if cronRule == nil || strings.TrimSpace(*cronRule) == "" {
			return errcode.HTTPErrCodeBadRequest.Detail("cron is required for scheduled trigger")
		}
		if _, err := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor).Parse(*cronRule); err != nil {
			return errcode.HTTPErrCodeBadRequest.Detail(fmt.Sprintf("invalid cron rule: %v", err))
		}
	}
	if sourceEndpointID != nil && *sourceEndpointID == destEndpointID {
		return errcode.HTTPErrCodeBadRequest.Detail("source and destination endpoints must differ")
	}
	destEndpoint, err := s.RepoEndpoint.Get(ctx, destEndpointID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errcode.HTTPErrCodeBadRequest.Detail("destination endpoint not found")
		}
		return errcode.HTTPErrCodeInternalError.Detail(err.Error())
	}
	if sourceEndpointID == nil {
		if s.sameAsLocal(destEndpoint.Endpoint) {
			return errcode.HTTPErrCodeBadRequest.Detail("source and destination must not be the same sigma instance")
		}
	} else {
		sourceEndpoint, err := s.RepoEndpoint.Get(ctx, *sourceEndpointID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errcode.HTTPErrCodeBadRequest.Detail("source endpoint not found")
			}
			return errcode.HTTPErrCodeInternalError.Detail(err.Error())
		}
		if strings.EqualFold(strings.TrimSuffix(sourceEndpoint.Endpoint, "/"), strings.TrimSuffix(destEndpoint.Endpoint, "/")) {
			return errcode.HTTPErrCodeBadRequest.Detail("source and destination endpoints must differ")
		}
	}
	if _, err := compileFilter(filterRepo); err != nil {
		return errcode.HTTPErrCodeBadRequest.Detail(fmt.Sprintf("invalid repository filter regex: %v", err))
	}
	if _, err := compileFilter(filterTag); err != nil {
		return errcode.HTTPErrCodeBadRequest.Detail(fmt.Sprintf("invalid tag filter regex: %v", err))
	}
	return nil
}

func (s *service) CreateRule(ctx context.Context, req api.PostReplicationRuleRequest) (*models.ReplicationRule, error) {
	name := strings.TrimSpace(req.Name)
	if existing, err := s.RepoReplication.GetRuleByName(ctx, name); err == nil && existing != nil {
		return nil, errcode.HTTPErrCodeConflict.Detail("replication rule already exists")
	} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errcode.HTTPErrCodeInternalError.Detail(err.Error())
	}
	if err := validateRuleFields(ctx, s, req.NamespaceID, req.SourceEndpointID, req.DestEndpointID, req.TriggerMode, req.Cron, req.FilterRepo, req.FilterTag); err != nil {
		return nil, err
	}
	rule := &models.ReplicationRule{
		ID:             ulid.NewString(),
		Name:           name,
		NamespaceID:    ulid.ID(req.NamespaceID),
		TriggerMode:    req.TriggerMode,
		Cron:           req.Cron,
		FilterRepo:     req.FilterRepo,
		FilterTag:      req.FilterTag,
		FilterLabels:   req.FilterLabels,
		DestEndpointID: ulid.ID(req.DestEndpointID),
		Override:       true,
		Enabled:        true,
	}
	if req.SourceEndpointID != nil && *req.SourceEndpointID != "" {
		id := ulid.ID(*req.SourceEndpointID)
		rule.SourceEndpointID = &id
	}
	if req.Override != nil {
		rule.Override = *req.Override
	}
	if req.Prune != nil {
		rule.Prune = *req.Prune
	}
	if req.Enabled != nil {
		rule.Enabled = *req.Enabled
	}
	if err := s.RepoReplication.CreateRule(ctx, rule); err != nil {
		return nil, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("create replication rule failed: %v", err))
	}
	return rule, nil
}

func (s *service) UpdateRule(ctx context.Context, id string, req api.PutReplicationRuleRequest) error {
	existing, err := s.GetRule(ctx, id)
	if err != nil {
		return err
	}
	namespaceID := string(existing.NamespaceID)
	if req.NamespaceID != nil {
		namespaceID = *req.NamespaceID
	}
	sourceEndpointID := (*string)(nil)
	if existing.SourceEndpointID != nil {
		v := string(*existing.SourceEndpointID)
		sourceEndpointID = &v
	}
	if req.SourceEndpointID != nil {
		if *req.SourceEndpointID == "" {
			sourceEndpointID = nil
		} else {
			sourceEndpointID = req.SourceEndpointID
		}
	}
	destEndpointID := string(existing.DestEndpointID)
	if req.DestEndpointID != nil {
		destEndpointID = *req.DestEndpointID
	}
	trigger := existing.TriggerMode
	if req.TriggerMode != nil {
		trigger = *req.TriggerMode
	}
	cronRule := existing.Cron
	if req.Cron != nil {
		cronRule = req.Cron
	}
	filterRepo := existing.FilterRepo
	if req.FilterRepo != nil {
		filterRepo = req.FilterRepo
	}
	filterTag := existing.FilterTag
	if req.FilterTag != nil {
		filterTag = req.FilterTag
	}
	if err := validateRuleFields(ctx, s, namespaceID, sourceEndpointID, destEndpointID, trigger, cronRule, filterRepo, filterTag); err != nil {
		return err
	}
	updates := map[string]any{
		query.ReplicationRule.NamespaceID.ColumnName().String():    ulid.ID(namespaceID),
		query.ReplicationRule.DestEndpointID.ColumnName().String(): ulid.ID(destEndpointID),
		query.ReplicationRule.TriggerMode.ColumnName().String():    trigger,
		query.ReplicationRule.Cron.ColumnName().String():           cronRule,
		query.ReplicationRule.FilterRepo.ColumnName().String():     filterRepo,
		query.ReplicationRule.FilterTag.ColumnName().String():      filterTag,
	}
	if sourceEndpointID == nil {
		updates[query.ReplicationRule.SourceEndpointID.ColumnName().String()] = nil
	} else {
		updates[query.ReplicationRule.SourceEndpointID.ColumnName().String()] = ulid.ID(*sourceEndpointID)
	}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name != existing.Name {
			if other, err := s.RepoReplication.GetRuleByName(ctx, name); err == nil && other != nil && other.ID != existing.ID {
				return errcode.HTTPErrCodeConflict.Detail("replication rule already exists")
			} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return errcode.HTTPErrCodeInternalError.Detail(err.Error())
			}
		}
		updates[query.ReplicationRule.Name.ColumnName().String()] = name
	}
	if req.FilterLabels != nil {
		updates[query.ReplicationRule.FilterLabels.ColumnName().String()] = req.FilterLabels
	}
	if req.Override != nil {
		updates[query.ReplicationRule.Override.ColumnName().String()] = *req.Override
	}
	if req.Prune != nil {
		updates[query.ReplicationRule.Prune.ColumnName().String()] = *req.Prune
	}
	if req.Enabled != nil {
		updates[query.ReplicationRule.Enabled.ColumnName().String()] = *req.Enabled
	}
	if err := s.RepoReplication.UpdateRule(ctx, id, updates); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errcode.HTTPErrCodeNotFound.Detail("replication rule not found")
		}
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("update replication rule failed: %v", err))
	}
	return nil
}

func (s *service) DeleteRule(ctx context.Context, id string) error {
	if _, err := s.GetRule(ctx, id); err != nil {
		return err
	}
	if err := s.RepoReplication.DeleteRule(ctx, id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errcode.HTTPErrCodeNotFound.Detail("replication rule not found")
		}
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("delete replication rule failed: %v", err))
	}
	return nil
}

func (s *service) ListRuns(ctx context.Context, ruleID *string, pagination api.Pagination, sort api.Sortable) ([]*models.ReplicationRun, int64, error) {
	return s.RepoReplication.ListRuns(ctx, ruleID, pagination, sort)
}

func (s *service) GetRun(ctx context.Context, id string) (*models.ReplicationRun, error) {
	run, err := s.RepoReplication.GetRun(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.HTTPErrCodeNotFound.Detail("replication run not found")
		}
		return nil, errcode.HTTPErrCodeInternalError.Detail(err.Error())
	}
	return run, nil
}

func (s *service) ListTasks(ctx context.Context, runID string, pagination api.Pagination, sort api.Sortable) ([]*models.ReplicationTask, int64, error) {
	return s.RepoReplication.ListTasks(ctx, runID, pagination, sort)
}

func matchFilter(re *regexp.Regexp, value string) bool {
	return re == nil || re.MatchString(value)
}

func (s *service) TriggerRule(ctx context.Context, ruleID, operatorID string) (*models.ReplicationRun, error) {
	rule, err := s.GetRule(ctx, ruleID)
	if err != nil {
		return nil, err
	}
	if rule.TriggerMode == enums.ReplicationTriggerModeEvent {
		return nil, errcode.HTTPErrCodeBadRequest.Detail("event-triggered rule cannot be triggered manually")
	}
	run, err := s.triggerRule(ctx, rule, enums.ReplicationTriggerModeManual, &operatorID)
	if err != nil {
		return nil, err
	}
	return run, nil
}

func (s *service) TriggerScheduledRule(ctx context.Context, ruleID string) error {
	rule, err := s.GetRule(ctx, ruleID)
	if err != nil {
		return err
	}
	_, err = s.triggerRule(ctx, rule, enums.ReplicationTriggerModeScheduled, nil)
	return err
}

func (s *service) triggerRule(ctx context.Context, rule *models.ReplicationRule, trigger enums.ReplicationTriggerMode, operatorID *string) (*models.ReplicationRun, error) {
	now := time.Now().UnixMilli()
	run := &models.ReplicationRun{
		ID:        ulid.NewString(),
		RuleID:    rule.ID,
		Trigger:   trigger,
		Status:    enums.ReplicationRunStatusDoing,
		Operator:  nil,
		StartedAt: &now,
	}
	if operatorID != nil && *operatorID != "" {
		id := ulid.ID(*operatorID)
		run.Operator = &id
	}
	if err := s.RepoReplication.CreateRun(ctx, run); err != nil {
		return nil, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("create replication run failed: %v", err))
	}
	if err := s.RepoReplication.UpdateRuleLastRun(ctx, string(rule.ID), string(run.ID)); err != nil {
		return nil, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("update replication rule last run failed: %v", err))
	}
	if rule.SourceEndpointID != nil {
		s.markRunFailed(ctx, run, "remote source enumeration is not supported yet")
		return run, errcode.HTTPErrCodeBadRequest.Detail("remote source enumeration is not supported yet")
	}
	tasks, err := s.collectLocalTasks(ctx, rule, string(run.ID))
	if err != nil {
		s.markRunFailed(ctx, run, err.Error())
		return run, err
	}
	if len(tasks) == 0 {
		end := time.Now().UnixMilli()
		duration := end - now
		_ = s.RepoReplication.UpdateRun(ctx, string(run.ID), map[string]any{
			query.ReplicationRun.Status.ColumnName().String():   enums.ReplicationRunStatusSuccess,
			query.ReplicationRun.EndedAt.ColumnName().String():  end,
			query.ReplicationRun.Duration.ColumnName().String(): duration,
		})
		return run, nil
	}
	if err := s.RepoReplication.CreateTasks(ctx, tasks); err != nil {
		s.markRunFailed(ctx, run, err.Error())
		return run, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("create replication tasks failed: %v", err))
	}
	for _, task := range tasks {
		if err := s.Producer.Produce(ctx, enums.DaemonReplicationTask, api.DaemonReplicationTaskPayload{TaskID: string(task.ID)}); err != nil {
			_ = s.RepoReplication.UpdateTask(ctx, string(task.ID), map[string]any{
				query.ReplicationTask.Status.ColumnName().String():  enums.TaskCommonStatusFailed,
				query.ReplicationTask.Message.ColumnName().String(): new(fmt.Sprintf("enqueue task failed: %v", err)),
			})
		}
	}
	return run, nil
}

func (s *service) markRunFailed(ctx context.Context, run *models.ReplicationRun, message string) {
	end := time.Now().UnixMilli()
	var duration int64
	if run.StartedAt != nil {
		duration = end - *run.StartedAt
	}
	_ = s.RepoReplication.UpdateRun(ctx, string(run.ID), map[string]any{
		query.ReplicationRun.Status.ColumnName().String():   enums.ReplicationRunStatusFailed,
		query.ReplicationRun.Message.ColumnName().String():  message,
		query.ReplicationRun.EndedAt.ColumnName().String():  end,
		query.ReplicationRun.Duration.ColumnName().String(): duration,
	})
}

func (s *service) collectLocalTasks(ctx context.Context, rule *models.ReplicationRule, runID string) ([]*models.ReplicationTask, error) {
	repoFilter, err := compileFilter(rule.FilterRepo)
	if err != nil {
		return nil, err
	}
	tagFilter, err := compileFilter(rule.FilterTag)
	if err != nil {
		return nil, err
	}
	repos, err := query.Q.Repository.WithContext(ctx).
		Where(query.Q.Repository.NamespaceID.Eq(rule.NamespaceID)).
		Order(query.Q.Repository.Name).
		Find()
	if err != nil {
		return nil, errcode.HTTPErrCodeInternalError.Detail(err.Error())
	}
	tasks := make([]*models.ReplicationTask, 0)
	for _, repo := range repos {
		if !matchFilter(repoFilter, repo.Name) {
			continue
		}
		tags, err := query.Q.Tag.WithContext(ctx).
			Where(query.Q.Tag.RepositoryID.Eq(repo.ID)).
			Preload(query.Q.Tag.Artifact).
			Order(query.Q.Tag.Name).
			Find()
		if err != nil {
			return nil, errcode.HTTPErrCodeInternalError.Detail(err.Error())
		}
		for _, tag := range tags {
			if !matchFilter(tagFilter, tag.Name) {
				continue
			}
			digest := ""
			if tag.Artifact != nil {
				digest = tag.Artifact.Digest
			}
			tasks = append(tasks, &models.ReplicationTask{
				ID:         ulid.NewString(),
				RunID:      ulid.ID(runID),
				Action:     enums.ReplicationActionPush,
				Repository: repo.Name,
				Digest:     digest,
				Tag:        tag.Name,
				Status:     enums.TaskCommonStatusPending,
			})
		}
	}
	return tasks, nil
}

func (s *service) HandleEvent(ctx context.Context, payload api.DaemonReplicationEventPayload) error {
	repo, err := query.Q.Repository.WithContext(ctx).
		Where(query.Q.Repository.ID.Eq(ulid.ID(payload.RepositoryID))).
		First()
	if err != nil {
		return fmt.Errorf("get repository failed: %w", err)
	}
	rules, err := s.RepoReplication.ListEnabledEventRules(ctx, string(repo.NamespaceID))
	if err != nil {
		return err
	}
	for _, rule := range rules {
		repoFilter, err := compileFilter(rule.FilterRepo)
		if err != nil {
			return err
		}
		tagFilter, err := compileFilter(rule.FilterTag)
		if err != nil {
			return err
		}
		if !matchFilter(repoFilter, repo.Name) || !matchFilter(tagFilter, payload.Tag) {
			continue
		}
		if payload.OriginHost != "" && s.endpointMatchesHost(ctx, rule.DestEndpointID, payload.OriginHost) {
			continue
		}
		now := time.Now().UnixMilli()
		run := &models.ReplicationRun{
			ID:        ulid.NewString(),
			RuleID:    rule.ID,
			Trigger:   enums.ReplicationTriggerModeEvent,
			Status:    enums.ReplicationRunStatusDoing,
			StartedAt: &now,
		}
		if err := s.RepoReplication.CreateRun(ctx, run); err != nil {
			return err
		}
		_ = s.RepoReplication.UpdateRuleLastRun(ctx, string(rule.ID), string(run.ID))
		task := &models.ReplicationTask{
			ID:         ulid.NewString(),
			RunID:      run.ID,
			Action:     payload.Action,
			Repository: repo.Name,
			Digest:     payload.Digest,
			Tag:        payload.Tag,
			Status:     enums.TaskCommonStatusPending,
		}
		if payload.Action == enums.ReplicationActionDelete && task.Digest == "" {
			if tag, err := query.Q.Tag.WithContext(ctx).
				Where(query.Q.Tag.RepositoryID.Eq(repo.ID), query.Q.Tag.Name.Eq(payload.Tag)).
				Preload(query.Q.Tag.Artifact).
				First(); err == nil && tag.Artifact != nil {
				task.Digest = tag.Artifact.Digest
			}
		}
		if err := s.RepoReplication.CreateTask(ctx, task); err != nil {
			return err
		}
		if err := s.Producer.Produce(ctx, enums.DaemonReplicationTask, api.DaemonReplicationTaskPayload{TaskID: string(task.ID)}); err != nil {
			_ = s.RepoReplication.UpdateTask(ctx, string(task.ID), map[string]any{
				query.ReplicationTask.Status.ColumnName().String():  enums.TaskCommonStatusFailed,
				query.ReplicationTask.Message.ColumnName().String(): new(fmt.Sprintf("enqueue task failed: %v", err)),
			})
		}
	}
	return nil
}

func (s *service) endpointMatchesHost(ctx context.Context, endpointID ulid.ID, host string) bool {
	endpoint, err := s.RepoEndpoint.Get(ctx, string(endpointID))
	if err != nil || endpoint == nil {
		return false
	}
	u, err := url.Parse(endpoint.Endpoint)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, host)
}

func (s *service) RetryTask(ctx context.Context, taskID string) error {
	task, err := s.RepoReplication.GetTask(ctx, taskID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errcode.HTTPErrCodeNotFound.Detail("replication task not found")
		}
		return errcode.HTTPErrCodeInternalError.Detail(err.Error())
	}
	if err := s.RepoReplication.UpdateTask(ctx, taskID, map[string]any{
		query.ReplicationTask.Status.ColumnName().String():  enums.TaskCommonStatusPending,
		query.ReplicationTask.Message.ColumnName().String(): nil,
	}); err != nil {
		return errcode.HTTPErrCodeInternalError.Detail(err.Error())
	}
	return s.Producer.Produce(ctx, enums.DaemonReplicationTask, api.DaemonReplicationTaskPayload{TaskID: string(task.ID)})
}

func (s *service) ExecuteTask(ctx context.Context, taskID string) error {
	task, err := s.RepoReplication.GetTask(ctx, taskID)
	if err != nil {
		return err
	}
	if task.Status == enums.TaskCommonStatusSuccess {
		return nil
	}
	run, err := s.RepoReplication.GetRun(ctx, string(task.RunID))
	if err != nil {
		return err
	}
	rule, err := s.RepoReplication.GetRule(ctx, string(run.RuleID))
	if err != nil {
		return err
	}
	_ = s.RepoReplication.UpdateTask(ctx, taskID, map[string]any{
		query.ReplicationTask.Status.ColumnName().String():   enums.TaskCommonStatusDoing,
		query.ReplicationTask.Attempts.ColumnName().String(): task.Attempts + 1,
	})
	execErr := s.execute(ctx, task, rule)
	message := ""
	if execErr != nil {
		message = execErr.Error()
		_ = s.RepoReplication.UpdateTask(ctx, taskID, map[string]any{
			query.ReplicationTask.Status.ColumnName().String():  enums.TaskCommonStatusFailed,
			query.ReplicationTask.Message.ColumnName().String(): message,
		})
	} else {
		_ = s.RepoReplication.UpdateTask(ctx, taskID, map[string]any{
			query.ReplicationTask.Status.ColumnName().String():  enums.TaskCommonStatusSuccess,
			query.ReplicationTask.Message.ColumnName().String(): nil,
		})
	}
	_ = s.refreshRunStatus(ctx, run)
	return nil
}

func (s *service) refreshRunStatus(ctx context.Context, run *models.ReplicationRun) error {
	counts, err := s.RepoReplication.CountTasksByRun(ctx, string(run.ID))
	if err != nil {
		return err
	}
	var pending, doing, success, failed int64
	for status, count := range counts {
		switch status {
		case enums.TaskCommonStatusPending:
			pending += count
		case enums.TaskCommonStatusDoing:
			doing += count
		case enums.TaskCommonStatusSuccess:
			success += count
		case enums.TaskCommonStatusFailed:
			failed += count
		}
	}
	status := enums.ReplicationRunStatusSuccess
	switch {
	case pending > 0 || doing > 0:
		status = enums.ReplicationRunStatusDoing
	case failed > 0 && success > 0:
		status = enums.ReplicationRunStatusPartialFailed
	case failed > 0:
		status = enums.ReplicationRunStatusFailed
	}
	updates := map[string]any{
		query.ReplicationRun.Status.ColumnName().String():       status,
		query.ReplicationRun.SuccessCount.ColumnName().String(): success,
		query.ReplicationRun.FailedCount.ColumnName().String():  failed,
	}
	if pending == 0 && doing == 0 {
		end := time.Now().UnixMilli()
		var duration int64
		if run.StartedAt != nil {
			duration = end - *run.StartedAt
		}
		updates[query.ReplicationRun.EndedAt.ColumnName().String()] = end
		updates[query.ReplicationRun.Duration.ColumnName().String()] = duration
	} else {
		updates[query.ReplicationRun.Status.ColumnName().String()] = enums.ReplicationRunStatusDoing
	}
	return s.RepoReplication.UpdateRun(ctx, string(run.ID), updates)
}

func (s *service) destinationClient(ctx context.Context, endpointID ulid.ID) (clients.Clients, error) {
	endpoint, err := s.RepoEndpoint.Get(ctx, string(endpointID))
	if err != nil {
		return nil, err
	}
	cfg, err := s.EndpointSvc.ToConfig(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	cfgCopy := *s.Config
	cfgCopy.Proxy = *cfg
	return clients.NewClientsFactory().New(ctx, &cfgCopy)
}

func (s *service) sourceClient(ctx context.Context, endpointID *ulid.ID) (clients.Clients, error) {
	if endpointID == nil {
		return nil, nil
	}
	return s.destinationClient(ctx, *endpointID)
}

type copyContext struct {
	ctx       context.Context
	repo      string
	sourceCli clients.Clients
	destCli   clients.Clients
	visited   map[string]struct{}
}

func isManifestMediaType(mediaType string) bool {
	switch mediaType {
	case schema2.MediaTypeManifest, manifestlist.MediaTypeManifestList,
		imgspecv1.MediaTypeImageManifest, imgspecv1.MediaTypeImageIndex:
		return true
	}
	return false
}

func (s *service) execute(ctx context.Context, task *models.ReplicationTask, rule *models.ReplicationRule) error {
	destCli, err := s.destinationClient(ctx, rule.DestEndpointID)
	if err != nil {
		return fmt.Errorf("create destination client failed: %w", err)
	}
	if task.Action == enums.ReplicationActionDelete {
		header := s.replicationHeaders(http.MethodDelete, manifestRequestPath(task.Repository, task.Tag))
		if err := destCli.DeleteManifest(ctx, task.Repository, task.Tag, header); err != nil {
			return fmt.Errorf("delete destination tag failed: %w", err)
		}
		return nil
	}
	sourceCli, err := s.sourceClient(ctx, rule.SourceEndpointID)
	if err != nil {
		return fmt.Errorf("create source client failed: %w", err)
	}
	cc := &copyContext{
		ctx:       ctx,
		repo:      task.Repository,
		sourceCli: sourceCli,
		destCli:   destCli,
		visited:   make(map[string]struct{}),
	}
	if task.Tag != "" {
		exists, err := destCli.HeadManifest(ctx, task.Repository, task.Tag)
		if err == nil && exists {
			raw, _, err := destCli.GetManifestRaw(ctx, task.Repository, task.Tag)
			if err == nil && digest.FromBytes(raw) == digest.Digest(task.Digest) {
				return nil
			}
			if !rule.Override {
				return fmt.Errorf("destination tag %s exists with a different digest", task.Tag)
			}
		}
	}
	if err := s.copyManifest(cc, task.Digest); err != nil {
		return err
	}
	if task.Tag != "" {
		raw, mediaType, err := s.manifestRaw(cc, task.Digest)
		if err != nil {
			return err
		}
		header := s.replicationHeaders(http.MethodPut, manifestRequestPath(task.Repository, task.Tag))
		if err := destCli.PutManifest(ctx, task.Repository, task.Tag, mediaType, raw, header); err != nil {
			return fmt.Errorf("push destination tag failed: %w", err)
		}
	}
	if err := s.copyAccessories(cc, task.Repository, task.Digest); err != nil {
		slog.Warn("copy replication accessories failed", "err", err, "repository", task.Repository, "digest", task.Digest)
	}
	return nil
}

func (s *service) copyManifest(cc *copyContext, digestStr string) error {
	if digestStr == "" {
		return fmt.Errorf("empty digest")
	}
	if _, ok := cc.visited[digestStr]; ok {
		return nil
	}
	cc.visited[digestStr] = struct{}{}
	raw, mediaType, err := s.manifestRaw(cc, digestStr)
	if err != nil {
		return err
	}
	manifest, _, err := distribution.UnmarshalManifest(mediaType, raw)
	if err != nil {
		return fmt.Errorf("unmarshal manifest %s failed: %w", digestStr, err)
	}
	for _, descriptor := range manifest.References() {
		if isManifestMediaType(descriptor.MediaType) {
			if err := s.copyManifest(cc, descriptor.Digest.String()); err != nil {
				return err
			}
			continue
		}
		if err := s.copyBlob(cc, descriptor.Digest); err != nil {
			return err
		}
	}
	header := s.replicationHeaders(http.MethodPut, manifestRequestPath(cc.repo, digestStr))
	if err := cc.destCli.PutManifest(cc.ctx, cc.repo, digestStr, mediaType, raw, header); err != nil {
		return fmt.Errorf("push manifest %s failed: %w", digestStr, err)
	}
	return nil
}

func (s *service) manifestRaw(cc *copyContext, digestStr string) ([]byte, string, error) {
	if cc.sourceCli != nil {
		return cc.sourceCli.GetManifestRaw(cc.ctx, cc.repo, digestStr)
	}
	dgst, err := digest.Parse(digestStr)
	if err != nil {
		return nil, "", err
	}
	reader, err := s.Storage.Reader(cc.ctx, utils.GenManifestPathByDigest(dgst))
	if err != nil {
		return nil, "", fmt.Errorf("read local manifest %s failed: %w", digestStr, err)
	}
	defer reader.Close()
	raw, err := readAll(reader)
	if err != nil {
		return nil, "", err
	}
	repoObj, err := s.RepoRegistry.GetByName(cc.ctx, cc.repo)
	if err != nil {
		return nil, "", fmt.Errorf("get local repository %s failed: %w", cc.repo, err)
	}
	artifact, err := query.Q.Artifact.WithContext(cc.ctx).
		Where(query.Q.Artifact.RepositoryID.Eq(repoObj.ID), query.Q.Artifact.Digest.Eq(digestStr)).
		First()
	if err != nil {
		return nil, "", fmt.Errorf("get local artifact %s failed: %w", digestStr, err)
	}
	return raw, artifact.ContentType, nil
}

func (s *service) copyBlob(cc *copyContext, blobDigest digest.Digest) error {
	if _, err := cc.destCli.HeadBlob(cc.ctx, cc.repo, blobDigest); err == nil {
		return nil
	}
	var reader ioReader
	if cc.sourceCli != nil {
		_, rc, err := cc.sourceCli.GetBlob(cc.ctx, cc.repo, blobDigest)
		if err != nil {
			return fmt.Errorf("get source blob %s failed: %w", blobDigest, err)
		}
		defer rc.Close()
		reader = rc
	} else {
		rc, err := s.Storage.Reader(cc.ctx, utils.GenBlobPathByDigest(blobDigest))
		if err != nil {
			return fmt.Errorf("read local blob %s failed: %w", blobDigest, err)
		}
		defer rc.Close()
		reader = rc
	}
	if err := cc.destCli.PutBlob(cc.ctx, cc.repo, blobDigest, reader); err != nil {
		return fmt.Errorf("put destination blob %s failed: %w", blobDigest, err)
	}
	return nil
}

func (s *service) copyAccessories(cc *copyContext, repoName, subjectDigest string) error {
	if cc.sourceCli != nil {
		manifestDigest, err := digest.Parse(subjectDigest)
		if err != nil {
			return err
		}
		referrers, err := cc.sourceCli.GetReferrers(cc.ctx, repoName, manifestDigest.String())
		if err != nil {
			return fmt.Errorf("get remote referrers failed: %w", err)
		}
		for _, referrer := range referrers {
			if err := s.copyManifest(cc, referrer.Digest.String()); err != nil {
				return err
			}
		}
		return nil
	}
	repoObj, err := s.RepoRegistry.GetByName(cc.ctx, repoName)
	if err != nil {
		return err
	}
	referrers, err := query.Q.Artifact.WithContext(cc.ctx).
		Where(query.Q.Artifact.RepositoryID.Eq(repoObj.ID), query.Q.Artifact.ReferrerDigest.Eq(subjectDigest)).
		Find()
	if err != nil {
		return err
	}
	for _, referrer := range referrers {
		if err := s.copyManifest(cc, referrer.Digest); err != nil {
			return err
		}
	}
	return nil
}

type ioReader = io.Reader

func readAll(reader io.Reader) ([]byte, error) {
	return io.ReadAll(reader)
}

func (s *service) sameAsLocal(endpoint string) bool {
	local := s.originHost()
	if local == "" {
		return false
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, local)
}

func (s *service) originHost() string {
	if s.Config == nil {
		return ""
	}
	endpoint := strings.TrimSpace(s.Config.HTTP.Endpoint)
	if endpoint == "" {
		return ""
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return ""
	}
	return u.Host
}

func manifestRequestPath(repository, reference string) string {
	return path.Join("/v2/", repository, "manifests", reference)
}

func (s *service) replicationHeaders(method, requestPath string) http.Header {
	header := http.Header{}
	if s.Config == nil {
		return header
	}
	utils.SetReplicationHeaders(header, s.Config.Replication.OriginSecret, method, requestPath, s.originHost(), time.Now())
	return header
}
