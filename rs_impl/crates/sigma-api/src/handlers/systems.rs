//! System endpoints.

use axum::Json;
use axum::extract::State;
use serde_json::{Value, json};

use crate::AppState;

pub async fn version() -> Json<Value> {
    Json(json!({
        "version": sigma_core::consts::VERSION,
        "commit": option_env!("SIGMA_GIT_COMMIT").unwrap_or(""),
        "date": option_env!("SIGMA_BUILD_DATE").unwrap_or(""),
        "rust_version": option_env!("SIGMA_RUSTC_VERSION").unwrap_or(""),
    }))
}

pub async fn endpoint(State(state): State<AppState>) -> Json<Value> {
    Json(json!({ "endpoint": state.config.http_endpoint() }))
}

pub async fn config(State(state): State<AppState>) -> Json<Value> {
    Json(json!({
        "daemon": { "builder": state.config.daemon.builder.enabled },
        "anonymous": state.config.auth.anonymous.enabled,
        "oauth2": {
            "github": state.config.auth.oauth2.github.enabled,
            "gitlab": state.config.auth.oauth2.gitlab.enabled,
        },
    }))
}
