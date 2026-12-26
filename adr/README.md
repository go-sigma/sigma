# Architecture Decision Records

This directory records significant architecture decisions made for Sigma in
English. The records use the concise format described by Michael Nygard:
[architecture-decision-record](https://github.com/architecture-decision-record/architecture-decision-record).

## Conventions

- Number files sequentially: `NNNN-present-tense-decision.md`.
- Use `Accepted` for implemented decisions and `Rejected` for explicitly
  rejected or deferred decisions.
- Keep accepted records immutable. Add a new record to supersede or replace an
  earlier decision.
- Capture the context and consequences, not a complete implementation log.

New records should start from [`template.md`](./template.md).

## Index

| ADR                                                                  | Status   | Decision                                           |
| -------------------------------------------------------------------- | -------- | -------------------------------------------------- |
| [0001](./0001-defer-general-rate-limiting-and-circuit-breaking.md)   | Rejected | Defer general rate limiting and circuit breaking   |
| [0002](./0002-keep-upload-progress-client-side.md)                   | Rejected | Keep upload progress client-side                   |
| [0003](./0003-reject-email-based-password-recovery.md)               | Rejected | Reject email-based password recovery               |
| [0004](./0004-keep-logs-unsampled.md)                                | Rejected | Keep logs unsampled                                |
| [0005](./0005-bound-http-and-storage-traffic.md)                     | Accepted | Bound HTTP and storage traffic                     |
| [0006](./0006-revalidate-garbage-collection-candidates.md)           | Accepted | Revalidate garbage collection candidates           |
| [0007](./0007-harden-security-boundaries.md)                         | Accepted | Harden security boundaries                         |
| [0008](./0008-serialize-background-task-ownership.md)                | Accepted | Serialize background task ownership                |
| [0009](./0009-bound-database-connection-pools.md)                    | Accepted | Bound database connection pools                    |
| [0010](./0010-maintain-quota-counters-incrementally.md)              | Accepted | Maintain quota counters incrementally              |
| [0011](./0011-aggregate-analytics-outside-the-database.md)           | Accepted | Aggregate analytics outside the database           |
| [0012](./0012-cache-metadata-behind-decorators.md)                   | Accepted | Cache metadata behind decorators                   |
| [0013](./0013-renew-distributed-redis-locks.md)                      | Accepted | Renew distributed Redis locks                      |
| [0014](./0014-use-driver-neutral-multipart-uploads.md)               | Accepted | Use driver-neutral multipart uploads               |
| [0015](./0015-coordinate-shutdown-and-readiness.md)                  | Accepted | Coordinate shutdown and readiness                  |
| [0016](./0016-modernize-kubernetes-operations.md)                    | Accepted | Modernize Kubernetes operations                    |
| [0017](./0017-inject-infrastructure-and-centralize-orchestration.md) | Accepted | Inject infrastructure and centralize orchestration |
| [0018](./0018-prioritize-tests-by-runtime-risk.md)                   | Accepted | Prioritize tests by runtime risk                   |
| [0019](./0019-purge-expired-gc-deletion-tasks.md)                    | Accepted | Purge expired GC deletion tasks                    |
| [0020](./0020-reclaim-orphaned-artifact-referrers.md)                | Accepted | Reclaim orphaned artifact referrers                |
| [0021](./0021-protect-repository-gc-with-parent-row-locks.md)        | Accepted | Protect repository GC with parent-row locks        |
| [0022](./0022-expose-storage-and-workqueue-capacity.md)              | Accepted | Expose storage and workqueue capacity              |
| [0023](./0023-measure-quotas-from-deduplicated-blob-attributions.md) | Accepted | Measure quotas from deduplicated blob attributions |
| [0024](./0024-implement-registry-replication-async.md)               | Proposed | Implement registry replication asynchronously      |
