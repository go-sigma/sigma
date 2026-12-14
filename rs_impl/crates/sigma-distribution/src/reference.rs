//! OCI reference and error helpers.

use axum::Json;
use axum::http::{StatusCode, header};
use axum::response::{IntoResponse, Response};
use serde_json::json;

use sigma_core::utils::validate_digest;

/// Distribution errors use the OCI error envelope:
/// `{"errors":[{"code":"...","message":"...","detail":...}]}`.
#[derive(Debug, Clone)]
pub struct DistributionError {
    pub status: StatusCode,
    pub code: &'static str,
    pub message: String,
}

impl DistributionError {
    pub fn new(status: StatusCode, code: &'static str, message: impl Into<String>) -> Self {
        Self {
            status,
            code,
            message: message.into(),
        }
    }

    pub fn name_invalid(message: impl Into<String>) -> Self {
        Self::new(StatusCode::BAD_REQUEST, "NAME_INVALID", message)
    }

    pub fn manifest_unknown(message: impl Into<String>) -> Self {
        Self::new(StatusCode::NOT_FOUND, "MANIFEST_UNKNOWN", message)
    }

    pub fn blob_unknown(message: impl Into<String>) -> Self {
        Self::new(StatusCode::NOT_FOUND, "BLOB_UNKNOWN", message)
    }

    pub fn digest_invalid(message: impl Into<String>) -> Self {
        Self::new(StatusCode::BAD_REQUEST, "DIGEST_INVALID", message)
    }

    pub fn unauthorized() -> Self {
        Self::new(
            StatusCode::UNAUTHORIZED,
            "UNAUTHORIZED",
            "authentication required",
        )
    }

    pub fn unsupported(message: impl Into<String>) -> Self {
        Self::new(StatusCode::METHOD_NOT_ALLOWED, "UNSUPPORTED", message)
    }

    pub fn internal(error: impl std::fmt::Display) -> Self {
        tracing::error!(%error, "distribution internal error");
        Self::new(
            StatusCode::INTERNAL_SERVER_ERROR,
            "UNKNOWN",
            "internal server error",
        )
    }
}

impl IntoResponse for DistributionError {
    fn into_response(self) -> Response {
        let body = Json(json!({
            "errors": [{
                "code": self.code,
                "message": self.message,
                "detail": null,
            }]
        }));
        let mut response = (self.status, body).into_response();
        if self.status == StatusCode::UNAUTHORIZED {
            response.headers_mut().insert(
                header::WWW_AUTHENTICATE,
                axum::http::HeaderValue::from_static("Basic realm=\"sigma\""),
            );
        }
        response.headers_mut().insert(
            header::HeaderName::from_static("docker-distribution-api-version"),
            axum::http::HeaderValue::from_static(
                sigma_core::consts::DOCKER_DISTRIBUTION_API_VERSION,
            ),
        );
        response
    }
}

/// Validate an OCI repository name.
pub fn validate_name(name: &str) -> Result<(), DistributionError> {
    sigma_core::utils::validate_repository(name).map_err(DistributionError::name_invalid)
}

/// A manifest reference is either a digest or a tag.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum Reference {
    Digest(String),
    Tag(String),
}

impl Reference {
    pub fn parse(raw: &str) -> Result<Self, DistributionError> {
        if raw.is_empty() {
            return Err(DistributionError::name_invalid("empty reference"));
        }
        if raw.contains(':') {
            validate_digest(raw).map_err(DistributionError::digest_invalid)?;
            return Ok(Reference::Digest(raw.to_string()));
        }
        if raw.len() > 128 {
            return Err(DistributionError::name_invalid("tag is too long"));
        }
        if !raw
            .chars()
            .all(|c| c.is_ascii_alphanumeric() || matches!(c, '_' | '.' | '-'))
        {
            return Err(DistributionError::name_invalid("invalid tag"));
        }
        Ok(Reference::Tag(raw.to_string()))
    }

    pub fn as_tag(&self) -> Option<&str> {
        match self {
            Reference::Tag(tag) => Some(tag),
            Reference::Digest(_) => None,
        }
    }
}

/// Parse a `Range: bytes=start-end` header.
pub fn parse_range(header: Option<&str>, size: u64) -> Option<(u64, u64)> {
    let header = header?;
    let spec = header.strip_prefix("bytes=")?;
    let (start, end) = spec.split_once('-')?;
    let start: u64 = start.parse().ok()?;
    if start >= size {
        return None;
    }
    let end = if end.is_empty() {
        size - 1
    } else {
        end.parse::<u64>().ok()?.min(size - 1)
    };
    if end < start {
        return None;
    }
    Some((start, end))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_references() {
        assert_eq!(
            Reference::parse("latest").unwrap(),
            Reference::Tag("latest".into())
        );
        assert!(matches!(
            Reference::parse(
                "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
            )
            .unwrap(),
            Reference::Digest(_)
        ));
        assert!(Reference::parse("bad tag!").is_err());
    }

    #[test]
    fn parses_ranges() {
        assert_eq!(parse_range(Some("bytes=0-9"), 100), Some((0, 9)));
        assert_eq!(parse_range(Some("bytes=90-"), 100), Some((90, 99)));
        assert_eq!(parse_range(Some("bytes=100-"), 100), None);
        assert_eq!(parse_range(None, 100), None);
    }
}
