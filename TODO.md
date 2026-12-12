# High Availability and High Load Optimization TODO

> Architecture analysis based on the current codebase as of 2026-07-13.
> Re-audited on 2026-08-01 against the current codebase and git history.
> Items are grouped by status and ordered by priority.
> Existing item numbers are retained when items move between sections.
> Markers: `[ ]` means pending; `✅` means completed; `⏭️` means not planned.

---

## Pending

### 2. Weak Observability

**Current state**: [`pkg/server/middlewares/metrics/metrics.go`](file:///Users/tosone/code/github/sigma/pkg/server/middlewares/metrics/metrics.go) only exposes `http_requests_total` and `http_request_duration_seconds`.

- [ ] Add business-level Prometheus metrics: blob upload/download throughput and size distributions, manifest push/pull latency, GC task duration and cleanup volume, storage usage, workqueue backlog
- [ ] Add daemon and cronjob task metrics for success, failure, and duration
- [ ] Implement log sampling through `slog` with `NewSamplingHandler` or a custom handler
- [ ] Confirm and document the existing `/metrics` endpoint (or add one)
- [ ] Define key alert rules for error rate, P99 latency, storage usage, and queue backlog

**Why high priority**: fully open, and an HA system cannot be operated or capacity-planned without business metrics and alerting; it is the enabler for validating all other work in this document.

### 3. Frozen Blob GC Retry Path

- [ ] Make `UpsertGcStorageDeletionTask` backfill/return the persisted task ID after a conflict, and use it in `gc_blob`

**Location**: `pkg/background/daemon/gc/gc_blob.go` `deleteBlobObject`; `pkg/dal/repository/daemon/daemon.go` `UpsertGcStorageDeletionTask`

**Problem**: when an upsert conflicts during retry, the caller retains a newly generated ID instead of the persisted task ID. Later updates affect zero rows, so the storage object is never deleted.

### 5. Every GC Batch Recalculates Full Scope Size

- [ ] Recalculate once per GC run and deduplicate by scope

**Location**: `gc_artifact.go`, `gc_repository.go`, `quota_reconcile.go`

**Problem**: every batch performs a full-scope aggregation and locking transaction, creating repeated scans and concurrent goroutines.

### 6. Analytics Consistency and Scheduling Follow-Ups

- [ ] Restore the current-hour counters from the database on startup so a rolling restart does not lose the in-flight hour
- [ ] Wire the `analytics.reconcileCron` config value to a reconcile job (defined in config but not yet scheduled)

## Backlog (non-HA)

### 8. Password Recovery Flow Is Not Usable End-to-End

**Current state**: the backend is already wired up — `GET /recover-password` and
`PUT /recover-password-reset/:code`, `UserService.RecoverPassword` /
`RecoverPasswordReset`, the `UserRecoverCode` model, its generated query, and
the `user_recover_codes` migration all exist.

What is missing is the delivery path: a code is generated and stored, but never
sent to the user (there is no SMTP/email sender or related config), and the web
UI has no recover/reset pages. As a result the code is created but nobody can
receive or use it.

- [ ] Deliver the recovery code to the user (email sender + `smtp`/`mail` config)
- [ ] Add recover-password and reset-password pages to the web UI
- [ ] Give recovery codes a TTL and rate-limit/reset them on use

---

## Not Planned

### 1. Rate Limiting and Circuit Breaking

The completed timeout, request-size, and redirect protections remain in
[Completed](#completed); this section only tracks the deferred portions.

- ⏭️ Add rate-limiting middleware by IP, user, or namespace (token bucket or sliding window)
- ⏭️ Add circuit breakers (e.g. `sony/gobreaker`) to protect DB and Redis calls, with graceful degradation

Revisit when production traffic patterns and capacity requirements justify the
additional complexity.

### 7. Streaming Upload Progress

- ⏭️ Expose upload progress through a `StreamingWriter`/progress callback API

Docker clients track bytes while sending the request and receive the
server-confirmed `Range` after the OCI `PATCH` completes. A server-side progress
callback cannot provide that confirmation to the client in real time.

---

## Completed

### 1. Basic Request and Storage Protections

- ✅ Configure full `http.Server` timeouts: `ReadTimeout`, `WriteTimeout`, `IdleTimeout`
- ✅ Add `MaxBytesReader` request body limits (`http.bodyLimit`, split by regular API / manifest / blob upload)
- ✅ Support `storage.redirect` to redirect blob pull traffic to object storage

### 4. Artifact/Tag GC Revalidates Stale Candidates

**Result**: `gc_artifact.go`, `gc_tag.go`, and their repository query helpers

- ✅ Candidate selection remains the discovery step; deletion eligibility is rechecked inside the transaction
- ✅ Artifact and tag GC use the same namespace → repository lock order as manifest pushes
- ✅ Artifact candidates are locked and revalidated against recent pulls, tags, referrers, subjects, and parent indexes
- ✅ Tag candidates are locked and revalidated against the active day or quantity retention rule
- ✅ Stale candidates are skipped without emitting success records or mutating GC counters
- ✅ Regression coverage verifies recently pulled/tagged artifacts and newly retained tags survive

### 9. Security Hardening

**Result**:

- ✅ Support injecting database, Redis, and object storage credentials through Kubernetes Secrets and overriding YAML configuration through environment variables
- ✅ Remove `multiStatements=true` from MySQL DSNs ([`pkg/dal/dal.go`](file:///Users/tosone/code/github/sigma/pkg/dal/dal.go)) and use single-statement execution
- ✅ Add failed-login throttling per username through `auth.loginRateLimit`; all Basic failures, including `/v2/`, are counted through `pkg/infra/cache`

### 10. Fine-Grained Distributed Mutual Exclusion for Background Tasks

**Result**:

- ✅ Workqueue uses channels in single-instance mode and Redis MQ in multi-instance mode; consumers never claim the same message twice
- ✅ GC uses rule-level locks, builder uses builder-ID locks, analytics flush uses hour-level locks, and audit/size/vulnerability tasks use their own logical keys
- ✅ Lock acquisition failure skips the current task quickly; builder and vulnerability tasks recover stale work through conditional DB transitions
- ✅ Multi-replica deployments use Redis workqueue + Redis locker; operations remain idempotent with atomic DB transitions as the fallback

### 11. Database Connection Pool Configuration

**Result**: [`pkg/dal/dal.go`](file:///Users/tosone/code/github/sigma/pkg/dal/dal.go)

- ✅ MySQL and PostgreSQL now configure `SetMaxOpenConns`, `SetMaxIdleConns`, `SetConnMaxLifetime`, and `SetConnMaxIdleTime` instead of using unlimited driver defaults
- ✅ All pool parameters are exposed in `config.yaml` so each environment can tune them

### 12. Full Aggregation Queries on the Push Hot Path

**Result**: [`pkg/dal/repository/registry/artifact.go`](file:///Users/tosone/code/github/sigma/pkg/dal/repository/registry/artifact.go)

- ✅ Repository/namespace size is updated atomically inside the push transaction with `UPDATE repository SET size = size + ?` (O(1) instead of O(N))
- ✅ Quota checks use incremental counters instead of real-time `SELECT SUM(...)`

### 13. Database Hot Spots in the Analytics Backend

**Result**: [`pkg/infra/counter/`](file:///Users/tosone/code/github/sigma/pkg/infra/counter/), [`pkg/background/daemon/analytics/flush.go`](file:///Users/tosone/code/github/sigma/pkg/background/daemon/analytics/flush.go), [`pkg/service/analytics/analytics.go`](file:///Users/tosone/code/github/sigma/pkg/service/analytics/analytics.go)

- ✅ The `database` counter backend has been removed; only `inmemory` and `redis` are registered
- ✅ `counterBackend` defaults to `inmemory` in `conf/config.yaml`; the inmemory counter aggregates by hour and flushes dirty hours to the DB
- ✅ Inmemory and redis backends flush during graceful shutdown via `graceful.RunAtShutdown`
- ✅ Production deployments can switch to `redis` for shared multi-replica aggregation

### 14. Insufficient Cache System

**Result**: [`pkg/infra/cache/`](file:///Users/tosone/code/github/sigma/pkg/infra/cache/), [`pkg/dal/repository/namespace/namespace_cache.go`](file:///Users/tosone/code/github/sigma/pkg/dal/repository/namespace/namespace_cache.go), [`pkg/dal/repository/registry/repository_cache.go`](file:///Users/tosone/code/github/sigma/pkg/dal/repository/registry/repository_cache.go), [`pkg/app/cache_prewarm.go`](file:///Users/tosone/code/github/sigma/pkg/app/cache_prewarm.go)

- ✅ `Get` merges concurrent misses with `singleflight`; in-memory and Redis caches support TTL
- ✅ Short-lived negative caching prevents deterministic misses from hitting the DB
- ✅ `cache_requests_total` and `cache_fetch_duration_seconds` expose low-cardinality metrics
- ✅ Namespace/repository metadata uses DI-injected cached decorators; transactional repositories remain raw
- ✅ Successful writes invalidate cache; startup prewarming respects `cache.prewarm.limit`
- ✅ Multi-replica production can use Redis cache; single-node development can use inmemory

### 15. Distributed Lock Reliability

**Result**: [`pkg/infra/lock/`](file:///Users/tosone/code/github/sigma/pkg/infra/lock/)

- ✅ Redis locks use `github.com/go-redsync/redsync/v4` with a renewal watchdog on `AcquireWithRenew`
- ✅ Lock retry uses exponential backoff through the redsync retry delay function
- ✅ Metrics cover lock wait time, hold time, and renewal results
- ℹ️ Multi-node Redlock/Raft quorum was evaluated and intentionally not introduced; re-evaluate only if stronger multi-Redis consistency is required

### 16. Missing Streaming and Multipart Uploads in Storage

**Result**: [`pkg/storage/storage.go`](file:///Users/tosone/code/github/sigma/pkg/storage/storage.go), drivers in [`pkg/storage/`](file:///Users/tosone/code/github/sigma/pkg/storage/), [`pkg/service/distribution/upload/upload.go`](file:///Users/tosone/code/github/sigma/pkg/service/distribution/upload/upload.go)

- ✅ The `StorageDriver` interface exposes `CreateUploadID`, `UploadPart`, `CommitUpload`, and `AbortUpload`
- ✅ Filesystem, S3, COS, and OSS implement multipart upload with part-number tracking
- ✅ Multipart copy thresholds, chunk sizes, and concurrency limits support large objects

### 17. Incomplete Graceful Shutdown and Startup Checks

**Result**: [`pkg/graceful/graceful.go`](file:///Users/tosone/code/github/sigma/pkg/graceful/graceful.go), [`pkg/app/readiness.go`](file:///Users/tosone/code/github/sigma/pkg/app/readiness.go), [`pkg/app/drain.go`](file:///Users/tosone/code/github/sigma/pkg/app/drain.go)

- ✅ One shared 30-second timeout budget covers HTTP and application shutdown
- ✅ `Shutdown(ctx)` is idempotent, panic-safe, and reports deadline expiry
- ✅ `/readyz` checks DB, Redis, and storage; startup retries dependencies with bounded backoff
- ✅ Pre-stop draining, readiness transition, lifecycle fallback, and termination grace are configured
- ✅ Tests cover idempotency and panic recovery with project conventions

### 18. Outdated Kubernetes Deployment Configuration

**Result**: [`deploy/sigma/templates/`](file:///Users/tosone/code/github/sigma/deploy/sigma/templates/)

- ✅ HPA uses `autoscaling/v2`; PodDisruptionBudgets were added
- ✅ Server, worker, distribution, and web have default requests/limits
- ✅ Go components use `/readyz` for readiness and `/healthz` for liveness; termination grace periods are configured

### 19. Code Architecture Optimization

**Result**: [`pkg/dal/dal.go`](file:///Users/tosone/code/github/sigma/pkg/dal/dal.go), [`pkg/service/repositories/repositories.go`](file:///Users/tosone/code/github/sigma/pkg/service/repositories/repositories.go), [`pkg/service/distribution/manifest/manifest.go`](file:///Users/tosone/code/github/sigma/pkg/service/distribution/manifest/manifest.go)

- ✅ Global `DB *gorm.DB` was removed; database connections are injected through dig
- ✅ Commented-out dead code was removed
- ✅ Audit records request context through Gin middleware
- ✅ Auto-create orchestration moved to repository and manifest services

### 20. Unit Test Coverage Priorities

**Result**: coverage added across the runtime-critical paths:

- ✅ P0: `pkg/service/distribution/manifest` — push/pull flows, digest validation, tag handling, delete, error mapping, referrers (commit `a7abbb63`)
- ✅ P0: `pkg/service/distribution/blob` / `upload` — blob reads, uploads, mounts, cleanup, storage errors
- ✅ P0: `pkg/server/handlers/distribution/base`, `blob`, `manifest`, `upload` — HTTP methods, headers, status codes, range behavior, distribution-spec errors (commit `72107f6f`)
- ✅ P0: `pkg/service/repositories`, `namespaces`, `users` — permissions, quotas, member changes, login flows, state updates
- ✅ P0: `pkg/service/builders`, `coderepos`, `daemons` — task creation, queue payloads, status transitions
- ✅ P1: `pkg/server/handlers/webhooks` + `pkg/service/webhooks` — validation, authorization, event enqueueing, log deletion/resend
- ✅ P1: `pkg/dal/repository/namespace` and `registry` — complex queries, soft delete, count updates, size reconciliation
- ✅ P2: `pkg/background/daemon/gc`, `pkg/background/daemon/scan/vulngrype`, `pkg/infra/workq` (+redis) — background executor and queue adapters

**Leftovers**: keep `analytics`, `validators`, `systems`, `tokens`, `password`, `pkg/storage`, and `pkg/telemetry` tests current when their adapters change; extend integration-style tests for `pkg/background/buildrunner/docker` and any new storage driver behavior.

### 21. GC Storage Deletion Task Cleanup

- ✅ `pkg/background/cronjob/gcstorage` periodically hard-deletes expired terminal deletion tasks
- ✅ Status, deletion-time, and update-time indexes support continuous cleanup

### 22. Artifact GC Referrer Reclamation

- ✅ Referrers must point to a live subject; tags no longer protect referrers by themselves
- ✅ When a subject disappears, its referrers and tags are reclaimed in the same transaction
- ✅ Removed the incomplete `FindReferrersBySubjects` cascade

### 23. Repository GC Preserves Live Artifacts

- ✅ Candidate queries exclude repositories with live tags or live artifacts
- ✅ Delete transactions lock namespace → repository and recheck retention, tags, and artifacts
- ✅ Manifest pushes acquire the same parent-row locks before writing artifacts or tags
- ✅ Regression coverage verifies stale candidates are skipped after revalidation
