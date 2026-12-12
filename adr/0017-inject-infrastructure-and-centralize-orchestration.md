# ADR-0017: Inject infrastructure and centralize orchestration

- Status: Accepted
- Date: 2026-12-12

## Context

Global database state and repository-layer side effects made tests depend on
process order and obscured which layer owned cross-entity orchestration.

## Decision

Inject database and service dependencies through Dig, keep DAL repositories
focused on persistence, move auto-create and cross-entity workflows into
service layers, and record audits from Gin request context.

## Consequences

Dependencies and transactions are explicit and orchestration is testable at
service boundaries. New cross-entity workflows must not be added to DAL
repositories, and constructors or test containers must provide the required
dependencies.

## References

- `pkg/dal/dig.go`
- `pkg/service/repositories/repositories.go`
- `pkg/service/distribution/manifest/manifest.go`

