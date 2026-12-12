# ADR-0016: Modernize Kubernetes operations

- Status: Accepted
- Date: 2026-12-12

## Context

Legacy autoscaling, absent disruption controls, unlimited resource consumption,
and process-only readiness make replica replacement and capacity management
unsafe.

## Decision

Use `autoscaling/v2` HPA configuration, add PodDisruptionBudgets, configure
requests and limits for all deployments, use dependency-aware readiness and
process liveness probes, and allow a termination grace period for draining.

## Consequences

The chart supports safer scaling and voluntary disruption. Operators must size
limits and HPA targets for their workload; chart defaults remain initial
guidance rather than a capacity guarantee.

## References

- `deploy/sigma/templates/`

