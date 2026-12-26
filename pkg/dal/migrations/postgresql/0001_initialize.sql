-- +goose Up
CREATE TABLE IF NOT EXISTS "users" (
  "id" bytea PRIMARY KEY,
  "username" varchar(64) NOT NULL,
  "password" varchar(256),
  "email" varchar(256),
  "avatar" text,
  "last_login" bigint NOT NULL,
  "namespace_limit" bigint NOT NULL DEFAULT 0,
  "namespace_count" bigint NOT NULL DEFAULT 0,
  "status" varchar(64) NOT NULL DEFAULT 'Active',
  "role" varchar(64) NOT NULL DEFAULT 'User',
  "password_change_required" boolean NOT NULL DEFAULT FALSE,
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0,
  CONSTRAINT "users_unique_with_username" UNIQUE ("username", "deleted_at")
);

CREATE INDEX "users_idx_status" ON "users" ("status");

CREATE INDEX "users_idx_role" ON "users" ("role");

CREATE INDEX "users_idx_last_login" ON "users" ("last_login");

CREATE TABLE IF NOT EXISTS "user_3rdparty" (
  "id" bytea PRIMARY KEY,
  "user_id" bytea NOT NULL,
  "provider" varchar(64) NOT NULL DEFAULT 'github',
  "account_id" varchar(256),
  "cr_last_update_timestamp" bigint NOT NULL,
  "cr_last_update_status" varchar(64) NOT NULL DEFAULT 'Doing',
  "cr_last_update_message" varchar(256),
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0,
  CONSTRAINT "user_3rdparty_unique_with_account_id" UNIQUE ("provider", "account_id", "deleted_at")
);

CREATE TABLE IF NOT EXISTS "code_repository_clone_credentials" (
  "id" bytea PRIMARY KEY,
  "user_3rdparty_id" bytea NOT NULL,
  "type" varchar(64) NOT NULL,
  "ssh_key" bytea,
  "username" varchar(256),
  "password" varchar(512),
  "token" varchar(512),
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0,
  CONSTRAINT "code_repository_clone_credentials_unique_with_user_3rdparty_id" UNIQUE ("user_3rdparty_id", "deleted_at")
);

CREATE INDEX "code_repository_clone_credentials_idx_created_at" ON "code_repository_clone_credentials" ("created_at");

CREATE INDEX "code_repository_clone_credentials_idx_updated_at" ON "code_repository_clone_credentials" ("updated_at");

CREATE INDEX "code_repository_clone_credentials_idx_deleted_at" ON "code_repository_clone_credentials" ("deleted_at");

CREATE TABLE IF NOT EXISTS "code_repository_owners" (
  "id" bytea PRIMARY KEY,
  "user_3rdparty_id" bytea NOT NULL,
  "is_org" boolean NOT NULL DEFAULT FALSE,
  "owner_id" varchar(256) NOT NULL,
  "owner" varchar(256) NOT NULL,
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0,
  CONSTRAINT "code_repository_owners_unique_with_name" UNIQUE ("user_3rdparty_id", "owner_id", "deleted_at")
);

CREATE INDEX "code_repository_owners_idx_created_at" ON "code_repository_owners" ("created_at");

CREATE INDEX "code_repository_owners_idx_updated_at" ON "code_repository_owners" ("updated_at");

CREATE INDEX "code_repository_owners_idx_deleted_at" ON "code_repository_owners" ("deleted_at");

CREATE TABLE IF NOT EXISTS "code_repositories" (
  "id" bytea PRIMARY KEY,
  "user_3rdparty_id" bytea NOT NULL,
  "repository_id" varchar(256) NOT NULL,
  "is_org" boolean NOT NULL DEFAULT FALSE,
  "owner_id" varchar(256) NOT NULL,
  "owner" varchar(256) NOT NULL,
  "name" varchar(256) NOT NULL,
  "ssh_url" varchar(256) NOT NULL,
  "clone_url" varchar(256) NOT NULL,
  "oci_repo_count" bigint NOT NULL DEFAULT 0,
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0,
  "pushed_at" bigint NOT NULL DEFAULT 0,
  CONSTRAINT "code_repositories_unique_with_name" UNIQUE (
    "user_3rdparty_id",
    "owner_id",
    "repository_id",
    "deleted_at"
  )
);

CREATE INDEX "code_repositories_idx_created_at" ON "code_repositories" ("created_at");

CREATE INDEX "code_repositories_idx_pushed_at" ON "code_repositories" ("pushed_at");

CREATE INDEX "code_repositories_idx_updated_at" ON "code_repositories" ("updated_at");

CREATE INDEX "code_repositories_idx_deleted_at" ON "code_repositories" ("deleted_at");

CREATE TABLE IF NOT EXISTS "registry_endpoints" (
  "id" bytea PRIMARY KEY,
  "name" varchar(64) NOT NULL,
  "endpoint" varchar(512) NOT NULL,
  "username" varchar(256),
  "password" varchar(1024),
  "token" varchar(2048),
  "tls_verify" boolean NOT NULL DEFAULT TRUE,
  "retry_count" integer NOT NULL DEFAULT 3,
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0,
  CONSTRAINT "registry_endpoints_unique_with_name" UNIQUE ("name", "deleted_at")
);

CREATE TABLE IF NOT EXISTS "namespace_registry_endpoints" (
  "id" bytea PRIMARY KEY,
  "namespace_id" bytea NOT NULL,
  "endpoint_id" bytea NOT NULL,
  "prefix" varchar(256) NOT NULL DEFAULT '',
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  CONSTRAINT "namespace_registry_endpoints_unique_prefix" UNIQUE ("namespace_id", "prefix")
);

CREATE TABLE IF NOT EXISTS "namespaces" (
  "id" bytea PRIMARY KEY,
  "name" varchar(64) NOT NULL,
  "description" varchar(256),
  "avatar" text,
  "overview" bytea,
  "visibility" varchar(64) NOT NULL DEFAULT 'private',
  "size_limit" bigint NOT NULL DEFAULT 0,
  "size" bigint NOT NULL DEFAULT 0,
  "size_dirty" boolean NOT NULL DEFAULT FALSE,
  "repository_limit" bigint NOT NULL DEFAULT 0,
  "repository_count" bigint NOT NULL DEFAULT 0,
  "tag_limit" bigint NOT NULL DEFAULT 0,
  "tag_count" bigint NOT NULL DEFAULT 0,
  "proxy_enabled" boolean NOT NULL DEFAULT FALSE,
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0,
  CONSTRAINT "namespaces_unique_with_name" UNIQUE ("name", "deleted_at")
);

CREATE INDEX "namespaces_idx_created_at" ON "namespaces" ("created_at");

CREATE INDEX "namespaces_idx_updated_at" ON "namespaces" ("updated_at");

CREATE INDEX "namespaces_idx_deleted_at" ON "namespaces" ("deleted_at");

CREATE INDEX "namespace_registry_endpoints_idx_endpoint" ON "namespace_registry_endpoints" ("endpoint_id");

CREATE TABLE IF NOT EXISTS "audits" (
  "id" bytea PRIMARY KEY,
  "user_id" bytea NOT NULL,
  "username" varchar(128) NOT NULL DEFAULT '',
  "user_role" varchar(64) NOT NULL DEFAULT '',
  "namespace_id" bytea,
  "method" varchar(16) NOT NULL,
  "path" varchar(512) NOT NULL,
  "route" varchar(512) NOT NULL,
  "query" text,
  "status_code" integer NOT NULL,
  "client_ip" varchar(128) NOT NULL DEFAULT '',
  "user_agent" varchar(512) NOT NULL DEFAULT '',
  "latency_ms" bigint NOT NULL DEFAULT 0,
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0
);

CREATE INDEX "audits_idx_created_at" ON "audits" ("created_at");

CREATE INDEX "audits_idx_user_created_at" ON "audits" ("user_id", "created_at");

CREATE TABLE IF NOT EXISTS "repositories" (
  "id" bytea PRIMARY KEY,
  "name" varchar(64) NOT NULL,
  "description" varchar(255),
  "overview" bytea,
  "size_limit" bigint NOT NULL DEFAULT 0,
  "size" bigint NOT NULL DEFAULT 0,
  "size_dirty" boolean NOT NULL DEFAULT FALSE,
  "tag_limit" bigint NOT NULL DEFAULT 0,
  "tag_count" bigint NOT NULL DEFAULT 0,
  "namespace_id" bytea NOT NULL,
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0,
  CONSTRAINT "repositories_unique_with_namespace" UNIQUE ("namespace_id", "name", "deleted_at")
);

CREATE INDEX "repositories_idx_created_at" ON "repositories" ("created_at");

CREATE INDEX "repositories_idx_updated_at" ON "repositories" ("updated_at");

CREATE INDEX "repositories_idx_deleted_at" ON "repositories" ("deleted_at");

CREATE INDEX "repositories_idx_gc_deletable" ON "repositories" ("namespace_id", "deleted_at", "updated_at", "id");

CREATE TABLE IF NOT EXISTS "artifacts" (
  "id" bytea PRIMARY KEY,
  "namespace_id" bytea NOT NULL,
  "repository_id" bytea NOT NULL,
  "digest" varchar(256) NOT NULL,
  "size" bigint NOT NULL DEFAULT 0,
  "blobs_size" bigint NOT NULL DEFAULT 0,
  "content_type" varchar(256) NOT NULL,
  "config_raw" bytea,
  "config_media_type" varchar(256),
  "type" varchar(64) NOT NULL DEFAULT 'Unknown',
  "pushed_at" bigint NOT NULL,
  "last_pull" bigint,
  "pull_times" bigint NOT NULL DEFAULT 0,
  "referrer_id" bytea,
  "referrer_digest" varchar(256),
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0,
  CONSTRAINT "artifacts_unique_with_repo" UNIQUE ("repository_id", "digest", "deleted_at")
);

CREATE INDEX "artifacts_idx_created_at" ON "artifacts" ("created_at");

CREATE INDEX "artifacts_idx_updated_at" ON "artifacts" ("updated_at");

CREATE INDEX "artifacts_idx_deleted_at" ON "artifacts" ("deleted_at");

CREATE INDEX "artifacts_idx_gc_deletable" ON "artifacts" (
  "repository_id",
  "deleted_at",
  "last_pull",
  "updated_at",
  "id"
);

CREATE INDEX "artifacts_idx_referrer_deleted" ON "artifacts" ("referrer_id", "deleted_at");

CREATE INDEX "artifacts_idx_referrer_digest" ON "artifacts" ("repository_id", "referrer_digest", "deleted_at");

CREATE TABLE IF NOT EXISTS "artifact_sboms" (
  "id" bytea PRIMARY KEY,
  "artifact_id" bytea NOT NULL,
  "raw_path" varchar(512),
  "result" bytea,
  "status" varchar(64) NOT NULL,
  "stdout" bytea,
  "stderr" bytea,
  "message" varchar(256),
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0,
  CONSTRAINT "artifact_sbom_unique_with_artifact" UNIQUE ("artifact_id", "deleted_at")
);

CREATE INDEX "artifact_sboms_idx_created_at" ON "artifact_sboms" ("created_at");

CREATE INDEX "artifact_sboms_idx_updated_at" ON "artifact_sboms" ("updated_at");

CREATE INDEX "artifact_sboms_idx_deleted_at" ON "artifact_sboms" ("deleted_at");

CREATE TABLE IF NOT EXISTS "artifact_vulnerabilities" (
  "id" bytea PRIMARY KEY,
  "artifact_id" bytea NOT NULL,
  "version" bigint,
  "raw_path" varchar(512),
  "result" bytea,
  "status" varchar(64) NOT NULL,
  "stdout" bytea,
  "stderr" bytea,
  "message" varchar(256),
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0,
  CONSTRAINT "artifact_vulnerability_unique_with_artifact" UNIQUE ("artifact_id", "deleted_at")
);

CREATE TABLE IF NOT EXISTS "tags" (
  "id" bytea PRIMARY KEY,
  "repository_id" bytea NOT NULL,
  "artifact_id" bytea NOT NULL,
  "name" varchar(128) NOT NULL,
  "pushed_at" bigint NOT NULL,
  "last_pull" bigint,
  "pull_times" bigint NOT NULL DEFAULT 0,
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0,
  CONSTRAINT "tags_unique_with_repo" UNIQUE ("repository_id", "name", "deleted_at")
);

CREATE INDEX "tags_idx_gc_deletable" ON "tags" ("repository_id", "deleted_at", "updated_at", "id");

CREATE INDEX "tags_idx_artifact_deleted" ON "tags" ("artifact_id", "deleted_at");

CREATE TABLE IF NOT EXISTS "blobs" (
  "id" bytea PRIMARY KEY,
  "digest" varchar(256) NOT NULL UNIQUE,
  "size" bigint NOT NULL DEFAULT 0,
  "content_type" varchar(256) NOT NULL,
  "pushed_at" bigint NOT NULL,
  "last_pull" bigint,
  "pull_times" bigint NOT NULL DEFAULT 0,
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0,
  CONSTRAINT "blobs_unique_with_digest" UNIQUE ("digest", "deleted_at")
);

CREATE INDEX "blobs_idx_gc_deletable" ON "blobs" ("deleted_at", "last_pull", "updated_at", "id");

CREATE TABLE IF NOT EXISTS "blob_uploads" (
  "id" bytea PRIMARY KEY,
  "part_number" int NOT NULL,
  "upload_id" varchar(256) NOT NULL,
  "etag" varchar(256) NOT NULL,
  "repository" varchar(256) NOT NULL,
  "file_id" varchar(256) NOT NULL,
  "size" bigint NOT NULL DEFAULT 0,
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0,
  CONSTRAINT "blob_uploads_unique_with_upload_id_etag" UNIQUE ("upload_id", "etag", "deleted_at")
);

CREATE TABLE IF NOT EXISTS "artifact_artifacts" (
  "artifact_id" bytea NOT NULL,
  "artifact_sub_id" bytea NOT NULL,
  PRIMARY KEY ("artifact_id", "artifact_sub_id")
);

CREATE INDEX "artifact_artifacts_idx_sub_artifact" ON "artifact_artifacts" ("artifact_sub_id", "artifact_id");

CREATE TABLE IF NOT EXISTS "artifact_blobs" (
  "artifact_id" bytea NOT NULL,
  "blob_id" bytea NOT NULL,
  PRIMARY KEY ("artifact_id", "blob_id")
);

CREATE INDEX "artifact_blobs_idx_blob_artifact" ON "artifact_blobs" ("blob_id", "artifact_id");

CREATE TABLE IF NOT EXISTS "blob_attributions" (
  "scope_type" varchar(16) NOT NULL,
  "scope_id" bytea NOT NULL,
  "blob_id" bytea NOT NULL,
  "size" bigint NOT NULL DEFAULT 0,
  "batch_id" bytea NOT NULL DEFAULT '',
  "created_at" bigint NOT NULL,
  PRIMARY KEY ("scope_type", "scope_id", "blob_id")
);

CREATE INDEX "blob_attributions_idx_batch" ON "blob_attributions" ("batch_id");

CREATE INDEX "blob_attributions_idx_blob" ON "blob_attributions" ("blob_id");

CREATE TABLE IF NOT EXISTS "quota_usages" (
  "scope_type" varchar(16) NOT NULL,
  "scope_id" bytea NOT NULL DEFAULT '',
  "size" bigint NOT NULL DEFAULT 0,
  "updated_at" bigint NOT NULL,
  PRIMARY KEY ("scope_type", "scope_id")
);

INSERT INTO "quota_usages" ("scope_type", "scope_id", "size", "updated_at")
VALUES ('global', decode('00000000000000000000000000000000', 'hex'), 0, 0);

CREATE TABLE IF NOT EXISTS "daemon_gc_rules" (
  "id" bytea PRIMARY KEY,
  "type" varchar(64) NOT NULL,
  "namespace_id" bytea,
  "is_running" boolean NOT NULL DEFAULT FALSE,
  "retention_day" integer NOT NULL DEFAULT 0,
  "cron_enabled" boolean NOT NULL DEFAULT FALSE,
  "cron_rule" varchar(30),
  "cron_next_trigger" bigint,
  "retention_rule_type" varchar(64),
  "retention_rule_amount" bigint,
  "retention_pattern" varchar(64),
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0,
  UNIQUE ("type", "namespace_id", "deleted_at")
);

CREATE TABLE IF NOT EXISTS "daemon_gc_runners" (
  "id" bytea PRIMARY KEY,
  "rule_id" bytea NOT NULL,
  "message" bytea,
  "status" varchar(64) NOT NULL DEFAULT 'Pending',
  "operate_type" varchar(64) NOT NULL DEFAULT 'Automatic',
  "operate_user_id" bytea,
  "started_at" bigint,
  "ended_at" bigint,
  "duration" bigint,
  "success_count" bigint,
  "failed_count" bigint,
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS "daemon_gc_records" (
  "id" bytea PRIMARY KEY,
  "runner_id" bytea NOT NULL,
  "resource" varchar(256) NOT NULL,
  "status" varchar(64) NOT NULL DEFAULT 'Success',
  "message" bytea,
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS "gc_storage_deletion_tasks" (
  "id" bytea PRIMARY KEY,
  "daemon" varchar(64) NOT NULL,
  "runner_id" bytea NOT NULL,
  "resource_type" varchar(64) NOT NULL,
  "resource_id" bytea NOT NULL,
  "storage_path" varchar(1024) NOT NULL,
  "storage_path_hash" varchar(64) NOT NULL,
  "status" varchar(64) NOT NULL DEFAULT 'Pending',
  "attempts" integer NOT NULL DEFAULT 0,
  "message" bytea,
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0,
  UNIQUE (
    "resource_type",
    "resource_id",
    "storage_path_hash",
    "deleted_at"
  )
);

CREATE INDEX "gc_storage_deletion_tasks_idx_status" ON "gc_storage_deletion_tasks" ("status", "deleted_at", "updated_at");

CREATE TABLE IF NOT EXISTS "namespace_members" (
  "id" bytea PRIMARY KEY,
  "user_id" bytea NOT NULL,
  "namespace_id" bytea NOT NULL,
  "role" varchar(64) NOT NULL DEFAULT 'NamespaceReader',
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0,
  CONSTRAINT "namespace_members_unique_with_user_ns_role" UNIQUE ("user_id", "namespace_id", "role", "deleted_at")
);

CREATE TABLE IF NOT EXISTS "webhooks" (
  "id" bytea PRIMARY KEY,
  "namespace_id" bytea,
  "url" varchar(128) NOT NULL,
  "secret" varchar(63),
  "enable" boolean NOT NULL DEFAULT TRUE,
  "ssl_verify" boolean NOT NULL DEFAULT TRUE,
  "retry_times" smallint NOT NULL DEFAULT 1,
  "retry_duration" smallint NOT NULL DEFAULT 5,
  "event_namespace" boolean,
  "event_repository" boolean NOT NULL DEFAULT TRUE,
  "event_tag" boolean NOT NULL DEFAULT TRUE,
  "event_artifact" boolean NOT NULL DEFAULT TRUE,
  "event_member" boolean NOT NULL DEFAULT TRUE,
  "event_task_gc" boolean NOT NULL DEFAULT TRUE,
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS "webhook_logs" (
  "id" bytea PRIMARY KEY,
  "webhook_id" bytea,
  "resource_type" varchar(64) NOT NULL,
  "action" varchar(64) NOT NULL,
  "status_code" smallint NOT NULL,
  "trace_context" bytea,
  "req_header" bytea NOT NULL,
  "req_body" bytea NOT NULL,
  "resp_header" bytea NOT NULL,
  "resp_body" bytea,
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0
);

CREATE INDEX "webhook_logs_idx_created_at" ON "webhook_logs" ("created_at");

CREATE INDEX "webhook_logs_idx_updated_at" ON "webhook_logs" ("updated_at");

CREATE INDEX "webhook_logs_idx_deleted_at" ON "webhook_logs" ("deleted_at");

CREATE TABLE IF NOT EXISTS "builders" (
  "id" bytea PRIMARY KEY,
  "repository_id" bytea NOT NULL,
  "creator_id" bytea,
  "source" varchar(64) NOT NULL,
  -- source SelfCodeRepository
  "scm_credential_type" varchar(16),
  "scm_repository" varchar(256),
  "scm_ssh_key" bytea,
  "scm_token" varchar(256),
  "scm_username" varchar(30),
  "scm_password" varchar(30),
  -- source CodeRepository
  "code_repository_id" bytea,
  -- source Dockerfile
  "dockerfile" bytea,
  -- common settings
  "scm_branch" varchar(256),
  "scm_depth" smallint,
  "scm_submodule" boolean,
  -- cron settings
  "cron_rule" varchar(30),
  "cron_branch" varchar(256),
  "cron_tag_template" varchar(256),
  "cron_next_trigger" bigint,
  -- webhook settings
  "webhook_branch_name" varchar(256),
  "webhook_branch_tag_template" varchar(256),
  "webhook_tag_tag_template" varchar(256),
  -- buildkit settings
  "buildkit_insecure_registries" varchar(256),
  "buildkit_context" varchar(30),
  "buildkit_dockerfile" varchar(256),
  "buildkit_platforms" varchar(256) NOT NULL DEFAULT 'linux/amd64',
  "buildkit_build_args" varchar(256),
  -- build cache
  "buildkit_cache_enabled" boolean NOT NULL DEFAULT FALSE,
  -- other fields
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0,
  CONSTRAINT "builders_unique_with_repository" UNIQUE ("repository_id", "deleted_at")
);

CREATE TABLE IF NOT EXISTS "builder_runners" (
  "id" bytea PRIMARY KEY,
  "builder_id" bytea NOT NULL,
  "triggered_by" bytea,
  "log" bytea,
  "status" varchar(64) NOT NULL DEFAULT 'Pending',
  "status_message" varchar(255),
  -- common settings
  "tag" varchar(128),
  "raw_tag" varchar(255) NOT NULL,
  "description" varchar(255),
  "scm_branch" varchar(255),
  "started_at" bigint,
  "ended_at" bigint,
  -- other fields
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0
);

CREATE INDEX "builder_runners_idx_builder_started" ON "builder_runners" ("builder_id", "started_at");

CREATE INDEX "builder_runners_idx_started_at" ON "builder_runners" ("started_at");

CREATE TABLE IF NOT EXISTS "settings" (
  "id" bytea PRIMARY KEY,
  "key" varchar(256) NOT NULL UNIQUE,
  "val" bytea,
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS "user_activity_hourlies" (
  "id" bytea PRIMARY KEY,
  "hour" bigint NOT NULL,
  "user_id" bytea NOT NULL,
  "push_count" bigint NOT NULL DEFAULT 0,
  "pull_count" bigint NOT NULL DEFAULT 0,
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  CONSTRAINT "user_activity_hourlies_unique_with_hour_user" UNIQUE ("hour", "user_id")
);

CREATE INDEX "user_activity_hourlies_idx_user_hour" ON "user_activity_hourlies" ("user_id", "hour");

CREATE TABLE IF NOT EXISTS "namespace_activity_hourlies" (
  "id" bytea PRIMARY KEY,
  "hour" bigint NOT NULL,
  "namespace_id" bytea NOT NULL,
  "push_count" bigint NOT NULL DEFAULT 0,
  "pull_count" bigint NOT NULL DEFAULT 0,
  "size_delta" bigint NOT NULL DEFAULT 0,
  "tag_delta" bigint NOT NULL DEFAULT 0,
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  CONSTRAINT "namespace_activity_hourlies_unique_with_hour_namespace" UNIQUE ("hour", "namespace_id")
);

CREATE INDEX "namespace_activity_hourlies_idx_namespace_hour" ON "namespace_activity_hourlies" ("namespace_id", "hour");

CREATE TABLE IF NOT EXISTS "replication_rules" (
  "id" bytea PRIMARY KEY,
  "name" varchar(64) NOT NULL,
  "namespace_id" bytea NOT NULL,
  "source_endpoint_id" bytea,
  "dest_endpoint_id" bytea NOT NULL,
  "trigger_mode" varchar(64) NOT NULL DEFAULT 'manual',
  "cron" varchar(128),
  "filter_repo" varchar(512),
  "filter_tag" varchar(512),
  "filter_labels" text,
  "override" boolean NOT NULL DEFAULT FALSE,
  "prune" boolean NOT NULL DEFAULT FALSE,
  "enabled" boolean NOT NULL DEFAULT TRUE,
  "last_run_id" bytea,
  "last_run_at" bigint,
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0,
  CONSTRAINT "replication_rules_unique_with_name" UNIQUE ("name", "deleted_at")
);

CREATE INDEX "replication_rules_idx_namespace" ON "replication_rules" ("namespace_id");

CREATE TABLE IF NOT EXISTS "replication_runs" (
  "id" bytea PRIMARY KEY,
  "rule_id" bytea NOT NULL,
  "trigger" varchar(64) NOT NULL,
  "status" varchar(64) NOT NULL DEFAULT 'Pending',
  "message" text,
  "operator" bytea,
  "started_at" bigint,
  "ended_at" bigint,
  "duration" bigint,
  "success_count" bigint NOT NULL DEFAULT 0,
  "failed_count" bigint NOT NULL DEFAULT 0,
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0
);

CREATE INDEX "replication_runs_idx_rule" ON "replication_runs" ("rule_id");

CREATE TABLE IF NOT EXISTS "replication_tasks" (
  "id" bytea PRIMARY KEY,
  "run_id" bytea NOT NULL,
  "action" varchar(64) NOT NULL,
  "repository" varchar(512) NOT NULL,
  "digest" varchar(256) NOT NULL DEFAULT '',
  "tag" varchar(256) NOT NULL DEFAULT '',
  "status" varchar(64) NOT NULL DEFAULT 'Pending',
  "message" text,
  "attempts" integer NOT NULL DEFAULT 0,
  "created_at" bigint NOT NULL,
  "updated_at" bigint NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0
);

CREATE INDEX "replication_tasks_idx_run" ON "replication_tasks" ("run_id");

-- +goose Down
DROP TABLE IF EXISTS "namespace_activity_hourlies";

DROP TABLE IF EXISTS "user_activity_hourlies";

DROP TABLE IF EXISTS "namespaces";

DROP TABLE IF EXISTS "repositories";

DROP TABLE IF EXISTS "artifacts";

DROP TABLE IF EXISTS "tags";

DROP TABLE IF EXISTS "blobs";

DROP TABLE IF EXISTS "blob_uploads";

DROP TABLE IF EXISTS "quota_usages";

DROP TABLE IF EXISTS "blob_attributions";

DROP TABLE IF EXISTS "artifact_blobs";

DROP TABLE IF EXISTS "users";

DROP TABLE IF EXISTS "artifact_sbom";

DROP TABLE IF EXISTS "artifact_vulnerability";

DROP TABLE IF EXISTS "proxy_artifact_tasks";

DROP TABLE IF EXISTS "proxy_artifact_blobs";

DROP TABLE IF EXISTS "proxy_tag_tasks";

DROP TABLE IF EXISTS "audits";

DROP TABLE IF EXISTS "webhooks";

DROP TABLE IF EXISTS "webhook_logs";

DROP TABLE IF EXISTS "builders";

DROP TABLE IF EXISTS "builder_logs";

DROP TABLE IF EXISTS "user_3rdparty";

DROP TABLE IF EXISTS "code_repository_clone_credentials";

DROP TABLE IF EXISTS "code_repository_owners";

DROP TABLE IF EXISTS "code_repositories";

DROP TABLE IF EXISTS "settings";

DROP TABLE IF EXISTS "gc_storage_deletion_tasks";

DROP TABLE IF EXISTS "daemon_gc_records";

DROP TABLE IF EXISTS "daemon_gc_runners";

DROP TABLE IF EXISTS "daemon_gc_rules";

DROP TABLE IF EXISTS "replication_tasks";

DROP TABLE IF EXISTS "replication_runs";

DROP TABLE IF EXISTS "replication_rules";
