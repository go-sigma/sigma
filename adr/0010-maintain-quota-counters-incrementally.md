# ADR-0010: Maintain quota counters incrementally

- Status: Accepted
- Date: 2026-12-12

## Context

Calculating repository and namespace size by aggregating every related blob on
the manifest push hot path creates database work proportional to scope size and
competes with writes.

## Decision

Update repository and namespace size atomically in the push transaction with
incremental `UPDATE` operations. Use these counters for quota checks and retain
reconciliation paths for repair rather than real-time reads.

## Consequences

Push-path size updates become O(1). Counter correctness now depends on complete
transaction coverage and periodic reconciliation after exceptional repair.

## References

- `pkg/dal/repository/registry/artifact.go`

