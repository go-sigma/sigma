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

type gcArtifact struct {
	config *config.Configuration

	runnerObj *models.DaemonGcArtifactRunner

	successCount int64
	failedCount  int64

	repoNamespace  reponamespace.Namespace
	repoRepository reporegistry.Repository
	repoTag        reporegistry.Tag
	repoArtifact   reporegistry.Artifact
	repoDaemon     repodaemon.Daemon
	locker         lock.Locker
}

func (g *gcArtifact) Run(ctx context.Context, runner *runnerContext) error {
	if err := runner.start(); err != nil {
		return fmt.Errorf("start gc artifact runner failed: %w", err)
	}

	var err error
	g.runnerObj, err = g.repoDaemon.GetGcRunner(ctx, runner.runnerID)
	if err != nil {
		_ = runner.finish(enums.TaskCommonStatusFailed, fmt.Sprintf("get gc artifact runner failed: %v", err), g.successCount, g.failedCount)
		return fmt.Errorf("get gc artifact runner failed: %w", err)
	}

	lockCtx, cancel, err := acquireRuleLock(ctx, g.locker, g.config.Daemon.GC.LockExpire, g.config.Daemon.GC.LockWaitTimeout, enums.DaemonGcArtifact, string(g.runnerObj.RuleID))
	if err != nil {
		_ = runner.finish(enums.TaskCommonStatusFailed, fmt.Sprintf("acquire gc artifact lock failed: %v", err), g.successCount, g.failedCount)
		return fmt.Errorf("acquire gc artifact lock failed: %w", err)
	}
	defer cancel()

	runner.emitWebhook(api.WebhookPayload{
		ResourceType: enums.WebhookResourceTypeDaemonTaskGcArtifactRunner,
		Action:       enums.WebhookActionStarted,
	}, g.packWebhookObj(enums.WebhookActionStarted))

	timeTarget := time.Now().Add(-24 * time.Hour * time.Duration(g.runnerObj.Rule.RetentionDay)).UTC().UnixMilli()

	if g.runnerObj.Rule.NamespaceID != nil {
		if err := g.deleteArtifactsInNamespace(lockCtx, g.repoDaemon, g.repoRepository, g.repoArtifact, string(ptr.To(g.runnerObj.Rule.NamespaceID)), timeTarget); err != nil {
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
			for _, ns := range namespaceObjs {
				if err := g.deleteArtifactsInNamespace(lockCtx, g.repoDaemon, g.repoRepository, g.repoArtifact, string(ns.ID), timeTarget); err != nil {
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
		return fmt.Errorf("finish gc artifact runner failed: %w", err)
	}

	return nil
}

func (g *gcArtifact) deleteArtifactsInNamespace(ctx context.Context, repoDaemon repodaemon.Daemon, repoRepository reporegistry.Repository, repoArtifact reporegistry.Artifact, namespaceID string, before int64) error {
	var repositoryCurIndex string
	for {
		repositories, err := repoRepository.FindAll(ctx, namespaceID, int64(g.config.Daemon.GC.BatchSize), repositoryCurIndex)
		if err != nil {
			return fmt.Errorf("list repository failed: %w", err)
		}
		for _, repositoryObj := range repositories {
			if err := g.deleteArtifactsInRepository(ctx, repoDaemon, repoArtifact, repositoryObj, before); err != nil {
				return err
			}
		}
		if len(repositories) < g.config.Daemon.GC.BatchSize {
			return nil
		}
		repositoryCurIndex = string(repositories[len(repositories)-1].ID)
	}
}

func (g *gcArtifact) deleteArtifactsInRepository(ctx context.Context, repoDaemon repodaemon.Daemon, repoArtifact reporegistry.Artifact, repositoryObj *models.Repository, before int64) error {
	var artifactCurIndex string
	for {
		artifacts, err := repoArtifact.FindDeletableWithCursor(ctx, string(repositoryObj.ID), before, artifactCurIndex, int64(g.config.Daemon.GC.BatchSize))
		if err != nil {
			return fmt.Errorf("find deletable artifact failed: %w", err)
		}
		candidateIDs := make([]string, 0, len(artifacts))
		for _, artifactObj := range artifacts {
			candidateIDs = append(candidateIDs, string(artifactObj.ID))
		}
		records := make([]*models.DaemonGcRecord, 0, len(artifacts))
		if len(candidateIDs) > 0 {
			deleteErr := query.Q.Transaction(func(tx *query.Query) error {
				_, _, err := reporegistry.LockRepositoryForUpdate(
					ctx, tx, string(repositoryObj.NamespaceID), string(repositoryObj.ID),
				)
				if err != nil {
					return err
				}
				deletable, err := reporegistry.FindDeletableArtifactsForUpdate(
					ctx, tx, string(repositoryObj.ID), before, candidateIDs,
				)
				if err != nil {
					return err
				}
				deleteIDs := make([]string, 0, len(deletable))
				for _, artifactObj := range deletable {
					deleteIDs = append(deleteIDs, string(artifactObj.ID))
					records = append(records, &models.DaemonGcRecord{
						ID:       ulid.NewString(),
						RunnerID: g.runnerObj.ID,
						Resource: artifactObj.Digest,
						Status:   enums.GcRecordStatusSuccess,
					})
				}
				if len(deleteIDs) == 0 {
					return nil
				}
				if err := reporegistry.NewArtifact(tx).DeleteByIDs(ctx, deleteIDs); err != nil {
					return err
				}
				// A referrer collected because its subject is gone may still be
				// tagged: the tag is meaningless without the subject, so it is
				// removed in the same transaction instead of being left behind
				// pointing at a soft-deleted artifact.
				if err := reporegistry.NewTag(tx).DeleteByArtifactIDs(ctx, deleteIDs); err != nil {
					return err
				}
				// Keep the delete and the dirty markers in one transaction so a
				// crash cannot leave the scope uninvalidated.
				if err := reponamespace.NewNamespace(tx).UpdateByID(ctx, string(repositoryObj.NamespaceID), map[string]any{
					"size_dirty": true,
				}); err != nil {
					return err
				}
				return reporegistry.NewRepository(tx).UpdateRepository(ctx, string(repositoryObj.ID), map[string]any{
					"size_dirty": true,
				})
			})
			if deleteErr != nil && len(records) == 0 {
				for _, artifactObj := range artifacts {
					records = append(records, &models.DaemonGcRecord{
						ID:       ulid.NewString(),
						RunnerID: g.runnerObj.ID,
						Resource: artifactObj.Digest,
						Status:   enums.GcRecordStatusFailed,
						Message:  []byte(deleteErr.Error()),
					})
				}
			}
			if len(records) == 0 {
				// A concurrent push or pull made every stale candidate live.
				if deleteErr != nil {
					return deleteErr
				}
				if len(artifacts) < g.config.Daemon.GC.BatchSize {
					return nil
				}
				artifactCurIndex = string(artifacts[len(artifacts)-1].ID)
				continue
			}
			if deleteErr != nil {
				for _, record := range records {
					record.Status = enums.GcRecordStatusFailed
					record.Message = []byte(deleteErr.Error())
				}
				g.failedCount += int64(len(records))
			} else {
				g.successCount += int64(len(records))
				if invalidator, ok := g.repoNamespace.(reponamespace.NamespaceCacheInvalidator); ok {
					if err := invalidator.InvalidateNamespaceID(ctx, string(repositoryObj.NamespaceID)); err != nil {
						slog.Warn("invalidate namespace cache after gc failed", "err", err, "namespace_id", repositoryObj.NamespaceID)
					}
				}
				if invalidator, ok := g.repoRepository.(reporegistry.RepositoryCacheInvalidator); ok {
					if err := invalidator.InvalidateRepositoryID(ctx, string(repositoryObj.ID)); err != nil {
						slog.Warn("invalidate repository cache after gc failed", "err", err, "repository_id", repositoryObj.ID)
					}
				}
				g.reconcileScopeSizeAsync(ctx, string(repositoryObj.NamespaceID), string(repositoryObj.ID))
			}
			if err := repoDaemon.CreateGcRecords(ctx, records); err != nil {
				slog.Error("create gc artifact record failed", "err", err)
			}
		}
		if len(artifacts) < g.config.Daemon.GC.BatchSize {
			return nil
		}
		artifactCurIndex = string(artifacts[len(artifacts)-1].ID)
	}
}

func (g *gcArtifact) reconcileScopeSizeAsync(ctx context.Context, namespaceID, repositoryID string) {
	asyncCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	go func() {
		defer cancel()
		if _, err := reporegistry.ReconcileScopeSize(asyncCtx, reporegistry.ScopeTypeNamespace, namespaceID); err != nil {
			slog.Error("reconcile namespace size after gc failed", "err", err, "namespace_id", namespaceID)
		} else if invalidator, ok := g.repoNamespace.(reponamespace.NamespaceCacheInvalidator); ok {
			if err = invalidator.InvalidateNamespaceID(asyncCtx, namespaceID); err != nil {
				slog.Warn("invalidate namespace cache after gc failed", "err", err, "namespace_id", namespaceID)
			}
		}
		if _, err := reporegistry.ReconcileScopeSize(asyncCtx, reporegistry.ScopeTypeRepository, repositoryID); err != nil {
			slog.Error("reconcile repository size after gc failed", "err", err, "repository_id", repositoryID)
		} else if invalidator, ok := g.repoRepository.(reporegistry.RepositoryCacheInvalidator); ok {
			if err = invalidator.InvalidateRepositoryID(asyncCtx, repositoryID); err != nil {
				slog.Warn("invalidate repository cache after gc failed", "err", err, "repository_id", repositoryID)
			}
		}
	}()
}

func (g *gcArtifact) finalize(runner *runnerContext, status enums.TaskCommonStatus, message string) error {
	return runner.finalize(status, message, g.successCount, g.failedCount, api.WebhookPayload{
		ResourceType: enums.WebhookResourceTypeDaemonTaskGcArtifactRunner,
		Action:       enums.WebhookActionFinished,
	}, g.packWebhookObj(enums.WebhookActionFinished))
}

func (g *gcArtifact) packWebhookObj(action enums.WebhookAction) api.WebhookPayloadGcArtifact {
	payload := api.WebhookPayloadGcArtifact{
		ResourceType: enums.WebhookResourceTypeDaemonTaskGcArtifactRunner,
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
