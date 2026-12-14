//! Registry data: repositories, tags, artifacts and blobs.

use sigma_core::model::{
    Artifact, ArtifactType, Blob, Paged, Pagination, Repository, Tag, Visibility,
};
use sigma_core::utils::{now_millis, uuid_v7};
use sqlx::{FromRow, QueryBuilder, Sqlite};

use crate::repo::namespace::is_unique_violation;
use crate::{DalError, DalResult, Db};

#[derive(FromRow)]
struct RepositoryRow {
    id: String,
    namespace_id: String,
    name: String,
    description: Option<String>,
    overview: Option<Vec<u8>>,
    size_limit: i64,
    size: i64,
    tag_limit: i64,
    tag_count: i64,
    created_at: i64,
    updated_at: i64,
}

impl From<RepositoryRow> for Repository {
    fn from(row: RepositoryRow) -> Self {
        Repository {
            id: row.id,
            namespace_id: row.namespace_id,
            name: row.name,
            description: row.description,
            overview: row
                .overview
                .map(|bytes| String::from_utf8_lossy(&bytes).to_string()),
            // Repositories inherit their namespace visibility. The API layer
            // fills the effective value.
            visibility: Visibility::Private,
            size_limit: row.size_limit,
            size: row.size,
            tag_limit: row.tag_limit,
            tag_count: row.tag_count,
            created_at: row.created_at,
            updated_at: row.updated_at,
        }
    }
}

const REPOSITORY_COLUMNS: &str = "id, namespace_id, name, description, overview, size_limit, size, tag_limit, tag_count, created_at, updated_at";

/// Fields accepted when patching a repository.
#[derive(Debug, Clone, Default)]
pub struct PatchRepository {
    pub description: Option<String>,
    pub overview: Option<String>,
    pub size_limit: Option<i64>,
    pub tag_limit: Option<i64>,
}

/// Repository metadata queries.
#[derive(Clone)]
pub struct RepositoryRepository {
    db: Db,
}

impl RepositoryRepository {
    pub fn new(db: Db) -> Self {
        Self { db }
    }

    pub async fn create(
        &self,
        namespace_id: &str,
        name: &str,
        description: Option<&str>,
        size_limit: i64,
        tag_limit: i64,
    ) -> DalResult<Repository> {
        let now = now_millis();
        let repository = Repository {
            id: uuid_v7(),
            namespace_id: namespace_id.to_string(),
            name: name.to_string(),
            description: description.map(ToString::to_string),
            overview: None,
            visibility: Visibility::Private,
            size_limit,
            size: 0,
            tag_limit,
            tag_count: 0,
            created_at: now,
            updated_at: now,
        };
        sqlx::query(
            "INSERT INTO repositories (id, namespace_id, name, description, overview, size_limit, size, size_dirty, tag_limit, tag_count, created_at, updated_at, deleted_at)
             VALUES (?, ?, ?, ?, NULL, ?, 0, 0, ?, 0, ?, ?, 0)",
        )
        .bind(&repository.id)
        .bind(&repository.namespace_id)
        .bind(&repository.name)
        .bind(&repository.description)
        .bind(repository.size_limit)
        .bind(repository.tag_limit)
        .bind(repository.created_at)
        .bind(repository.updated_at)
        .execute(self.db.pool())
        .await
        .map_err(|error| {
            if is_unique_violation(&error) {
                DalError::Conflict(format!("repository {name:?} already exists"))
            } else {
                error.into()
            }
        })?;
        Ok(repository)
    }

    pub async fn by_id(&self, id: &str) -> DalResult<Option<Repository>> {
        let sql = format!(
            "SELECT {REPOSITORY_COLUMNS} FROM repositories WHERE id = ? AND deleted_at = 0"
        );
        let row = sqlx::query_as::<_, RepositoryRow>(&sql)
            .bind(id)
            .fetch_optional(self.db.pool())
            .await?;
        Ok(row.map(Into::into))
    }

    pub async fn by_name(&self, namespace_id: &str, name: &str) -> DalResult<Option<Repository>> {
        let sql = format!(
            "SELECT {REPOSITORY_COLUMNS} FROM repositories WHERE namespace_id = ? AND name = ? AND deleted_at = 0"
        );
        let row = sqlx::query_as::<_, RepositoryRow>(&sql)
            .bind(namespace_id)
            .bind(name)
            .fetch_optional(self.db.pool())
            .await?;
        Ok(row.map(Into::into))
    }

    /// Find or create a repository during a push.
    pub async fn ensure(&self, namespace_id: &str, name: &str) -> DalResult<Repository> {
        if let Some(repository) = self.by_name(namespace_id, name).await? {
            return Ok(repository);
        }
        self.create(namespace_id, name, None, 0, 0).await
    }

    pub async fn list(
        &self,
        namespace_id: &str,
        name: Option<&str>,
        pagination: &Pagination,
    ) -> DalResult<Paged<Repository>> {
        let pattern = name.map(|name| format!("%{name}%"));
        let total: (i64,) = match &pattern {
            Some(pattern) => {
                sqlx::query_as(
                    "SELECT COUNT(*) FROM repositories WHERE namespace_id = ? AND deleted_at = 0 AND name LIKE ?",
                )
                .bind(namespace_id)
                .bind(pattern)
                .fetch_one(self.db.pool())
                .await?
            }
            None => {
                sqlx::query_as(
                    "SELECT COUNT(*) FROM repositories WHERE namespace_id = ? AND deleted_at = 0",
                )
                .bind(namespace_id)
                .fetch_one(self.db.pool())
                .await?
            }
        };
        let sort = match pagination.sort.as_deref() {
            Some("name") => "name",
            Some("updated_at") => "updated_at",
            _ => "created_at",
        };
        let method = pagination.method.unwrap_or_default().as_sql();
        let sql = format!(
            "SELECT {REPOSITORY_COLUMNS} FROM repositories WHERE namespace_id = ? AND deleted_at = 0 {} ORDER BY {sort} {method} LIMIT ? OFFSET ?",
            if pattern.is_some() {
                "AND name LIKE ?"
            } else {
                ""
            }
        );
        let mut query = sqlx::query_as::<_, RepositoryRow>(&sql).bind(namespace_id);
        if let Some(pattern) = &pattern {
            query = query.bind(pattern);
        }
        let rows = query
            .bind(pagination.limit())
            .bind(pagination.offset())
            .fetch_all(self.db.pool())
            .await?;
        Ok(Paged {
            total: total.0,
            items: rows.into_iter().map(Into::into).collect(),
        })
    }

    pub async fn update(&self, id: &str, patch: &PatchRepository) -> DalResult<()> {
        let mut builder = QueryBuilder::<Sqlite>::new("UPDATE repositories SET updated_at = ");
        builder.push_bind(now_millis());
        if let Some(description) = &patch.description {
            builder
                .push(", description = ")
                .push_bind(description.clone());
        }
        if let Some(overview) = &patch.overview {
            builder.push(", overview = ").push_bind(overview.clone());
        }
        if let Some(limit) = patch.size_limit {
            builder.push(", size_limit = ").push_bind(limit);
        }
        if let Some(limit) = patch.tag_limit {
            builder.push(", tag_limit = ").push_bind(limit);
        }
        builder
            .push(" WHERE id = ")
            .push_bind(id.to_string())
            .push(" AND deleted_at = 0");
        builder.build().execute(self.db.pool()).await?;
        Ok(())
    }

    pub async fn soft_delete(&self, id: &str) -> DalResult<()> {
        let now = now_millis();
        sqlx::query(
            "UPDATE repositories SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at = 0",
        )
        .bind(now)
        .bind(now)
        .bind(id)
        .execute(self.db.pool())
        .await?;
        Ok(())
    }

    pub async fn adjust_counts(&self, id: &str, tag_delta: i64, size_delta: i64) -> DalResult<()> {
        sqlx::query(
            "UPDATE repositories SET tag_count = MAX(0, tag_count + ?), size = MAX(0, size + ?), updated_at = ? WHERE id = ? AND deleted_at = 0",
        )
        .bind(tag_delta)
        .bind(size_delta)
        .bind(now_millis())
        .bind(id)
        .execute(self.db.pool())
        .await?;
        Ok(())
    }

    /// List repositories across every namespace (used by `GET /v2/_catalog`).
    pub async fn list_all(&self, pagination: &Pagination) -> DalResult<Paged<Repository>> {
        let total: (i64,) =
            sqlx::query_as("SELECT COUNT(*) FROM repositories WHERE deleted_at = 0")
                .fetch_one(self.db.pool())
                .await?;
        let sql = format!(
            "SELECT {REPOSITORY_COLUMNS} FROM repositories WHERE deleted_at = 0 ORDER BY name ASC LIMIT ? OFFSET ?"
        );
        let rows = sqlx::query_as::<_, RepositoryRow>(&sql)
            .bind(pagination.limit())
            .bind(pagination.offset())
            .fetch_all(self.db.pool())
            .await?;
        Ok(Paged {
            total: total.0,
            items: rows.into_iter().map(Into::into).collect(),
        })
    }

    /// Repositories that have no live tags and have not been touched since
    /// `before`.
    pub async fn gc_candidates(&self, before: i64, limit: i64) -> DalResult<Vec<Repository>> {
        let sql = format!(
            "SELECT {REPOSITORY_COLUMNS} FROM repositories r
             WHERE r.deleted_at = 0 AND r.updated_at < ?
               AND NOT EXISTS (SELECT 1 FROM tags t WHERE t.repository_id = r.id AND t.deleted_at = 0)
             LIMIT ?"
        );
        let rows = sqlx::query_as::<_, RepositoryRow>(&sql)
            .bind(before)
            .bind(limit)
            .fetch_all(self.db.pool())
            .await?;
        Ok(rows.into_iter().map(Into::into).collect())
    }
}

#[derive(FromRow)]
struct TagRow {
    id: String,
    repository_id: String,
    artifact_id: String,
    name: String,
    pushed_at: i64,
    last_pull: Option<i64>,
    pull_times: i64,
    created_at: i64,
    updated_at: i64,
}

impl From<TagRow> for Tag {
    fn from(row: TagRow) -> Self {
        Tag {
            id: row.id,
            repository_id: row.repository_id,
            artifact_id: row.artifact_id,
            name: row.name,
            pushed_at: row.pushed_at,
            last_pull: row.last_pull,
            pull_times: row.pull_times,
            created_at: row.created_at,
            updated_at: row.updated_at,
        }
    }
}

const TAG_COLUMNS: &str = "id, repository_id, artifact_id, name, pushed_at, last_pull, pull_times, created_at, updated_at";

/// Tag queries.
#[derive(Clone)]
pub struct TagRepository {
    db: Db,
}

impl TagRepository {
    pub fn new(db: Db) -> Self {
        Self { db }
    }

    /// Create or retarget a tag.
    pub async fn upsert(
        &self,
        repository_id: &str,
        artifact_id: &str,
        name: &str,
        pushed_at: i64,
    ) -> DalResult<Tag> {
        let now = now_millis();
        if let Some(existing) = self.by_name(repository_id, name).await? {
            sqlx::query(
                "UPDATE tags SET artifact_id = ?, pushed_at = ?, updated_at = ? WHERE id = ? AND deleted_at = 0",
            )
            .bind(artifact_id)
            .bind(pushed_at)
            .bind(now)
            .bind(&existing.id)
            .execute(self.db.pool())
            .await?;
            let mut tag = existing;
            tag.artifact_id = artifact_id.to_string();
            tag.pushed_at = pushed_at;
            tag.updated_at = now;
            return Ok(tag);
        }
        let tag = Tag {
            id: uuid_v7(),
            repository_id: repository_id.to_string(),
            artifact_id: artifact_id.to_string(),
            name: name.to_string(),
            pushed_at,
            last_pull: None,
            pull_times: 0,
            created_at: now,
            updated_at: now,
        };
        sqlx::query(
            "INSERT INTO tags (id, repository_id, artifact_id, name, pushed_at, last_pull, pull_times, created_at, updated_at, deleted_at)
             VALUES (?, ?, ?, ?, ?, NULL, 0, ?, ?, 0)",
        )
        .bind(&tag.id)
        .bind(&tag.repository_id)
        .bind(&tag.artifact_id)
        .bind(&tag.name)
        .bind(tag.pushed_at)
        .bind(tag.created_at)
        .bind(tag.updated_at)
        .execute(self.db.pool())
        .await?;
        Ok(tag)
    }

    pub async fn by_name(&self, repository_id: &str, name: &str) -> DalResult<Option<Tag>> {
        let sql = format!(
            "SELECT {TAG_COLUMNS} FROM tags WHERE repository_id = ? AND name = ? AND deleted_at = 0"
        );
        let row = sqlx::query_as::<_, TagRow>(&sql)
            .bind(repository_id)
            .bind(name)
            .fetch_optional(self.db.pool())
            .await?;
        Ok(row.map(Into::into))
    }

    pub async fn by_id(&self, id: &str) -> DalResult<Option<Tag>> {
        let sql = format!("SELECT {TAG_COLUMNS} FROM tags WHERE id = ? AND deleted_at = 0");
        let row = sqlx::query_as::<_, TagRow>(&sql)
            .bind(id)
            .fetch_optional(self.db.pool())
            .await?;
        Ok(row.map(Into::into))
    }

    pub async fn list(
        &self,
        repository_id: &str,
        pagination: &Pagination,
    ) -> DalResult<Paged<Tag>> {
        let total: (i64,) =
            sqlx::query_as("SELECT COUNT(*) FROM tags WHERE repository_id = ? AND deleted_at = 0")
                .bind(repository_id)
                .fetch_one(self.db.pool())
                .await?;
        let sort = match pagination.sort.as_deref() {
            Some("name") => "name",
            Some("updated_at") => "updated_at",
            _ => "created_at",
        };
        let method = pagination.method.unwrap_or_default().as_sql();
        let sql = format!(
            "SELECT {TAG_COLUMNS} FROM tags WHERE repository_id = ? AND deleted_at = 0 ORDER BY {sort} {method} LIMIT ? OFFSET ?"
        );
        let rows = sqlx::query_as::<_, TagRow>(&sql)
            .bind(repository_id)
            .bind(pagination.limit())
            .bind(pagination.offset())
            .fetch_all(self.db.pool())
            .await?;
        Ok(Paged {
            total: total.0,
            items: rows.into_iter().map(Into::into).collect(),
        })
    }

    pub async fn by_artifact(&self, artifact_id: &str) -> DalResult<Vec<Tag>> {
        let sql = format!(
            "SELECT {TAG_COLUMNS} FROM tags WHERE artifact_id = ? AND deleted_at = 0 ORDER BY name ASC"
        );
        let rows = sqlx::query_as::<_, TagRow>(&sql)
            .bind(artifact_id)
            .fetch_all(self.db.pool())
            .await?;
        Ok(rows.into_iter().map(Into::into).collect())
    }

    pub async fn soft_delete(&self, id: &str) -> DalResult<()> {
        let now = now_millis();
        sqlx::query(
            "UPDATE tags SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at = 0",
        )
        .bind(now)
        .bind(now)
        .bind(id)
        .execute(self.db.pool())
        .await?;
        Ok(())
    }

    pub async fn gc_candidates(&self, before: i64, limit: i64) -> DalResult<Vec<Tag>> {
        let sql = format!(
            "SELECT {TAG_COLUMNS} FROM tags WHERE deleted_at = 0 AND pushed_at < ? ORDER BY pushed_at ASC LIMIT ?"
        );
        let rows = sqlx::query_as::<_, TagRow>(&sql)
            .bind(before)
            .bind(limit)
            .fetch_all(self.db.pool())
            .await?;
        Ok(rows.into_iter().map(Into::into).collect())
    }
}

#[derive(FromRow)]
struct ArtifactRow {
    id: String,
    namespace_id: String,
    repository_id: String,
    digest: String,
    size: i64,
    blobs_size: i64,
    content_type: String,
    #[sqlx(rename = "type")]
    kind: String,
    pushed_at: i64,
    last_pull: Option<i64>,
    referrer_id: Option<String>,
    referrer_digest: Option<String>,
    pull_times: i64,
    created_at: i64,
    updated_at: i64,
}

impl From<ArtifactRow> for Artifact {
    fn from(row: ArtifactRow) -> Self {
        Artifact {
            id: row.id,
            namespace_id: row.namespace_id,
            repository_id: row.repository_id,
            digest: row.digest,
            size: row.size,
            blobs_size: row.blobs_size,
            content_type: row.content_type,
            kind: match row.kind.as_str() {
                "Image" => ArtifactType::Image,
                "Chart" => ArtifactType::Chart,
                "Cnab" => ArtifactType::Cnab,
                "Wasm" => ArtifactType::Wasm,
                _ => ArtifactType::Unknown,
            },
            pushed_at: row.pushed_at,
            last_pull: row.last_pull,
            referrer_id: row.referrer_id,
            referrer_digest: row.referrer_digest,
            pull_times: row.pull_times,
            created_at: row.created_at,
            updated_at: row.updated_at,
        }
    }
}

const ARTIFACT_COLUMNS: &str = "id, namespace_id, repository_id, digest, size, blobs_size, content_type, \"type\", pushed_at, last_pull, referrer_id, referrer_digest, pull_times, created_at, updated_at";

/// Artifact (manifest) queries.
#[derive(Clone)]
pub struct ArtifactRepository {
    db: Db,
}

impl ArtifactRepository {
    pub fn new(db: Db) -> Self {
        Self { db }
    }

    pub async fn upsert_manifest(
        &self,
        namespace_id: &str,
        repository_id: &str,
        digest: &str,
        content_type: &str,
        size: i64,
        blobs_size: i64,
    ) -> DalResult<Artifact> {
        let now = now_millis();
        if let Some(mut existing) = self.by_digest(repository_id, digest).await? {
            sqlx::query(
                "UPDATE artifacts SET content_type = ?, size = ?, blobs_size = ?, updated_at = ? WHERE id = ? AND deleted_at = 0",
            )
            .bind(content_type)
            .bind(size)
            .bind(blobs_size)
            .bind(now)
            .bind(&existing.id)
            .execute(self.db.pool())
            .await?;
            existing.content_type = content_type.to_string();
            existing.size = size;
            existing.blobs_size = blobs_size;
            existing.updated_at = now;
            return Ok(existing);
        }
        let artifact = Artifact {
            id: uuid_v7(),
            namespace_id: namespace_id.to_string(),
            repository_id: repository_id.to_string(),
            digest: digest.to_string(),
            size,
            blobs_size,
            content_type: content_type.to_string(),
            kind: ArtifactType::Image,
            pushed_at: now,
            last_pull: None,
            referrer_id: None,
            referrer_digest: None,
            pull_times: 0,
            created_at: now,
            updated_at: now,
        };
        sqlx::query(
            "INSERT INTO artifacts (id, namespace_id, repository_id, digest, size, blobs_size, content_type, config_raw, config_media_type, \"type\", pushed_at, last_pull, referrer_id, referrer_digest, pull_times, created_at, updated_at, deleted_at)
             VALUES (?, ?, ?, ?, ?, ?, ?, NULL, NULL, ?, ?, NULL, NULL, NULL, 0, ?, ?, 0)",
        )
        .bind(&artifact.id)
        .bind(&artifact.namespace_id)
        .bind(&artifact.repository_id)
        .bind(&artifact.digest)
        .bind(artifact.size)
        .bind(artifact.blobs_size)
        .bind(&artifact.content_type)
        .bind(artifact.kind.as_str())
        .bind(artifact.pushed_at)
        .bind(artifact.created_at)
        .bind(artifact.updated_at)
        .execute(self.db.pool())
        .await?;
        Ok(artifact)
    }

    pub async fn by_digest(
        &self,
        repository_id: &str,
        digest: &str,
    ) -> DalResult<Option<Artifact>> {
        let sql = format!(
            "SELECT {ARTIFACT_COLUMNS} FROM artifacts WHERE repository_id = ? AND digest = ? AND deleted_at = 0"
        );
        let row = sqlx::query_as::<_, ArtifactRow>(&sql)
            .bind(repository_id)
            .bind(digest)
            .fetch_optional(self.db.pool())
            .await?;
        Ok(row.map(Into::into))
    }

    pub async fn by_id(&self, id: &str) -> DalResult<Option<Artifact>> {
        let sql =
            format!("SELECT {ARTIFACT_COLUMNS} FROM artifacts WHERE id = ? AND deleted_at = 0");
        let row = sqlx::query_as::<_, ArtifactRow>(&sql)
            .bind(id)
            .fetch_optional(self.db.pool())
            .await?;
        Ok(row.map(Into::into))
    }

    pub async fn list_by_repository(
        &self,
        repository_id: &str,
        pagination: &Pagination,
    ) -> DalResult<Paged<Artifact>> {
        let total: (i64,) = sqlx::query_as(
            "SELECT COUNT(*) FROM artifacts WHERE repository_id = ? AND deleted_at = 0",
        )
        .bind(repository_id)
        .fetch_one(self.db.pool())
        .await?;
        let sql = format!(
            "SELECT {ARTIFACT_COLUMNS} FROM artifacts WHERE repository_id = ? AND deleted_at = 0 ORDER BY created_at DESC LIMIT ? OFFSET ?"
        );
        let rows = sqlx::query_as::<_, ArtifactRow>(&sql)
            .bind(repository_id)
            .bind(pagination.limit())
            .bind(pagination.offset())
            .fetch_all(self.db.pool())
            .await?;
        Ok(Paged {
            total: total.0,
            items: rows.into_iter().map(Into::into).collect(),
        })
    }

    /// Link a referrer artifact to its subject digest.
    pub async fn set_referrer(
        &self,
        artifact_id: &str,
        subject_id: Option<&str>,
        subject_digest: &str,
    ) -> DalResult<()> {
        sqlx::query(
            "UPDATE artifacts SET referrer_id = ?, referrer_digest = ?, updated_at = ? WHERE id = ? AND deleted_at = 0",
        )
        .bind(subject_id)
        .bind(subject_digest)
        .bind(now_millis())
        .bind(artifact_id)
        .execute(self.db.pool())
        .await?;
        Ok(())
    }

    pub async fn referrers(
        &self,
        repository_id: &str,
        subject_digest: &str,
    ) -> DalResult<Vec<Artifact>> {
        let sql = format!(
            "SELECT {ARTIFACT_COLUMNS} FROM artifacts WHERE repository_id = ? AND referrer_digest = ? AND deleted_at = 0 ORDER BY created_at DESC"
        );
        let rows = sqlx::query_as::<_, ArtifactRow>(&sql)
            .bind(repository_id)
            .bind(subject_digest)
            .fetch_all(self.db.pool())
            .await?;
        Ok(rows.into_iter().map(Into::into).collect())
    }

    pub async fn link_blob(&self, artifact_id: &str, blob_id: &str) -> DalResult<()> {
        sqlx::query("INSERT OR IGNORE INTO artifact_blobs (artifact_id, blob_id) VALUES (?, ?)")
            .bind(artifact_id)
            .bind(blob_id)
            .execute(self.db.pool())
            .await?;
        Ok(())
    }

    pub async fn soft_delete(&self, id: &str) -> DalResult<()> {
        let now = now_millis();
        sqlx::query(
            "UPDATE artifacts SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at = 0",
        )
        .bind(now)
        .bind(now)
        .bind(id)
        .execute(self.db.pool())
        .await?;
        Ok(())
    }

    /// Artifacts with no live tag, not a referrer, untouched since `before`.
    pub async fn gc_candidates(&self, before: i64, limit: i64) -> DalResult<Vec<Artifact>> {
        let sql = format!(
            "SELECT {ARTIFACT_COLUMNS} FROM artifacts a
             WHERE a.deleted_at = 0 AND a.referrer_digest IS NULL AND a.updated_at < ?
               AND (a.last_pull IS NULL OR a.last_pull < ?)
               AND NOT EXISTS (SELECT 1 FROM tags t WHERE t.artifact_id = a.id AND t.deleted_at = 0)
             ORDER BY a.updated_at ASC LIMIT ?"
        );
        let rows = sqlx::query_as::<_, ArtifactRow>(&sql)
            .bind(before)
            .bind(before)
            .bind(limit)
            .fetch_all(self.db.pool())
            .await?;
        Ok(rows.into_iter().map(Into::into).collect())
    }
}

#[derive(FromRow)]
struct BlobRow {
    id: String,
    digest: String,
    size: i64,
    content_type: String,
    pushed_at: i64,
    last_pull: Option<i64>,
    pull_times: i64,
    created_at: i64,
    updated_at: i64,
}

impl From<BlobRow> for Blob {
    fn from(row: BlobRow) -> Self {
        Blob {
            id: row.id,
            digest: row.digest,
            size: row.size,
            content_type: row.content_type,
            pushed_at: row.pushed_at,
            last_pull: row.last_pull,
            pull_times: row.pull_times,
            created_at: row.created_at,
            updated_at: row.updated_at,
        }
    }
}

const BLOB_COLUMNS: &str =
    "id, digest, size, content_type, pushed_at, last_pull, pull_times, created_at, updated_at";

/// Blob metadata queries.
#[derive(Clone)]
pub struct BlobRepository {
    db: Db,
}

impl BlobRepository {
    pub fn new(db: Db) -> Self {
        Self { db }
    }

    pub async fn upsert(
        &self,
        digest: &str,
        size: i64,
        content_type: &str,
        pushed_at: i64,
    ) -> DalResult<Blob> {
        if let Some(mut existing) = self.by_digest(digest).await? {
            sqlx::query(
                "UPDATE blobs SET pushed_at = ?, updated_at = ? WHERE id = ? AND deleted_at = 0",
            )
            .bind(pushed_at)
            .bind(now_millis())
            .bind(&existing.id)
            .execute(self.db.pool())
            .await?;
            existing.pushed_at = pushed_at;
            return Ok(existing);
        }
        let now = now_millis();
        let blob = Blob {
            id: uuid_v7(),
            digest: digest.to_string(),
            size,
            content_type: content_type.to_string(),
            pushed_at,
            last_pull: None,
            pull_times: 0,
            created_at: now,
            updated_at: now,
        };
        sqlx::query(
            "INSERT INTO blobs (id, digest, size, content_type, pushed_at, last_pull, pull_times, created_at, updated_at, deleted_at)
             VALUES (?, ?, ?, ?, ?, NULL, 0, ?, ?, 0)",
        )
        .bind(&blob.id)
        .bind(&blob.digest)
        .bind(blob.size)
        .bind(&blob.content_type)
        .bind(blob.pushed_at)
        .bind(blob.created_at)
        .bind(blob.updated_at)
        .execute(self.db.pool())
        .await?;
        Ok(blob)
    }

    pub async fn by_digest(&self, digest: &str) -> DalResult<Option<Blob>> {
        let sql = format!("SELECT {BLOB_COLUMNS} FROM blobs WHERE digest = ? AND deleted_at = 0");
        let row = sqlx::query_as::<_, BlobRow>(&sql)
            .bind(digest)
            .fetch_optional(self.db.pool())
            .await?;
        Ok(row.map(Into::into))
    }

    pub async fn by_id(&self, id: &str) -> DalResult<Option<Blob>> {
        let sql = format!("SELECT {BLOB_COLUMNS} FROM blobs WHERE id = ? AND deleted_at = 0");
        let row = sqlx::query_as::<_, BlobRow>(&sql)
            .bind(id)
            .fetch_optional(self.db.pool())
            .await?;
        Ok(row.map(Into::into))
    }

    pub async fn touch_pull(&self, id: &str) -> DalResult<()> {
        let now = now_millis();
        sqlx::query(
            "UPDATE blobs SET last_pull = ?, pull_times = pull_times + 1 WHERE id = ? AND deleted_at = 0",
        )
        .bind(now)
        .bind(id)
        .execute(self.db.pool())
        .await?;
        Ok(())
    }

    pub async fn soft_delete(&self, id: &str) -> DalResult<()> {
        let now = now_millis();
        sqlx::query(
            "UPDATE blobs SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at = 0",
        )
        .bind(now)
        .bind(now)
        .bind(id)
        .execute(self.db.pool())
        .await?;
        Ok(())
    }

    /// Unreferenced blobs untouched since `before`.
    pub async fn gc_candidates(&self, before: i64, limit: i64) -> DalResult<Vec<Blob>> {
        let sql = format!(
            "SELECT {BLOB_COLUMNS} FROM blobs b
             WHERE b.deleted_at = 0 AND b.updated_at < ?
               AND NOT EXISTS (
                 SELECT 1 FROM artifact_blobs ab
                 JOIN artifacts a ON a.id = ab.artifact_id AND a.deleted_at = 0
                 WHERE ab.blob_id = b.id
               )
             ORDER BY b.updated_at ASC LIMIT ?"
        );
        let rows = sqlx::query_as::<_, BlobRow>(&sql)
            .bind(before)
            .bind(limit)
            .fetch_all(self.db.pool())
            .await?;
        Ok(rows.into_iter().map(Into::into).collect())
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::repo::test_db;

    #[tokio::test]
    async fn registry_lifecycle() {
        let db = test_db().await;
        let namespaces = crate::repo::NamespaceRepository::new(db.clone());
        let namespace = namespaces
            .create(crate::repo::namespace::NewNamespace {
                name: "library".into(),
                description: None,
                visibility: Visibility::Public,
                size_limit: 0,
                repository_limit: 0,
                tag_limit: 0,
            })
            .await
            .unwrap();
        let repositories = RepositoryRepository::new(db.clone());
        let repository = repositories
            .create(&namespace.id, "busybox", None, 0, 0)
            .await
            .unwrap();
        assert_eq!(
            repositories
                .by_name(&namespace.id, "busybox")
                .await
                .unwrap()
                .unwrap()
                .id,
            repository.id
        );

        let artifacts = ArtifactRepository::new(db.clone());
        let digest = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa";
        let artifact = artifacts
            .upsert_manifest(
                &namespace.id,
                &repository.id,
                digest,
                "application/vnd.oci.image.manifest.v1+json",
                42,
                0,
            )
            .await
            .unwrap();
        assert!(
            artifacts
                .by_digest(&repository.id, digest)
                .await
                .unwrap()
                .is_some()
        );

        let tags = TagRepository::new(db.clone());
        tags.upsert(&repository.id, &artifact.id, "latest", 1)
            .await
            .unwrap();
        assert_eq!(
            tags.list(&repository.id, &Pagination::default())
                .await
                .unwrap()
                .total,
            1
        );

        let blobs = BlobRepository::new(db);
        let blob_digest = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb";
        let blob = blobs
            .upsert(blob_digest, 10, "application/octet-stream", 1)
            .await
            .unwrap();
        artifacts.link_blob(&artifact.id, &blob.id).await.unwrap();
        assert!(blobs.gc_candidates(i64::MAX, 10).await.unwrap().is_empty());
    }
}
