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
	"log/slog"
	"time"

	"github.com/robfig/cron/v3"
	"go.uber.org/dig"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/background/cronjob"
	replicationrepo "github.com/go-sigma/sigma/pkg/dal/repository/replication"
	"github.com/go-sigma/sigma/pkg/infra/lock"
	"github.com/go-sigma/sigma/pkg/infra/timewheel"
	svcreplication "github.com/go-sigma/sigma/pkg/service/replication"
)

var replicationTw timewheel.TimeWheel

const (
	replicationLockExpire      = 30 * time.Second
	replicationLockWaitTimeout = 100 * time.Millisecond
)

func init() {
	cronjob.Starter = append(cronjob.Starter, replicationJob)
	cronjob.Stopper = append(cronjob.Stopper, func() {
		if replicationTw != nil {
			replicationTw.Stop()
		}
	})
}

type replicationParams struct {
	dig.In

	ReplicationRepository replicationrepo.Repository
	ReplicationService    svcreplication.Service
	Locker                lock.Locker
}

func replicationJob(digCon *dig.Container) error {
	var params replicationParams
	if err := digCon.Invoke(func(p replicationParams) { params = p }); err != nil {
		return err
	}
	replicationTw = timewheel.NewTimeWheel(context.Background(), cronjob.CronjobIterDuration)
	runner := replicationRunner{
		repoReplication: params.ReplicationRepository,
		replicationSvc:  params.ReplicationService,
		locker:          params.Locker,
	}
	replicationTw.AddRunner(runner.runner)
	return nil
}

type replicationRunner struct {
	repoReplication replicationrepo.Repository
	replicationSvc  svcreplication.Service
	locker          lock.Locker
}

func (r replicationRunner) runner(ctx context.Context, _ timewheel.TimeWheel) {
	now := time.Now()
	trigger := enums.ReplicationTriggerModeScheduled
	rules, err := r.repoReplication.ListEnabledRules(ctx, &trigger)
	if err != nil {
		slog.Error("list scheduled replication rules failed", "err", err)
		return
	}
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)
	for _, rule := range rules {
		if rule.Cron == nil || *rule.Cron == "" {
			continue
		}
		schedule, err := parser.Parse(*rule.Cron)
		if err != nil {
			slog.Error("parse replication cron rule failed", "err", err, "rule_id", rule.ID)
			continue
		}
		base := rule.CreatedAt
		if rule.LastRunAt != nil {
			base = *rule.LastRunAt
		}
		next := schedule.Next(time.Unix(0, base*int64(time.Millisecond)))
		if next.After(now) {
			continue
		}
		lockCtx, cancel := context.WithCancel(ctx)
		lockKey := fmt.Sprintf("replication:scheduled:%s", rule.ID)
		if err := r.locker.AcquireWithRenew(lockCtx, lockKey, replicationLockExpire, replicationLockWaitTimeout); err != nil {
			cancel()
			if !errors.Is(err, context.DeadlineExceeded) {
				slog.Error("acquire replication scheduled lock failed", "err", err, "rule_id", rule.ID)
			}
			continue
		}
		err = r.replicationSvc.TriggerScheduledRule(lockCtx, string(rule.ID))
		cancel()
		if err != nil {
			slog.Error("trigger scheduled replication rule failed", "err", err, "rule_id", rule.ID)
		}
	}
}
