//! Namespace, membership and repository metadata persistence.

use sigma_core::model::{Namespace, NamespaceMember, NamespaceRole, Paged, Pagination, Visibility};
use sigma_core::utils::{now_millis, uuid_v7};
use sqlx::{FromRow, QueryBuilder, Sqlite};

use crate::{DalError, DalResult, Db};

/// Detect unique constraint failures across SQLite builds.
pub(crate) fn is_unique_violation(error: &sqlx::Error) -> bool {
    matches!(error, sqlx::Error::Database(db) if db.is_unique_violation())
}

#[derive(FromRow)]
struct NamespaceRow {
    id: String,
    name: String,
    description: Option<String>,
    overview: Option<Vec<u8>>,
    visibility: String,
    size_limit: i64,
    size: i64,
    repository_limit: i64,
    repository_count: i64,
    tag_limit: i64,
    tag_count: i64,
    created_at: i64,
    updated_at: i64,
}

impl From<NamespaceRow> for Namespace {
    fn from(row: NamespaceRow) -> Self {
        Namespace {
            id: row.id,
            name: row.name,
            description: row.description,
            overview: row
                .overview
                .map(|bytes| String::from_utf8_lossy(&bytes).to_string()),
            visibility: row.visibility.parse().unwrap_or(Visibility::Private),
            size_limit: row.size_limit,
            size: row.size,
            repository_limit: row.repository_limit,
            repository_count: row.repository_count,
            tag_limit: row.tag_limit,
            tag_count: row.tag_count,
            created_at: row.created_at,
            updated_at: row.updated_at,
        }
    }
}

const COLUMNS: &str = "id, name, description, overview, visibility, size_limit, size, repository_limit, repository_count, tag_limit, tag_count, created_at, updated_at";

/// Fields accepted when creating a namespace.
#[derive(Debug, Clone)]
pub struct NewNamespace {
    pub name: String,
    pub description: Option<String>,
    pub visibility: Visibility,
    pub size_limit: i64,
    pub repository_limit: i64,
    pub tag_limit: i64,
}

/// Fields accepted when patching a namespace.
#[derive(Debug, Clone, Default)]
pub struct PatchNamespace {
    pub description: Option<String>,
    pub overview: Option<String>,
    pub visibility: Option<Visibility>,
    pub size_limit: Option<i64>,
    pub repository_limit: Option<i64>,
    pub tag_limit: Option<i64>,
}

/// Namespace queries and membership management.
#[derive(Clone)]
pub struct NamespaceRepository {
    db: Db,
}

impl NamespaceRepository {
    pub fn new(db: Db) -> Self {
        Self { db }
    }

    pub async fn create(&self, new: NewNamespace) -> DalResult<Namespace> {
        let now = now_millis();
        let namespace = Namespace {
            id: uuid_v7(),
            name: new.name,
            description: new.description,
            overview: None,
            visibility: new.visibility,
            size_limit: new.size_limit,
            size: 0,
            repository_limit: new.repository_limit,
            repository_count: 0,
            tag_limit: new.tag_limit,
            tag_count: 0,
            created_at: now,
            updated_at: now,
        };
        sqlx::query(
            "INSERT INTO namespaces (id, name, description, overview, visibility, size_limit, size, size_dirty, repository_limit, repository_count, tag_limit, tag_count, created_at, updated_at, deleted_at)
             VALUES (?, ?, ?, NULL, ?, ?, 0, 0, ?, 0, ?, 0, ?, ?, 0)",
        )
        .bind(&namespace.id)
        .bind(&namespace.name)
        .bind(&namespace.description)
        .bind(namespace.visibility.as_str())
        .bind(namespace.size_limit)
        .bind(namespace.repository_limit)
        .bind(namespace.tag_limit)
        .bind(namespace.created_at)
        .bind(namespace.updated_at)
        .execute(self.db.pool())
        .await
        .map_err(|error| {
            if is_unique_violation(&error) {
                DalError::Conflict(format!("namespace {:?} already exists", namespace.name))
            } else {
                error.into()
            }
        })?;
        Ok(namespace)
    }

    pub async fn by_id(&self, id: &str) -> DalResult<Option<Namespace>> {
        let sql = format!("SELECT {COLUMNS} FROM namespaces WHERE id = ? AND deleted_at = 0");
        let row = sqlx::query_as::<_, NamespaceRow>(&sql)
            .bind(id)
            .fetch_optional(self.db.pool())
            .await?;
        Ok(row.map(Into::into))
    }

    pub async fn by_name(&self, name: &str) -> DalResult<Option<Namespace>> {
        let sql = format!("SELECT {COLUMNS} FROM namespaces WHERE name = ? AND deleted_at = 0");
        let row = sqlx::query_as::<_, NamespaceRow>(&sql)
            .bind(name)
            .fetch_optional(self.db.pool())
            .await?;
        Ok(row.map(Into::into))
    }

    pub async fn list(
        &self,
        name: Option<&str>,
        pagination: &Pagination,
    ) -> DalResult<Paged<Namespace>> {
        let pattern = name.map(|name| format!("%{name}%"));
        let total: (i64,) = match &pattern {
            Some(pattern) => {
                sqlx::query_as(
                    "SELECT COUNT(*) FROM namespaces WHERE deleted_at = 0 AND name LIKE ?",
                )
                .bind(pattern)
                .fetch_one(self.db.pool())
                .await?
            }
            None => {
                sqlx::query_as("SELECT COUNT(*) FROM namespaces WHERE deleted_at = 0")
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
            "SELECT {COLUMNS} FROM namespaces WHERE deleted_at = 0 {} ORDER BY {sort} {method} LIMIT ? OFFSET ?",
            if pattern.is_some() {
                "AND name LIKE ?"
            } else {
                ""
            }
        );
        let mut query = sqlx::query_as::<_, NamespaceRow>(&sql);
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

    pub async fn upsert_initialize(
        &self,
        name: &str,
        visibility: Visibility,
    ) -> DalResult<Namespace> {
        if let Some(existing) = self.by_name(name).await? {
            return Ok(existing);
        }
        self.create(NewNamespace {
            name: name.to_string(),
            description: None,
            visibility,
            size_limit: 0,
            repository_limit: 0,
            tag_limit: 0,
        })
        .await
    }

    pub async fn update(&self, id: &str, patch: &PatchNamespace) -> DalResult<()> {
        let mut builder = QueryBuilder::<Sqlite>::new("UPDATE namespaces SET updated_at = ");
        builder.push_bind(now_millis());
        if let Some(description) = &patch.description {
            builder
                .push(", description = ")
                .push_bind(description.clone());
        }
        if let Some(overview) = &patch.overview {
            builder.push(", overview = ").push_bind(overview.clone());
        }
        if let Some(visibility) = patch.visibility {
            builder
                .push(", visibility = ")
                .push_bind(visibility.as_str());
        }
        if let Some(limit) = patch.size_limit {
            builder.push(", size_limit = ").push_bind(limit);
        }
        if let Some(limit) = patch.repository_limit {
            builder.push(", repository_limit = ").push_bind(limit);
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
            "UPDATE namespaces SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at = 0",
        )
        .bind(now)
        .bind(now)
        .bind(id)
        .execute(self.db.pool())
        .await?;
        Ok(())
    }

    /// Adjust denormalized counters. Negative results are clamped to zero.
    pub async fn adjust_counts(
        &self,
        id: &str,
        repository_delta: i64,
        tag_delta: i64,
        size_delta: i64,
    ) -> DalResult<()> {
        sqlx::query(
            "UPDATE namespaces SET repository_count = MAX(0, repository_count + ?), tag_count = MAX(0, tag_count + ?), size = MAX(0, size + ?), updated_at = ? WHERE id = ? AND deleted_at = 0",
        )
        .bind(repository_delta)
        .bind(tag_delta)
        .bind(size_delta)
        .bind(now_millis())
        .bind(id)
        .execute(self.db.pool())
        .await?;
        Ok(())
    }

    pub async fn member_role(
        &self,
        namespace_id: &str,
        user_id: &str,
    ) -> DalResult<Option<NamespaceRole>> {
        let row: Option<(String,)> = sqlx::query_as(
            "SELECT role FROM namespace_members WHERE namespace_id = ? AND user_id = ? AND deleted_at = 0 LIMIT 1",
        )
        .bind(namespace_id)
        .bind(user_id)
        .fetch_optional(self.db.pool())
        .await?;
        Ok(row.and_then(|(role,)| role.parse().ok()))
    }

    pub async fn add_member(
        &self,
        namespace_id: &str,
        user_id: &str,
        role: NamespaceRole,
    ) -> DalResult<()> {
        let now = now_millis();
        // One role per (user, namespace): update in place when a row exists.
        let updated = sqlx::query(
            "UPDATE namespace_members SET role = ?, updated_at = ? WHERE namespace_id = ? AND user_id = ? AND deleted_at = 0",
        )
        .bind(role.as_str())
        .bind(now)
        .bind(namespace_id)
        .bind(user_id)
        .execute(self.db.pool())
        .await?;
        if updated.rows_affected() > 0 {
            return Ok(());
        }
        sqlx::query(
            "INSERT INTO namespace_members (id, user_id, namespace_id, role, created_at, updated_at, deleted_at) VALUES (?, ?, ?, ?, ?, ?, 0)",
        )
        .bind(uuid_v7())
        .bind(user_id)
        .bind(namespace_id)
        .bind(role.as_str())
        .bind(now)
        .bind(now)
        .execute(self.db.pool())
        .await?;
        Ok(())
    }

    pub async fn remove_member(&self, namespace_id: &str, user_id: &str) -> DalResult<()> {
        let now = now_millis();
        sqlx::query(
            "UPDATE namespace_members SET deleted_at = ?, updated_at = ? WHERE namespace_id = ? AND user_id = ? AND deleted_at = 0",
        )
        .bind(now)
        .bind(now)
        .bind(namespace_id)
        .bind(user_id)
        .execute(self.db.pool())
        .await?;
        Ok(())
    }

    pub async fn list_members(
        &self,
        namespace_id: &str,
        pagination: &Pagination,
    ) -> DalResult<Paged<MemberRecord>> {
        let total: (i64,) = sqlx::query_as(
            "SELECT COUNT(*) FROM namespace_members WHERE namespace_id = ? AND deleted_at = 0",
        )
        .bind(namespace_id)
        .fetch_one(self.db.pool())
        .await?;
        let rows = sqlx::query_as::<_, MemberRow>(
            "SELECT m.id, m.user_id, m.namespace_id, m.role, m.created_at, m.updated_at, u.username, u.email
             FROM namespace_members m
             JOIN users u ON u.id = m.user_id AND u.deleted_at = 0
             WHERE m.namespace_id = ? AND m.deleted_at = 0
             ORDER BY m.created_at ASC LIMIT ? OFFSET ?",
        )
        .bind(namespace_id)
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
struct MemberRow {
    id: String,
    user_id: String,
    namespace_id: String,
    role: String,
    created_at: i64,
    updated_at: i64,
    username: String,
    email: Option<String>,
}

/// Membership row joined with the user profile.
#[derive(Debug, Clone)]
pub struct MemberRecord {
    pub member: NamespaceMember,
    pub username: String,
    pub email: Option<String>,
}

impl From<MemberRow> for MemberRecord {
    fn from(row: MemberRow) -> Self {
        MemberRecord {
            member: NamespaceMember {
                id: row.id,
                user_id: row.user_id,
                namespace_id: row.namespace_id,
                role: row.role.parse().unwrap_or(NamespaceRole::Reader),
                created_at: row.created_at,
                updated_at: row.updated_at,
            },
            username: row.username,
            email: row.email,
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::repo::test_db;

    #[tokio::test]
    async fn namespace_lifecycle_and_members() {
        let db = test_db().await;
        let repo = NamespaceRepository::new(db.clone());
        let users = crate::repo::UserRepository::new(db);
        let user = users
            .create(
                "alice",
                None,
                None,
                sigma_core::model::UserRole::User,
                false,
            )
            .await
            .unwrap();
        let namespace = repo
            .create(NewNamespace {
                name: "library".into(),
                description: Some("default".into()),
                visibility: Visibility::Public,
                size_limit: 0,
                repository_limit: 0,
                tag_limit: 0,
            })
            .await
            .unwrap();
        assert_eq!(
            repo.by_name("library").await.unwrap().unwrap().id,
            namespace.id
        );
        repo.update(
            &namespace.id,
            &PatchNamespace {
                description: Some("changed".into()),
                ..Default::default()
            },
        )
        .await
        .unwrap();
        assert_eq!(
            repo.by_id(&namespace.id)
                .await
                .unwrap()
                .unwrap()
                .description
                .as_deref(),
            Some("changed")
        );
        repo.add_member(&namespace.id, &user.id, NamespaceRole::Admin)
            .await
            .unwrap();
        assert_eq!(
            repo.member_role(&namespace.id, &user.id).await.unwrap(),
            Some(NamespaceRole::Admin)
        );
        assert_eq!(
            repo.list_members(&namespace.id, &Pagination::default())
                .await
                .unwrap()
                .total,
            1
        );
        repo.adjust_counts(&namespace.id, 2, 3, 100).await.unwrap();
        let updated = repo.by_id(&namespace.id).await.unwrap().unwrap();
        assert_eq!(updated.repository_count, 2);
        assert_eq!(updated.tag_count, 3);
        assert_eq!(updated.size, 100);
        repo.soft_delete(&namespace.id).await.unwrap();
        assert!(repo.by_id(&namespace.id).await.unwrap().is_none());
    }
}
