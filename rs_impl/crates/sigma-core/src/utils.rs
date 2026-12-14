//! Small shared utilities: UUIDv7, millisecond timestamps, digests and name
//! validation.

use sha2::{Digest, Sha256};

/// Current time in Unix milliseconds. Every timestamp in sigma uses the same
/// unit so databases remain interchangeable with the Go implementation.
pub fn now_millis() -> i64 {
    chrono::Utc::now().timestamp_millis()
}

/// Format a millisecond timestamp as `2006-01-02 15:04:05` (UTC).
pub fn format_timestamp(millis: i64) -> String {
    let Some(datetime) = chrono::DateTime::<chrono::Utc>::from_timestamp_millis(millis) else {
        return String::new();
    };
    datetime.format("%Y-%m-%d %H:%M:%S").to_string()
}

/// Generate a time-ordered UUIDv7 string.
pub fn uuid_v7() -> String {
    uuid::Uuid::now_v7().to_string()
}

/// SHA-256 digest in the OCI `sha256:<hex>` form.
pub fn sha256_digest(data: &[u8]) -> String {
    let digest = Sha256::digest(data);
    format!("sha256:{}", hex::encode(digest))
}

/// Validate the digest form `algorithm:hex`.
pub fn validate_digest(digest: &str) -> Result<(), String> {
    let Some((algorithm, encoded)) = digest.split_once(':') else {
        return Err("digest must look like sha256:<hex>".to_string());
    };
    if algorithm != "sha256" {
        return Err(format!("unsupported digest algorithm {algorithm:?}"));
    }
    if encoded.len() != 64 || !encoded.chars().all(|c| c.is_ascii_hexdigit()) {
        return Err("digest payload must be 64 hex characters".to_string());
    }
    Ok(())
}

/// Validate a namespace name.
pub fn validate_namespace(name: &str) -> Result<(), String> {
    let length = name.chars().count();
    if !(2..=20).contains(&length) {
        return Err("namespace name must be between 2 and 20 characters".to_string());
    }
    if !name
        .chars()
        .all(|c| c.is_ascii_alphanumeric() || c == '-' || c == '_')
    {
        return Err("namespace name may only contain letters, digits, '-' and '_'".to_string());
    }
    Ok(())
}

/// Validate a repository name (OCI relaxed grammar).
pub fn validate_repository(name: &str) -> Result<(), String> {
    if name.is_empty() || name.len() > 128 {
        return Err("repository name must be between 1 and 128 characters".to_string());
    }
    if !name
        .chars()
        .all(|c| c.is_ascii_lowercase() || c.is_ascii_digit() || matches!(c, '.' | '-' | '_' | '/'))
    {
        return Err(
            "repository name may only contain lowercase letters, digits, '.', '-', '_' and '/'"
                .to_string(),
        );
    }
    if name.starts_with('/') || name.ends_with('/') || name.contains("//") {
        return Err("repository name components must not be empty".to_string());
    }
    if name
        .split('/')
        .any(|component| component == "." || component == "..")
    {
        return Err("repository name must not contain '.' or '..' components".to_string());
    }
    Ok(())
}

/// Validate a username.
pub fn validate_username(name: &str) -> Result<(), String> {
    let length = name.chars().count();
    if !(2..=20).contains(&length) {
        return Err("username must be between 2 and 20 characters".to_string());
    }
    if !name
        .chars()
        .all(|c| c.is_ascii_alphanumeric() || c == '-' || c == '_')
    {
        return Err("username may only contain letters, digits, '-' and '_'".to_string());
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn uuid_v7_is_time_ordered() {
        let first = uuid::Uuid::parse_str(&uuid_v7()).unwrap();
        let second = uuid::Uuid::parse_str(&uuid_v7()).unwrap();
        assert!(first <= second);
    }

    #[test]
    fn digest_roundtrip() {
        let digest = sha256_digest(b"hello");
        assert!(digest.starts_with("sha256:"));
        assert!(validate_digest(&digest).is_ok());
        assert!(validate_digest("md5:abc").is_err());
    }

    #[test]
    fn validates_names() {
        assert!(validate_namespace("library").is_ok());
        assert!(validate_namespace("a").is_err());
        assert!(validate_repository("library/busybox").is_ok());
        assert!(validate_repository("../escape").is_err());
        assert!(validate_username("sigma").is_ok());
    }

    #[test]
    fn formats_timestamps() {
        assert_eq!(format_timestamp(0), "1970-01-01 00:00:00");
        assert_eq!(format_timestamp(i64::MAX), "");
    }
}
