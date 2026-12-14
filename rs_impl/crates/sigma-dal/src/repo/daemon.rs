//! Daemon GC rules, runs and per-resource records.

use sigma_core::model::{
    DaemonGcLatestRunner, DaemonGcRecord, DaemonGcRule, DaemonGcRunner, GcRecordStatus, GcRuleType,
    Paged, Pagination, RetentionRuleType, TaskStatus,
};
use sigma_core::utils::{now_millis, uuid_v7};
use sqlx::FromRow;

use crate::{DalResult, Db};

#[derive(FromRow)]
struct RuleRow {
    id: String,
    #[sqlx(rename = "type")]
    kind: String,
    namespace_id: Option<String>,
    is_running: i64,
    retention_day: i64,
    cron_enabled: i64,
    cron_rule: Option<String>,
    cron_next_trigger: Option<i64>,
    retention_rule_type: Option<String>,
    retention_rule_amount: Option<i64>,
    retention_pattern: Option<String>,
    created_at: i64,
    updated_at: i64,
    runner_id: Option<String>,
    runner_status: Option<String>,
    runner_started_at: Option<i64>,
    runner_ended_at: Option<i64>,
    runner_success_count: Option<i64>,
    runner_failed_count: Option<i64>,
    runner_created_at: Option<i64>,
}

impl RuleRow {
    fn split(self) -> (DaemonGcRule, Option<DaemonGcLatestRunner>) {
        let latest = match (
            self.runner_id.clone(),
            self.runner_status.clone(),
            self.runner_created_at,
        ) {
            (Some(id), Some(status), Some(created_at)) => Some(DaemonGcLatestRunner {
                id,
                status: status.parse().unwrap_or(TaskStatus::Pending),
                started_at: self.runner_started_at,
                ended_at: self.runner_ended_at,
                success_count: self.runner_success_count.unwrap_or(0),
                failed_count: self.runner_failed_count.unwrap_or(0),
                created_at,
            }),
            _ => None,
        };
        let rule = DaemonGcRule {
            id: self.id,
            namespace_id: self.namespace_id,
            kind: self.kind.parse().unwrap_or(GcRuleType::Blob),
            is_running: self.is_running != 0,
            retention_day: self.retention_day,
            cron_enabled: self.cron_enabled != 0,
            cron_rule: self.cron_rule,
            cron_next_trigger: self.cron_next_trigger,
            retention_rule_type: self
                .retention_rule_type
                .as_deref()
                .map(|value| match value {
                    "Quantity" => RetentionRuleType::Quantity,
                    _ => RetentionRuleType::Day,
                })
                .unwrap_or_default(),
            retention_rule_amount: self.retention_rule_amount.unwrap_or(0),
            retention_pattern: self.retention_pattern,
            created_at: self.created_at,
            updated_at: self.updated_at,
        };
        (rule, latest)
    }
}

const RULE_SELECT: &str = r#"
SELECT r.id, r."type", r.namespace_id, r.is_running, r.retention_day, r.cron_enabled,
       r.cron_rule, r.cron_next_trigger, r.retention_rule_type, r.retention_rule_amount,
       r.retention_pattern, r.created_at, r.updated_at,
       rr.id AS runner_id, rr.status AS runner_status, rr.started_at AS runner_started_at,
       rr.ended_at AS runner_ended_at, rr.success_count AS runner_success_count,
       rr.failed_count AS runner_failed_count, rr.created_at AS runner_created_at
FROM daemon_gc_rules r
LEFT JOIN daemon_gc_runners rr ON rr.id = (
    SELECT id FROM daemon_gc_runners
    WHERE rule_id = r.id AND deleted_at = 0
    ORDER BY created_at DESC LIMIT 1
)
WHERE r.deleted_at = 0
"#;

/// Values written when creating or updating a GC rule.
#[derive(Debug, Clone)]
pub struct NewGcRule {
    pub kind: GcRuleType,
    /// `None` means the global scope.
    pub namespace_id: Option<String>,
    pub retention_day: i64,
    pub cron_enabled: bool,
    pub cron_rule: Option<String>,
    pub cron_next_trigger: Option<i64>,
    pub retention_rule_type: RetentionRuleType,
    pub retention_rule_amount: i64,
    pub retention_pattern: Option<String>,
}

/// Daemon GC persistence.
#[derive(Clone)]
pub struct DaemonRepository {
    db: Db,
}

impl DaemonRepository {
    pub fn new(db: Db) -> Self {
        Self { db }
    }

    /// List rules with their latest run, scoped to a namespace or globally.
    pub async fn list_rules(
        &self,
        namespace_id: Option<&str>,
    ) -> DalResult<Vec<(DaemonGcRule, Option<DaemonGcLatestRunner>)>> {
        let sql = match namespace_id {
            Some(_) => format!("{RULE_SELECT} AND r.namespace_id = ? ORDER BY r.created_at DESC"),
            None => format!("{RULE_SELECT} AND r.namespace_id IS NULL ORDER BY r.created_at DESC"),
        };
        let mut query = sqlx::query_as::<_, RuleRow>(&sql);
        if let Some(namespace_id) = namespace_id {
            query = query.bind(namespace_id);
        }
        let rows = query.fetch_all(self.db.pool()).await?;
        Ok(rows.into_iter().map(RuleRow::split).collect())
    }

    pub async fn get_rule(
        &self,
        kind: GcRuleType,
        namespace_id: Option<&str>,
    ) -> DalResult<Option<DaemonGcRule>> {
        let rules = self.list_rules(namespace_id).await?;
        Ok(rules
            .into_iter()
            .find(|(rule, _)| rule.kind == kind)
            .map(|(rule, _)| rule))
    }

    pub async fn get_rule_by_id(&self, id: &str) -> DalResult<Option<DaemonGcRule>> {
        let sql = format!("{RULE_SELECT} AND r.id = ?");
        let row = sqlx::query_as::<_, RuleRow>(&sql)
            .bind(id)
            .fetch_optional(self.db.pool())
            .await?;
        Ok(row.map(|row| row.split().0))
    }

    pub async fn set_next_trigger(&self, rule_id: &str, next: Option<i64>) -> DalResult<()> {
        sqlx::query(
            "UPDATE daemon_gc_rules SET cron_next_trigger = ?, updated_at = ? WHERE id = ? AND deleted_at = 0",
        )
        .bind(next)
        .bind(now_millis())
        .bind(rule_id)
        .execute(self.db.pool())
        .await?;
        Ok(())
    }

    pub async fn upsert_rule(&self, new: NewGcRule) -> DalResult<DaemonGcRule> {
        let now = now_millis();
        if let Some(existing) = self.get_rule(new.kind, new.namespace_id.as_deref()).await? {
            sqlx::query(
                "UPDATE daemon_gc_rules SET retention_day = ?, cron_enabled = ?, cron_rule = ?, cron_next_trigger = ?, retention_rule_type = ?, retention_rule_amount = ?, retention_pattern = ?, updated_at = ? WHERE id = ? AND deleted_at = 0",
            )
            .bind(new.retention_day)
            .bind(crate::flag(new.cron_enabled))
            .bind(&new.cron_rule)
            .bind(new.cron_next_trigger)
            .bind(new.retention_rule_type.as_str())
            .bind(new.retention_rule_amount)
            .bind(&new.retention_pattern)
            .bind(now)
            .bind(&existing.id)
            .execute(self.db.pool())
            .await?;
            return Ok(DaemonGcRule {
                retention_day: new.retention_day,
                cron_enabled: new.cron_enabled,
                cron_rule: new.cron_rule,
                cron_next_trigger: new.cron_next_trigger,
                retention_rule_type: new.retention_rule_type,
                retention_rule_amount: new.retention_rule_amount,
                retention_pattern: new.retention_pattern,
                updated_at: now,
                ..existing
            });
        }
        let rule = DaemonGcRule {
            id: uuid_v7(),
            namespace_id: new.namespace_id,
            kind: new.kind,
            is_running: false,
            retention_day: new.retention_day,
            cron_enabled: new.cron_enabled,
            cron_rule: new.cron_rule,
            cron_next_trigger: new.cron_next_trigger,
            retention_rule_type: new.retention_rule_type,
            retention_rule_amount: new.retention_rule_amount,
            retention_pattern: new.retention_pattern,
            created_at: now,
            updated_at: now,
        };
        sqlx::query(
            "INSERT INTO daemon_gc_rules (id, \"type\", namespace_id, is_running, retention_day, cron_enabled, cron_rule, cron_next_trigger, retention_rule_type, retention_rule_amount, retention_pattern, created_at, updated_at, deleted_at)
             VALUES (?, ?, ?, 0, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0)",
        )
        .bind(&rule.id)
        .bind(rule.kind.as_str())
        .bind(&rule.namespace_id)
        .bind(rule.retention_day)
        .bind(crate::flag(rule.cron_enabled))
        .bind(&rule.cron_rule)
        .bind(rule.cron_next_trigger)
        .bind(rule.retention_rule_type.as_str())
        .bind(rule.retention_rule_amount)
        .bind(&rule.retention_pattern)
        .bind(rule.created_at)
        .bind(rule.updated_at)
        .execute(self.db.pool())
        .await?;
        Ok(rule)
    }

    pub async fn set_running(&self, rule_id: &str, running: bool) -> DalResult<()> {
        sqlx::query(
            "UPDATE daemon_gc_rules SET is_running = ?, updated_at = ? WHERE id = ? AND deleted_at = 0",
        )
        .bind(crate::flag(running))
        .bind(now_millis())
        .bind(rule_id)
        .execute(self.db.pool())
        .await?;
        Ok(())
    }

    pub async fn due_rules(&self, now: i64) -> DalResult<Vec<DaemonGcRule>> {
        let sql = format!(
            "{RULE_SELECT} AND r.cron_enabled = 1 AND r.is_running = 0 AND (r.cron_next_trigger IS NULL OR r.cron_next_trigger <= ?) ORDER BY r.cron_next_trigger ASC"
        );
        let rows = sqlx::query_as::<_, RuleRow>(&sql)
            .bind(now)
            .fetch_all(self.db.pool())
            .await?;
        Ok(rows.into_iter().map(|row| row.split().0).collect())
    }

    pub async fn create_runner(
        &self,
        rule_id: &str,
        status: TaskStatus,
        message: Option<&str>,
    ) -> DalResult<DaemonGcRunner> {
        let now = now_millis();
        let runner = DaemonGcRunner {
            id: uuid_v7(),
            rule_id: rule_id.to_string(),
            status,
            message: message.map(ToString::to_string),
            started_at: None,
            ended_at: None,
            duration: None,
            success_count: 0,
            failed_count: 0,
            created_at: now,
            updated_at: now,
        };
        sqlx::query(
            "INSERT INTO daemon_gc_runners (id, rule_id, message, status, operate_type, started_at, ended_at, duration, success_count, failed_count, created_at, updated_at, deleted_at)
             VALUES (?, ?, ?, ?, 'Automatic', NULL, NULL, NULL, 0, 0, ?, ?, 0)",
        )
        .bind(&runner.id)
        .bind(&runner.rule_id)
        .bind(runner.message.as_ref().map(|message| message.as_bytes().to_vec()))
        .bind(runner.status.as_str())
        .bind(runner.created_at)
        .bind(runner.updated_at)
        .execute(self.db.pool())
        .await?;
        Ok(runner)
    }

    /// Mark a runner as started (Doing).
    pub async fn start_runner(&self, runner_id: &str) -> DalResult<()> {
        let now = now_millis();
        sqlx::query(
            "UPDATE daemon_gc_runners SET status = 'Doing', started_at = ?, updated_at = ? WHERE id = ? AND deleted_at = 0",
        )
        .bind(now)
        .bind(now)
        .bind(runner_id)
        .execute(self.db.pool())
        .await?;
        Ok(())
    }

    pub async fn finish_runner(
        &self,
        runner_id: &str,
        status: TaskStatus,
        message: Option<&str>,
        success_count: i64,
        failed_count: i64,
    ) -> DalResult<()> {
        let now = now_millis();
        let started: Option<(Option<i64>,)> = sqlx::query_as(
            "SELECT started_at FROM daemon_gc_runners WHERE id = ? AND deleted_at = 0",
        )
        .bind(runner_id)
        .fetch_optional(self.db.pool())
        .await?;
        let duration = started
            .and_then(|(started_at,)| started_at)
            .map(|started_at| (now - started_at).max(0));
        sqlx::query(
            "UPDATE daemon_gc_runners SET status = ?, message = ?, ended_at = ?, duration = ?, success_count = ?, failed_count = ?, updated_at = ? WHERE id = ? AND deleted_at = 0",
        )
        .bind(status.as_str())
        .bind(message.map(|message| message.as_bytes().to_vec()))
        .bind(now)
        .bind(duration)
        .bind(success_count)
        .bind(failed_count)
        .bind(now)
        .bind(runner_id)
        .execute(self.db.pool())
        .await?;
        Ok(())
    }

    pub async fn insert_records(
        &self,
        runner_id: &str,
        records: &[(String, GcRecordStatus, Option<String>)],
    ) -> DalResult<()> {
        let mut transaction = self.db.pool().begin().await?;
        let now = now_millis();
        for (resource, status, message) in records {
            sqlx::query(
                "INSERT INTO daemon_gc_records (id, runner_id, resource, status, message, created_at, updated_at, deleted_at) VALUES (?, ?, ?, ?, ?, ?, ?, 0)",
            )
            .bind(uuid_v7())
            .bind(runner_id)
            .bind(resource)
            .bind(status.as_str())
            .bind(message.as_ref().map(|message| message.as_bytes().to_vec()))
            .bind(now)
            .bind(now)
            .execute(&mut *transaction)
            .await?;
        }
        transaction.commit().await?;
        Ok(())
    }

    pub async fn list_runners(
        &self,
        rule_id: &str,
        pagination: &Pagination,
    ) -> DalResult<Paged<DaemonGcRunner>> {
        let total: (i64,) = sqlx::query_as(
            "SELECT COUNT(*) FROM daemon_gc_runners WHERE rule_id = ? AND deleted_at = 0",
        )
        .bind(rule_id)
        .fetch_one(self.db.pool())
        .await?;
        let rows = sqlx::query_as::<_, RunnerRow>(
            "SELECT id, rule_id, message, status, started_at, ended_at, duration, success_count, failed_count, created_at, updated_at
             FROM daemon_gc_runners WHERE rule_id = ? AND deleted_at = 0 ORDER BY created_at DESC LIMIT ? OFFSET ?",
        )
        .bind(rule_id)
        .bind(pagination.limit())
        .bind(pagination.offset())
        .fetch_all(self.db.pool())
        .await?;
        Ok(Paged {
            total: total.0,
            items: rows.into_iter().map(Into::into).collect(),
        })
    }

    pub async fn get_runner(&self, runner_id: &str) -> DalResult<Option<DaemonGcRunner>> {
        let row = sqlx::query_as::<_, RunnerRow>(
            "SELECT id, rule_id, message, status, started_at, ended_at, duration, success_count, failed_count, created_at, updated_at
             FROM daemon_gc_runners WHERE id = ? AND deleted_at = 0",
        )
        .bind(runner_id)
        .fetch_optional(self.db.pool())
        .await?;
        Ok(row.map(Into::into))
    }

    pub async fn list_records(
        &self,
        runner_id: &str,
        pagination: &Pagination,
    ) -> DalResult<Paged<DaemonGcRecord>> {
        let total: (i64,) = sqlx::query_as(
            "SELECT COUNT(*) FROM daemon_gc_records WHERE runner_id = ? AND deleted_at = 0",
        )
        .bind(runner_id)
        .fetch_one(self.db.pool())
        .await?;
        let rows = sqlx::query_as::<_, RecordRow>(
            "SELECT id, runner_id, resource, status, message, created_at, updated_at
             FROM daemon_gc_records WHERE runner_id = ? AND deleted_at = 0 ORDER BY created_at ASC LIMIT ? OFFSET ?",
        )
        .bind(runner_id)
        .bind(pagination.limit())
        .bind(pagination.offset())
        .fetch_all(self.db.pool())
        .await?;
        Ok(Paged {
            total: total.0,
            items: rows.into_iter().map(Into::into).collect(),
        })
    }
}

#[derive(FromRow)]
struct RunnerRow {
    id: String,
    rule_id: String,
    message: Option<Vec<u8>>,
    status: String,
    started_at: Option<i64>,
    ended_at: Option<i64>,
    duration: Option<i64>,
    success_count: Option<i64>,
    failed_count: Option<i64>,
    created_at: i64,
    updated_at: i64,
}

impl From<RunnerRow> for DaemonGcRunner {
    fn from(row: RunnerRow) -> Self {
        DaemonGcRunner {
            id: row.id,
            rule_id: row.rule_id,
            status: row.status.parse().unwrap_or(TaskStatus::Pending),
            message: row
                .message
                .map(|message| String::from_utf8_lossy(&message).to_string()),
            started_at: row.started_at,
            ended_at: row.ended_at,
            duration: row.duration,
            success_count: row.success_count.unwrap_or(0),
            failed_count: row.failed_count.unwrap_or(0),
            created_at: row.created_at,
            updated_at: row.updated_at,
        }
    }
}

#[derive(FromRow)]
struct RecordRow {
    id: String,
    runner_id: String,
    resource: String,
    status: String,
    message: Option<Vec<u8>>,
    created_at: i64,
    updated_at: i64,
}

impl From<RecordRow> for DaemonGcRecord {
    fn from(row: RecordRow) -> Self {
        DaemonGcRecord {
            id: row.id,
            runner_id: row.runner_id,
            resource: row.resource,
            status: match row.status.as_str() {
                "Failed" => GcRecordStatus::Failed,
                _ => GcRecordStatus::Success,
            },
            message: row
                .message
                .map(|message| String::from_utf8_lossy(&message).to_string()),
            created_at: row.created_at,
            updated_at: row.updated_at,
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::repo::test_db;

    #[tokio::test]
    async fn rules_runners_and_records() {
        let db = test_db().await;
        let repo = DaemonRepository::new(db);
        let rule = repo
            .upsert_rule(NewGcRule {
                kind: GcRuleType::Blob,
                namespace_id: Some("ns".into()),
                retention_day: 3,
                cron_enabled: true,
                cron_rule: Some("0 0 * * *".into()),
                cron_next_trigger: Some(1),
                retention_rule_type: RetentionRuleType::Day,
                retention_rule_amount: 0,
                retention_pattern: None,
            })
            .await
            .unwrap();
        assert_eq!(rule.retention_day, 3);
        let rules = repo.list_rules(Some("ns")).await.unwrap();
        assert_eq!(rules.len(), 1);
        assert!(rules[0].1.is_none());

        let runner = repo
            .create_runner(&rule.id, TaskStatus::Pending, None)
            .await
            .unwrap();
        repo.start_runner(&runner.id).await.unwrap();
        repo.insert_records(
            &runner.id,
            &[
                ("blob-1".to_string(), GcRecordStatus::Success, None),
                (
                    "blob-2".to_string(),
                    GcRecordStatus::Failed,
                    Some("locked".to_string()),
                ),
            ],
        )
        .await
        .unwrap();
        repo.finish_runner(&runner.id, TaskStatus::Success, Some("done"), 1, 1)
            .await
            .unwrap();
        let finished = repo.get_runner(&runner.id).await.unwrap().unwrap();
        assert_eq!(finished.status, TaskStatus::Success);
        assert_eq!(finished.success_count, 1);
        assert_eq!(
            repo.list_records(&runner.id, &Pagination::default())
                .await
                .unwrap()
                .total,
            2
        );
        let rules = repo.list_rules(Some("ns")).await.unwrap();
        assert_eq!(rules[0].1.as_ref().unwrap().status, TaskStatus::Success);

        let updated = repo
            .upsert_rule(NewGcRule {
                kind: GcRuleType::Blob,
                namespace_id: Some("ns".into()),
                retention_day: 7,
                cron_enabled: false,
                cron_rule: None,
                cron_next_trigger: None,
                retention_rule_type: RetentionRuleType::Day,
                retention_rule_amount: 0,
                retention_pattern: None,
            })
            .await
            .unwrap();
        assert_eq!(updated.id, rule.id);
        assert_eq!(updated.retention_day, 7);
        assert_eq!(repo.list_rules(Some("ns")).await.unwrap().len(), 1);
    }
}
