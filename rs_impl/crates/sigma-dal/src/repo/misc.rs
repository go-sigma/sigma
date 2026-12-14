//! Settings and audit log persistence.

use sigma_core::model::AuditLog;
use sigma_core::utils::{now_millis, uuid_v7};

use crate::{DalResult, Db};

/// Key/value settings.
#[derive(Clone)]
pub struct SettingRepository {
    db: Db,
}

impl SettingRepository {
    pub fn new(db: Db) -> Self {
        Self { db }
    }

    pub async fn get(&self, key: &str) -> DalResult<Option<String>> {
        let row: Option<(Option<Vec<u8>>,)> =
            sqlx::query_as("SELECT val FROM settings WHERE key = ? AND deleted_at = 0")
                .bind(key)
                .fetch_optional(self.db.pool())
                .await?;
        Ok(row
            .and_then(|(value,)| value)
            .map(|bytes| String::from_utf8_lossy(&bytes).to_string()))
    }

    pub async fn set(&self, key: &str, value: &str) -> DalResult<()> {
        let now = now_millis();
        sqlx::query(
            "INSERT INTO settings (id, key, val, created_at, updated_at, deleted_at) VALUES (?, ?, ?, ?, ?, 0)
             ON CONFLICT(key) DO UPDATE SET val = excluded.val, updated_at = excluded.updated_at",
        )
        .bind(uuid_v7())
        .bind(key)
        .bind(value.as_bytes().to_vec())
        .bind(now)
        .bind(now)
        .execute(self.db.pool())
        .await?;
        Ok(())
    }

    /// Read a setting, inserting `default` when it is missing.
    pub async fn get_or_insert(&self, key: &str, default: &str) -> DalResult<String> {
        if let Some(value) = self.get(key).await? {
            return Ok(value);
        }
        self.set(key, default).await?;
        Ok(default.to_string())
    }
}

/// Audit log writes.
#[derive(Clone)]
pub struct AuditRepository {
    db: Db,
}

impl AuditRepository {
    pub fn new(db: Db) -> Self {
        Self { db }
    }

    pub async fn insert(&self, log: &AuditLog) -> DalResult<()> {
        sqlx::query(
            "INSERT INTO audits (id, user_id, username, user_role, namespace_id, method, path, route, query, status_code, client_ip, user_agent, latency_ms, created_at, updated_at, deleted_at)
             VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0)",
        )
        .bind(&log.id)
        .bind(&log.user_id)
        .bind(&log.username)
        .bind(&log.user_role)
        .bind(&log.namespace_id)
        .bind(&log.method)
        .bind(&log.path)
        .bind(&log.route)
        .bind(&log.query)
        .bind(log.status_code)
        .bind(&log.client_ip)
        .bind(&log.user_agent)
        .bind(log.latency_ms)
        .bind(log.created_at)
        .bind(log.updated_at)
        .execute(self.db.pool())
        .await?;
        Ok(())
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::repo::test_db;

    #[tokio::test]
    async fn settings_are_upserted() {
        let db = test_db().await;
        let repo = SettingRepository::new(db);
        assert_eq!(repo.get("missing").await.unwrap(), None);
        repo.set("k", "v1").await.unwrap();
        assert_eq!(repo.get("k").await.unwrap().as_deref(), Some("v1"));
        repo.set("k", "v2").await.unwrap();
        assert_eq!(repo.get("k").await.unwrap().as_deref(), Some("v2"));
        assert_eq!(repo.get_or_insert("k", "default").await.unwrap(), "v2");
        assert_eq!(
            repo.get_or_insert("new", "default").await.unwrap(),
            "default"
        );
    }
}
