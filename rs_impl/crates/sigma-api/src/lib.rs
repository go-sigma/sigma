//! HTTP API: state bootstrap, authentication, audit/metrics middleware and
//! route assembly.

mod dto;
mod handlers;

use std::sync::Arc;
use std::time::Instant;

use axum::body::Body;
use axum::extract::{Request, State};
use axum::http::{HeaderMap, Method, StatusCode, header};
use axum::middleware::{self, Next};
use axum::response::{IntoResponse, Response};
use axum::routing::get;
use axum::{Extension, Json, Router};
use base64::Engine;
use serde_json::json;
use sigma_config::Config;
use sigma_core::auth::{TokenManager, verify_password};
use sigma_core::consts::SETTING_JWT_SECRET;
use sigma_core::error::{ApiError, codes};
use sigma_core::model::{AuditLog, Namespace, User, UserRole, Visibility};
use sigma_core::utils::{now_millis, uuid_v7};
use sigma_daemon::{DaemonState, GcService};
use sigma_dal::repo::{AuditRepository, NamespaceRepository, SettingRepository, UserRepository};
use sigma_dal::{DalError, Db};
use sigma_infra::{Cache, Locker, build_cache, build_locker};
use sigma_storage::{Storage, build_storage};

pub use dto::*;

/// Shared application state.
#[derive(Clone)]
pub struct AppState {
    pub config: Arc<Config>,
    pub db: Db,
    pub storage: Arc<dyn Storage>,
    pub cache: Arc<dyn Cache>,
    pub locker: Arc<dyn Locker>,
    pub tokens: Arc<TokenManager>,
    pub gc: GcService,
}

impl AppState {
    pub fn new(
        config: Arc<Config>,
        db: Db,
        storage: Arc<dyn Storage>,
        cache: Arc<dyn Cache>,
        locker: Arc<dyn Locker>,
        tokens: Arc<TokenManager>,
    ) -> Self {
        let daemon_state = Arc::new(DaemonState::new(
            config.clone(),
            db.clone(),
            storage.clone(),
            locker.clone(),
        ));
        Self {
            config,
            db,
            storage,
            cache,
            locker,
            tokens,
            gc: GcService::new(daemon_state),
        }
    }

    pub fn users(&self) -> UserRepository {
        UserRepository::new(self.db.clone())
    }

    pub fn namespaces(&self) -> NamespaceRepository {
        NamespaceRepository::new(self.db.clone())
    }

    pub fn settings(&self) -> SettingRepository {
        SettingRepository::new(self.db.clone())
    }
}

/// Authenticated caller, stored as a request extension.
#[derive(Clone, Debug)]
pub struct CurrentUser(pub User);

/// Connect the database, load secrets, ensure the admin and initial
/// namespaces, and return the API state.
pub async fn bootstrap(config: Config) -> anyhow::Result<AppState> {
    let config = Arc::new(config);
    let db = Db::connect(&config).await?;
    db.migrate().await?;
    let storage = build_storage(&config)?;
    let cache = build_cache(&config)?;
    let locker = build_locker(&config)?;
    let settings = SettingRepository::new(db.clone());
    let secret = load_secret(&config, &settings).await?;
    let tokens = Arc::new(TokenManager::new(
        secret,
        config.auth.jwt.ttl.as_std(),
        config.auth.jwt.refresh_ttl.as_std(),
    ));
    let users = UserRepository::new(db.clone());
    let (admin, bootstrap_password) = users
        .ensure_admin(
            &config.auth.admin.username,
            &config.auth.admin.password,
            &config.auth.admin.email,
        )
        .await
        .map_err(|error| anyhow::anyhow!(error))?;
    if let Some(password) = bootstrap_password {
        tracing::warn!(
            username = %admin.username,
            password = %password,
            "initial admin password generated; change it after the first login"
        );
    }
    let namespaces = NamespaceRepository::new(db.clone());
    for initialize in &config.namespace.initialize {
        let visibility = initialize
            .visibility
            .as_deref()
            .and_then(|value| value.parse().ok())
            .unwrap_or(Visibility::Public);
        namespaces
            .upsert_initialize(&initialize.name, visibility)
            .await
            .map_err(|error| anyhow::anyhow!(error))?;
    }
    Ok(AppState::new(config, db, storage, cache, locker, tokens))
}

async fn load_secret(config: &Config, settings: &SettingRepository) -> anyhow::Result<Vec<u8>> {
    if !config.auth.jwt.private_key.trim().is_empty() {
        return Ok(decode_secret(&config.auth.jwt.private_key));
    }
    if let Some(stored) = settings.get(SETTING_JWT_SECRET).await? {
        return Ok(decode_secret(&stored));
    }
    let generated = TokenManager::random_secret();
    let encoded = base64::engine::general_purpose::STANDARD.encode(&generated);
    settings.set(SETTING_JWT_SECRET, &encoded).await?;
    Ok(generated)
}

fn decode_secret(raw: &str) -> Vec<u8> {
    base64::engine::general_purpose::STANDARD
        .decode(raw.trim())
        .unwrap_or_else(|_| raw.as_bytes().to_vec())
}

/// Build the API router (health, swagger and `/api/v1`).
pub fn router(state: AppState) -> Router {
    let limit = state.config.http.body_limit.default.max(1);
    let api = handlers::router()
        .layer(axum::extract::DefaultBodyLimit::max(limit))
        .layer(middleware::from_fn_with_state(
            state.clone(),
            request_middleware,
        ));
    Router::new()
        .route("/healthz", get(healthz))
        .route("/swagger", get(swagger_ui))
        .route("/swagger/", get(swagger_ui))
        .route("/swagger/openapi.json", get(openapi))
        .nest("/api/v1", api)
        .with_state(state)
}

async fn healthz(State(state): State<AppState>) -> Response {
    match state.db.ping().await {
        Ok(()) => (StatusCode::OK, Json(json!({"status": "ok"}))).into_response(),
        Err(error) => {
            tracing::error!(%error, "health check failed");
            (
                StatusCode::SERVICE_UNAVAILABLE,
                Json(json!({"status": "unavailable"})),
            )
                .into_response()
        }
    }
}

async fn swagger_ui() -> Response {
    const HTML: &str = r##"<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8"/>
  <title>sigma API</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css"/>
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    window.ui = SwaggerUIBundle({url: "/swagger/openapi.json", dom_id: "#swagger-ui"});
  </script>
</body>
</html>"##;
    ([(header::CONTENT_TYPE, "text/html; charset=utf-8")], HTML).into_response()
}

async fn openapi() -> Json<serde_json::Value> {
    Json(handlers::openapi())
}

/// Authentication, audit and metrics in one pass.
async fn request_middleware(
    State(state): State<AppState>,
    mut request: Request,
    next: Next,
) -> Result<Response, ApiError> {
    let started = Instant::now();
    let method = request.method().clone();
    let path = request.uri().path().to_string();
    let query = request.uri().query().map(ToString::to_string);

    let user = authenticate(&state, request.headers(), &path).await?;
    if let Some(user) = &user {
        request.extensions_mut().insert(CurrentUser(user.clone()));
    }

    let response = next.run(request).await;
    let elapsed = started.elapsed();

    metrics::counter!(
        "sigma_http_requests_total",
        "method" => method.to_string(),
        "status" => response.status().as_u16().to_string()
    )
    .increment(1);
    metrics::histogram!(
        "sigma_http_request_duration_seconds",
        "method" => method.to_string()
    )
    .record(elapsed.as_secs_f64());

    if should_audit(&state, &method, user.as_ref()) {
        let user = user.as_ref().expect("audit requires a user");
        let log = AuditLog {
            id: uuid_v7(),
            user_id: user.id.clone(),
            username: user.username.clone(),
            user_role: user.role.as_str().to_string(),
            namespace_id: None,
            method: method.to_string(),
            path: path.clone(),
            route: path,
            query,
            status_code: response.status().as_u16() as i64,
            client_ip: String::new(),
            user_agent: String::new(),
            latency_ms: elapsed.as_millis() as i64,
            created_at: now_millis(),
            updated_at: now_millis(),
        };
        if let Err(error) = AuditRepository::new(state.db.clone()).insert(&log).await {
            tracing::warn!(%error, "write audit log");
        }
    }

    Ok(response)
}

fn should_audit(state: &AppState, method: &Method, user: Option<&User>) -> bool {
    state.config.audit.enabled
        && user.is_some()
        && (method != Method::GET || state.config.audit.record_list_get)
}

/// Authenticate Basic or Bearer credentials. Missing credentials are allowed
/// for public routes when anonymous access is enabled.
pub(crate) async fn authenticate(
    state: &AppState,
    headers: &HeaderMap,
    path: &str,
) -> Result<Option<User>, ApiError> {
    let Some(value) = headers.get(header::AUTHORIZATION) else {
        if state.config.auth.anonymous.enabled || public_without_credentials(path) {
            return Ok(None);
        }
        return Err(ApiError::unauthorized(
            "authentication credentials were not provided",
        ));
    };
    let value = value
        .to_str()
        .map_err(|_| ApiError::unauthorized("invalid authorization header"))?;
    if let Some(encoded) = value.strip_prefix("Basic ") {
        let decoded = base64::engine::general_purpose::STANDARD
            .decode(encoded.trim())
            .map_err(|_| ApiError::unauthorized("invalid basic credentials"))?;
        let decoded = String::from_utf8(decoded)
            .map_err(|_| ApiError::unauthorized("invalid basic credentials"))?;
        let (username, password) = decoded
            .split_once(':')
            .ok_or_else(|| ApiError::unauthorized("invalid basic credentials"))?;
        let Some(user) = state.users().by_username(username).await.map_err(map_dal)? else {
            return Err(ApiError::unauthorized("invalid username or password"));
        };
        let Some(hash) = user.password.as_deref() else {
            return Err(ApiError::unauthorized("invalid username or password"));
        };
        if !verify_password(password, hash) {
            return Err(ApiError::unauthorized("invalid username or password"));
        }
        let _ = state.users().touch_login(&user.id).await;
        return Ok(Some(user));
    }
    if let Some(token) = value.strip_prefix("Bearer ") {
        let claims = state
            .tokens
            .verify_access(token)
            .map_err(|_| ApiError::unauthorized("invalid or expired token"))?;
        let Some(user) = state.users().by_id(&claims.sub).await.map_err(map_dal)? else {
            return Err(ApiError::unauthorized("user no longer exists"));
        };
        return Ok(Some(user));
    }
    Err(ApiError::unauthorized("unsupported authorization scheme"))
}

fn public_without_credentials(path: &str) -> bool {
    matches!(
        path,
        "/api/v1/users/login"
            | "/api/v1/users/signup"
            | "/api/v1/systems/version"
            | "/api/v1/systems/endpoint"
            | "/api/v1/systems/config"
    )
}

pub(crate) fn require_user(user: Option<Extension<CurrentUser>>) -> Result<User, ApiError> {
    user.map(|Extension(user)| user.0)
        .ok_or_else(|| ApiError::unauthorized("this endpoint requires authentication"))
}

pub(crate) async fn namespace_by_id(state: &AppState, id: &str) -> Result<Namespace, ApiError> {
    state
        .namespaces()
        .by_id(id)
        .await
        .map_err(map_dal)?
        .ok_or_else(|| {
            ApiError::not_found(
                codes::NAMESPACE_NOT_FOUND,
                format!("namespace {id} does not exist"),
            )
        })
}

/// Authorize a namespace action, treating public namespaces as readable.
pub(crate) async fn authorize_namespace(
    state: &AppState,
    user: &User,
    namespace: &Namespace,
    action: sigma_core::authz::Action,
) -> Result<(), ApiError> {
    let role = if user.role == UserRole::Admin {
        None
    } else {
        state
            .namespaces()
            .member_role(&namespace.id, &user.id)
            .await
            .map_err(map_dal)?
    };
    let allowed = sigma_core::authz::can(role, Some(user), action)
        || (action == sigma_core::authz::Action::Read
            && namespace.visibility == Visibility::Public);
    if allowed {
        Ok(())
    } else {
        Err(ApiError::forbidden(format!(
            "user {} cannot {} namespace {}",
            user.username,
            action.as_str(),
            namespace.name
        )))
    }
}

pub(crate) fn map_dal(error: DalError) -> ApiError {
    match error {
        DalError::NotFound(message) => ApiError::not_found("not_found", message),
        DalError::Conflict(message) => ApiError::conflict("conflict", message),
        DalError::Database(error) => ApiError::internal(error),
    }
}

pub(crate) fn map_daemon(error: sigma_daemon::DaemonError) -> ApiError {
    use sigma_daemon::DaemonError;
    match error {
        DaemonError::NotFound(message) => ApiError::not_found(codes::RULE_NOT_FOUND, message),
        DaemonError::Conflict(message) => ApiError::conflict("conflict", message),
        DaemonError::Invalid(message) => ApiError::bad_request(codes::INVALID_ARGUMENT, message),
        other => ApiError::internal(other),
    }
}

/// Serve a request body as JSON bytes, keeping the error mapping consistent.
pub(crate) async fn read_json<T: serde::de::DeserializeOwned>(
    body: Body,
    limit: usize,
) -> Result<T, ApiError> {
    let bytes = axum::body::to_bytes(body, limit.max(1))
        .await
        .map_err(|error| ApiError::bad_request(codes::INVALID_ARGUMENT, error.to_string()))?;
    serde_json::from_slice(&bytes)
        .map_err(|error| ApiError::bad_request(codes::INVALID_ARGUMENT, error.to_string()))
}
