//! Background daemon: GC rules and runner lifecycle.
//!
//! GC runs are recorded in `daemon_gc_runners`/`daemon_gc_records` exactly like
//! the Go implementation, and the same rule rows drive both the scheduler and
//! the API. Deletions are soft deletes, matching the rest of the system.

pub mod webhook;

use std::str::FromStr;
use std::sync::Arc;
use std::time::Duration;

use chrono::{DateTime, Utc};
use cron::Schedule;
use sigma_config::Config;
use sigma_core::model::{
    DaemonGcLatestRunner, DaemonGcRecord, DaemonGcRule, DaemonGcRunner, GcRecordStatus, GcRuleType,
    Paged, Pagination, RetentionRuleType, TaskStatus,
};
use sigma_core::utils::now_millis;
use sigma_dal::repo::{
    ArtifactRepository, BlobRepository, DaemonRepository, NamespaceRepository,
    RepositoryRepository, TagRepository,
};
use sigma_dal::{DalError, Db};
use sigma_infra::Locker;
use sigma_storage::Storage;
use tokio_util::sync::CancellationToken;

/// Daemon failures.
#[derive(Debug, thiserror::Error)]
pub enum DaemonError {
    #[error(transparent)]
    Dal(#[from] DalError),
    #[error("storage: {0}")]
    Storage(#[from] sigma_storage::StorageError),
    #[error("{0}")]
    Invalid(String),
    #[error("{0}")]
    NotFound(String),
    #[error("{0}")]
    Conflict(String),
}

/// Shared daemon state.
#[derive(Clone)]
pub struct DaemonState {
    pub config: Arc<Config>,
    pub db: Db,
    pub storage: Arc<dyn Storage>,
    pub locker: Arc<dyn Locker>,
}

impl DaemonState {
    pub fn new(
        config: Arc<Config>,
        db: Db,
        storage: Arc<dyn Storage>,
        locker: Arc<dyn Locker>,
    ) -> Self {
        Self {
            config,
            db,
            storage,
            locker,
        }
    }

    pub fn rules(&self) -> DaemonRepository {
        DaemonRepository::new(self.db.clone())
    }
}

/// GC operations exposed to the API and the scheduler.
#[derive(Clone)]
pub struct GcService {
    state: Arc<DaemonState>,
}

impl GcService {
    pub fn new(state: Arc<DaemonState>) -> Self {
        Self { state }
    }

    pub fn state(&self) -> &Arc<DaemonState> {
        &self.state
    }

    pub async fn list_rules(
        &self,
        namespace_id: Option<&str>,
    ) -> Result<Vec<(DaemonGcRule, Option<DaemonGcLatestRunner>)>, DaemonError> {
        Ok(self.state.rules().list_rules(namespace_id).await?)
    }

    pub async fn list_runners(
        &self,
        rule_id: &str,
        pagination: &Pagination,
    ) -> Result<Paged<DaemonGcRunner>, DaemonError> {
        Ok(self.state.rules().list_runners(rule_id, pagination).await?)
    }

    pub async fn list_records(
        &self,
        runner_id: &str,
        pagination: &Pagination,
    ) -> Result<Paged<DaemonGcRecord>, DaemonError> {
        Ok(self
            .state
            .rules()
            .list_records(runner_id, pagination)
            .await?)
    }

    /// Create or replace a GC rule.
    #[allow(clippy::too_many_arguments)]
    pub async fn update_rule(
        &self,
        kind: GcRuleType,
        namespace_id: Option<&str>,
        retention_day: i64,
        cron_enabled: bool,
        cron_rule: Option<&str>,
        retention_rule_type: RetentionRuleType,
        retention_rule_amount: i64,
        retention_pattern: Option<&str>,
    ) -> Result<DaemonGcRule, DaemonError> {
        if !(0..=180).contains(&retention_day) {
            return Err(DaemonError::Invalid(
                "retention_day must be between 0 and 180".to_string(),
            ));
        }
        let next_trigger = match (cron_enabled, cron_rule) {
            (true, Some(rule)) => Some(
                next_trigger(rule, now_millis())
                    .ok_or_else(|| DaemonError::Invalid("invalid cron rule".to_string()))?,
            ),
            (true, None) => {
                return Err(DaemonError::Invalid(
                    "cron_rule is required when cron is enabled".to_string(),
                ));
            }
            (false, _) => None,
        };
        Ok(self
            .state
            .rules()
            .upsert_rule(sigma_dal::repo::NewGcRule {
                kind,
                namespace_id: namespace_id.map(ToString::to_string),
                retention_day,
                cron_enabled,
                cron_rule: cron_rule.map(ToString::to_string),
                cron_next_trigger: next_trigger,
                retention_rule_type,
                retention_rule_amount,
                retention_pattern: retention_pattern.map(ToString::to_string),
            })
            .await?)
    }

    /// Trigger a run immediately and return the pending runner.
    pub async fn trigger(
        &self,
        kind: GcRuleType,
        namespace_id: Option<&str>,
    ) -> Result<DaemonGcRunner, DaemonError> {
        let rules = self.state.rules();
        let Some(rule) = rules.get_rule(kind, namespace_id).await? else {
            return Err(DaemonError::NotFound(format!(
                "no {kind} rule configured for this scope"
            )));
        };
        if rule.is_running {
            return Err(DaemonError::Conflict("rule is already running".to_string()));
        }
        rules.set_running(&rule.id, true).await?;
        let runner = rules
            .create_runner(&rule.id, TaskStatus::Pending, None)
            .await?;
        let service = self.clone();
        let pending = runner.clone();
        tokio::spawn(async move {
            let runner_id = pending.id.clone();
            if let Err(error) = service.run(rule, pending).await {
                tracing::error!(%error, runner_id, "gc run failed");
            }
        });
        Ok(runner)
    }

    /// Execute a rule and wait for completion (used by the scheduler and tests).
    pub async fn execute(&self, rule: DaemonGcRule) -> Result<DaemonGcRunner, DaemonError> {
        let rules = self.state.rules();
        rules.set_running(&rule.id, true).await?;
        let runner = rules
            .create_runner(&rule.id, TaskStatus::Pending, None)
            .await?;
        self.run(rule, runner.clone()).await?;
        Ok(rules.get_runner(&runner.id).await?.unwrap_or(runner))
    }

    async fn run(&self, rule: DaemonGcRule, runner: DaemonGcRunner) -> Result<(), DaemonError> {
        let rules = self.state.rules();
        rules.start_runner(&runner.id).await?;
        let result = self.collect(&rule).await;
        match result {
            Ok(records) => {
                let success = records
                    .iter()
                    .filter(|(_, status, _)| *status == GcRecordStatus::Success)
                    .count() as i64;
                let failed = records.len() as i64 - success;
                rules
                    .insert_records(&runner.id, &records)
                    .await
                    .inspect_err(|error| tracing::error!(%error, "insert gc records"))?;
                rules
                    .finish_runner(
                        &runner.id,
                        TaskStatus::Success,
                        Some(&format!("removed {success} resources")),
                        success,
                        failed,
                    )
                    .await?;
            }
            Err(error) => {
                rules
                    .finish_runner(
                        &runner.id,
                        TaskStatus::Failed,
                        Some(&error.to_string()),
                        0,
                        0,
                    )
                    .await?;
                tracing::error!(%error, rule = %rule.id, "gc run failed");
            }
        }
        rules.set_running(&rule.id, false).await?;
        if rule.cron_enabled
            && let Some(expression) = rule.cron_rule.as_deref()
            && let Some(next) = next_trigger(expression, now_millis())
        {
            rules.set_next_trigger(&rule.id, Some(next)).await?;
        }
        Ok(())
    }

    async fn collect(
        &self,
        rule: &DaemonGcRule,
    ) -> Result<Vec<(String, GcRecordStatus, Option<String>)>, DaemonError> {
        let before = now_millis() - rule.retention_day.max(0) * 86_400_000;
        let limit = self.state.config.daemon.gc.batch_size.max(1);
        let mut records = Vec::new();
        match rule.kind {
            GcRuleType::Blob => {
                let blobs = BlobRepository::new(self.state.db.clone());
                for blob in blobs.gc_candidates(before, limit).await? {
                    let path = blob_storage_path(&blob.digest);
                    match self.state.storage.delete(&path).await {
                        Ok(()) | Err(sigma_storage::StorageError::NotFound(_)) => {
                            if let Err(error) = blobs.soft_delete(&blob.id).await {
                                records.push((
                                    blob.digest.clone(),
                                    GcRecordStatus::Failed,
                                    Some(error.to_string()),
                                ));
                                continue;
                            }
                            records.push((blob.digest.clone(), GcRecordStatus::Success, None));
                        }
                        Err(error) => records.push((
                            blob.digest.clone(),
                            GcRecordStatus::Failed,
                            Some(error.to_string()),
                        )),
                    }
                }
            }
            GcRuleType::Tag => {
                let tags = TagRepository::new(self.state.db.clone());
                let repositories = RepositoryRepository::new(self.state.db.clone());
                let namespaces = NamespaceRepository::new(self.state.db.clone());
                for tag in tags.gc_candidates(before, limit).await? {
                    if let Err(error) = tags.soft_delete(&tag.id).await {
                        records.push((
                            tag.name.clone(),
                            GcRecordStatus::Failed,
                            Some(error.to_string()),
                        ));
                        continue;
                    }
                    if let Some(repository) = repositories.by_id(&tag.repository_id).await? {
                        let _ = repositories.adjust_counts(&repository.id, -1, 0).await;
                        let _ = namespaces
                            .adjust_counts(&repository.namespace_id, 0, -1, 0)
                            .await;
                    }
                    records.push((tag.name.clone(), GcRecordStatus::Success, None));
                }
            }
            GcRuleType::Artifact => {
                let artifacts = ArtifactRepository::new(self.state.db.clone());
                for artifact in artifacts.gc_candidates(before, limit).await? {
                    if let Err(error) = artifacts.soft_delete(&artifact.id).await {
                        records.push((
                            artifact.digest.clone(),
                            GcRecordStatus::Failed,
                            Some(error.to_string()),
                        ));
                        continue;
                    }
                    records.push((artifact.digest.clone(), GcRecordStatus::Success, None));
                }
            }
            GcRuleType::Repository => {
                let repositories = RepositoryRepository::new(self.state.db.clone());
                let namespaces = NamespaceRepository::new(self.state.db.clone());
                for repository in repositories.gc_candidates(before, limit).await? {
                    if let Err(error) = repositories.soft_delete(&repository.id).await {
                        records.push((
                            repository.name.clone(),
                            GcRecordStatus::Failed,
                            Some(error.to_string()),
                        ));
                        continue;
                    }
                    let _ = namespaces
                        .adjust_counts(&repository.namespace_id, -1, 0, 0)
                        .await;
                    records.push((repository.name.clone(), GcRecordStatus::Success, None));
                }
            }
        }
        Ok(records)
    }

    /// Scheduler loop. Runs until `cancel` is triggered.
    pub async fn scheduler_loop(self, cancel: CancellationToken) {
        let mut ticker = tokio::time::interval(Duration::from_secs(15));
        ticker.set_missed_tick_behavior(tokio::time::MissedTickBehavior::Skip);
        loop {
            tokio::select! {
                _ = cancel.cancelled() => break,
                _ = ticker.tick() => {
                    if let Err(error) = self.tick().await {
                        tracing::warn!(%error, "gc scheduler tick failed");
                    }
                }
            }
        }
    }

    async fn tick(&self) -> Result<(), DaemonError> {
        let rules = self.state.rules().due_rules(now_millis()).await?;
        for rule in rules {
            let key = format!("gc:{}", rule.id);
            let lock_ttl = self.state.config.daemon.gc.lock_expire.as_std();
            if !self.state.locker.try_lock(&key, lock_ttl).await {
                continue;
            }
            let service = self.clone();
            let locker = self.state.locker.clone();
            tokio::spawn(async move {
                if let Err(error) = service.execute(rule).await {
                    tracing::warn!(%error, "scheduled gc failed");
                }
                locker.unlock(&key).await;
            });
        }
        Ok(())
    }
}

/// Compute the next trigger for a cron expression after `after_ms`.
pub fn next_trigger(expression: &str, after_ms: i64) -> Option<i64> {
    let schedule = Schedule::from_str(expression).ok()?;
    let after = DateTime::<Utc>::from_timestamp_millis(after_ms)?;
    schedule
        .after(&after)
        .next()
        .map(|datetime| datetime.timestamp_millis())
}

/// Storage key for a blob, shared with the distribution layer.
pub fn blob_storage_path(digest: &str) -> String {
    let hex = digest.strip_prefix("sha256:").unwrap_or(digest);
    format!("blobs/sha256/{hex}")
}

#[cfg(test)]
mod tests {
    use super::*;
    use bytes::Bytes;
    use sigma_core::model::{UserRole, Visibility};
    use sigma_dal::repo::NewNamespace;
    use sigma_infra::InMemoryLocker;
    use sigma_storage::FilesystemStorage;

    async fn service() -> (GcService, Db, Arc<dyn Storage>, tempfile::TempDir) {
        let pool = sqlx::sqlite::SqlitePoolOptions::new()
            .max_connections(1)
            .connect("sqlite::memory:")
            .await
            .unwrap();
        let db = Db::from_pool(pool);
        db.migrate().await.unwrap();
        let dir = tempfile::tempdir().unwrap();
        let storage: Arc<dyn Storage> = Arc::new(FilesystemStorage::new(dir.path()).unwrap());
        let state = Arc::new(DaemonState::new(
            Arc::new(Config::default()),
            db.clone(),
            storage.clone(),
            Arc::new(InMemoryLocker::new("test")),
        ));
        (GcService::new(state), db, storage, dir)
    }

    #[tokio::test]
    async fn runs_blob_gc_and_records_results() {
        let (service, db, storage, _dir) = service().await;
        let namespaces = NamespaceRepository::new(db.clone());
        let namespace = namespaces
            .create(NewNamespace {
                name: "library".into(),
                description: None,
                visibility: Visibility::Public,
                size_limit: 0,
                repository_limit: 0,
                tag_limit: 0,
            })
            .await
            .unwrap();
        let blobs = BlobRepository::new(db.clone());
        let digest = "sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc";
        let _blob = blobs
            .upsert(digest, 5, "application/octet-stream", 1)
            .await
            .unwrap();
        storage
            .put(&blob_storage_path(digest), Bytes::from_static(b"hello"))
            .await
            .unwrap();
        tokio::time::sleep(Duration::from_millis(2)).await;

        let rule = service
            .update_rule(
                GcRuleType::Blob,
                Some(&namespace.id),
                0,
                false,
                None,
                RetentionRuleType::Day,
                0,
                None,
            )
            .await
            .unwrap();
        let runner = service.execute(rule).await.unwrap();
        assert_eq!(runner.status, TaskStatus::Success);
        assert_eq!(runner.success_count, 1);
        assert!(blobs.by_digest(digest).await.unwrap().is_none());
        let records = service
            .list_records(&runner.id, &Pagination::default())
            .await
            .unwrap();
        assert_eq!(records.total, 1);
    }

    #[tokio::test]
    async fn trigger_requires_a_rule() {
        let (service, db, _storage, _dir) = service().await;
        let user = sigma_dal::repo::UserRepository::new(db.clone())
            .create("u", None, None, UserRole::User, false)
            .await
            .unwrap();
        let _ = user;
        let error = service
            .trigger(GcRuleType::Blob, Some("missing"))
            .await
            .unwrap_err();
        assert!(matches!(error, DaemonError::NotFound(_)));
    }

    #[test]
    fn computes_next_trigger() {
        let next = next_trigger("0 0 * * * *", 0).unwrap();
        assert!(next > 0);
        assert!(next_trigger("not a cron", 0).is_none());
    }
}
