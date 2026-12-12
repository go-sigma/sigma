# ADR-0012: Cache metadata behind decorators

- Status: Accepted
- Date: 2026-12-12

## Context

Frequently read namespace and repository metadata was repeatedly fetched from
the database, while naive caching risks serving uncommitted writes or
amplifying concurrent misses.

## Decision

Inject inmemory or Redis cache decorators around non-transactional metadata
repositories. Merge concurrent misses with `singleflight`, apply TTL and
short-lived negative caching, invalidate after successful writes, and keep
transactional repositories uncached. Prewarm bounded recent metadata at
startup.

## Consequences

Read latency and database load decrease without exposing transactional cache
state. Multi-replica deployments should use Redis to share invalidation, and all
new metadata write paths must preserve cache invalidation.

## References

- `pkg/infra/cache/`
- `pkg/app/cache_prewarm.go`

