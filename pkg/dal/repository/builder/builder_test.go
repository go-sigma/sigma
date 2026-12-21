// Copyright 2024 sigma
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

package builder_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	repobuilder "github.com/go-sigma/sigma/pkg/dal/repository/builder"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/ptr"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestNewBuilderRepository(t *testing.T) {
	require.NotNil(t, repobuilder.NewBuilder())
	require.NotNil(t, repobuilder.NewBuilder(query.Q))
}

func TestBuilderRepositoryClaimNextTrigger(t *testing.T) {
	require.NotNil(t, testkit.InitRepository(t))

	ctx := t.Context()
	now := time.Now().Truncate(time.Second)
	dueBefore := now.Add(time.Minute)
	next := now.Add(time.Hour)
	builderObj := &models.Builder{
		ID:              ulid.NewString(),
		RepositoryID:    ulid.NewString(),
		Source:          enums.BuilderSourceDockerfile,
		CronNextTrigger: new(now.UnixMilli()),
	}
	require.NoError(t, query.Q.Builder.WithContext(ctx).Create(builderObj))

	repoBuilder := repobuilder.NewBuilder()
	claimed, err := repoBuilder.ClaimNextTrigger(ctx, string(builderObj.ID), dueBefore, next)
	require.NoError(t, err)
	require.True(t, claimed)

	claimed, err = repoBuilder.ClaimNextTrigger(ctx, string(builderObj.ID), dueBefore, next.Add(time.Hour))
	require.NoError(t, err)
	require.False(t, claimed)

	futureBuilder := &models.Builder{
		ID:              ulid.NewString(),
		RepositoryID:    ulid.NewString(),
		Source:          enums.BuilderSourceDockerfile,
		CronNextTrigger: new(next.UnixMilli()),
	}
	require.NoError(t, query.Q.Builder.WithContext(ctx).Create(futureBuilder))
	claimed, err = repoBuilder.ClaimNextTrigger(ctx, string(futureBuilder.ID), dueBefore, next.Add(time.Hour))
	require.NoError(t, err)
	require.False(t, claimed)
}

func TestBuilderRepositoryLifecycle(t *testing.T) {
	require.NotNil(t, testkit.InitRepository(t))

	ctx := t.Context()
	repoBuilder := repobuilder.NewBuilder()
	branch := "main"
	builderObj := &models.Builder{
		ID:           ulid.NewString(),
		RepositoryID: ulid.NewString(),
		Source:       enums.BuilderSourceDockerfile,
		Dockerfile:   []byte("FROM scratch"),
		ScmBranch:    &branch,
	}

	require.NoError(t, repoBuilder.Create(ctx, builderObj))

	got, err := repoBuilder.Get(ctx, string(builderObj.RepositoryID))
	require.NoError(t, err)
	require.Equal(t, builderObj.ID, got.ID)
	require.Equal(t, []byte("FROM scratch"), got.Dockerfile)

	byIDs, err := repoBuilder.GetByRepositoryIDs(ctx, []string{string(builderObj.RepositoryID), string(ulid.NewString())})
	require.NoError(t, err)
	require.Len(t, byIDs, 1)
	require.Equal(t, builderObj.ID, byIDs[string(builderObj.RepositoryID)].ID)

	empty, err := repoBuilder.GetByRepositoryIDs(ctx, nil)
	require.NoError(t, err)
	require.Nil(t, empty)

	require.NoError(t, repoBuilder.Update(ctx, string(builderObj.ID), map[string]any{
		query.Builder.ScmBranch.ColumnName().String(): "release",
	}))
	require.NoError(t, repoBuilder.Update(ctx, string(builderObj.ID), map[string]any{}))

	got, err = repoBuilder.Get(ctx, string(builderObj.RepositoryID))
	require.NoError(t, err)
	require.Equal(t, "release", ptr.To(got.ScmBranch))

	err = repoBuilder.Update(ctx, string(ulid.NewString()), map[string]any{
		query.Builder.ScmBranch.ColumnName().String(): "missing",
	})
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestBuilderRunnerLifecycle(t *testing.T) {
	require.NotNil(t, testkit.InitRepository(t))

	ctx := t.Context()
	repoBuilder := repobuilder.NewBuilder()
	builderObj := &models.Builder{
		ID:           ulid.NewString(),
		RepositoryID: ulid.NewString(),
		Source:       enums.BuilderSourceDockerfile,
	}
	require.NoError(t, repoBuilder.Create(ctx, builderObj))

	runnerOne := &models.BuilderRunner{
		ID:        ulid.NewString(),
		BuilderID: builderObj.ID,
		Status:    enums.BuildStatusPending,
		RawTag:    "v1",
	}
	runnerTwo := &models.BuilderRunner{
		ID:        ulid.NewString(),
		BuilderID: builderObj.ID,
		Status:    enums.BuildStatusBuilding,
		RawTag:    "v2",
	}
	require.NoError(t, repoBuilder.CreateRunner(ctx, runnerOne))
	require.NoError(t, repoBuilder.CreateRunner(ctx, runnerTwo))

	got, err := repoBuilder.GetRunner(ctx, string(runnerOne.ID))
	require.NoError(t, err)
	require.Equal(t, builderObj.ID, got.Builder.ID)

	method := enums.SortMethodAsc
	page := 1
	limit := 10
	sortBy := "raw_tag"
	runners, total, err := repoBuilder.ListRunners(ctx, string(builderObj.ID), nil, api.Pagination{
		Page:  &page,
		Limit: &limit,
	}, api.Sortable{Sort: &sortBy, Method: &method})
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, runners, 2)
	require.Equal(t, []string{"v1", "v2"}, []string{runners[0].RawTag, runners[1].RawTag})

	runners, total, err = repoBuilder.ListRunners(ctx, string(builderObj.ID), new("v2"), api.Pagination{
		Page:  &page,
		Limit: &limit,
	}, api.Sortable{Sort: &sortBy, Method: &method})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, runners, 1)
	require.Equal(t, "v2", runners[0].RawTag)

	// Tag search is a prefix match so the database can use an index.
	runners, total, err = repoBuilder.ListRunners(ctx, string(builderObj.ID), new("2"), api.Pagination{
		Page:  &page,
		Limit: &limit,
	}, api.Sortable{Sort: &sortBy, Method: &method})
	require.NoError(t, err)
	require.Equal(t, int64(0), total)
	require.Empty(t, runners)

	require.NoError(t, repoBuilder.UpdateRunner(ctx, string(builderObj.ID), string(runnerOne.ID), map[string]any{
		query.BuilderRunner.Status.ColumnName().String(): enums.BuildStatusSuccess,
	}))
	require.NoError(t, repoBuilder.UpdateRunner(ctx, string(builderObj.ID), string(runnerOne.ID), map[string]any{}))

	got, err = repoBuilder.GetRunner(ctx, string(runnerOne.ID))
	require.NoError(t, err)
	require.Equal(t, enums.BuildStatusSuccess, got.Status)

	err = repoBuilder.UpdateRunner(ctx, string(builderObj.ID), string(ulid.NewString()), map[string]any{
		query.BuilderRunner.Status.ColumnName().String(): enums.BuildStatusFailed,
	})
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestUpdateRunnerIgnoresPrimaryKeyInUpdates(t *testing.T) {
	require.NotNil(t, testkit.InitRepository(t))

	ctx := t.Context()
	repoBuilder := repobuilder.NewBuilder()
	builderObj := &models.Builder{
		ID:           ulid.NewString(),
		RepositoryID: ulid.NewString(),
		Source:       enums.BuilderSourceDockerfile,
	}
	require.NoError(t, repoBuilder.Create(ctx, builderObj))

	runnerOne := &models.BuilderRunner{ID: ulid.NewString(), BuilderID: builderObj.ID, RawTag: "v1"}
	runnerTwo := &models.BuilderRunner{ID: ulid.NewString(), BuilderID: builderObj.ID, RawTag: "v2"}
	require.NoError(t, repoBuilder.CreateRunner(ctx, runnerOne))
	require.NoError(t, repoBuilder.CreateRunner(ctx, runnerTwo))

	require.NoError(t, repoBuilder.UpdateRunner(ctx, string(builderObj.ID), string(runnerOne.ID), map[string]any{
		query.BuilderRunner.ID.ColumnName().String():  runnerOne.ID,
		query.BuilderRunner.Log.ColumnName().String(): []byte("log"),
	}))
	require.NoError(t, repoBuilder.UpdateRunner(ctx, string(builderObj.ID), string(runnerTwo.ID), map[string]any{
		query.BuilderRunner.Status.ColumnName().String(): enums.BuildStatusBuilding,
	}))

	got, err := repoBuilder.GetRunner(ctx, string(runnerTwo.ID))
	require.NoError(t, err)
	require.Equal(t, enums.BuildStatusBuilding, got.Status)
}

func TestUpdateRunnerTruncatesStatusMessage(t *testing.T) {
	require.NotNil(t, testkit.InitRepository(t))

	ctx := t.Context()
	repoBuilder := repobuilder.NewBuilder()
	builderObj := &models.Builder{
		ID:           ulid.NewString(),
		RepositoryID: ulid.NewString(),
		Source:       enums.BuilderSourceDockerfile,
	}
	require.NoError(t, repoBuilder.Create(ctx, builderObj))
	runner := &models.BuilderRunner{ID: ulid.NewString(), BuilderID: builderObj.ID, RawTag: "v1"}
	require.NoError(t, repoBuilder.CreateRunner(ctx, runner))

	message := strings.Repeat("x", 400)
	require.NoError(t, repoBuilder.UpdateRunner(ctx, string(builderObj.ID), string(runner.ID), map[string]any{
		query.BuilderRunner.StatusMessage.ColumnName().String(): message,
	}))

	got, err := repoBuilder.GetRunner(ctx, string(runner.ID))
	require.NoError(t, err)
	require.NotNil(t, got.StatusMessage)
	require.Len(t, []rune(*got.StatusMessage), 255)
}

func TestBuilderRepositoryNextTrigger(t *testing.T) {
	require.NotNil(t, testkit.InitRepository(t))

	ctx := t.Context()
	repoBuilder := repobuilder.NewBuilder()
	now := time.Now().Truncate(time.Second)
	dueAt := now.Add(-time.Minute)
	futureAt := now.Add(time.Minute)
	nextAt := now.Add(time.Hour)
	dueMillis := dueAt.UnixMilli()
	futureMillis := futureAt.UnixMilli()

	dueBuilder := &models.Builder{
		ID:              ulid.NewString(),
		RepositoryID:    ulid.NewString(),
		Source:          enums.BuilderSourceDockerfile,
		CronNextTrigger: &dueMillis,
	}
	futureBuilder := &models.Builder{
		ID:              ulid.NewString(),
		RepositoryID:    ulid.NewString(),
		Source:          enums.BuilderSourceDockerfile,
		CronNextTrigger: &futureMillis,
	}
	require.NoError(t, repoBuilder.Create(ctx, dueBuilder))
	require.NoError(t, repoBuilder.Create(ctx, futureBuilder))

	builders, err := repoBuilder.GetByNextTrigger(ctx, now, 10)
	require.NoError(t, err)
	require.Len(t, builders, 1)
	require.Equal(t, dueBuilder.ID, builders[0].ID)

	require.NoError(t, repoBuilder.UpdateNextTrigger(ctx, string(dueBuilder.ID), nextAt))
	got, err := query.Q.Builder.WithContext(ctx).Where(query.Q.Builder.ID.Eq(dueBuilder.ID)).First()
	require.NoError(t, err)
	require.Equal(t, nextAt.UnixMilli(), ptr.To(got.CronNextTrigger))

	err = repoBuilder.UpdateNextTrigger(ctx, string(ulid.NewString()), nextAt)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}
