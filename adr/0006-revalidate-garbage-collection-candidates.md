# ADR-0006: Revalidate garbage collection candidates

- Status: Accepted
- Date: 2026-12-12

## Context

Artifact and tag candidates selected outside a delete transaction can become
live before deletion. Treating discovery results as final creates a
time-of-check/time-of-use race with pulls and manifest pushes.

## Decision

Use discovery queries only to find candidates. Inside the deletion
transaction, lock candidates and their namespace/repository parents in the same
order as pushes, then recheck retention rules, references, and recent activity.
Skip stale candidates without recording success or updating counters.

## Consequences

GC is slower by one locked revalidation but cannot rely on stale candidates.
Lock ordering must remain consistent across GC and manifest write paths.

## References

- `gc_artifact.go`
- `gc_tag.go`
- PR: #500

