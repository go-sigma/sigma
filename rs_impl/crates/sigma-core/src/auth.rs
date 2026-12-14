//! Password hashing and JWT issuing/verification.

use std::time::Duration;

use argon2::Argon2;
use argon2::password_hash::{PasswordHash, PasswordHasher, PasswordVerifier, SaltString};
use jsonwebtoken::{Algorithm, DecodingKey, EncodingKey, Header, Validation, decode, encode};
use rand_core::OsRng;
use serde::{Deserialize, Serialize};

use crate::model::User;

/// Authentication failures.
#[derive(Debug, thiserror::Error)]
pub enum AuthError {
    #[error("hash password: {0}")]
    Hash(String),
    #[error("invalid credentials")]
    InvalidCredentials,
    #[error("token expired")]
    Expired,
    #[error("invalid token: {0}")]
    InvalidToken(String),
    #[error(transparent)]
    Jwt(#[from] jsonwebtoken::errors::Error),
}

/// Issued access/refresh token pair.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct TokenPair {
    pub token: String,
    pub refresh_token: String,
    pub expires_in: i64,
}

/// Token claims. This is an internal contract: tokens are never accepted from
/// third parties, so the signature algorithm is an implementation detail.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Claims {
    pub sub: String,
    pub username: String,
    pub role: String,
    pub typ: String,
    pub iat: i64,
    pub exp: i64,
    pub jti: String,
}

/// Hash a plaintext password with Argon2id.
pub fn hash_password(plain: &str) -> Result<String, AuthError> {
    let salt = SaltString::generate(&mut OsRng);
    Argon2::default()
        .hash_password(plain.as_bytes(), &salt)
        .map(|hash| hash.to_string())
        .map_err(|error| AuthError::Hash(error.to_string()))
}

/// Verify a plaintext password against a stored hash.
pub fn verify_password(plain: &str, hash: &str) -> bool {
    let Ok(parsed) = PasswordHash::new(hash) else {
        return false;
    };
    Argon2::default()
        .verify_password(plain.as_bytes(), &parsed)
        .is_ok()
}

/// Stateless token manager (HS256).
pub struct TokenManager {
    secret: Vec<u8>,
    ttl: Duration,
    refresh_ttl: Duration,
}

impl TokenManager {
    pub fn new(secret: impl Into<Vec<u8>>, ttl: Duration, refresh_ttl: Duration) -> Self {
        Self {
            secret: secret.into(),
            ttl,
            refresh_ttl,
        }
    }

    /// Generate a random signing secret. Two UUIDv7 values provide 256 bits of
    /// randomness and stay time ordered, which keeps them easy to audit.
    pub fn random_secret() -> Vec<u8> {
        let mut secret = Vec::with_capacity(32);
        secret.extend_from_slice(uuid::Uuid::now_v7().as_bytes());
        secret.extend_from_slice(uuid::Uuid::now_v7().as_bytes());
        secret
    }

    pub fn issue(&self, user: &User) -> Result<TokenPair, AuthError> {
        let access = self.issue_one(user, "access", self.ttl)?;
        let refresh = self.issue_one(user, "refresh", self.refresh_ttl)?;
        Ok(TokenPair {
            token: access,
            refresh_token: refresh,
            expires_in: self.ttl.as_secs() as i64,
        })
    }

    fn issue_one(&self, user: &User, kind: &str, ttl: Duration) -> Result<String, AuthError> {
        let now = chrono::Utc::now().timestamp();
        let claims = Claims {
            sub: user.id.clone(),
            username: user.username.clone(),
            role: user.role.as_str().to_string(),
            typ: kind.to_string(),
            iat: now,
            exp: now + ttl.as_secs() as i64,
            jti: uuid::Uuid::now_v7().to_string(),
        };
        encode(
            &Header::new(Algorithm::HS256),
            &claims,
            &EncodingKey::from_secret(&self.secret),
        )
        .map_err(AuthError::from)
    }

    pub fn verify_access(&self, token: &str) -> Result<Claims, AuthError> {
        self.verify(token, "access")
    }

    pub fn verify_refresh(&self, token: &str) -> Result<Claims, AuthError> {
        self.verify(token, "refresh")
    }

    fn verify(&self, token: &str, expected: &str) -> Result<Claims, AuthError> {
        let mut validation = Validation::new(Algorithm::HS256);
        validation.validate_exp = true;
        validation.leeway = 0;
        let data = decode::<Claims>(token, &DecodingKey::from_secret(&self.secret), &validation)
            .map_err(|error| match error.kind() {
                jsonwebtoken::errors::ErrorKind::ExpiredSignature => AuthError::Expired,
                _ => AuthError::InvalidToken(error.to_string()),
            })?;
        if data.claims.typ != expected {
            return Err(AuthError::InvalidToken(format!(
                "expected a {expected} token"
            )));
        }
        Ok(data.claims)
    }
}

/// Password policy shared by signup, reset and login validation.
pub fn validate_password(password: &str) -> Result<(), String> {
    let length = password.chars().count();
    if !(5..=20).contains(&length) {
        return Err("password must be between 5 and 20 characters".to_string());
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::model::{UserRole, UserStatus};

    fn user() -> User {
        User {
            id: uuid::Uuid::now_v7().to_string(),
            username: "sigma".to_string(),
            password: None,
            email: Some("sigma@sigma.io".to_string()),
            password_change_required: false,
            last_login: 0,
            status: UserStatus::Active,
            role: UserRole::Admin,
            namespace_limit: 0,
            namespace_count: 0,
            created_at: 0,
            updated_at: 0,
        }
    }

    #[test]
    fn hashes_and_verifies_passwords() {
        let hash = hash_password("Admin@123").unwrap();
        assert!(verify_password("Admin@123", &hash));
        assert!(!verify_password("wrong", &hash));
    }

    #[test]
    fn issues_and_verifies_tokens() {
        let manager = TokenManager::new(
            TokenManager::random_secret(),
            Duration::from_secs(60),
            Duration::from_secs(600),
        );
        let pair = manager.issue(&user()).unwrap();
        let claims = manager.verify_access(&pair.token).unwrap();
        assert_eq!(claims.username, "sigma");
        assert_eq!(claims.typ, "access");
        assert!(manager.verify_access(&pair.refresh_token).is_err());
    }
}
