# ADR-0013: Renew distributed Redis locks

- Status: Accepted
- Date: 2026-12-12

## Context

Long or paused background operations can outlive a fixed Redis lock TTL.
Reacquisition without renewal would allow another replica to perform the same
work while the original task is still active.

## Decision

Use Redsync Redis locks with renewal on `AcquireWithRenew`, exponential retry
backoff, and low-cardinality acquisition, hold, and renewal metrics. Do not add
a multi-node Redlock or Raft quorum until stronger multi-Redis consistency is
demonstrated to be required.

## Consequences

Long tasks retain ownership more reliably and lock outcomes are observable.
Renewal depends on Redis availability and tasks must remain idempotent because
process failure still permits later recovery.

## References

- `pkg/infra/lock/`

