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

package gc

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	repodaemon "github.com/go-sigma/sigma/pkg/dal/repository/daemon"
	reponamespace "github.com/go-sigma/sigma/pkg/dal/repository/namespace"
	reporegistry "github.com/go-sigma/sigma/pkg/dal/repository/registry"
	"github.com/go-sigma/sigma/pkg/infra/lock"
	"github.com/go-sigma/sigma/pkg/utils/ptr"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

type gcRepository struct {
	config *config.Configuration

	runnerObj *models.DaemonGcRepositoryRunner

	successCount int64
	failedCount  int64

	repoNamespace  reponamespace.Namespace
	repoRepository reporegistry.Repository
	repoTag        reporegistry.Tag
	repoDaemon     repodaemon.Daemon
	locker         lock.Locker
}

// Run deletes repositories left empty past the rule's retention period, either scoped to the rule's namespace or across all namespaces in cursor batches, recording a DaemonGcRecord for each deletion.
func (g *gcRepository) Run(ctx context.Context, runner *runnerContext) error {
	if err := runner.start(); err != nil {
		return fmt.Errorf("start gc repository runner failed: %w", err)
	}

	var err error
	g.runnerObj, err = g.repoDaemon.GetGcRunner(ctx, runner.runnerID)
	if err != nil {
		_ = runner.finish(enums.TaskCommonStatusFailed, fmt.Sprintf("get gc repository runner failed: %v", err), g.successCount, g.failedCount)
		return fmt.Errorf("get gc repository runner failed: %w", err)
	}

	lockCtx, cancel, err := acquireRuleLock(ctx, g.locker, g.config.Daemon.GC.LockExpire, g.config.Daemon.GC.LockWaitTimeout, enums.DaemonGcRepository, string(g.runnerObj.RuleID))
	if err != nil {
		_ = runner.finish(enums.TaskCommonStatusFailed, fmt.Sprintf("acquire gc repository lock failed: %v", err), g.successCount, g.failedCount)
		return fmt.Errorf("acquire gc repository lock failed: %w", err)
	}
	defer cancel()

	runner.emitWebhook(api.WebhookPayload{
		ResourceType: enums.WebhookResourceTypeDaemonTaskGcRepositoryRunner,
		Action:       enums.WebhookActionStarted,
	}, g.packWebhookObj(enums.WebhookActionStarted))

	timeTarget := time.Now().Add(-24 * time.Hour * time.Duration(g.runnerObj.Rule.RetentionDay)).UTC().UnixMilli()

	if g.runnerObj.Rule.NamespaceID != nil {
		if err := g.deleteRepositoriesInNamespace(lockCtx, g.repoDaemon, g.repoRepository, string(ptr.To(g.runnerObj.Rule.NamespaceID)), timeTarget); err != nil {
			_ = g.finalize(runner, enums.TaskCommonStatusFailed, err.Error())
			return err
		}
	} else {
		var namespaceCurIndex string
		for {
			namespaceObjs, err := g.repoNamespace.FindWithCursor(lockCtx, int64(g.config.Daemon.GC.BatchSize), namespaceCurIndex)
			if err != nil {
				_ = g.finalize(runner, enums.TaskCommonStatusFailed, fmt.Sprintf("get namespace with cursor failed: %v", err))
				return fmt.Errorf("get namespace with cursor failed: %w", err)
			}
			for _, nsObj := range namespaceObjs {
				if err := g.deleteRepositoriesInNamespace(lockCtx, g.repoDaemon, g.repoRepository, string(nsObj.ID), timeTarget); err != nil {
					_ = g.finalize(runner, enums.TaskCommonStatusFailed, err.Error())
					return err
				}
			}
			if len(namespaceObjs) < g.config.Daemon.GC.BatchSize {
				break
			}
			namespaceCurIndex = string(namespaceObjs[len(namespaceObjs)-1].ID)
		}
	}

	if err := g.finalize(runner, enums.TaskCommonStatusSuccess, ""); err != nil {
		return fmt.Errorf("finish gc repository runner failed: %w", err)
	}

	return nil
}

func (g *gcRepository) deleteRepositoriesInNamespace(ctx context.Context, repoDaemon repodaemon.Daemon, repoRepository reporegistry.Repository, namespaceID string, before int64) error {
	var curIndex string
	for {
		repositories, err := repoRepository.FindDeletableWithCursor(ctx, namespaceID, before, curIndex, int64(g.config.Daemon.GC.BatchSize))
		if err != nil {
			return fmt.Errorf("find deletable repository failed: %w", err)
		}
		var mu sync.Mutex
		deletedAny := false
		if err := runWorkers(ctx, g.config.Daemon.GC.WorkerCount, repositories, func(ctx context.Context, repositoryObj *models.Repository) error {
			deleted := false
			deleteErr := query.Q.Transaction(func(tx *query.Query) error {
				_, lockedRepositoryObj, err := reporegistry.LockRepositoryForUpdate(
					ctx, tx, namespaceID, string(repositoryObj.ID),
				)
				if err != nil {
					return err
				}
				if lockedRepositoryObj.UpdatedAt >= before {
					return nil
				}

				tagCount, err := tx.Tag.WithContext(ctx).
					Where(tx.Tag.RepositoryID.Eq(lockedRepositoryObj.ID)).
					Count()
				if err != nil {
					return err
				}
				artifactCount, err := tx.Artifact.WithContext(ctx).
					Where(tx.Artifact.RepositoryID.Eq(lockedRepositoryObj.ID)).
					Count()
				if err != nil {
					return err
				}
				if tagCount > 0 || artifactCount > 0 {
					return nil
				}

				if err := reponamespace.NewNamespace(tx).UpdateByID(ctx, namespaceID, map[string]any{
					"size_dirty": true,
				}); err != nil {
					return err
				}
				if err := reporegistry.NewRepository(tx).DeleteByID(ctx, string(lockedRepositoryObj.ID)); err != nil {
					return err
				}
				deleted = true
				return nil
			})
			if deleteErr == nil && !deleted {
				return nil
			}

			record := &models.DaemonGcRecord{
				ID:       ulid.NewString(),
				RunnerID: g.runnerObj.ID,
				Resource: repositoryObj.Name,
				Status:   enums.GcRecordStatusSuccess,
			}
			if deleteErr != nil {
				record.Status = enums.GcRecordStatusFailed
				record.Message = []byte(deleteErr.Error())
				mu.Lock()
				g.failedCount++
				mu.Unlock()
			} else {
				mu.Lock()
				g.successCount++
				deletedAny = true
				mu.Unlock()
			}
			if err := repoDaemon.CreateGcRecords(ctx, []*models.DaemonGcRecord{record}); err != nil {
				slog.Error("create gc repository record failed", "err", err)
			}
			return nil
		}); err != nil {
			return err
		}
		if deletedAny {
			if invalidator, ok := g.repoNamespace.(reponamespace.NamespaceCacheInvalidator); ok {
				if err := invalidator.InvalidateNamespaceID(ctx, namespaceID); err != nil {
					slog.Warn("invalidate namespace cache after gc repository failed", "err", err, "namespace_id", namespaceID)
				}
			}
			g.reconcileNamespaceSizeAsync(ctx, namespaceID)
		}
		if len(repositories) < g.config.Daemon.GC.BatchSize {
			return nil
		}
		curIndex = string(repositories[len(repositories)-1].ID)
	}
}

func (g *gcRepository) reconcileNamespaceSizeAsync(ctx context.Context, namespaceID string) {
	asyncCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	go func() {
		defer cancel()
		if _, err := reporegistry.ReconcileScopeSize(asyncCtx, reporegistry.ScopeTypeNamespace, namespaceID); err != nil {
			slog.Error("reconcile namespace size after gc repository failed", "err", err, "namespace_id", namespaceID)
			return
		}
		if invalidator, ok := g.repoNamespace.(reponamespace.NamespaceCacheInvalidator); ok {
			if err := invalidator.InvalidateNamespaceID(asyncCtx, namespaceID); err != nil {
				slog.Warn("invalidate namespace cache after gc repository failed", "err", err, "namespace_id", namespaceID)
			}
		}
	}()
}

func (g *gcRepository) finalize(runner *runnerContext, status enums.TaskCommonStatus, message string) error {
	return runner.finalize(status, message, g.successCount, g.failedCount, api.WebhookPayload{
		ResourceType: enums.WebhookResourceTypeDaemonTaskGcRepositoryRunner,
		Action:       enums.WebhookActionFinished,
	}, g.packWebhookObj(enums.WebhookActionFinished))
}

func (g *gcRepository) packWebhookObj(action enums.WebhookAction) api.WebhookPayloadGcRepository {
	payload := api.WebhookPayloadGcRepository{
		ResourceType: enums.WebhookResourceTypeDaemonTaskGcRepositoryRunner,
		Action:       action,
		OperateType:  g.runnerObj.OperateType,
		SuccessCount: g.successCount,
		FailedCount:  g.failedCount,
	}
	if g.runnerObj.OperateType == enums.OperateTypeManual && g.runnerObj.OperateUser != nil {
		payload.OperateUser = &api.WebhookPayloadUser{
			ID:        string(g.runnerObj.OperateUser.ID),
			Username:  g.runnerObj.OperateUser.Username,
			Email:     ptr.To(g.runnerObj.OperateUser.Email),
			Status:    g.runnerObj.OperateUser.Status,
			LastLogin: time.Unix(0, int64(time.Millisecond)*g.runnerObj.OperateUser.LastLogin).UTC().Format(consts.DefaultTimePattern),
			CreatedAt: time.Unix(0, int64(time.Millisecond)*g.runnerObj.OperateUser.CreatedAt).UTC().Format(consts.DefaultTimePattern),
			UpdatedAt: time.Unix(0, int64(time.Millisecond)*g.runnerObj.OperateUser.CreatedAt).UTC().Format(consts.DefaultTimePattern),
		}
	}
	return payload
}
