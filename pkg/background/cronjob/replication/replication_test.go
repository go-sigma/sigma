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
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/dig"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	replicationrepo "github.com/go-sigma/sigma/pkg/dal/repository/replication"
	replicationrepomocks "github.com/go-sigma/sigma/pkg/dal/repository/replication/mocks"
	"github.com/go-sigma/sigma/pkg/infra/lock"
	lockmocks "github.com/go-sigma/sigma/pkg/infra/lock/mocks"
	svcreplication "github.com/go-sigma/sigma/pkg/service/replication"
	svcreplicationmocks "github.com/go-sigma/sigma/pkg/service/replication/mocks"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestReplicationJobStartsTimeWheel(t *testing.T) {
	ctrl := gomock.NewController(t)
	digCon := dig.New()
	require.NoError(t, digCon.Provide(func() replicationrepo.Repository { return replicationrepomocks.NewMockRepository(ctrl) }))
	require.NoError(t, digCon.Provide(func() svcreplication.Service { return svcreplicationmocks.NewMockReplicationService(ctrl) }))
	require.NoError(t, digCon.Provide(func() lock.Locker { return lockmocks.NewMockLocker(ctrl) }))
	require.NoError(t, replicationJob(digCon))
	require.NotNil(t, replicationTw)
	replicationTw.Stop()
	replicationTw = nil
}

func TestReplicationRunnerTriggersDueRules(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := replicationrepomocks.NewMockRepository(ctrl)
	svc := svcreplicationmocks.NewMockReplicationService(ctrl)
	locker := lockmocks.NewMockLocker(ctrl)
	runner := replicationRunner{repoReplication: repo, replicationSvc: svc, locker: locker}

	now := time.Now()
	past := now.Add(-2 * time.Minute).UnixMilli()
	due := &models.ReplicationRule{ID: ulid.NewString(), Cron: new("* * * * *"), CreatedAt: past}
	future := &models.ReplicationRule{ID: ulid.NewString(), Cron: new("* * * * *"), CreatedAt: now.UnixMilli(), LastRunAt: new(now.UnixMilli())}
	noCron := &models.ReplicationRule{ID: ulid.NewString(), CreatedAt: past}
	badCron := &models.ReplicationRule{ID: ulid.NewString(), Cron: new("bad"), CreatedAt: past}
	repo.EXPECT().ListEnabledRules(gomock.Any(), gomock.Any()).Return([]*models.ReplicationRule{due, future, noCron, badCron}, nil)
	locker.EXPECT().AcquireWithRenew(gomock.Any(), "replication:scheduled:"+string(due.ID), gomock.Any(), gomock.Any()).Return(nil)
	svc.EXPECT().TriggerScheduledRule(gomock.Any(), string(due.ID)).Return(nil)
	runner.runner(t.Context(), nil)
}

func TestReplicationRunnerHandlesErrors(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := replicationrepomocks.NewMockRepository(ctrl)
	svc := svcreplicationmocks.NewMockReplicationService(ctrl)
	locker := lockmocks.NewMockLocker(ctrl)
	runner := replicationRunner{repoReplication: repo, replicationSvc: svc, locker: locker}

	// List rules failure returns early.
	repo.EXPECT().ListEnabledRules(gomock.Any(), gomock.Any()).Return(nil, errors.New("list failed"))
	runner.runner(t.Context(), nil)

	now := time.Now()
	past := now.Add(-2 * time.Minute).UnixMilli()
	ruleLockFail := &models.ReplicationRule{ID: ulid.NewString(), Cron: new("* * * * *"), CreatedAt: past}
	ruleTriggerFail := &models.ReplicationRule{ID: ulid.NewString(), Cron: new("* * * * *"), CreatedAt: past}
	repo.EXPECT().ListEnabledRules(gomock.Any(), gomock.Any()).Return([]*models.ReplicationRule{ruleLockFail, ruleTriggerFail}, nil)
	locker.EXPECT().AcquireWithRenew(gomock.Any(), "replication:scheduled:"+string(ruleLockFail.ID), gomock.Any(), gomock.Any()).Return(context.DeadlineExceeded)
	locker.EXPECT().AcquireWithRenew(gomock.Any(), "replication:scheduled:"+string(ruleTriggerFail.ID), gomock.Any(), gomock.Any()).Return(nil)
	svc.EXPECT().TriggerScheduledRule(gomock.Any(), string(ruleTriggerFail.ID)).Return(errors.New("trigger failed"))
	runner.runner(t.Context(), nil)
}

func TestReplicationScheduledTriggerEnum(t *testing.T) {
	require.Equal(t, enums.ReplicationTriggerModeScheduled, enums.ReplicationTriggerMode("scheduled"))
}
