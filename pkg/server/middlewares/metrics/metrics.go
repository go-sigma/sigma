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
	"context"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"

	reporegistry "github.com/go-sigma/sigma/pkg/dal/repository/registry"
)

var (
	httpRequestsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Total number of HTTP requests.",
		},
		[]string{"code", "method", "handler", "status"},
	)
	httpRequestDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request duration in seconds.",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"code", "method", "handler", "status"},
	)
	blobStorage = newBlobStorageCollector()
)

func init() {
	prometheus.MustRegister(httpRequestsTotal, httpRequestDuration, blobStorage)
}

type blobStorageCollector struct {
	mu         sync.RWMutex
	repository reporegistry.QuotaUsage
	backend    string
	capacity   int64

	usedDesc      *prometheus.Desc
	maxDesc       *prometheus.Desc
	collectErr    *prometheus.Desc
	collectErrors atomic.Uint64
}

func newBlobStorageCollector() *blobStorageCollector {
	return &blobStorageCollector{
		usedDesc: prometheus.NewDesc(
			"sigma_blob_storage_used_bytes",
			"Current bytes stored in live registry blobs.",
			[]string{"backend"},
			nil,
		),
		maxDesc: prometheus.NewDesc(
			"sigma_blob_storage_capacity_bytes",
			"Configured blob storage capacity in bytes; zero means unlimited.",
			[]string{"backend"},
			nil,
		),
		collectErr: prometheus.NewDesc(
			"sigma_blob_storage_collect_errors_total",
			"Total blob storage metric collection errors.",
			nil,
			nil,
		),
	}
}

// Middleware returns a gin middleware that records Prometheus metrics for
// each request. It is the gin equivalent of echoprometheus.NewMiddleware.
func Middleware(subsystem string) gin.HandlerFunc {
	// subsystem is kept for API parity with echoprometheus.NewMiddleware(name);
	// the metric names are already globally registered above.
	_ = subsystem
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		duration := time.Since(start).Seconds()
		status := strconv.Itoa(c.Writer.Status())
		labels := prometheus.Labels{
			"code":    status,
			"method":  c.Request.Method,
			"handler": c.FullPath(),
			"status":  status,
		}
		httpRequestsTotal.With(labels).Inc()
		httpRequestDuration.With(labels).Observe(duration)
	}
}

// ConfigureBlobStorage configures the blob usage collector registered with
// the process Prometheus registry.
func ConfigureBlobStorage(repository reporegistry.QuotaUsage, backend string, capacity int64) {
	blobStorage.mu.Lock()
	blobStorage.repository = repository
	blobStorage.backend = backend
	blobStorage.capacity = capacity
	blobStorage.mu.Unlock()
}

func (c *blobStorageCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.usedDesc
	ch <- c.maxDesc
	ch <- c.collectErr
}

func (c *blobStorageCollector) Collect(ch chan<- prometheus.Metric) {
	c.mu.RLock()
	repository := c.repository
	backend := c.backend
	capacity := c.capacity
	c.mu.RUnlock()

	if repository == nil || backend == "" {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		c.maxDesc,
		prometheus.GaugeValue,
		float64(capacity),
		backend,
	)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	used, err := repository.GetGlobal(ctx)
	if err != nil {
		ch <- prometheus.MustNewConstMetric(
			c.collectErr,
			prometheus.CounterValue,
			float64(c.collectErrors.Add(1)),
		)
		return
	}
	ch <- prometheus.MustNewConstMetric(
		c.collectErr,
		prometheus.CounterValue,
		float64(c.collectErrors.Load()),
	)
	ch <- prometheus.MustNewConstMetric(
		c.usedDesc,
		prometheus.GaugeValue,
		float64(used),
		backend,
	)
}
