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

package analytics_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-sigma/sigma/pkg/dal/query"
	repoanalytics "github.com/go-sigma/sigma/pkg/dal/repository/analytics"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestNewAnalyticsRepository(t *testing.T) {
	require.NotNil(t, repoanalytics.NewAnalytics())
	require.NotNil(t, repoanalytics.NewAnalytics(query.Q))
}

func TestAnalyticsRepository(t *testing.T) {
	testkit.InitRepository(t)

	ctx := t.Context()
	repoAnalytics := repoanalytics.NewAnalytics()

	userID := ulid.NewString()
	otherUserID := ulid.NewString()
	namespaceID := ulid.NewString()
	otherNamespaceID := ulid.NewString()

	require.NoError(t, repoAnalytics.IncrUser(ctx, 10, string(userID), 2, 1))
	require.NoError(t, repoAnalytics.IncrUser(ctx, 10, string(userID), 3, 2))
	require.NoError(t, repoAnalytics.IncrUser(ctx, 11, string(userID), 5, 0))
	require.NoError(t, repoAnalytics.IncrUser(ctx, 10, string(otherUserID), 7, 3))

	userRollups, err := repoAnalytics.ListUserPush(ctx, string(userID), 9, 10)
	require.NoError(t, err)
	require.Len(t, userRollups, 1)
	require.Equal(t, int64(10), userRollups[0].Hour)
	require.Equal(t, int64(5), userRollups[0].PushCount)
	require.Equal(t, int64(3), userRollups[0].PullCount)

	userRollups, err = repoAnalytics.ListUserPush(ctx, string(userID), 10, 11)
	require.NoError(t, err)
	require.Len(t, userRollups, 2)
	require.Equal(t, []int64{10, 11}, []int64{userRollups[0].Hour, userRollups[1].Hour})

	require.NoError(t, repoAnalytics.IncrNamespace(ctx, 20, string(namespaceID), 1, 2, 3, 4))
	require.NoError(t, repoAnalytics.IncrNamespace(ctx, 20, string(namespaceID), 5, 6, 7, 8))
	require.NoError(t, repoAnalytics.IncrNamespace(ctx, 21, string(namespaceID), 9, 10, 11, 12))
	require.NoError(t, repoAnalytics.IncrNamespace(ctx, 20, string(otherNamespaceID), 13, 14, 15, 16))

	namespaceRollups, err := repoAnalytics.ListNamespaceActivity(ctx, string(namespaceID), 19, 20)
	require.NoError(t, err)
	require.Len(t, namespaceRollups, 1)
	require.Equal(t, int64(20), namespaceRollups[0].Hour)
	require.Equal(t, int64(6), namespaceRollups[0].PushCount)
	require.Equal(t, int64(8), namespaceRollups[0].PullCount)
	require.Equal(t, int64(10), namespaceRollups[0].SizeDelta)
	require.Equal(t, int64(12), namespaceRollups[0].TagDelta)

	namespaceRollups, err = repoAnalytics.ListNamespaceActivity(ctx, string(namespaceID), 20, 21)
	require.NoError(t, err)
	require.Len(t, namespaceRollups, 2)
	require.Equal(t, []int64{20, 21}, []int64{namespaceRollups[0].Hour, namespaceRollups[1].Hour})

	allNamespaceRollups, err := repoAnalytics.ListAllNamespaceActivity(ctx, 20, 20)
	require.NoError(t, err)
	require.Len(t, allNamespaceRollups, 2)
	require.ElementsMatch(t, []string{string(namespaceID), string(otherNamespaceID)}, []string{string(allNamespaceRollups[0].NamespaceID), string(allNamespaceRollups[1].NamespaceID)})

	require.NoError(t, repoAnalytics.DeleteBeforeHour(ctx, 11))

	userRollups, err = repoAnalytics.ListUserPush(ctx, string(userID), 9, 12)
	require.NoError(t, err)
	require.Len(t, userRollups, 1)
	require.Equal(t, int64(11), userRollups[0].Hour)

	namespaceRollups, err = repoAnalytics.ListNamespaceActivity(ctx, string(namespaceID), 19, 22)
	require.NoError(t, err)
	require.Len(t, namespaceRollups, 2)
	require.Equal(t, []int64{20, 21}, []int64{namespaceRollups[0].Hour, namespaceRollups[1].Hour})
}
