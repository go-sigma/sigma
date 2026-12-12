# ADR-0009: Bound database connection pools

- Status: Accepted
- Date: 2026-12-12

## Context

Unbounded driver defaults let concurrent replicas consume more database
connections than the database can sustain and keep stale connections open.

## Decision

Configure maximum open and idle connections plus maximum connection lifetime
and idle time for MySQL and PostgreSQL. Expose all values through configuration.

## Consequences

Connection consumption becomes predictable and tunable per deployment. Pool
settings that are too low can cause waits; settings that are too high can still
overload the database, so they require capacity-based review.

## References

- `pkg/dal/dal.go`

