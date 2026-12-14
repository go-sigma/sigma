-- +goose Up
-- SQLite schema for the Rust implementation.
--
-- Column names and semantics mirror `pkg/dal/migrations/sqlite3/0001_initialize.sql`
-- of the Go implementation so both back ends can share a database file.

CREATE TABLE IF NOT EXISTS "users" (
  "id" varchar(36) PRIMARY KEY,
  "username" varchar(64) NOT NULL,
  "password" varchar(256),
  "email" varchar(256),
  "last_login" integer NOT NULL DEFAULT 0,
  "namespace_limit" bigint NOT NULL DEFAULT 0,
  "namespace_count" bigint NOT NULL DEFAULT 0,
  "status" varchar(64) NOT NULL DEFAULT 'Active',
  "role" varchar(64) NOT NULL DEFAULT 'User',
  "password_change_required" integer NOT NULL DEFAULT 0,
  "created_at" integer NOT NULL,
  "updated_at" integer NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0,
  CONSTRAINT "users_unique_with_username" UNIQUE ("username", "deleted_at")
);

CREATE INDEX IF NOT EXISTS "users_idx_status" ON "users" ("status");
CREATE INDEX IF NOT EXISTS "users_idx_role" ON "users" ("role");

CREATE TABLE IF NOT EXISTS "namespaces" (
  "id" varchar(36) PRIMARY KEY,
  "name" varchar(64) NOT NULL,
  "description" varchar(256),
  "overview" BLOB,
  "visibility" varchar(64) NOT NULL DEFAULT 'private',
  "size_limit" integer NOT NULL DEFAULT 0,
  "size" integer NOT NULL DEFAULT 0,
  "size_dirty" integer NOT NULL DEFAULT 0,
  "repository_limit" integer NOT NULL DEFAULT 0,
  "repository_count" integer NOT NULL DEFAULT 0,
  "tag_limit" integer NOT NULL DEFAULT 0,
  "tag_count" integer NOT NULL DEFAULT 0,
  "created_at" integer NOT NULL,
  "updated_at" integer NOT NULL,
  "deleted_at" integer NOT NULL DEFAULT 0,
  CONSTRAINT "namespaces_unique_with_name" UNIQUE ("name", "deleted_at")
);

CREATE TABLE IF NOT EXISTS "namespace_members" (
  "id" varchar(36) PRIMARY KEY,
  "user_id" varchar(36) NOT NULL,
  "namespace_id" varchar(36) NOT NULL,
  "role" varchar(64) NOT NULL DEFAULT 'namespace_reader',
  "created_at" integer NOT NULL,
  "updated_at" integer NOT NULL,
  "deleted_at" integer NOT NULL DEFAULT 0,
  CONSTRAINT "namespace_members_unique_with_user_ns_role" UNIQUE ("user_id", "namespace_id", "role", "deleted_at")
);

CREATE TABLE IF NOT EXISTS "repositories" (
  "id" varchar(36) PRIMARY KEY,
  "name" varchar(64) NOT NULL,
  "description" varchar(255),
  "overview" BLOB,
  "size_limit" integer NOT NULL DEFAULT 0,
  "size" integer NOT NULL DEFAULT 0,
  "size_dirty" integer NOT NULL DEFAULT 0,
  "tag_limit" integer NOT NULL DEFAULT 0,
  "tag_count" integer NOT NULL DEFAULT 0,
  "namespace_id" varchar(36) NOT NULL,
  "created_at" integer NOT NULL,
  "updated_at" integer NOT NULL,
  "deleted_at" integer NOT NULL DEFAULT 0,
  CONSTRAINT "repositories_unique_with_namespace" UNIQUE ("namespace_id", "name", "deleted_at")
);

CREATE INDEX IF NOT EXISTS "repositories_idx_namespace" ON "repositories" ("namespace_id", "deleted_at", "name");

CREATE TABLE IF NOT EXISTS "artifacts" (
  "id" varchar(36) PRIMARY KEY,
  "namespace_id" varchar(36) NOT NULL,
  "repository_id" varchar(36) NOT NULL,
  "digest" varchar(256) NOT NULL,
  "size" integer NOT NULL DEFAULT 0,
  "blobs_size" integer NOT NULL DEFAULT 0,
  "content_type" varchar(256) NOT NULL,
  "config_raw" BLOB,
  "config_media_type" varchar(256),
  "type" varchar(64) NOT NULL DEFAULT 'Unknown',
  "pushed_at" integer NOT NULL,
  "last_pull" integer,
  "referrer_id" varchar(36),
  "referrer_digest" varchar(256),
  "pull_times" bigint NOT NULL DEFAULT 0,
  "created_at" integer NOT NULL,
  "updated_at" integer NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0,
  CONSTRAINT "artifacts_unique_with_repo" UNIQUE ("repository_id", "digest", "deleted_at")
);

CREATE INDEX IF NOT EXISTS "artifacts_idx_repository" ON "artifacts" ("repository_id", "deleted_at", "digest");

CREATE TABLE IF NOT EXISTS "tags" (
  "id" varchar(36) PRIMARY KEY,
  "repository_id" varchar(36) NOT NULL,
  "artifact_id" varchar(36) NOT NULL,
  "name" varchar(128) NOT NULL,
  "pushed_at" integer NOT NULL,
  "last_pull" integer,
  "pull_times" integer NOT NULL DEFAULT 0,
  "created_at" integer NOT NULL,
  "updated_at" integer NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0,
  CONSTRAINT "tags_unique_with_repo" UNIQUE ("repository_id", "name", "deleted_at")
);

CREATE INDEX IF NOT EXISTS "tags_idx_repository" ON "tags" ("repository_id", "deleted_at", "name");
CREATE INDEX IF NOT EXISTS "tags_idx_artifact" ON "tags" ("artifact_id", "deleted_at");

CREATE TABLE IF NOT EXISTS "blobs" (
  "id" varchar(36) PRIMARY KEY,
  "digest" varchar(256) NOT NULL,
  "size" integer NOT NULL,
  "content_type" varchar(256) NOT NULL DEFAULT 'application/octet-stream',
  "pushed_at" integer NOT NULL,
  "last_pull" integer,
  "pull_times" integer NOT NULL DEFAULT 0,
  "created_at" integer NOT NULL,
  "updated_at" integer NOT NULL,
  "deleted_at" bigint NOT NULL DEFAULT 0,
  CONSTRAINT "blobs_unique_with_digest" UNIQUE ("digest", "deleted_at")
);

CREATE TABLE IF NOT EXISTS "artifact_blobs" (
  "artifact_id" varchar(36) NOT NULL,
  "blob_id" varchar(36) NOT NULL,
  PRIMARY KEY ("artifact_id", "blob_id")
);

CREATE INDEX IF NOT EXISTS "artifact_blobs_idx_blob" ON "artifact_blobs" ("blob_id", "artifact_id");

CREATE TABLE IF NOT EXISTS "daemon_gc_rules" (
  "id" varchar(36) PRIMARY KEY,
  "type" varchar(64) NOT NULL,
  "namespace_id" varchar(36),
  "is_running" integer NOT NULL DEFAULT 0,
  "retention_day" integer NOT NULL DEFAULT 0,
  "cron_enabled" integer NOT NULL DEFAULT 0,
  "cron_rule" varchar(30),
  "cron_next_trigger" integer,
  "retention_rule_type" varchar(64),
  "retention_rule_amount" integer,
  "retention_pattern" varchar(64),
  "created_at" integer NOT NULL,
  "updated_at" integer NOT NULL,
  "deleted_at" integer NOT NULL DEFAULT 0,
  CONSTRAINT "daemon_gc_rules_unique_type_namespace" UNIQUE ("type", "namespace_id", "deleted_at")
);

CREATE TABLE IF NOT EXISTS "daemon_gc_runners" (
  "id" varchar(36) PRIMARY KEY,
  "rule_id" varchar(36) NOT NULL,
  "message" BLOB,
  "status" varchar(64) NOT NULL DEFAULT 'Pending',
  "operate_type" varchar(64) NOT NULL DEFAULT 'Automatic',
  "operate_user_id" varchar(36),
  "started_at" integer,
  "ended_at" integer,
  "duration" integer,
  "success_count" integer,
  "failed_count" integer,
  "created_at" integer NOT NULL,
  "updated_at" integer NOT NULL,
  "deleted_at" integer NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS "daemon_gc_runners_idx_rule" ON "daemon_gc_runners" ("rule_id", "created_at");

CREATE TABLE IF NOT EXISTS "daemon_gc_records" (
  "id" varchar(36) PRIMARY KEY,
  "runner_id" varchar(36) NOT NULL,
  "resource" varchar(256) NOT NULL,
  "status" varchar(64) NOT NULL DEFAULT 'Success',
  "message" BLOB,
  "created_at" integer NOT NULL,
  "updated_at" integer NOT NULL,
  "deleted_at" integer NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS "daemon_gc_records_idx_runner" ON "daemon_gc_records" ("runner_id", "created_at");

CREATE TABLE IF NOT EXISTS "settings" (
  "id" varchar(36) PRIMARY KEY,
  "key" varchar(256) NOT NULL UNIQUE,
  "val" BLOB,
  "created_at" integer NOT NULL,
  "updated_at" integer NOT NULL,
  "deleted_at" integer NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS "audits" (
  "id" varchar(36) PRIMARY KEY,
  "user_id" varchar(36) NOT NULL,
  "username" varchar(128) NOT NULL DEFAULT '',
  "user_role" varchar(64) NOT NULL DEFAULT '',
  "namespace_id" varchar(36),
  "method" varchar(16) NOT NULL,
  "path" varchar(512) NOT NULL,
  "route" varchar(512) NOT NULL,
  "query" text,
  "status_code" integer NOT NULL,
  "client_ip" varchar(128) NOT NULL DEFAULT '',
  "user_agent" varchar(512) NOT NULL DEFAULT '',
  "latency_ms" integer NOT NULL DEFAULT 0,
  "created_at" integer NOT NULL,
  "updated_at" integer NOT NULL,
  "deleted_at" integer NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS "audits_idx_created_at" ON "audits" ("created_at");
CREATE INDEX IF NOT EXISTS "audits_idx_user_created_at" ON "audits" ("user_id", "created_at");
