//! Repository implementations grouped by domain.

mod daemon;
mod misc;
mod namespace;
mod registry;
mod user;

pub use daemon::{DaemonRepository, NewGcRule};
pub use misc::{AuditRepository, SettingRepository};
pub use namespace::{MemberRecord, NamespaceRepository, NewNamespace, PatchNamespace};
pub use registry::{
    ArtifactRepository, BlobRepository, PatchRepository, RepositoryRepository, TagRepository,
};
pub use user::UserRepository;

#[cfg(test)]
pub(crate) async fn test_db() -> crate::Db {
    use sqlx::sqlite::SqlitePoolOptions;

    let pool = SqlitePoolOptions::new()
        .max_connections(1)
        .connect("sqlite::memory:")
        .await
        .expect("open in-memory sqlite");
    let db = crate::Db::from_pool(pool);
    db.migrate().await.expect("apply schema");
    db
}
