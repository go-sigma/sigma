//! User persistence.

use sigma_core::error::{ApiError, Result};
use sigma_core::model::{Paged, Pagination, User, UserRole, UserStatus};
use sigma_core::utils::{now_millis, uuid_v7};
use sqlx::FromRow;

use crate::repo::namespace::is_unique_violation;
use crate::{DalResult, Db};

#[derive(FromRow)]
struct UserRow {
    id: String,
    username: String,
    password: Option<String>,
    email: Option<String>,
    last_login: i64,
    namespace_limit: i64,
    namespace_count: i64,
    status: String,
    role: String,
    password_change_required: i64,
    created_at: i64,
    updated_at: i64,
}

impl From<UserRow> for User {
    fn from(row: UserRow) -> Self {
        User {
            id: row.id,
            username: row.username,
            password: row.password,
            email: row.email,
            password_change_required: row.password_change_required != 0,
            last_login: row.last_login,
            status: match row.status.as_str() {
                "Inactive" => UserStatus::Inactive,
                _ => UserStatus::Active,
            },
            role: row.role.parse().unwrap_or(UserRole::User),
            namespace_limit: row.namespace_limit,
            namespace_count: row.namespace_count,
            created_at: row.created_at,
            updated_at: row.updated_at,
        }
    }
}

const COLUMNS: &str = "id, username, password, email, last_login, namespace_limit, namespace_count, status, role, password_change_required, created_at, updated_at";

/// User queries.
#[derive(Clone)]
pub struct UserRepository {
    db: Db,
}

impl UserRepository {
    pub fn new(db: Db) -> Self {
        Self { db }
    }

    pub async fn by_id(&self, id: &str) -> DalResult<Option<User>> {
        let sql = format!("SELECT {COLUMNS} FROM users WHERE id = ? AND deleted_at = 0");
        let row = sqlx::query_as::<_, UserRow>(&sql)
            .bind(id)
            .fetch_optional(self.db.pool())
            .await?;
        Ok(row.map(Into::into))
    }

    pub async fn by_username(&self, username: &str) -> DalResult<Option<User>> {
        let sql = format!("SELECT {COLUMNS} FROM users WHERE username = ? AND deleted_at = 0");
        let row = sqlx::query_as::<_, UserRow>(&sql)
            .bind(username)
            .fetch_optional(self.db.pool())
            .await?;
        Ok(row.map(Into::into))
    }

    pub async fn count(&self) -> DalResult<i64> {
        let (count,): (i64,) = sqlx::query_as("SELECT COUNT(*) FROM users WHERE deleted_at = 0")
            .fetch_one(self.db.pool())
            .await?;
        Ok(count)
    }

    pub async fn create(
        &self,
        username: &str,
        password_hash: Option<&str>,
        email: Option<&str>,
        role: UserRole,
        password_change_required: bool,
    ) -> DalResult<User> {
        let now = now_millis();
        let user = User {
            id: uuid_v7(),
            username: username.to_string(),
            password: password_hash.map(ToString::to_string),
            email: email.map(ToString::to_string),
            password_change_required,
            last_login: 0,
            status: UserStatus::Active,
            role,
            namespace_limit: 0,
            namespace_count: 0,
            created_at: now,
            updated_at: now,
        };
        sqlx::query(
            "INSERT INTO users (id, username, password, email, last_login, namespace_limit, namespace_count, status, role, password_change_required, created_at, updated_at, deleted_at)
             VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0)",
        )
        .bind(&user.id)
        .bind(&user.username)
        .bind(&user.password)
        .bind(&user.email)
        .bind(user.last_login)
        .bind(user.namespace_limit)
        .bind(user.namespace_count)
        .bind(user.status.as_str())
        .bind(user.role.as_str())
        .bind(crate::flag(user.password_change_required))
        .bind(user.created_at)
        .bind(user.updated_at)
        .execute(self.db.pool())
        .await
        .map_err(|error| {
            if is_unique_violation(&error) {
                crate::DalError::Conflict("user already exists".to_string())
            } else {
                error.into()
            }
        })?;
        Ok(user)
    }

    pub async fn update_profile(
        &self,
        id: &str,
        username: Option<&str>,
        email: Option<&str>,
    ) -> DalResult<()> {
        sqlx::query(
            "UPDATE users SET username = COALESCE(?, username), email = COALESCE(?, email), updated_at = ? WHERE id = ? AND deleted_at = 0",
        )
        .bind(username)
        .bind(email)
        .bind(now_millis())
        .bind(id)
        .execute(self.db.pool())
        .await
        .map_err(|error| {
            if is_unique_violation(&error) {
                crate::DalError::Conflict("username already exists".to_string())
            } else {
                error.into()
            }
        })?;
        Ok(())
    }

    pub async fn update_password(&self, id: &str, password_hash: &str) -> DalResult<()> {
        let now = now_millis();
        sqlx::query(
            "UPDATE users SET password = ?, password_change_required = 0, updated_at = ? WHERE id = ? AND deleted_at = 0",
        )
        .bind(password_hash)
        .bind(now)
        .bind(id)
        .execute(self.db.pool())
        .await?;
        Ok(())
    }

    pub async fn touch_login(&self, id: &str) -> DalResult<()> {
        let now = now_millis();
        sqlx::query(
            "UPDATE users SET last_login = ?, updated_at = ? WHERE id = ? AND deleted_at = 0",
        )
        .bind(now)
        .bind(now)
        .bind(id)
        .execute(self.db.pool())
        .await?;
        Ok(())
    }

    pub async fn list(&self, pagination: &Pagination) -> DalResult<Paged<User>> {
        let total = self.count().await?;
        let sql = format!(
            "SELECT {COLUMNS} FROM users WHERE deleted_at = 0 ORDER BY created_at DESC LIMIT ? OFFSET ?"
        );
        let rows = sqlx::query_as::<_, UserRow>(&sql)
            .bind(pagination.limit())
            .bind(pagination.offset())
            .fetch_all(self.db.pool())
            .await?;
        Ok(Paged {
            total,
            items: rows.into_iter().map(Into::into).collect(),
        })
    }

    /// Ensure the configured initial admin exists. Returns the plaintext
    /// bootstrap password when a user was created.
    pub async fn ensure_admin(
        &self,
        username: &str,
        password: &str,
        email: &str,
    ) -> Result<(User, Option<String>)> {
        if let Some(existing) = self.by_username(username).await.map_err(map_dal)? {
            return Ok((existing, None));
        }
        let generated = password.trim().is_empty();
        let plaintext = if generated {
            format!("Sigma@{}", &uuid_v7()[..8])
        } else {
            password.to_string()
        };
        let hash = sigma_core::auth::hash_password(&plaintext).map_err(ApiError::internal)?;
        let user = self
            .create(
                username,
                Some(&hash),
                Some(email),
                UserRole::Admin,
                generated,
            )
            .await
            .map_err(map_dal)?;
        Ok((user, generated.then_some(plaintext)))
    }
}

fn map_dal(error: crate::DalError) -> ApiError {
    match error {
        crate::DalError::Conflict(message) => {
            ApiError::conflict(sigma_core::error::codes::USER_EXISTS, message)
        }
        other => ApiError::internal(other),
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::repo::test_db;

    #[tokio::test]
    async fn creates_and_finds_users() {
        let db = test_db().await;
        let repo = UserRepository::new(db);
        let hash = sigma_core::auth::hash_password("secret").unwrap();
        let user = repo
            .create(
                "sigma",
                Some(&hash),
                Some("sigma@sigma.io"),
                UserRole::Admin,
                false,
            )
            .await
            .unwrap();
        assert_eq!(
            repo.by_username("sigma").await.unwrap().unwrap().id,
            user.id
        );
        assert_eq!(
            repo.by_id(&user.id).await.unwrap().unwrap().username,
            "sigma"
        );
        assert_eq!(repo.count().await.unwrap(), 1);
        assert!(
            repo.create("sigma", Some(&hash), None, UserRole::User, false)
                .await
                .is_err()
        );
    }
}
