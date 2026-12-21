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

package cronjob

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/robfig/cron/v3"
	"go.uber.org/dig"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/background/cronjob"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	repobuilder "github.com/go-sigma/sigma/pkg/dal/repository/builder"
	"github.com/go-sigma/sigma/pkg/infra/lock"
	"github.com/go-sigma/sigma/pkg/infra/timewheel"
	"github.com/go-sigma/sigma/pkg/infra/workq"
	"github.com/go-sigma/sigma/pkg/utils"
	"github.com/go-sigma/sigma/pkg/utils/ptr"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

var builderTw timewheel.TimeWheel

const (
	builderLockExpire      = 30 * time.Second
	builderLockWaitTimeout = 100 * time.Millisecond
)

func init() {
	cronjob.Starter = append(cronjob.Starter, builderJob)
	cronjob.Stopper = append(cronjob.Stopper, func() {
		if builderTw != nil {
			builderTw.Stop()
		}
	})
}

type builderParams struct {
	dig.In

	BuilderRepository repobuilder.Builder
	Producer          workq.Producer
	Locker            lock.Locker
}

func builderJob(digCon *dig.Container) error {
	var params builderParams
	if err := digCon.Invoke(func(p builderParams) { params = p }); err != nil {
		return err
	}

	builderTw = timewheel.NewTimeWheel(context.Background(), cronjob.CronjobIterDuration)

	runner := builderRunner{
		repoBuilder: params.BuilderRepository,
		producer:    params.Producer,
		locker:      params.Locker,
	}
	builderTw.AddRunner(runner.runner)
	return nil
}

type builderRunner struct {
	repoBuilder repobuilder.Builder
	producer    workq.Producer
	locker      lock.Locker
}

func (r builderRunner) runner(ctx context.Context, tw timewheel.TimeWheel) {
	scanTime := time.Now()
	builderObjs, err := r.repoBuilder.GetByNextTrigger(ctx, scanTime, cronjob.MaxJob)
	if err != nil {
		slog.Error("get builders by next trigger failed", "err", err)
		return
	}
	cronParser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	for _, builderObj := range builderObjs {
		lockCtx, cancel := context.WithCancel(ctx)
		err = r.locker.AcquireWithRenew(lockCtx, builderLockKey(string(builderObj.ID)), builderLockExpire, builderLockWaitTimeout)
		if err != nil {
			cancel()
			if errors.Is(err, context.DeadlineExceeded) {
				slog.Info("skip cron builder because another runner holds the lock", "builder_id", builderObj.ID)
			} else {
				slog.Error("acquire cron builder lock failed", "builder_id", builderObj.ID, "err", err)
			}
			continue
		}

		err = r.runBuilder(lockCtx, scanTime, builderObj, cronParser)
		cancel()
		if err != nil {
			slog.Error("cronjob create builder runner failed", "builder", builderObj, "err", err)
		}
	}
	if len(builderObjs) >= cronjob.MaxJob {
		tw.TickNext(cronjob.TickNextDuration)
	}
}

func (r builderRunner) runBuilder(ctx context.Context, scanTime time.Time, builderObj *models.Builder, cronParser cron.Parser) error {
	schedule, err := cronParser.Parse(ptr.To(builderObj.CronRule))
	if err != nil {
		return err
	}
	nextTrigger := schedule.Next(scanTime)

	var runnerID string
	err = query.Q.Transaction(func(tx *query.Query) error {
		repoBuilder := repobuilder.NewBuilder(tx)
		claimed, err := repoBuilder.ClaimNextTrigger(ctx, string(builderObj.ID), scanTime, nextTrigger)
		if err != nil {
			return err
		}
		if !claimed {
			return nil
		}
		rawTag := ptr.To(builderObj.CronTagTemplate)
		tag, err := utils.RenderTagTemplate(rawTag, api.BuildTagOption{ScmBranch: ptr.To(builderObj.CronBranch)})
		if err != nil {
			return err
		}
		runner, err := buildRunner(builderObj, buildRunnerOption{
			Tag:       tag,
			RawTag:    rawTag,
			ScmBranch: builderObj.CronBranch,
		})
		if err != nil {
			return err
		}
		if err = repoBuilder.CreateRunner(ctx, runner); err != nil {
			return err
		}
		runnerID = string(runner.ID)
		return nil
	})
	if err != nil || runnerID == "" {
		return err
	}
	// The message is produced after the runner row is committed: the in-memory queue hands it to the
	// builder daemon right away, and that daemon cannot update a row it cannot see yet.
	return r.producer.Produce(ctx, enums.DaemonBuilder, api.DaemonBuilderPayload{
		Action:       enums.DaemonBuilderActionStart,
		BuilderID:    string(builderObj.ID),
		RunnerID:     runnerID,
		RepositoryID: string(builderObj.RepositoryID),
	})
}

func builderLockKey(builderID string) string {
	return fmt.Sprintf("%s:%s", consts.LockerCronjobBuilder, builderID)
}

// buildRunnerOption carries the resolved tag, raw template, and source branch to apply to the runner.
type buildRunnerOption struct {
	Tag       string
	RawTag    string
	ScmBranch *string
}

// buildRunner creates a pending BuilderRunner for builder with a fresh ULID and the tag/branch from option.
// nolint: unparam
func buildRunner(builder *models.Builder, option buildRunnerOption) (*models.BuilderRunner, error) {
	tag := option.Tag
	rawTag := option.RawTag
	if rawTag == "" {
		rawTag = option.Tag
	}
	runner := &models.BuilderRunner{
		ID:        ulid.NewString(),
		BuilderID: builder.ID,
		Status:    enums.BuildStatusPending,

		Tag:       &tag,
		RawTag:    rawTag,
		ScmBranch: option.ScmBranch,
	}
	return runner, nil
}
