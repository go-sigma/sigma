# ADR-0008: Serialize background task ownership

- Status: Accepted
- Date: 2026-12-12

## Context

Multiple replicas and retrying workers can claim the same logical work. A
single broad lock would reduce concurrency, while no coordination risks
duplicate side effects.

## Decision

Use fine-grained locks keyed by the task domain: GC rules, builder IDs,
analytics hours, and audit/size/vulnerability task keys. Use channels for
single-instance queues and Redis MQ plus Redis locks for multi-instance
deployments. Preserve idempotent conditional database transitions as fallback
recovery.

## Consequences

Independent tasks can run concurrently while duplicate ownership is avoided.
Deployments that scale beyond one replica must use shared queue and lock
backends, and every task key must remain stable across retries.

## References

- `pkg/infra/workq/`
- `pkg/infra/lock/`

