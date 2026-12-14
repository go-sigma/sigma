//! Structured API errors.
//!
//! The wire format matches the Go implementation:
//! `{ "code": ..., "title": ..., "description": ..., "http_status_code": ... }`.
//! Handlers never return framework default bodies; every failure goes through
//! [`ApiError`] so that the front end and the operator skill keep working.

use std::fmt;

use serde::{Deserialize, Serialize};

/// Result alias used across the workspace.
pub type Result<T, E = ApiError> = std::result::Result<T, E>;

/// HTTP status subset used by sigma.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Status {
    BadRequest,
    Unauthorized,
    Forbidden,
    NotFound,
    Conflict,
    UnprocessableEntity,
    TooManyRequests,
    InternalServerError,
    NotImplemented,
}

impl Status {
    pub const fn code(self) -> u16 {
        match self {
            Status::BadRequest => 400,
            Status::Unauthorized => 401,
            Status::Forbidden => 403,
            Status::NotFound => 404,
            Status::Conflict => 409,
            Status::UnprocessableEntity => 422,
            Status::TooManyRequests => 429,
            Status::InternalServerError => 500,
            Status::NotImplemented => 501,
        }
    }

    pub const fn reason(self) -> &'static str {
        match self {
            Status::BadRequest => "Bad Request",
            Status::Unauthorized => "Unauthorized",
            Status::Forbidden => "Forbidden",
            Status::NotFound => "Not Found",
            Status::Conflict => "Conflict",
            Status::UnprocessableEntity => "Unprocessable Entity",
            Status::TooManyRequests => "Too Many Requests",
            Status::InternalServerError => "Internal Server Error",
            Status::NotImplemented => "Not Implemented",
        }
    }
}

/// Serialized error body.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ErrorBody {
    pub code: String,
    pub title: String,
    pub description: String,
    pub http_status_code: u16,
}

/// Known, client-visible error.
#[derive(Debug, Clone)]
pub struct KnownError {
    pub status: Status,
    pub code: String,
    pub title: String,
    pub description: String,
}

/// The single error type returned by handlers and services.
#[derive(Debug, Clone)]
pub enum ApiError {
    Known(KnownError),
    Internal(String),
}

impl fmt::Display for ApiError {
    fn fmt(&self, formatter: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            ApiError::Known(error) => {
                write!(formatter, "{}: {}", error.title, error.description)
            }
            ApiError::Internal(message) => write!(formatter, "internal error: {message}"),
        }
    }
}

impl std::error::Error for ApiError {}

impl ApiError {
    pub fn new(
        status: Status,
        code: impl Into<String>,
        title: impl Into<String>,
        description: impl Into<String>,
    ) -> Self {
        ApiError::Known(KnownError {
            status,
            code: code.into(),
            title: title.into(),
            description: description.into(),
        })
    }

    pub fn bad_request(code: impl Into<String>, description: impl Into<String>) -> Self {
        Self::new(Status::BadRequest, code, "Bad Request", description)
    }

    pub fn unauthorized(description: impl Into<String>) -> Self {
        Self::new(
            Status::Unauthorized,
            "unauthorized",
            "Unauthorized",
            description,
        )
    }

    pub fn forbidden(description: impl Into<String>) -> Self {
        Self::new(Status::Forbidden, "forbidden", "Forbidden", description)
    }

    pub fn not_found(code: impl Into<String>, description: impl Into<String>) -> Self {
        Self::new(Status::NotFound, code, "Not Found", description)
    }

    pub fn conflict(code: impl Into<String>, description: impl Into<String>) -> Self {
        Self::new(Status::Conflict, code, "Conflict", description)
    }

    pub fn unsupported(description: impl Into<String>) -> Self {
        Self::new(
            Status::NotImplemented,
            "not_implemented",
            "Not Implemented",
            description,
        )
    }

    pub fn internal(error: impl fmt::Display) -> Self {
        ApiError::Internal(error.to_string())
    }

    pub fn status(&self) -> Status {
        match self {
            ApiError::Known(error) => error.status,
            ApiError::Internal(_) => Status::InternalServerError,
        }
    }

    pub fn body(&self) -> ErrorBody {
        match self {
            ApiError::Known(error) => ErrorBody {
                code: error.code.clone(),
                title: error.title.clone(),
                description: error.description.clone(),
                http_status_code: error.status.code(),
            },
            ApiError::Internal(_) => ErrorBody {
                code: "internal_error".to_string(),
                title: "Internal Server Error".to_string(),
                // The Go implementation hides internals from the client; keep
                // the detail in logs instead.
                description: "internal server error".to_string(),
                http_status_code: Status::InternalServerError.code(),
            },
        }
    }
}

#[cfg(feature = "axum")]
impl axum::response::IntoResponse for ApiError {
    fn into_response(self) -> axum::response::Response {
        use axum::http::{HeaderValue, StatusCode, header};

        let body = self.body();
        let status = StatusCode::from_u16(body.http_status_code)
            .unwrap_or(StatusCode::INTERNAL_SERVER_ERROR);
        let mut response = axum::response::IntoResponse::into_response((status, axum::Json(body)));
        if status == StatusCode::UNAUTHORIZED {
            response.headers_mut().insert(
                header::WWW_AUTHENTICATE,
                HeaderValue::from_static("Basic realm=\"sigma\""),
            );
        }
        response
    }
}

/// Common error codes shared by handlers.
pub mod codes {
    pub const NAMESPACE_NOT_FOUND: &str = "namespace_not_found";
    pub const NAMESPACE_EXISTS: &str = "namespace_exists";
    pub const REPOSITORY_NOT_FOUND: &str = "repository_not_found";
    pub const TAG_NOT_FOUND: &str = "tag_not_found";
    pub const ARTIFACT_NOT_FOUND: &str = "artifact_not_found";
    pub const BLOB_NOT_FOUND: &str = "blob_not_found";
    pub const USER_NOT_FOUND: &str = "user_not_found";
    pub const USER_EXISTS: &str = "user_exists";
    pub const INVALID_CREDENTIALS: &str = "invalid_credentials";
    pub const RULE_NOT_FOUND: &str = "daemon_gc_rule_not_found";
    pub const RUNNER_NOT_FOUND: &str = "daemon_gc_runner_not_found";
    pub const INVALID_ARGUMENT: &str = "invalid_argument";
    pub const UNAUTHORIZED: &str = "unauthorized";
    pub const FORBIDDEN: &str = "forbidden";
    pub const TOKEN_EXPIRED: &str = "token_expired";
    pub const TOKEN_INVALID: &str = "token_invalid";
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn error_body_matches_go_shape() {
        let error = ApiError::not_found(codes::NAMESPACE_NOT_FOUND, "namespace not found");
        let body = error.body();
        assert_eq!(body.http_status_code, 404);
        assert_eq!(body.code, "namespace_not_found");
        assert_eq!(body.title, "Not Found");
    }

    #[test]
    fn internal_errors_do_not_leak_details() {
        let error = ApiError::internal("connection refused at 10.0.0.1");
        let body = error.body();
        assert_eq!(body.http_status_code, 500);
        assert_eq!(body.description, "internal server error");
    }
}
