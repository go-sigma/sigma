# ADR-0011: Aggregate analytics outside the database

- Status: Accepted
- Date: 2026-12-12

## Context

Updating database-backed analytics counters for every event makes the database
a synchronous hotspot. Analytics must remain accurate enough for reporting
without serializing the request path on it.

## Decision

Remove the database counter backend. Aggregate hourly counters in the inmemory
or Redis backend, flush dirty hours asynchronously, and flush both backends
during graceful shutdown.

## Consequences

The event hot path avoids database writes. Inmemory mode is single-node and can
lose in-flight counters on abrupt termination; production replicas can use
Redis for shared aggregation and durable coordination.

## References

- `pkg/infra/counter/`
- `pkg/background/daemon/analytics/flush.go`

