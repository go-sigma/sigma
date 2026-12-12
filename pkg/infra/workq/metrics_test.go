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

package workq

import (
	"context"
	"errors"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
)

func TestWorkqueueCollector(t *testing.T) {
	collector := newWorkqueueCollector()
	collector.providers["redis"] = func(context.Context) ([]Backlog, error) {
		return []Backlog{
			{Queue: "default", State: "pending", Count: 3},
			{Queue: "default", State: "retry", Count: 1},
		}, nil
	}
	collector.providers["inmemory"] = func(context.Context) ([]Backlog, error) {
		return nil, errors.New("inspect failed")
	}

	registry := prometheus.NewPedanticRegistry()
	registry.MustRegister(collector)
	families, err := registry.Gather()
	require.NoError(t, err)

	values := map[string]float64{}
	for _, family := range families {
		switch family.GetName() {
		case "sigma_workqueue_backlog":
			for _, metric := range family.Metric {
				labels := make(map[string]string, len(metric.Label))
				for _, label := range metric.Label {
					labels[label.GetName()] = label.GetValue()
				}
				values[labels["backend"]+"/"+labels["queue"]+"/"+labels["state"]] = metric.GetGauge().GetValue()
			}
		case "sigma_workqueue_collect_errors_total":
			values[family.GetName()] = family.Metric[0].GetCounter().GetValue()
		}
	}
	require.Equal(t, float64(3), values["redis/default/pending"])
	require.Equal(t, float64(1), values["redis/default/retry"])
	require.Equal(t, float64(1), values["sigma_workqueue_collect_errors_total"])
}
