# ADR-0022: Expose storage and workqueue capacity

- Status: Accepted
- Date: 2026-12-12

## Context

Operators need current blob storage consumption and queue accumulation to
detect capacity exhaustion. Recomputing blob totals during every Prometheus
scrape would perform expensive database scans.

## Decision

Expose blob usage and configured capacity from maintained quota aggregates
through `/metrics`. Expose workqueue backlog by backend, queue, and state using
lightweight Redis queue inspection or inmemory channel lengths. Record
collection failures separately.

## Consequences

Capacity and backlog can support alerts without a high-cardinality or
scrape-time full-table scan. Gauge accuracy depends on quota reconciliation and
workqueue backend integration; the endpoint must remain cheap to scrape.

## References

- `pkg/server/middlewares/metrics/metrics.go`
- `pkg/infra/workq/metrics.go`

