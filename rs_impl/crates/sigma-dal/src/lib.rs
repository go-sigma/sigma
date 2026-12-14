//! Data access layer.
//!
//! One SQLite pool backs every repository implementation; the schema mirrors
//! the Go migration so an existing sigma database can be read and written by
//! both implementations. Repository methods return domain models, never raw
//! rows, and map database failures to [`DalError`].

use std::path::{Path, PathBuf};
use std::time::Duration;

use sigma_config::Config;
use sqlx::sqlite::{SqliteConnectOptions, SqliteJournalMode, SqlitePool, SqlitePoolOptions};

pub mod repo;

/// SQLite stores booleans as integers.
pub(crate) fn flag(value: bool) -> i64 {
    if value { 1 } else { 0 }
}

/// Data access failures.
#[derive(Debug, thiserror::Error)]
pub enum DalError {
    #[error("not found: {0}")]
    NotFound(String),
    #[error("conflict: {0}")]
    Conflict(String),
    #[error(transparent)]
    Database(#[from] sqlx::Error),
}

pub type DalResult<T> = Result<T, DalError>;

impl DalError {
    pub fn not_found(what: impl Into<String>) -> Self {
        DalError::NotFound(what.into())
    }

    pub fn conflict(what: impl Into<String>) -> Self {
        DalError::Conflict(what.into())
    }
}

/// Embedded initial schema. The file is idempotent, so running it on an
/// existing database is safe.
pub const SCHEMA: &str = include_str!("../../../migrations/0001_initialize.sql");

/// Connection bundle shared by all repositories.
#[derive(Clone)]
pub struct Db {
    pool: SqlitePool,
    path: PathBuf,
}

impl Db {
    /// Open (and create when missing) the configured SQLite database.
    pub async fn connect(config: &Config) -> anyhow::Result<Self> {
        let path = config.database_path();
        if let Some(parent) = path.parent()
            && !parent.as_os_str().is_empty()
        {
            std::fs::create_dir_all(parent)?;
        }
        let options = SqliteConnectOptions::new()
            .filename(&path)
            .create_if_missing(true)
            .journal_mode(SqliteJournalMode::Wal)
            .busy_timeout(Duration::from_secs(10))
            .foreign_keys(false);
        let pool = SqlitePoolOptions::new()
            .max_connections(config.database.max_open_conns.max(1))
            .acquire_timeout(Duration::from_secs(30))
            .connect_with(options)
            .await?;
        Ok(Self { pool, path })
    }

    /// Build a database handle from an existing pool (used by tests).
    pub fn from_pool(pool: SqlitePool) -> Self {
        Self {
            pool,
            path: PathBuf::new(),
        }
    }

    /// Apply the embedded schema.
    pub async fn migrate(&self) -> anyhow::Result<()> {
        sqlx::raw_sql(SCHEMA).execute(&self.pool).await?;
        Ok(())
    }

    pub fn pool(&self) -> &SqlitePool {
        &self.pool
    }

    pub fn path(&self) -> &Path {
        &self.path
    }

    pub async fn ping(&self) -> anyhow::Result<()> {
        sqlx::query("SELECT 1").execute(&self.pool).await?;
        Ok(())
    }

    pub async fn close(&self) {
        self.pool.close().await;
    }
}
