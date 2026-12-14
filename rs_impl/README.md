# sigma (Rust implementation)

This directory contains the Rust rewrite of the sigma backend described in
[`../.agents/rust-rewrite.md`](../.agents/rust-rewrite.md). It is a Cargo
workspace with the same process model and external contracts as the Go
implementation:

- binary `sigma` with `server`, `worker`, `web`, `builder`, `distribution` and
  `tools` subcommands;
- standalone `sigma-cli` client;
- fixed ports `3000` (server), `3001` (worker), `3002` (distribution),
  `8080` (web);
- `/api/v1` JSON API with the same error envelope
  (`code`/`title`/`description`/`http_status_code`);
- `/v2/` OCI Distribution endpoints;
- the SQLite schema mirrors `pkg/dal/migrations/sqlite3/0001_initialize.sql`,
  so an existing sigma database can be opened by both implementations.

## Status

The workspace builds, tests and runs a complete vertical slice:

| Area | Implemented |
| --- | --- |
| `sigma-config` | full YAML schema (log/database/cache/workqueue/locker/http/storage/daemon/auth/audit/trace), defaults, `SIGMA_*` env overrides, validation |
| `sigma-core` | constants, error envelope, domain models/enums, Argon2 passwords, JWT tokens, authz matrix, UUIDv7/timestamps/digests |
| `sigma-dal` | SQLite pool, embedded schema, user/namespace/member/repository/tag/artifact/blob/daemon/settings/audit repositories |
| `sigma-storage` | filesystem backend with traversal protection, atomic writes, range streaming and file ingestion |
| `sigma-infra` | in-memory cache (Moka), locker and bounded work queue |
| `sigma-api` | bootstrap (admin + initial namespaces), Basic/Bearer auth, audit + Prometheus middleware, systems/users/namespaces/members/repositories/tags/daemons endpoints, OpenAPI + Swagger UI |
| `sigma-distribution` | `/v2/` version, streaming blob uploads/downloads with Range, manifests, tags, referrers, `_catalog`, Docker Hub manifest proxy |
| `sigma-daemon` | GC for repositories/tags/artifacts/blobs, runner/record persistence, cron scheduler, webhook delivery |
| `sigma-builder` | docker/podman/kubectl build backends |
| `sigma-web` | static UI with SPA fallback, `no-cache` index, immutable assets, `/swagger/` never falls back |
| `sigma-telemetry` | `tracing` subscriber and Prometheus recorder |
| `sigma-cli` | `sigma` server commands + `sigma-cli` API client |

Still to port before deleting the Go tree (tracked in the plan):

- PostgreSQL/MySQL drivers and a first-class libsql/Turso adapter;
- Redis cache, locker and work queue;
- S3/COS/OSS storage backends (configuration is parsed, startup fails with a
  clear "not linked" error instead of silently using local disk);
- OTLP trace export (the tracing layer is in place);
- cosign signing/verification parity;
- remaining API domains (analytics, code repositories, OAuth2, webhooks,
  builders, vulnerability scanning) and the full Swagger document;
- TLS termination inside the binary (put it in the gateway for now);
- Helm chart and image publishing.

## Layout

```text
rs_impl/
  Cargo.toml                 workspace
  config/config.yaml         container-friendly example
  config/config-dev.yaml     local development (explicit admin password)
  migrations/0001_initialize.sql
  crates/
    sigma-config/ sigma-core/ sigma-dal/ sigma-storage/ sigma-infra/
    sigma-api/ sigma-distribution/ sigma-daemon/ sigma-builder/
    sigma-web/ sigma-telemetry/ sigma-cli/
```

## Quick start

Run from the repository root so the relative paths in the config resolve:

```bash
cd rs_impl
cargo build

# local development configuration
../rs_impl/target/debug/sigma server -c config/config-dev.yaml
```

Then open <http://127.0.0.1:3000>, log in as `sigma` / `Admin@123`, or use the
API:

```bash
curl -u sigma:Admin@123 http://127.0.0.1:3000/api/v1/systems/version
curl -u sigma:Admin@123 http://127.0.0.1:3000/api/v1/namespaces/
curl http://127.0.0.1:3000/healthz
curl http://127.0.0.1:3000/metrics
```

The default `config/config.yaml` leaves the admin password empty: the server
generates one on first start and prints it in the log. Override any leaf with an
environment variable, e.g. `SIGMA_AUTH_ADMIN_PASSWORD=...` or
`SIGMA_DATABASE_SQLITE3_PATH=/tmp/sigma.db`.

### OCI push/pull

```bash
REGISTRY=127.0.0.1:3000
DATA=hello-sigma
DIGEST="sha256:$(printf %s "$DATA" | shasum -a 256 | awk '{print $1}')"

LOC=$(curl -sS -D - -o /dev/null -u sigma:Admin@123 \
  -X POST http://$REGISTRY/v2/library/busybox/blobs/uploads/ \
  | tr -d '\r' | awk -F': ' 'tolower($1)=="location"{print $2}')
curl -u sigma:Admin@123 -X PATCH --data-binary "$DATA" "http://$REGISTRY$LOC"
curl -u sigma:Admin@123 -X PUT "http://$REGISTRY$LOC?digest=$DIGEST"
curl "http://$REGISTRY/v2/library/busybox/blobs/$DIGEST"
```

Or simply `docker login 127.0.0.1:3000` / `docker push`.

### Client and tools

```bash
cargo run --bin sigma-cli -- \
  --username sigma --password Admin@123 namespace list

sigma tools check-config -c config/config-dev.yaml
sigma tools migrate -c config/config-dev.yaml
sigma tools generate-secret
```

## Container

```bash
# from rs_impl/
docker build -t sigma-rs .
# mount the built UI and the database directory
docker run --rm -p 3000:3000 \
  -v "$PWD/../web/dist:/app:ro" \
  -v "$PWD/data:/var/lib/sigma" \
  sigma-rs
```

`config/config.yaml` is container-friendly (`/var/lib/sigma` for state and
`/app` for the UI). Use `config/config-dev.yaml` for local runs from the
repository root.

## Integration with the Go tree

Until the rewrite is complete the Rust implementation lives in this directory
and builds independently:

- CI template: `ci/rust.yml` (copy to `.github/workflows/` when the Rust tree
  becomes the primary implementation);
- the web UI is served from `web/dist` when `http.static.enabled` is true;
- `sigma` and `sigma-cli` are separate binaries, matching the Go layout;
- `AGENTS.md` still describes the Go conventions; the Rust conventions are
  summarised in `.agents/rust-rewrite.md` (edition 2024, `Result` errors, no
  `unwrap` on request paths, UUIDv7 ids, parameterised SQL).

## Verification

```bash
cd rs_impl
cargo fmt --all -- --check
cargo clippy --workspace --all-targets -- -D warnings
cargo test --workspace
```
