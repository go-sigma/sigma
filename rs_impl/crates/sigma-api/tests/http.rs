//! HTTP integration tests for the implemented API surface.

use std::sync::Arc;
use std::time::Duration;

use axum::body::{Body, to_bytes};
use axum::http::{Request, StatusCode, header};
use serde_json::Value;
use sigma_api::{AppState, router};
use sigma_config::Config;
use sigma_core::auth::TokenManager;
use sigma_core::model::{UserRole, Visibility};
use sigma_dal::Db;
use sigma_infra::{InMemoryCache, InMemoryLocker};
use sigma_storage::FilesystemStorage;
use tower::ServiceExt;

async fn state() -> AppState {
    let pool = sqlx::sqlite::SqlitePoolOptions::new()
        .max_connections(1)
        .connect("sqlite::memory:")
        .await
        .expect("open sqlite");
    let db = Db::from_pool(pool);
    db.migrate().await.expect("migrate");
    let directory = tempfile::tempdir().expect("tempdir").keep();
    let storage = Arc::new(FilesystemStorage::new(directory).expect("storage"));
    let config = Arc::new(Config::default());
    let tokens = Arc::new(TokenManager::new(
        TokenManager::random_secret(),
        Duration::from_secs(3_600),
        Duration::from_secs(7_200),
    ));
    let state = AppState::new(
        config,
        db,
        storage,
        Arc::new(InMemoryCache::new(128, "test")),
        Arc::new(InMemoryLocker::new("test")),
        tokens,
    );
    let hash = sigma_core::auth::hash_password("secret").expect("hash");
    state
        .users()
        .create(
            "sigma",
            Some(&hash),
            Some("sigma@sigma.io"),
            UserRole::Admin,
            false,
        )
        .await
        .expect("admin");
    state
        .namespaces()
        .upsert_initialize("library", Visibility::Public)
        .await
        .expect("namespace");
    state
}

#[tokio::test]
async fn serves_health_and_version() {
    let app = router(state().await);
    let response = app
        .clone()
        .oneshot(
            Request::builder()
                .uri("/healthz")
                .body(Body::empty())
                .unwrap(),
        )
        .await
        .unwrap();
    assert_eq!(response.status(), StatusCode::OK);

    let response = app
        .oneshot(
            Request::builder()
                .uri("/api/v1/systems/version")
                .body(Body::empty())
                .unwrap(),
        )
        .await
        .unwrap();
    assert_eq!(response.status(), StatusCode::OK);
    let body = to_bytes(response.into_body(), 1024).await.unwrap();
    let value: Value = serde_json::from_slice(&body).unwrap();
    assert!(value.get("version").is_some());
}

#[tokio::test]
async fn logs_in_and_lists_namespaces() {
    let app = router(state().await);
    let response = app
        .clone()
        .oneshot(
            Request::builder()
                .method("POST")
                .uri("/api/v1/users/login")
                .header(header::CONTENT_TYPE, "application/json")
                .body(Body::from(r#"{"username":"sigma","password":"secret"}"#))
                .unwrap(),
        )
        .await
        .unwrap();
    assert_eq!(response.status(), StatusCode::OK);
    let body = to_bytes(response.into_body(), 4096).await.unwrap();
    let value: Value = serde_json::from_slice(&body).unwrap();
    let token = value["token"].as_str().expect("token");

    let response = app
        .clone()
        .oneshot(
            Request::builder()
                .uri("/api/v1/namespaces/")
                .header(header::AUTHORIZATION, format!("Bearer {token}"))
                .body(Body::empty())
                .unwrap(),
        )
        .await
        .unwrap();
    assert_eq!(response.status(), StatusCode::OK);
    let body = to_bytes(response.into_body(), 8192).await.unwrap();
    let value: Value = serde_json::from_slice(&body).unwrap();
    assert_eq!(value["items"][0]["name"], "library");

    // Wrong password must not issue a token.
    let response = app
        .oneshot(
            Request::builder()
                .method("POST")
                .uri("/api/v1/users/login")
                .header(header::CONTENT_TYPE, "application/json")
                .body(Body::from(r#"{"username":"sigma","password":"wrong"}"#))
                .unwrap(),
        )
        .await
        .unwrap();
    assert_eq!(response.status(), StatusCode::UNAUTHORIZED);
    assert_eq!(
        response.headers().get(header::WWW_AUTHENTICATE).unwrap(),
        "Basic realm=\"sigma\""
    );
}

#[tokio::test]
async fn rejects_anonymous_access_when_disabled() {
    let mut state = state().await;
    let mut config = (*state.config).clone();
    config.auth.anonymous.enabled = false;
    state.config = Arc::new(config);
    let app = router(state);
    let response = app
        .oneshot(
            Request::builder()
                .uri("/api/v1/namespaces/")
                .body(Body::empty())
                .unwrap(),
        )
        .await
        .unwrap();
    assert_eq!(response.status(), StatusCode::UNAUTHORIZED);
}
