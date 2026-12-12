# ADR-0001: Defer general rate limiting and circuit breaking

- Status: Rejected
- Date: 2026-12-12

## Context

General request throttling by IP, user, or namespace and circuit breakers for
database and Redis calls would add shared state, policy, and recovery
complexity. Current production traffic patterns do not establish the limits or
failure budgets those controls require.

## Decision

Do not add general rate-limiting middleware or `sony/gobreaker`-style circuit
breakers at this time. Keep the existing focused login-failure throttling,
HTTP timeouts, body-size limits, and dependency readiness checks.

## Consequences

The request path remains simpler. Admission control and dependency isolation
must be reconsidered with real traffic distributions, capacity measurements,
and required degradation behavior.


