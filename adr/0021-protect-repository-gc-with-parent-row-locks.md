# ADR-0021: Protect repository GC with parent-row locks

- Status: Accepted
- Date: 2026-12-12

## Context

A repository found empty by a GC query can receive artifacts or tags before the
delete transaction completes. Deleting based only on the earlier query loses
new live content.

## Decision

Exclude repositories with live tags or artifacts during discovery. In the
delete transaction, lock namespace and repository rows in namespace-to-
repository order and recheck retention, tags, and artifacts. Manifest pushes
must acquire the same parent-row locks before writing.

## Consequences

Push and repository GC are serialized on the same parent rows, preventing stale
candidates from deleting newly populated repositories. The shared lock order
is an invariant and must be preserved by future write paths.

## References

- PR: #498

