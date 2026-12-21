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
	"regexp"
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

type gcTag struct {
	config *config.Configuration

	runnerObj *models.DaemonGcTagRunner

	successCount int64
	failedCount  int64

	repoNamespace  reponamespace.Namespace
	repoRepository reporegistry.Repository
	repoTag        reporegistry.Tag
	repoArtifact   reporegistry.Artifact
	repoBlob       reporegistry.Blob
	repoDaemon     repodaemon.Daemon
	locker         lock.Locker
}

// Run deletes tags matching the rule's retention type (age or count) and optional name pattern, scoped to the rule's namespace or all namespaces, and fails early on an unsupported retention type or invalid pattern.
func (g *gcTag) Run(ctx context.Context, runner *runnerContext) error {
	if err := runner.start(); err != nil {
		return fmt.Errorf("start gc tag runner failed: %w", err)
	}

	var err error
	g.runnerObj, err = g.repoDaemon.GetGcRunner(ctx, runner.runnerID)
	if err != nil {
		_ = runner.finish(enums.TaskCommonStatusFailed, fmt.Sprintf("get gc tag runner failed: %v", err), g.successCount, g.failedCount)
		return fmt.Errorf("get gc tag runner failed: %w", err)
	}

	lockCtx, cancel, err := acquireRuleLock(ctx, g.locker, g.config.Daemon.GC.LockExpire, g.config.Daemon.GC.LockWaitTimeout, enums.DaemonGcTag, string(g.runnerObj.RuleID))
	if err != nil {
		_ = runner.finish(enums.TaskCommonStatusFailed, fmt.Sprintf("acquire gc tag lock failed: %v", err), g.successCount, g.failedCount)
		return fmt.Errorf("acquire gc tag lock failed: %w", err)
	}
	defer cancel()

	runner.emitWebhook(api.WebhookPayload{
		ResourceType: enums.WebhookResourceTypeDaemonTaskGcTagRunner,
		Action:       enums.WebhookActionStarted,
	}, g.packWebhookObj(enums.WebhookActionStarted))

	if g.runnerObj.Rule.RetentionRuleType != enums.RetentionRuleTypeDay && g.runnerObj.Rule.RetentionRuleType != enums.RetentionRuleTypeQuantity {
		_ = g.finalize(runner, enums.TaskCommonStatusFailed, fmt.Sprintf("gc tag rule retention type(%s) is invalid", g.runnerObj.Rule.RetentionRuleType))
		return fmt.Errorf("gc tag rule retention type is invalid: %v", g.runnerObj.Rule.RetentionRuleType)
	}

	var pattern *regexp.Regexp
	if g.runnerObj.Rule.RetentionPattern != nil {
		pattern, err = regexp.Compile(ptr.To(g.runnerObj.Rule.RetentionPattern))
		if err != nil {
			_ = g.finalize(runner, enums.TaskCommonStatusFailed, fmt.Sprintf("compile gc tag pattern failed: %v", err))
			return fmt.Errorf("compile gc tag pattern failed: %w", err)
		}
	}

	if g.runnerObj.Rule.NamespaceID != nil {
		if err := g.deleteTagsInNamespace(lockCtx, g.repoDaemon, g.repoRepository, g.repoTag, string(ptr.To(g.runnerObj.Rule.NamespaceID)), pattern); err != nil {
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
				if err := g.deleteTagsInNamespace(lockCtx, g.repoDaemon, g.repoRepository, g.repoTag, string(nsObj.ID), pattern); err != nil {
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
		return fmt.Errorf("finish gc tag runner failed: %w", err)
	}

	return nil
}

func (g *gcTag) deleteTagsInNamespace(ctx context.Context, repoDaemon repodaemon.Daemon, repoRepository reporegistry.Repository, repoTag reporegistry.Tag, namespaceID string, pattern *regexp.Regexp) error {
	var repositoryCurIndex string
	for {
		repositories, err := repoRepository.FindAll(ctx, namespaceID, int64(g.config.Daemon.GC.BatchSize), repositoryCurIndex)
		if err != nil {
			return fmt.Errorf("list repository failed: %w", err)
		}
		for _, repositoryObj := range repositories {
			if err := g.deleteTagsInRepository(ctx, repoDaemon, repoTag, namespaceID, string(repositoryObj.ID), pattern); err != nil {
				return err
			}
		}
		if len(repositories) < g.config.Daemon.GC.BatchSize {
			return nil
		}
		repositoryCurIndex = string(repositories[len(repositories)-1].ID)
	}
}

func (g *gcTag) deleteTagsInRepository(ctx context.Context, repoDaemon repodaemon.Daemon, repoTag reporegistry.Tag, namespaceID, repositoryID string, pattern *regexp.Regexp) error {
	var tagCurIndex string
	for {
		var tags []*models.Tag
		var err error
		switch g.runnerObj.Rule.RetentionRuleType {
		case enums.RetentionRuleTypeDay:
			tags, err = repoTag.FindWithDayCursor(ctx, repositoryID, int(g.runnerObj.Rule.RetentionRuleAmount), g.config.Daemon.GC.BatchSize, tagCurIndex)
		case enums.RetentionRuleTypeQuantity:
			tags, err = repoTag.FindWithQuantityCursor(ctx, repositoryID, int(g.runnerObj.Rule.RetentionRuleAmount), g.config.Daemon.GC.BatchSize, tagCurIndex)
		}
		if err != nil {
			return fmt.Errorf("find deletable tag failed: %w", err)
		}
		var mu sync.Mutex
		var deletedInBatch int64
		if err := runWorkers(ctx, g.config.Daemon.GC.WorkerCount, tags, func(ctx context.Context, tagObj *models.Tag) error {
			if pattern != nil && !pattern.MatchString(tagObj.Name) {
				return nil
			}
			record := &models.DaemonGcRecord{ID: ulid.NewString(), RunnerID: g.runnerObj.ID, Resource: tagObj.Name, Status: enums.GcRecordStatusSuccess}
			deleted := false
			deleteErr := query.Q.Transaction(func(tx *query.Query) error {
				_, _, err := reporegistry.LockRepositoryForUpdate(ctx, tx, namespaceID, repositoryID)
				if err != nil {
					return err
				}
				deletable, err := reporegistry.FindDeletableTagForUpdate(
					ctx,
					tx,
					repositoryID,
					string(tagObj.ID),
					g.runnerObj.Rule.RetentionRuleType,
					int(g.runnerObj.Rule.RetentionRuleAmount),
				)
				if err != nil {
					return err
				}
				if deletable == nil {
					return nil
				}
				if err := reporegistry.NewTag(tx).DeleteByID(ctx, string(deletable.ID)); err != nil {
					return err
				}
				deleted = true
				return nil
			})
			if deleteErr == nil && !deleted {
				return nil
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
				deletedInBatch++
				mu.Unlock()
			}
			if err := repoDaemon.CreateGcRecords(ctx, []*models.DaemonGcRecord{record}); err != nil {
				slog.Error("create gc tag record failed", "err", err)
			}
			return nil
		}); err != nil {
			return err
		}
		mu.Lock()
		deleted := deletedInBatch
		mu.Unlock()
		if deleted > 0 {
			if invalidator, ok := g.repoRepository.(reporegistry.RepositoryCacheInvalidator); ok {
				if err := invalidator.InvalidateRepositoryID(ctx, repositoryID); err != nil {
					slog.Warn("invalidate repository cache after gc tag failed", "err", err, "repository_id", repositoryID)
				}
			}
			if invalidator, ok := g.repoNamespace.(reponamespace.NamespaceCacheInvalidator); ok {
				if err := invalidator.InvalidateNamespaceID(ctx, namespaceID); err != nil {
					slog.Warn("invalidate namespace cache after gc tag failed", "err", err, "namespace_id", namespaceID)
				}
			}
		}
		if len(tags) < g.config.Daemon.GC.BatchSize {
			return nil
		}
		tagCurIndex = string(tags[len(tags)-1].ID)
	}
}

func (g *gcTag) finalize(runner *runnerContext, status enums.TaskCommonStatus, message string) error {
	return runner.finalize(status, message, g.successCount, g.failedCount, api.WebhookPayload{
		ResourceType: enums.WebhookResourceTypeDaemonTaskGcTagRunner,
		Action:       enums.WebhookActionFinished,
	}, g.packWebhookObj(enums.WebhookActionFinished))
}

func (g *gcTag) packWebhookObj(action enums.WebhookAction) api.WebhookPayloadGcTag {
	payload := api.WebhookPayloadGcTag{
		ResourceType: enums.WebhookResourceTypeDaemonTaskGcTagRunner,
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
