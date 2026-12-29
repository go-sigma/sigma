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

package daemons

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/robfig/cron/v3"
	"go.uber.org/dig"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	repodaemon "github.com/go-sigma/sigma/pkg/dal/repository/daemon"
	"github.com/go-sigma/sigma/pkg/infra/workq"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	"github.com/go-sigma/sigma/pkg/utils"
	"github.com/go-sigma/sigma/pkg/utils/ptr"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

//go:generate go tool mockgen -mock_names Service=MockDaemonService -destination=mocks/daemons_mocks.go -package=mocks github.com/go-sigma/sigma/pkg/service/daemons Service

// Service encapsulates daemon GC runner related business logic
type Service interface {
	// --- GcRules ---

	// ListGcRules lists the GC rules configured for a namespace, or the global rules when namespaceID is empty
	ListGcRules(ctx context.Context, namespaceID string) ([]*GcRuleWithLatestRunner, error)

	// --- GcArtifact ---

	// UpdateGcArtifactRule updates or creates the GC artifact rule and emits a webhook when updating
	UpdateGcArtifactRule(ctx context.Context, req api.UpdateGcArtifactRuleRequest) error
	// CreateGcArtifactRunner creates a GC artifact runner and queues the GC task and webhook event
	CreateGcArtifactRunner(ctx context.Context, req api.CreateGcArtifactRunnerRequest) error
	// ListGcArtifactRunners lists GC artifact runners by namespace ID
	ListGcArtifactRunners(ctx context.Context, namespaceID string, pagination api.Pagination, sort api.Sortable) ([]*models.DaemonGcArtifactRunner, int64, error)
	// ListGcArtifactRecords lists GC artifact records by runner ID within the namespace rule
	ListGcArtifactRecords(ctx context.Context, namespaceID, runnerID string, pagination api.Pagination, sort api.Sortable) ([]*models.DaemonGcArtifactRecord, int64, error)

	// --- GcRepository ---

	// UpdateGcRepositoryRule updates or creates the GC repository rule and emits a webhook when updating
	UpdateGcRepositoryRule(ctx context.Context, req api.UpdateGcRepositoryRuleRequest) error
	// CreateGcRepositoryRunner creates a GC repository runner and queues the GC task and webhook event
	CreateGcRepositoryRunner(ctx context.Context, req api.CreateGcRepositoryRunnerRequest) error
	// ListGcRepositoryRunners lists GC repository runners by namespace ID
	ListGcRepositoryRunners(ctx context.Context, namespaceID string, pagination api.Pagination, sort api.Sortable) ([]*models.DaemonGcRepositoryRunner, int64, error)
	// ListGcRepositoryRecords lists GC repository records by runner ID within the namespace rule
	ListGcRepositoryRecords(ctx context.Context, namespaceID, runnerID string, pagination api.Pagination, sort api.Sortable) ([]*models.DaemonGcRepositoryRecord, int64, error)

	// --- GcTag ---

	// UpdateGcTagRule updates or creates the GC tag rule and emits a webhook when updating
	UpdateGcTagRule(ctx context.Context, req api.UpdateGcTagRuleRequest) error
	// CreateGcTagRunner creates a GC tag runner and queues the GC task and webhook event
	CreateGcTagRunner(ctx context.Context, req api.CreateGcTagRunnerRequest) error
	// ListGcTagRunners lists GC tag runners by namespace ID
	ListGcTagRunners(ctx context.Context, namespaceID string, pagination api.Pagination, sort api.Sortable) ([]*models.DaemonGcTagRunner, int64, error)
	// ListGcTagRecords lists GC tag records by runner ID
	ListGcTagRecords(ctx context.Context, runnerID string, pagination api.Pagination, sort api.Sortable) ([]*models.DaemonGcTagRecord, int64, error)

	// --- GcBlob ---

	// UpdateGcBlobRule updates or creates the global GC blob rule and emits a webhook when updating
	UpdateGcBlobRule(ctx context.Context, req api.UpdateGcBlobRuleRequest) error
	// CreateGcBlobRunner creates a global GC blob runner and queues the GC task and webhook event
	CreateGcBlobRunner(ctx context.Context, userID string, req api.CreateGcBlobRunnerRequest) error
	// ListGcBlobRunners lists global GC blob runners
	ListGcBlobRunners(ctx context.Context, pagination api.Pagination, sort api.Sortable) ([]*models.DaemonGcBlobRunner, int64, error)
	// ListGcBlobRecords lists global GC blob records by runner ID
	ListGcBlobRecords(ctx context.Context, runnerID string, pagination api.Pagination, sort api.Sortable) ([]*models.DaemonGcBlobRecord, int64, error)
}

type service struct {
	dig.In

	RepoDaemon repodaemon.Daemon
	Producer   workq.Producer
}

func NewService(params service) Service {
	return &params
}

// GcRuleWithLatestRunner pairs a GC rule with its most recent run.
type GcRuleWithLatestRunner struct {
	Rule   *models.DaemonGcRule
	Latest *models.DaemonGcRunner
}

// ListGcRules lists the GC rules configured for a namespace, or the global rules when namespaceID is empty
func (s *service) ListGcRules(ctx context.Context, namespaceID string) ([]*GcRuleWithLatestRunner, error) {
	var nsID *string
	if namespaceID != "" {
		nsID = &namespaceID
	}
	ruleObjs, err := s.RepoDaemon.ListGcRules(ctx, nsID)
	if err != nil {
		slog.Error("list gc rules failed", "err", err, "namespaceID", namespaceID)
		return nil, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("List gc rules failed: %v", err))
	}
	result := make([]*GcRuleWithLatestRunner, 0, len(ruleObjs))
	for _, ruleObj := range ruleObjs {
		runnerObj, err := s.RepoDaemon.GetGcLatestRunner(ctx, string(ruleObj.ID))
		if err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				slog.Error("get gc latest runner failed", "err", err, "ruleID", ruleObj.ID)
				return nil, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get gc latest runner failed: %v", err))
			}
			runnerObj = nil
		}
		result = append(result, &GcRuleWithLatestRunner{Rule: ruleObj, Latest: runnerObj})
	}
	return result, nil
}

// parseCronNextTrigger parses the cron rule and returns the next trigger timestamp in milliseconds
func parseCronNextTrigger(cronRule *string) *int64 {
	if cronRule == nil {
		return nil
	}
	schedule, _ := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow).Parse(ptr.To(cronRule))
	next := schedule.Next(time.Now()).UnixMilli()
	return &next
}

// ===================== GcArtifact =====================

// UpdateGcArtifactRule updates or creates the GC artifact rule and emits a webhook when updating
func (s *service) UpdateGcArtifactRule(ctx context.Context, req api.UpdateGcArtifactRuleRequest) error {
	var namespaceID *string
	if req.NamespaceID != "" {
		namespaceID = &req.NamespaceID
	}
	ruleObj, err := s.RepoDaemon.GetGcRule(ctx, enums.DaemonGcArtifact, namespaceID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		slog.Error("get gc artifact rule failed", "err", err)
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get gc artifact rule failed: %v", err))
	}
	if ruleObj != nil && ruleObj.IsRunning {
		slog.Error("the gc artifact rule is running", "NamespaceID", ptr.To(namespaceID))
		return errcode.HTTPErrCodeBadRequest.Detail("The gc artifact rule is running")
	}
	var nextTrigger *int64
	if req.CronRule != nil {
		nextTrigger = parseCronNextTrigger(req.CronRule)
	}
	updates := make(map[string]any, 5)
	updates[query.DaemonGcRule.RetentionDay.ColumnName().String()] = req.RetentionDay
	updates[query.DaemonGcRule.CronEnabled.ColumnName().String()] = req.CronEnabled
	if req.CronEnabled {
		updates[query.DaemonGcRule.CronRule.ColumnName().String()] = ptr.To(req.CronRule)
		updates[query.DaemonGcRule.CronNextTrigger.ColumnName().String()] = ptr.To(nextTrigger)
	}
	return query.Q.Transaction(func(tx *query.Query) error {
		repoDaemon := repodaemon.NewDaemon(tx)
		if ruleObj == nil {
			err = repoDaemon.CreateGcRule(ctx, &models.DaemonGcArtifactRule{
				Type:            enums.DaemonGcArtifact,
				ID:              ulid.NewString(),
				NamespaceID:     ulid.Ptr(namespaceID),
				RetentionDay:    req.RetentionDay,
				CronEnabled:     req.CronEnabled,
				CronRule:        req.CronRule,
				CronNextTrigger: nextTrigger,
			})
			if err != nil {
				slog.Error("create gc artifact rule failed", "err", err)
				return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Create gc artifact rule failed: %v", err))
			}
			return nil
		}
		err = repoDaemon.UpdateGcRule(ctx, string(ruleObj.ID), updates)
		if err != nil {
			slog.Error("update gc artifact rule failed", "err", err)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Update gc artifact rule failed: %v", err))
		}
		err = s.Producer.Produce(ctx, enums.DaemonWebhook, api.DaemonWebhookPayload{
			NamespaceID:  namespaceID,
			Action:       enums.WebhookActionUpdate,
			ResourceType: enums.WebhookResourceTypeTaskGcArtifactRule,
			Payload:      utils.MustMarshal(req),
		})
		if err != nil {
			slog.Error("webhook event produce failed", "err", err)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Webhook event produce failed: %v", err))
		}
		return nil
	})
}

// CreateGcArtifactRunner creates a GC artifact runner and queues the GC task and webhook event
func (s *service) CreateGcArtifactRunner(ctx context.Context, req api.CreateGcArtifactRunnerRequest) error {
	var namespaceID *string
	if req.NamespaceID != "" {
		namespaceID = &req.NamespaceID
	}
	ruleObj, err := s.RepoDaemon.GetGcRule(ctx, enums.DaemonGcArtifact, namespaceID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("get gc artifact rule not found", "err", err, "namespaceID", req.NamespaceID)
			return errcode.HTTPErrCodeNotFound.Detail(fmt.Sprintf("Get gc artifact rule not found: %v", err))
		}
		slog.Error("get gc artifact rule failed", "err", err)
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get gc artifact rule failed: %v", err))
	}
	if ruleObj != nil && ruleObj.IsRunning {
		slog.Error("the gc artifact rule is running", "NamespaceID", ptr.To(namespaceID))
		return errcode.HTTPErrCodeBadRequest.Detail("The gc artifact rule is running")
	}
	return query.Q.Transaction(func(tx *query.Query) error {
		runnerObj := &models.DaemonGcArtifactRunner{ID: ulid.NewString(), RuleID: ruleObj.ID, Status: enums.TaskCommonStatusPending, OperateType: enums.OperateTypeManual}
		err = s.RepoDaemon.CreateGcRunner(ctx, runnerObj)
		if err != nil {
			slog.Error(fmt.Sprintf("Create gc artifact runner failed: %v", err), "ruleID", ruleObj.ID)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Create gc artifact runner failed: %v", err))
		}
		err = s.Producer.Produce(ctx, enums.DaemonGcArtifact,
			api.DaemonGcPayload{RunnerID: string(runnerObj.ID)})
		if err != nil {
			slog.Error(fmt.Sprintf("Send topic %s to work queue failed", enums.DaemonGcArtifact.String()), "err", err)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Send topic %s to work queue failed", enums.DaemonGcArtifact.String()))
		}
		err = s.Producer.Produce(ctx, enums.DaemonWebhook, api.DaemonWebhookPayload{
			NamespaceID:  namespaceID,
			Action:       enums.WebhookActionCreate,
			ResourceType: enums.WebhookResourceTypeTaskGcArtifactRunner,
			Payload:      utils.MustMarshal(req),
		})
		if err != nil {
			slog.Error("webhook event produce failed", "err", err)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Webhook event produce failed: %v", err))
		}
		return nil
	})
}

// ListGcArtifactRunners lists GC artifact runners by namespace ID
func (s *service) ListGcArtifactRunners(ctx context.Context, namespaceID string, pagination api.Pagination, sort api.Sortable) ([]*models.DaemonGcArtifactRunner, int64, error) {
	var nsID *string
	if namespaceID != "" {
		nsID = &namespaceID
	}
	ruleObj, err := s.RepoDaemon.GetGcRule(ctx, enums.DaemonGcArtifact, nsID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("get gc artifact rule not found", "err", err, "namespaceID", namespaceID)
			return nil, 0, errcode.HTTPErrCodeNotFound.Detail(fmt.Sprintf("Get gc artifact rule not found: %v", err))
		}
		slog.Error("get gc artifact rule failed", "err", err)
		return nil, 0, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get gc artifact rule failed: %v", err))
	}
	runnerObjs, total, err := s.RepoDaemon.ListGcRunners(ctx, string(ruleObj.ID), pagination, sort)
	if err != nil {
		slog.Error("list gc artifact rules failed", "err", err)
		return nil, 0, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("List gc artifact rules failed: %v", err))
	}
	return runnerObjs, total, nil
}

// ListGcArtifactRecords lists GC artifact records by runner ID within the namespace rule
func (s *service) ListGcArtifactRecords(ctx context.Context, namespaceID, runnerID string, pagination api.Pagination, sort api.Sortable) ([]*models.DaemonGcArtifactRecord, int64, error) {
	return s.listGcRecords(ctx, enums.DaemonGcArtifact, namespaceID, runnerID, pagination, sort)
}

// listGcRecords verifies that the runner belongs to the GC rule of the requested namespace
// before listing its records.
func (s *service) listGcRecords(ctx context.Context, daemon enums.Daemon, namespaceID, runnerID string, pagination api.Pagination, sort api.Sortable) ([]*models.DaemonGcRecord, int64, error) {
	var nsID *string
	if namespaceID != "" {
		nsID = &namespaceID
	}
	ruleObj, err := s.RepoDaemon.GetGcRule(ctx, daemon, nsID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("get gc rule not found", "err", err, "daemon", daemon, "namespace_id", namespaceID)
			return nil, 0, errcode.HTTPErrCodeNotFound.Detail(fmt.Sprintf("Get gc rule not found: %v", err))
		}
		slog.Error("get gc rule failed", "err", err, "daemon", daemon, "namespace_id", namespaceID)
		return nil, 0, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get gc rule failed: %v", err))
	}
	runnerObj, err := s.RepoDaemon.GetGcRunner(ctx, runnerID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("get gc runner not found", "err", err, "daemon", daemon, "runner_id", runnerID)
			return nil, 0, errcode.HTTPErrCodeNotFound.Detail(fmt.Sprintf("Get gc runner not found: %v", err))
		}
		slog.Error("get gc runner failed", "err", err, "daemon", daemon, "runner_id", runnerID)
		return nil, 0, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get gc runner failed: %v", err))
	}
	if runnerObj.RuleID != ruleObj.ID {
		slog.Warn("gc runner does not belong to namespace rule", "daemon", daemon, "runner_id", runnerID, "namespace_id", namespaceID)
		return nil, 0, errcode.HTTPErrCodeNotFound.Detail(fmt.Sprintf("Get gc runner(%s) not found", runnerID))
	}
	recordObjs, total, err := s.RepoDaemon.ListGcRecords(ctx, runnerID, pagination, sort)
	if err != nil {
		slog.Error("list gc records failed", "err", err, "daemon", daemon, "runner_id", runnerID)
		return nil, 0, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("List gc records failed: %v", err))
	}
	return recordObjs, total, nil
}

// ===================== GcRepository =====================

// UpdateGcRepositoryRule updates or creates the GC repository rule and emits a webhook when updating
func (s *service) UpdateGcRepositoryRule(ctx context.Context, req api.UpdateGcRepositoryRuleRequest) error {
	var namespaceID *string
	if req.NamespaceID != "" {
		namespaceID = &req.NamespaceID
	}
	ruleObj, err := s.RepoDaemon.GetGcRule(ctx, enums.DaemonGcRepository, namespaceID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		slog.Error("get gc repository rule failed", "err", err)
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get gc repository rule failed: %v", err))
	}
	if ruleObj != nil && ruleObj.IsRunning {
		slog.Error("the gc repository rule is running", "NamespaceID", ptr.To(namespaceID))
		return errcode.HTTPErrCodeBadRequest.Detail("The gc repository rule is running")
	}
	var nextTrigger *int64
	if req.CronRule != nil {
		nextTrigger = parseCronNextTrigger(req.CronRule)
	}
	updates := make(map[string]any, 5)
	updates[query.DaemonGcRule.RetentionDay.ColumnName().String()] = req.RetentionDay
	updates[query.DaemonGcRule.CronEnabled.ColumnName().String()] = req.CronEnabled
	if ptr.To(req.CronEnabled) {
		updates[query.DaemonGcRule.CronRule.ColumnName().String()] = ptr.To(req.CronRule)
		updates[query.DaemonGcRule.CronNextTrigger.ColumnName().String()] = ptr.To(nextTrigger)
	}
	return query.Q.Transaction(func(tx *query.Query) error {
		repoDaemon := repodaemon.NewDaemon(tx)
		if ruleObj == nil {
			err = repoDaemon.CreateGcRule(ctx, &models.DaemonGcRepositoryRule{
				Type:            enums.DaemonGcRepository,
				ID:              ulid.NewString(),
				NamespaceID:     ulid.Ptr(namespaceID),
				RetentionDay:    req.RetentionDay,
				CronEnabled:     ptr.To(req.CronEnabled),
				CronRule:        req.CronRule,
				CronNextTrigger: nextTrigger,
			})
			if err != nil {
				slog.Error("create gc repository rule failed", "err", err)
				return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Create gc repository rule failed: %v", err))
			}
			return nil
		}
		err = repoDaemon.UpdateGcRule(ctx, string(ruleObj.ID), updates)
		if err != nil {
			slog.Error("update gc repository rule failed", "err", err)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Update gc repository rule failed: %v", err))
		}
		err = s.Producer.Produce(ctx, enums.DaemonWebhook, api.DaemonWebhookPayload{
			NamespaceID:  namespaceID,
			Action:       enums.WebhookActionUpdate,
			ResourceType: enums.WebhookResourceTypeTaskGcRepositoryRule,
			Payload:      utils.MustMarshal(req),
		})
		if err != nil {
			slog.Error("webhook event produce failed", "err", err)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Webhook event produce failed: %v", err))
		}
		return nil
	})
}

// CreateGcRepositoryRunner creates a GC repository runner and queues the GC task and webhook event
func (s *service) CreateGcRepositoryRunner(ctx context.Context, req api.CreateGcRepositoryRunnerRequest) error {
	var namespaceID *string
	if req.NamespaceID != "" {
		namespaceID = &req.NamespaceID
	}
	ruleObj, err := s.RepoDaemon.GetGcRule(ctx, enums.DaemonGcRepository, namespaceID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("get gc repository rule not found", "err", err, "namespaceID", req.NamespaceID)
			return errcode.HTTPErrCodeNotFound.Detail(fmt.Sprintf("Get gc repository rule not found: %v", err))
		}
		slog.Error("get gc repository rule failed", "err", err)
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get gc repository rule failed: %v", err))
	}
	if ruleObj != nil && ruleObj.IsRunning {
		slog.Error("the gc repository rule is running", "NamespaceID", ptr.To(namespaceID))
		return errcode.HTTPErrCodeBadRequest.Detail("The gc repository rule is running")
	}
	return query.Q.Transaction(func(tx *query.Query) error {
		runnerObj := &models.DaemonGcRepositoryRunner{ID: ulid.NewString(), RuleID: ruleObj.ID, Status: enums.TaskCommonStatusPending, OperateType: enums.OperateTypeManual}
		err = s.RepoDaemon.CreateGcRunner(ctx, runnerObj)
		if err != nil {
			slog.Error(fmt.Sprintf("Create gc repository runner failed: %v", err), "ruleID", ruleObj.ID)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Create gc repository runner failed: %v", err))
		}
		err = s.Producer.Produce(ctx, enums.DaemonGcRepository,
			api.DaemonGcPayload{RunnerID: string(runnerObj.ID)})
		if err != nil {
			slog.Error(fmt.Sprintf("Send topic %s to work queue failed", enums.DaemonGcRepository.String()), "err", err)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Send topic %s to work queue failed", enums.DaemonGcRepository.String()))
		}
		err = s.Producer.Produce(ctx, enums.DaemonWebhook, api.DaemonWebhookPayload{
			NamespaceID:  namespaceID,
			Action:       enums.WebhookActionCreate,
			ResourceType: enums.WebhookResourceTypeTaskGcRepositoryRunner,
			Payload:      utils.MustMarshal(req),
		})
		if err != nil {
			slog.Error("webhook event produce failed", "err", err)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Webhook event produce failed: %v", err))
		}
		return nil
	})
}

// ListGcRepositoryRunners lists GC repository runners by namespace ID
func (s *service) ListGcRepositoryRunners(ctx context.Context, namespaceID string, pagination api.Pagination, sort api.Sortable) ([]*models.DaemonGcRepositoryRunner, int64, error) {
	var nsID *string
	if namespaceID != "" {
		nsID = &namespaceID
	}
	ruleObj, err := s.RepoDaemon.GetGcRule(ctx, enums.DaemonGcRepository, nsID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("get gc repository rule not found", "err", err, "NamespaceID", namespaceID)
			return nil, 0, errcode.HTTPErrCodeNotFound.Detail(fmt.Sprintf("Get gc repository rule not found: %v", err))
		}
		slog.Error("get gc repository rule failed", "err", err)
		return nil, 0, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get gc repository rule failed: %v", err))
	}
	runnerObjs, total, err := s.RepoDaemon.ListGcRunners(ctx, string(ruleObj.ID), pagination, sort)
	if err != nil {
		slog.Error("list gc repository rule failed", "err", err)
		return nil, 0, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("List gc repository rule failed: %v", err))
	}
	return runnerObjs, total, nil
}

// ListGcRepositoryRecords lists GC repository records by runner ID within the namespace rule
func (s *service) ListGcRepositoryRecords(ctx context.Context, namespaceID, runnerID string, pagination api.Pagination, sort api.Sortable) ([]*models.DaemonGcRepositoryRecord, int64, error) {
	return s.listGcRecords(ctx, enums.DaemonGcRepository, namespaceID, runnerID, pagination, sort)
}

// ===================== GcTag =====================

// UpdateGcTagRule updates or creates the GC tag rule and emits a webhook when updating
func (s *service) UpdateGcTagRule(ctx context.Context, req api.UpdateGcTagRuleRequest) error {
	var namespaceID *string
	if req.NamespaceID != "" {
		namespaceID = &req.NamespaceID
	}
	ruleObj, err := s.RepoDaemon.GetGcRule(ctx, enums.DaemonGcTag, namespaceID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		slog.Error("get gc tag rule failed", "err", err)
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get gc tag rule failed: %v", err))
	}
	if ruleObj != nil && ruleObj.IsRunning {
		slog.Error("the gc tag rule is running", "NamespaceID", ptr.To(namespaceID))
		return errcode.HTTPErrCodeBadRequest.Detail("The gc tag rule is running")
	}
	var nextTrigger *int64
	if req.CronRule != nil {
		nextTrigger = parseCronNextTrigger(req.CronRule)
	}
	updates := make(map[string]any, 6)
	updates[query.DaemonGcRule.CronEnabled.ColumnName().String()] = req.CronEnabled
	updates[query.DaemonGcRule.RetentionRuleType.ColumnName().String()] = req.RetentionRuleType
	updates[query.DaemonGcRule.RetentionRuleAmount.ColumnName().String()] = req.RetentionRuleAmount
	if req.CronEnabled {
		if req.CronRule != nil {
			updates[query.DaemonGcRule.CronRule.ColumnName().String()] = ptr.To(req.CronRule)
			updates[query.DaemonGcRule.CronNextTrigger.ColumnName().String()] = ptr.To(nextTrigger)
		}
	}
	if req.RetentionPattern != nil {
		updates[query.DaemonGcRule.RetentionPattern.ColumnName().String()] = ptr.To(req.RetentionPattern)
	}
	return query.Q.Transaction(func(tx *query.Query) error {
		repoDaemon := repodaemon.NewDaemon(tx)
		if ruleObj == nil {
			err = repoDaemon.CreateGcRule(ctx, &models.DaemonGcTagRule{
				Type:                enums.DaemonGcTag,
				ID:                  ulid.NewString(),
				NamespaceID:         ulid.Ptr(namespaceID),
				CronEnabled:         req.CronEnabled,
				CronRule:            req.CronRule,
				CronNextTrigger:     nextTrigger,
				RetentionPattern:    req.RetentionPattern,
				RetentionRuleType:   req.RetentionRuleType,
				RetentionRuleAmount: req.RetentionRuleAmount,
			})
			if err != nil {
				slog.Error("create gc tag rule failed", "err", err)
				return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Create gc tag rule failed: %v", err))
			}
			return nil
		}
		err = repoDaemon.UpdateGcRule(ctx, string(ruleObj.ID), updates)
		if err != nil {
			slog.Error("update gc tag rule failed", "err", err)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Update gc tag rule failed: %v", err))
		}
		err = s.Producer.Produce(ctx, enums.DaemonWebhook, api.DaemonWebhookPayload{
			NamespaceID:  namespaceID,
			Action:       enums.WebhookActionUpdate,
			ResourceType: enums.WebhookResourceTypeTaskGcTagRule,
			Payload:      utils.MustMarshal(req),
		})
		if err != nil {
			slog.Error("webhook event produce failed", "err", err)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Webhook event produce failed: %v", err))
		}
		return nil
	})
}

// CreateGcTagRunner creates a GC tag runner and queues the GC task and webhook event
func (s *service) CreateGcTagRunner(ctx context.Context, req api.CreateGcTagRunnerRequest) error {
	var namespaceID *string
	if req.NamespaceID != "" {
		namespaceID = &req.NamespaceID
	}
	ruleObj, err := s.RepoDaemon.GetGcRule(ctx, enums.DaemonGcTag, namespaceID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("get gc tag rule not found", "err", err, "NamespaceID", req.NamespaceID)
			return errcode.HTTPErrCodeNotFound.Detail(fmt.Sprintf("Get gc tag rule not found: %v", err))
		}
		slog.Error("get gc tag rule failed", "err", err)
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get gc tag rule failed: %v", err))
	}
	if ruleObj != nil && ruleObj.IsRunning {
		slog.Error("the gc tag rule is running", "NamespaceID", req.NamespaceID)
		return errcode.HTTPErrCodeBadRequest.Detail("The gc tag rule is running")
	}
	return query.Q.Transaction(func(tx *query.Query) error {
		runnerObj := &models.DaemonGcTagRunner{ID: ulid.NewString(), RuleID: ruleObj.ID, Status: enums.TaskCommonStatusPending, OperateType: enums.OperateTypeManual}
		err = s.RepoDaemon.CreateGcRunner(ctx, runnerObj)
		if err != nil {
			slog.Error(fmt.Sprintf("Create gc tag runner failed: %v", err), "RuleID", ruleObj.ID)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Create gc tag runner failed: %v", err))
		}
		err = s.Producer.Produce(ctx, enums.DaemonGcTag,
			api.DaemonGcPayload{RunnerID: string(runnerObj.ID)})
		if err != nil {
			slog.Error(fmt.Sprintf("Send topic %s to work queue failed", enums.DaemonGcTag.String()), "err", err)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Send topic %s to work queue failed", enums.DaemonGcTag.String()))
		}
		err = s.Producer.Produce(ctx, enums.DaemonWebhook, api.DaemonWebhookPayload{
			NamespaceID:  namespaceID,
			Action:       enums.WebhookActionCreate,
			ResourceType: enums.WebhookResourceTypeTaskGcTagRule,
			Payload:      utils.MustMarshal(req),
		})
		if err != nil {
			slog.Error("webhook event produce failed", "err", err)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Webhook event produce failed: %v", err))
		}
		return nil
	})
}

// ListGcTagRunners lists GC tag runners by namespace ID
func (s *service) ListGcTagRunners(ctx context.Context, namespaceID string, pagination api.Pagination, sort api.Sortable) ([]*models.DaemonGcTagRunner, int64, error) {
	var nsID *string
	if namespaceID != "" {
		nsID = &namespaceID
	}
	ruleObj, err := s.RepoDaemon.GetGcRule(ctx, enums.DaemonGcTag, nsID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("get gc tag rule not found", "err", err, "NamespaceID", namespaceID)
			return nil, 0, errcode.HTTPErrCodeNotFound.Detail(fmt.Sprintf("Get gc tag rule not found: %v", err))
		}
		slog.Error("get gc tag rule failed", "err", err)
		return nil, 0, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get gc tag rule failed: %v", err))
	}
	runnerObjs, total, err := s.RepoDaemon.ListGcRunners(ctx, string(ruleObj.ID), pagination, sort)
	if err != nil {
		slog.Error("list gc tag rule failed", "err", err)
		return nil, 0, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("List gc tag rule failed: %v", err))
	}
	return runnerObjs, total, nil
}

// ListGcTagRecords lists GC tag records by runner ID
func (s *service) ListGcTagRecords(ctx context.Context, runnerID string, pagination api.Pagination, sort api.Sortable) ([]*models.DaemonGcTagRecord, int64, error) {
	recordObjs, total, err := s.RepoDaemon.ListGcRecords(ctx, runnerID, pagination, sort)
	if err != nil {
		slog.Error("list gc tag records failed", "err", err, "RuleID", runnerID)
		return nil, 0, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("List gc tag records failed: %v", err))
	}
	return recordObjs, total, nil
}

// ===================== GcBlob =====================

// isGlobalNamespace reports whether the namespace id refers to the global scope. The web UI
// passes "0" for global daemon tasks, while API callers may simply omit the namespace.
func isGlobalNamespace(namespaceID string) bool {
	return namespaceID == "" || namespaceID == "0"
}

// UpdateGcBlobRule updates or creates the global GC blob rule and emits a webhook when updating
func (s *service) UpdateGcBlobRule(ctx context.Context, req api.UpdateGcBlobRuleRequest) error {
	if !isGlobalNamespace(req.NamespaceID) {
		slog.Error("namespaceID should always be 0 or empty in action UpdateGcBlobRule", "namespaceID", req.NamespaceID)
		return errcode.HTTPErrCodeUnauthorized.Detail("NamespaceID should always be 0 or empty in action UpdateGcBlobRule")
	}
	ruleObj, err := s.RepoDaemon.GetGcRule(ctx, enums.DaemonGcBlob, nil)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		slog.Error("get gc tag rule failed", "err", err)
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get gc tag rule failed: %v", err))
	}
	if ruleObj != nil && ruleObj.IsRunning {
		slog.Error("the gc blob rule is running")
		return errcode.HTTPErrCodeBadRequest.Detail("The gc tag rule is running")
	}
	var nextTrigger *int64
	if req.CronRule != nil {
		nextTrigger = parseCronNextTrigger(req.CronRule)
	}
	updates := make(map[string]any, 5)
	updates[query.DaemonGcRule.RetentionDay.ColumnName().String()] = req.RetentionDay
	updates[query.DaemonGcRule.CronEnabled.ColumnName().String()] = req.CronEnabled
	if req.CronEnabled {
		updates[query.DaemonGcRule.CronRule.ColumnName().String()] = ptr.To(req.CronRule)
		updates[query.DaemonGcRule.CronNextTrigger.ColumnName().String()] = ptr.To(nextTrigger)
	}
	return query.Q.Transaction(func(tx *query.Query) error {
		repoDaemon := repodaemon.NewDaemon(tx)
		if ruleObj == nil {
			err = repoDaemon.CreateGcRule(ctx, &models.DaemonGcBlobRule{
				Type:            enums.DaemonGcBlob,
				ID:              ulid.NewString(),
				CronEnabled:     req.CronEnabled,
				RetentionDay:    req.RetentionDay,
				CronRule:        req.CronRule,
				CronNextTrigger: nextTrigger,
			})
			if err != nil {
				slog.Error("create gc blob rule failed", "err", err)
				return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Create gc blob rule failed: %v", err))
			}
			return nil
		}
		err = repoDaemon.UpdateGcRule(ctx, string(ruleObj.ID), updates)
		if err != nil {
			slog.Error("update gc blob rule failed", "err", err)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Update gc blob rule failed: %v", err))
		}
		err = s.Producer.Produce(ctx, enums.DaemonWebhook, api.DaemonWebhookPayload{
			Action:       enums.WebhookActionUpdate,
			ResourceType: enums.WebhookResourceTypeTaskGcBlobRule,
			Payload:      utils.MustMarshal(req),
		})
		if err != nil {
			slog.Error("webhook event produce failed", "err", err)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Webhook event produce failed: %v", err))
		}
		return nil
	})
}

// CreateGcBlobRunner creates a global GC blob runner and queues the GC task and webhook event
func (s *service) CreateGcBlobRunner(ctx context.Context, userID string, req api.CreateGcBlobRunnerRequest) error {
	ruleObj, err := s.RepoDaemon.GetGcRule(ctx, enums.DaemonGcBlob, nil)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("get gc blob rule not found", "err", err)
			return errcode.HTTPErrCodeNotFound.Detail(fmt.Sprintf("Get gc blob rule not found: %v", err))
		}
		slog.Error("get gc blob rule failed", "err", err)
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get gc blob rule failed: %v", err))
	}
	if ruleObj != nil && ruleObj.IsRunning {
		slog.Error("the gc blob rule is running")
		return errcode.HTTPErrCodeBadRequest.Detail("The gc blob rule is running")
	}
	return query.Q.Transaction(func(tx *query.Query) error {
		runnerObj := &models.DaemonGcBlobRunner{ID: ulid.NewString(), RuleID: ruleObj.ID, Status: enums.TaskCommonStatusPending,
			OperateType:   enums.OperateTypeManual,
			OperateUserID: ulid.Ptr(&userID)}
		err = s.RepoDaemon.CreateGcRunner(ctx, runnerObj)
		if err != nil {
			slog.Error(fmt.Sprintf("Create gc blob runner failed: %v", err), "RuleID", ruleObj.ID)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Create gc blob runner failed: %v", err))
		}
		err = s.Producer.Produce(ctx, enums.DaemonGcBlob,
			api.DaemonGcPayload{RunnerID: string(runnerObj.ID)})
		if err != nil {
			slog.Error(fmt.Sprintf("Send topic %s to work queue failed", enums.DaemonGcBlob.String()), "err", err)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Send topic %s to work queue failed", enums.DaemonGcBlob.String()))
		}
		err = s.Producer.Produce(ctx, enums.DaemonWebhook, api.DaemonWebhookPayload{
			Action:       enums.WebhookActionCreate,
			ResourceType: enums.WebhookResourceTypeTaskGcBlobRunner,
			Payload:      utils.MustMarshal(req),
		})
		if err != nil {
			slog.Error("webhook event produce failed", "err", err)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Webhook event produce failed: %v", err))
		}
		return nil
	})
}

// ListGcBlobRunners lists global GC blob runners
func (s *service) ListGcBlobRunners(ctx context.Context, pagination api.Pagination, sort api.Sortable) ([]*models.DaemonGcBlobRunner, int64, error) {
	ruleObj, err := s.RepoDaemon.GetGcRule(ctx, enums.DaemonGcBlob, nil)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("get gc blob rule not found", "err", err)
			return nil, 0, errcode.HTTPErrCodeNotFound.Detail(fmt.Sprintf("Get gc blob rule not found: %v", err))
		}
		slog.Error("get gc blob rule failed", "err", err)
		return nil, 0, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get gc blob rule failed: %v", err))
	}
	runnerObjs, total, err := s.RepoDaemon.ListGcRunners(ctx, string(ruleObj.ID), pagination, sort)
	if err != nil {
		slog.Error("list gc blob rule failed", "err", err)
		return nil, 0, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("List gc blob rule failed: %v", err))
	}
	return runnerObjs, total, nil
}

// ListGcBlobRecords lists global GC blob records by runner ID
func (s *service) ListGcBlobRecords(ctx context.Context, runnerID string, pagination api.Pagination, sort api.Sortable) ([]*models.DaemonGcBlobRecord, int64, error) {
	recordObjs, total, err := s.RepoDaemon.ListGcRecords(ctx, runnerID, pagination, sort)
	if err != nil {
		slog.Error("list gc blob records failed", "err", err, "RuleID", runnerID)
		return nil, 0, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("List gc blob records failed: %v", err))
	}
	return recordObjs, total, nil
}
