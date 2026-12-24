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

package replication_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	replicationrepo "github.com/go-sigma/sigma/pkg/dal/repository/replication"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestReplicationRepositoryRules(t *testing.T) {
	testkit.InitRepository(t)
	ctx := t.Context()
	repo := replicationrepo.NewReplication()
	require.NotNil(t, replicationrepo.NewReplication(query.Q))
	ns1, ns2 := ulid.NewString(), ulid.NewString()
	src, dest := ulid.NewString(), ulid.NewString()

	r1 := &models.ReplicationRule{
		ID: ulid.NewString(), Name: "alpha", NamespaceID: ns1, SourceEndpointID: &src, DestEndpointID: dest,
		TriggerMode: enums.ReplicationTriggerModeEvent, Enabled: true, FilterRepo: new("mirror/"), FilterTag: new("^v"),
	}
	r2 := &models.ReplicationRule{
		ID: ulid.NewString(), Name: "beta", NamespaceID: ns2, DestEndpointID: dest,
		TriggerMode: enums.ReplicationTriggerModeScheduled, Enabled: false,
	}
	require.NoError(t, repo.CreateRule(ctx, r1))
	require.NoError(t, repo.CreateRule(ctx, r2))
	require.NoError(t, repo.UpdateRule(ctx, string(r2.ID), map[string]any{query.ReplicationRule.Enabled.ColumnName().String(): false}))

	got, err := repo.GetRule(ctx, string(r1.ID))
	require.NoError(t, err)
	require.Equal(t, r1.Name, got.Name)
	got, err = repo.GetRuleByName(ctx, "beta")
	require.NoError(t, err)
	require.Equal(t, r2.ID, got.ID)
	_, err = repo.GetRule(ctx, string(ulid.NewString()))
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	list, total, err := repo.ListRules(ctx, new("al"), api.Pagination{Page: new(1), Limit: new(10)}, api.Sortable{Sort: new("name"), Method: new(enums.SortMethodAsc)})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, list, 1)
	_, total, err = repo.ListRules(ctx, nil, api.Pagination{Page: new(1), Limit: new(10)}, api.Sortable{Sort: new("name"), Method: new(enums.SortMethodDesc)})
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	_, total, err = repo.ListRules(ctx, nil, api.Pagination{}, api.Sortable{Sort: new("unknown")})
	require.NoError(t, err)
	require.EqualValues(t, 2, total)

	enabled, err := repo.ListEnabledRules(ctx, nil)
	require.NoError(t, err)
	require.Len(t, enabled, 1)
	mode := enums.ReplicationTriggerModeEvent
	eventRules, err := repo.ListEnabledRules(ctx, &mode)
	require.NoError(t, err)
	require.Len(t, eventRules, 1)
	eventRules, err = repo.ListEnabledEventRules(ctx, string(ns1))
	require.NoError(t, err)
	require.Len(t, eventRules, 1)
	eventRules, err = repo.ListEnabledEventRules(ctx, string(ns2))
	require.NoError(t, err)
	require.Empty(t, eventRules)

	run := &models.ReplicationRun{ID: ulid.NewString(), RuleID: r1.ID, Trigger: enums.ReplicationTriggerModeEvent, Status: enums.ReplicationRunStatusDoing}
	require.NoError(t, repo.CreateRun(ctx, run))
	require.NoError(t, repo.UpdateRuleLastRun(ctx, string(r1.ID), string(run.ID)))
	got, err = repo.GetRule(ctx, string(r1.ID))
	require.NoError(t, err)
	require.NotNil(t, got.LastRunID)
	require.NotNil(t, got.LastRunAt)
	require.Equal(t, run.ID, *got.LastRunID)

	require.NoError(t, repo.UpdateRule(ctx, string(r1.ID), map[string]any{query.ReplicationRule.Enabled.ColumnName().String(): false}))
	require.NoError(t, repo.UpdateRule(ctx, string(r1.ID), nil))
	require.ErrorIs(t, repo.UpdateRule(ctx, string(ulid.NewString()), map[string]any{"enabled": true}), gorm.ErrRecordNotFound)
	require.NoError(t, repo.DeleteRule(ctx, string(r2.ID)))
	require.ErrorIs(t, repo.DeleteRule(ctx, string(r2.ID)), gorm.ErrRecordNotFound)
}

func TestReplicationRepositoryRunsAndTasks(t *testing.T) {
	testkit.InitRepository(t)
	ctx := t.Context()
	repo := replicationrepo.NewReplication()
	ruleID := ulid.NewString()
	run1 := &models.ReplicationRun{ID: ulid.NewString(), RuleID: ruleID, Trigger: enums.ReplicationTriggerModeManual, Status: enums.ReplicationRunStatusDoing}
	run2 := &models.ReplicationRun{ID: ulid.NewString(), RuleID: ruleID, Trigger: enums.ReplicationTriggerModeManual, Status: enums.ReplicationRunStatusSuccess}
	require.NoError(t, repo.CreateRun(ctx, run1))
	require.NoError(t, repo.CreateRun(ctx, run2))
	gotRun, err := repo.GetRun(ctx, string(run1.ID))
	require.NoError(t, err)
	require.Equal(t, run1.ID, gotRun.ID)
	_, err = repo.GetRun(ctx, string(ulid.NewString()))
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	runs, total, err := repo.ListRuns(ctx, new(string(ruleID)), api.Pagination{Page: new(1), Limit: new(10)}, api.Sortable{Sort: new("created_at"), Method: new(enums.SortMethodAsc)})
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, runs, 2)
	_, _, err = repo.ListRuns(ctx, nil, api.Pagination{}, api.Sortable{Sort: new("unknown")})
	require.NoError(t, err)
	require.NoError(t, repo.UpdateRun(ctx, string(run1.ID), map[string]any{query.ReplicationRun.Status.ColumnName().String(): enums.ReplicationRunStatusFailed}))
	require.NoError(t, repo.UpdateRun(ctx, string(run1.ID), nil))
	require.ErrorIs(t, repo.UpdateRun(ctx, string(ulid.NewString()), map[string]any{"status": enums.ReplicationRunStatusFailed}), gorm.ErrRecordNotFound)

	tasks := []*models.ReplicationTask{
		{ID: ulid.NewString(), RunID: run1.ID, Action: enums.ReplicationActionPush, Repository: "mirror/app", Digest: "sha256:a", Tag: "latest", Status: enums.TaskCommonStatusPending},
		{ID: ulid.NewString(), RunID: run1.ID, Action: enums.ReplicationActionDelete, Repository: "mirror/app", Digest: "sha256:a", Tag: "old", Status: enums.TaskCommonStatusFailed},
	}
	require.NoError(t, repo.CreateTasks(ctx, tasks))
	require.NoError(t, repo.CreateTasks(ctx, nil))
	require.NoError(t, repo.CreateTask(ctx, &models.ReplicationTask{ID: ulid.NewString(), RunID: run2.ID, Action: enums.ReplicationActionPush, Repository: "mirror/app", Tag: "v1", Status: enums.TaskCommonStatusSuccess}))

	gotTask, err := repo.GetTask(ctx, string(tasks[0].ID))
	require.NoError(t, err)
	require.Equal(t, tasks[0].Tag, gotTask.Tag)
	_, err = repo.GetTask(ctx, string(ulid.NewString()))
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	list, total, err := repo.ListTasks(ctx, string(run1.ID), api.Pagination{Page: new(1), Limit: new(10)}, api.Sortable{})
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, list, 2)
	require.NoError(t, repo.UpdateTask(ctx, string(tasks[0].ID), map[string]any{query.ReplicationTask.Status.ColumnName().String(): enums.TaskCommonStatusDoing}))
	require.NoError(t, repo.UpdateTask(ctx, string(tasks[0].ID), nil))
	require.ErrorIs(t, repo.UpdateTask(ctx, string(ulid.NewString()), map[string]any{"status": enums.TaskCommonStatusFailed}), gorm.ErrRecordNotFound)

	pending, err := repo.ListPendingTasksByRun(ctx, string(run1.ID))
	require.NoError(t, err)
	require.Empty(t, pending)
	counts, err := repo.CountTasksByRun(ctx, string(run1.ID))
	require.NoError(t, err)
	require.EqualValues(t, 1, counts[enums.TaskCommonStatusDoing])
	require.EqualValues(t, 1, counts[enums.TaskCommonStatusFailed])
}
