# ADR-0007: Harden security boundaries

- Status: Accepted
- Date: 2026-12-12

## Context

Credentials in configuration, multi-statement MySQL execution, and unbounded
failed Basic authentication attempts increase operational and application
risk.

## Decision

Inject infrastructure credentials through Kubernetes Secrets and environment
overrides, remove `multiStatements=true` from MySQL connections, and throttle
failed Basic authentication per username through the cache-backed login
rate limiter.

## Consequences

Deployments have a clearer secret boundary and database statements are more
constrained. Cache availability and login-rate-limit configuration become part
of authentication behavior and must be monitored.

## References

- `pkg/dal/dal.go`
- `pkg/infra/ratelimit/`

