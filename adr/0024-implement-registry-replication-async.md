# ADR-0024: Implement registry replication asynchronously

- Status: Accepted
- Date: 2026-12-24

## Context

Sigma does not yet replicate artifacts to another registry. Harbor-style
replication needs more than copying during the push request: a manual trigger,
a scheduled catch-up path for existing artifacts, and an event-based path for
new pushes. Push handling must stay fast and must not fail when the destination
registry is unavailable. Replication also has to avoid re-copying blobs that
already exist on the destination, preserve index manifests and accessories, and
avoid loops when two Sigma instances replicate to each other.

Sigma already has the building blocks: asynchronous work queues
(`pkg/infra/workq`), background daemons (`pkg/background/daemon`), cron jobs
(`pkg/background/cronjob`), encrypted credentials
(`pkg/service/credential`), storage drivers, OCI repositories, and a registry
v2 client (`pkg/distribution/clients`). The client currently supports pull and
blob upload but needs manifest/tag push support. Remote registries are currently
modeled as `ProxyUpstream` for pull-through caching, which duplicates credential
and endpoint management if replication adds its own table.

## Decision

Implement replication as a first-class service with three trigger modes and
asynchronous execution.

1. **Triggers**
   - `event`: replication is driven only by tag-level events: tag push
     (create) and tag delete on a local repository. No artifact/digest-level
     push or delete events trigger replication. Each event produces a
     dedicated `DaemonReplicationEvent` payload with `action` (`push` or
     `delete`), repository ID, tag, digest, and origin host through `workq`.
     Event-triggered rules only apply when the source is the local Sigma
     instance. A separate `DaemonReplicationTask` topic carries per-tag work so
     event matching and execution can scale and retry independently.
   - `manual`: the API creates a run and enqueues its tasks directly.
   - `scheduled`: a cron job enumerates source tags, compares them with the
     destination by digest, and enqueues only missing or changed tag pushes.
     Manual and scheduled runs are push-only by default and never prune extra
     destination tags; the rule schema reserves a `Prune` flag (default false)
     for a future opt-in full-mirror mode.
2. **Execution model**
   - A `ReplicationRule` selects a local namespace, source (local or remote
     endpoint), destination endpoint, trigger mode, filters (repository and tag
     regex), override behavior, and enabled state. Rules where source and
     destination resolve to the same endpoint or the same local Sigma instance
     are rejected.
   - Promote the existing `ProxyUpstream` into a shared `RegistryEndpoint`:
     rename the model/table `ProxyUpstream`/`proxy_upstreams` to
     `RegistryEndpoint`/`registry_endpoints`, and keep a namespace binding table
     for proxy prefix routes. Extract generic endpoint CRUD, sealed credentials,
     and connectivity testing into a shared endpoint repository/service
     (`pkg/dal/repository/endpoint`, `pkg/service/endpoint`); `pkg/service/proxy`
     keeps only prefix binding and resolution, while replication rules reference
     `registry_endpoints` via `source_endpoint_id` (nullable means local Sigma)
     and `dest_endpoint_id`.
   - Rename the proxy API route `/api/v1/proxy/upstreams` to
     `/api/v1/endpoints`, and rename the related UI types/pages, mocks, generated
     queries, and Swagger accordingly. Keep no compatibility alias.
   - Each trigger creates a `ReplicationRun`; each matched tag operation
     becomes a `ReplicationTask`. Workers consume both the event-matching topic
     and the task topic, with concurrency and timeouts configured like other
     daemons.
   - Tasks are idempotent and retryable. Run status is aggregated from tasks.
3. **Copy engine**
   - For local sources, read manifests and blobs from Sigma storage and
     metadata; for remote sources, use the registry v2 client.
   - For every blob, `HEAD` the destination first and upload only when missing.
   - Push child manifests and indexes in dependency order, then create the
     tag. Copy accessories (referrers such as signatures and SBOMs) with the
     tagged manifest; accessories are not triggered independently.
   - For a tag delete task, delete only the matching tag on the destination;
     never delete the destination artifact or digest, which may be referenced by
     other tags or repositories.
   - Extend `pkg/distribution/clients` with `PutManifest`/tag support and keep
     authentication, TLS verification, and retries consistent with pull.
   - Destination writes use ordinary registry push semantics: never auto-create
     the destination namespace/project, never bypass destination quota checks,
     and surface permission or quota failures on the task for retry after
     fixing endpoint credentials or destination state. An existing destination
     tag with a different digest follows the rule's `Override` setting.
4. **Scope limits**
   - Replication is tag-scoped. Untagged artifact pushes, digest deletes, and
     artifact-level events do not trigger replication. Deleting a tag replicates
     tag deletion only; destination artifact/digest retention is left to the
     destination's own GC/retention policy.
   - Loop prevention uses a provenance header, not event suppression:
     replication-originated pushes carry `X-Sigma-Replication-Origin` set to
     the origin host. The destination still emits `DaemonReplicationEvent`,
     with the origin host included in the payload. Rule matching skips only
     rules whose destination host equals the origin host (direct bounce back
     to the source), while chained replication such as A -> B -> C still runs.
     Destination-side digest/tag existence checks also skip no-op pushes as a
     fallback against longer cycles. Non-Sigma destinations ignore the header.
   - Schema changes are added to the four existing `0001_initialize.sql` files
     in this repository rather than a new incremental migration, following the
     current baseline convention.
5. **API and operations**
   - CRUD for rules and endpoints, manual trigger/retry, and run/task history
     under `/api/v1/replication`.
   - Distributed locks prevent duplicate execution of the same run or scheduled
     rule across workers.
   - Any new configuration leaf is mirrored in `conf/config.yaml` and the English
     and Chinese configuration docs; no listen-port configuration is added.

## Consequences

Push and tag-delete requests return before replication finishes, so destination
visibility is eventually consistent and temporarily shows queue delay or
failures. Operators can inspect runs and tasks and retry failures. Scheduled
runs provide catch-up for tags pushed before a rule existed, at the cost of
enumerating source tags. Tag deletes remove destination tags without removing
destination artifacts, so stale untagged artifacts rely on destination GC. Existing blobs are not re-uploaded, and index/accessory handling
requires recursive manifest traversal tests. Sharing registry endpoints means proxy cache and replication use the same
credential sealing, TLS, retry, and connectivity-test behavior, and avoid
maintaining two remote-registry resources. Proxy-cache semantics remain in the
namespace prefix binding and resolution layer. Deleting or updating a shared
endpoint affects every rule and proxy binding that references it, so reference
checks and clearer UI/API naming are required. Existing proxy tables, queries,
mocks, Swagger, and UI code change together in the baseline schema.

The dedicated `DaemonReplicationEvent` topic is used instead of reusing
`DaemonTagPushed`, keeping replication trigger payloads and consumer semantics
independent from tag bookkeeping. Provenance-based loop prevention preserves
chained replication (A -> B -> C) while blocking direct bounce-back, and the
idempotent destination check bounds longer cycles at the cost of potentially
one no-op run on a cycle.

No open design decisions remain. Implementation note: local-source event, manual, and
scheduled replication, tag push/delete, copy engine, shared registry endpoints,
API/handlers, route/UI/query/Swagger updates, and the Settings replication
rules/runs UI are implemented. Remote-source
enumeration for manual/scheduled rules remains follow-up work; remote-source
rules currently fail with an explicit error. Remote-source referrers are
discovered through the OCI referrers API.

## References

- `.agents/replication.md` — detailed design and implementation TODO
- `pkg/infra/workq` — work queue producer/consumer
- `pkg/background/daemon` — background daemon registration
- `pkg/background/cronjob` — scheduled job registration
- `pkg/service/distribution/manifest/manifest.go` — manifest push commit path
- `pkg/dal/models/proxy.go` — current proxy upstream model to rename
- `pkg/service/proxy/proxy.go` — proxy resolution to split from endpoint CRUD
- `pkg/distribution/clients/clients.go` — registry v2 client
- `pkg/service/credential` — credential sealing
