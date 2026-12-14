# ADR-0023: Measure quotas from deduplicated blob attributions

- Status: Accepted
- Date: 2026-12-14

## Context

Repository and namespace size was calculated from the client-declared
`artifact.blobs_size`, which double-counts shared blobs, trusts unverified
manifest sizes, and is not updated by blob uploads or several delete paths.
Tag and repository count limits were not enforced, and `storage.capacity` was
display-only. Blobs are shared across repositories and namespaces, so a single
ownership column on `blobs` cannot represent the relationship.

## Decision

Measure size from server-measured `blob.size` over distinct blobs reachable
from non-deleted artifacts. Record per-scope ownership in a polymorphic
`blob_attributions` table keyed by `(scope_type, scope_id, blob_id)`; manifest
push writes rows idempotently and increments scope sizes from the rows inserted
by its `batch_id`. Blob uploads perform best-effort per-scope admission checks
and the authoritative per-scope check happens on manifest push. Index manifests
and manifest JSON bytes do not count toward size.

Enforce `tag_limit` and `repository_limit` with locked live counts, allow
`size_limit` only to increase (`0` means unlimited), and reject deleting a
child manifest referenced by an index with `409 Conflict`.

Delete paths soft-delete, mark the scope size dirty, and trigger asynchronous
reconciliation instead of subtracting synchronously; the periodic size job
also repairs attribution rows from the reachable blob set.

Enforce `storage.capacity` as a global hard limit on physical `blob.size`,
including orphans and proxy-cached blobs, using an atomic single-row
`quota_usages('global')` counter reserved at blob commit and released when the
storage object is deleted. Capacity overflow returns `507 Insufficient Storage`;
per-scope overflow keeps returning `403 Denied`.

Schema changes go directly into the four `0001_initialize.sql` files without a
`0002` migration or historical backfill.

## Consequences

Quota usage becomes deduplicated logical usage per scope while global capacity
tracks physical bytes. Push concurrency cannot double-count due to the
attribution primary key, and delete races can only temporarily over-count
until reconciliation. Every path changing reachable blobs must mark the scope
dirty, and delete paths must trigger reconciliation promptly. Orphan blobs are
not charged to a scope but consume global capacity.

Deferred: counting manifest JSON or orphan blobs per scope, synchronous exact
delete with row locks, a separate orphan quota, and a distributed global
capacity counter.

## References

- `pkg/dal/migrations/{sqlite3,turso,mysql,postgresql}/0001_initialize.sql`
- `pkg/dal/repository/registry/blob_attribution.go`
- `pkg/dal/repository/registry/quota_usage.go`
- `pkg/service/distribution/manifest/manifest.go`
- `pkg/service/distribution/upload/upload.go`
- `pkg/background/cronjob/size/size.go`
- `pkg/server/errcode/distribution.go`
