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

package metrics

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	reporegistry "github.com/go-sigma/sigma/pkg/dal/repository/registry"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestBlobStorageCollector(t *testing.T) {
	testkit.InitRepository(t)
	require.NoError(t, query.Q.UnderlyingDB().
		Model(&models.QuotaUsage{}).
		Where("scope_type = ? AND scope_id = ?", "global", ulid.ID("")).
		Update("size", 12345).Error)

	collector := newBlobStorageCollector()
	collector.repository = reporegistry.NewQuotaUsage()
	collector.backend = "s3"
	collector.capacity = 1 << 20

	registry := prometheus.NewPedanticRegistry()
	registry.MustRegister(collector)
	families, err := registry.Gather()
	require.NoError(t, err)

	values := make(map[string]float64, len(families))
	for _, family := range families {
		require.Len(t, family.Metric, 1)
		values[family.GetName()] = family.Metric[0].GetGauge().GetValue()
	}
	require.Equal(t, float64(12345), values["sigma_blob_storage_used_bytes"])
	require.Equal(t, float64(1<<20), values["sigma_blob_storage_capacity_bytes"])
}
