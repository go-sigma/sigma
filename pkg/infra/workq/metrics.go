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
	"sync"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// Backlog describes the number of work items in one queue state.
type Backlog struct {
	Queue string
	State string
	Count int
}

type backlogProvider func(context.Context) ([]Backlog, error)

var workqueueMetrics = newWorkqueueCollector()

func init() {
	prometheus.MustRegister(workqueueMetrics)
}

type workqueueCollector struct {
	mu        sync.RWMutex
	providers map[string]backlogProvider

	backlogDesc *prometheus.Desc
	errorDesc   *prometheus.Desc
	errors      atomic.Uint64
}

func newWorkqueueCollector() *workqueueCollector {
	return &workqueueCollector{
		providers: make(map[string]backlogProvider),
		backlogDesc: prometheus.NewDesc(
			"sigma_workqueue_backlog",
			"Current number of work items by backend, queue, and state.",
			[]string{"backend", "queue", "state"},
			nil,
		),
		errorDesc: prometheus.NewDesc(
			"sigma_workqueue_collect_errors_total",
			"Total workqueue metric collection errors.",
			nil,
			nil,
		),
	}
}

// SetBacklogProvider sets the current queue backend's backlog provider.
func SetBacklogProvider(backend string, provider func(context.Context) ([]Backlog, error)) {
	workqueueMetrics.mu.Lock()
	workqueueMetrics.providers[backend] = provider
	workqueueMetrics.mu.Unlock()
}

func (c *workqueueCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.backlogDesc
	ch <- c.errorDesc
}

func (c *workqueueCollector) Collect(ch chan<- prometheus.Metric) {
	c.mu.RLock()
	providers := make(map[string]backlogProvider, len(c.providers))
	for backend, provider := range c.providers {
		providers[backend] = provider
	}
	c.mu.RUnlock()

	for backend, provider := range providers {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		backlogs, err := provider(ctx)
		cancel()
		if err != nil {
			c.errors.Add(1)
			continue
		}
		for _, backlog := range backlogs {
			ch <- prometheus.MustNewConstMetric(
				c.backlogDesc,
				prometheus.GaugeValue,
				float64(backlog.Count),
				backend,
				backlog.Queue,
				backlog.State,
			)
		}
	}

	ch <- prometheus.MustNewConstMetric(
		c.errorDesc,
		prometheus.CounterValue,
		float64(c.errors.Load()),
	)
}
