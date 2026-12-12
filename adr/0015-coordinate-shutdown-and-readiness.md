# ADR-0015: Coordinate shutdown and readiness

- Status: Accepted
- Date: 2026-12-12

## Context

Independent shutdown timers, absent dependency readiness, and immediate pod
termination can interrupt accepted HTTP requests and background cleanup.

## Decision

Use one bounded shutdown context for HTTP and application resources, make
shutdown idempotent and panic-safe, expose dependency-aware `/readyz`, retry
startup dependencies for a bounded period, and drain traffic before process
termination.

## Consequences

Rolling operations reduce interrupted work and unhealthy dependencies stop new
traffic. The termination grace period must remain longer than drain and shutdown
budgets, and readiness callbacks must not perform expensive scrape-time work.

## References

- `pkg/graceful/graceful.go`
- `pkg/app/readiness.go`
- `pkg/app/drain.go`

