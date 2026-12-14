//! OCI Distribution (`/v2/`) implementation.
//!
//! Push/pull paths stream through [`sigma_storage::Storage`]; manifests are
//! content addressed and tags are resolved through the DAL. Uploads are
//! staged in a temporary file so blob size does not drive process memory.
//!
//! Repository names may contain `/`, which axum wildcards cannot express
//! together with trailing segments, so `/v2/{*rest}` is parsed by hand.

mod blobs;
mod manifests;
mod proxy;
mod reference;

use std::sync::Arc;

use axum::body::Body;
use axum::extract::{Path, State};
use axum::http::{HeaderMap, HeaderValue, Method, StatusCode, Uri, header};
use axum::response::{IntoResponse, Response};
use axum::routing::{any, get};
use axum::{Json, Router};
use dashmap::DashMap;
use serde_json::json;
use sigma_config::Config;
use sigma_core::auth::{TokenManager, verify_password};
use sigma_core::consts::DOCKER_DISTRIBUTION_API_VERSION;
use sigma_core::model::User;
use sigma_dal::Db;
use sigma_dal::repo::{BlobRepository, UserRepository};
use sigma_storage::Storage;

pub use reference::{DistributionError, Reference, parse_range};

/// Shared distribution state.
#[derive(Clone)]
pub struct DistributionState {
    pub config: Arc<Config>,
    pub db: Db,
    pub storage: Arc<dyn Storage>,
    pub tokens: Arc<TokenManager>,
    pub uploads: Arc<DashMap<String, UploadSession>>,
    pub http: reqwest::Client,
}

impl DistributionState {
    pub fn new(
        config: Arc<Config>,
        db: Db,
        storage: Arc<dyn Storage>,
        tokens: Arc<TokenManager>,
    ) -> Self {
        let http = reqwest::Client::builder()
            .danger_accept_invalid_certs(!config.proxy.tls_verify)
            .build()
            .unwrap_or_default();
        Self {
            config,
            db,
            storage,
            tokens,
            uploads: Arc::new(DashMap::new()),
            http,
        }
    }
}

/// An in-flight blob upload.
#[derive(Debug, Clone)]
pub struct UploadSession {
    pub name: String,
    pub path: std::path::PathBuf,
}

/// Build the `/v2/` router.
pub fn router(state: DistributionState) -> Router {
    Router::new()
        .route("/v2/", get(version))
        .route("/v2/{*rest}", any(dispatch))
        .with_state(state)
}

async fn version() -> Response {
    let mut response = StatusCode::OK.into_response();
    response.headers_mut().insert(
        header::HeaderName::from_static("docker-distribution-api-version"),
        HeaderValue::from_static(DOCKER_DISTRIBUTION_API_VERSION),
    );
    response.headers_mut().insert(
        header::CONTENT_TYPE,
        HeaderValue::from_static("application/json"),
    );
    *response.body_mut() = Body::from("{}");
    response
}

/// Parse `/v2/<name>/<kind>/...` and dispatch.
async fn dispatch(
    State(state): State<DistributionState>,
    method: Method,
    uri: Uri,
    headers: HeaderMap,
    Path(rest): Path<String>,
    body: Body,
) -> Result<Response, DistributionError> {
    let segments: Vec<&str> = rest.trim_matches('/').split('/').collect();
    if segments == ["_catalog"] {
        return catalog(&state, &uri).await;
    }
    let marker = segments
        .iter()
        .position(|segment| matches!(*segment, "manifests" | "blobs" | "tags" | "referrers"));
    let Some(index) = marker else {
        return Err(DistributionError::new(
            StatusCode::NOT_FOUND,
            "NAME_UNKNOWN",
            "unknown registry path",
        ));
    };
    let name = segments[..index].join("/");
    reference::validate_name(&name)?;
    let tail = &segments[index..];
    let is_head = method == Method::HEAD;
    match (tail, method) {
        (["manifests", reference], Method::GET | Method::HEAD) => {
            manifests::get(&state, &headers, &name, reference, is_head).await
        }
        (["manifests", reference], Method::PUT) => {
            manifests::put(&state, &headers, &name, reference, body).await
        }
        (["manifests", reference], Method::DELETE) => {
            manifests::delete(&state, &headers, &name, reference).await
        }
        (["blobs", "uploads"], Method::POST) => blobs::start_upload(&state, &headers, &name).await,
        (["blobs", "uploads", uuid], Method::PATCH) => {
            blobs::append_upload(&state, &headers, uuid, body).await
        }
        (["blobs", "uploads", uuid], Method::PUT) => {
            blobs::finish_upload(&state, &headers, uuid, &uri, body).await
        }
        (["blobs", "uploads", uuid], Method::GET) => blobs::upload_status(&state, uuid).await,
        (["blobs", "uploads", uuid], Method::DELETE) => blobs::cancel_upload(&state, uuid).await,
        (["blobs", digest], Method::GET | Method::HEAD) => {
            blobs::get(&state, &headers, &name, digest, is_head).await
        }
        (["blobs", digest], Method::DELETE) => blobs::delete(&state, &headers, &name, digest).await,
        (["tags", "list"], Method::GET) => tags_list(&state, &name, &uri).await,
        (["referrers", digest], Method::GET) => referrers(&state, &name, digest).await,
        _ => Err(DistributionError::unsupported(
            "unsupported registry operation",
        )),
    }
}

/// Resolve `<namespace>/<repository>`. A bare name lives in `library`.
pub(crate) fn split_name(name: &str) -> (&str, &str) {
    match name.split_once('/') {
        Some((namespace, repository)) => (namespace, repository),
        None => ("library", name),
    }
}

pub(crate) async fn authenticate(state: &DistributionState, headers: &HeaderMap) -> Option<User> {
    let value = headers.get(header::AUTHORIZATION)?.to_str().ok()?;
    if let Some(encoded) = value.strip_prefix("Basic ") {
        let decoded = base64_decode(encoded)?;
        let decoded = String::from_utf8(decoded).ok()?;
        let (username, password) = decoded.split_once(':')?;
        let user = UserRepository::new(state.db.clone())
            .by_username(username)
            .await
            .ok()??;
        let hash = user.password.as_deref()?;
        if verify_password(password, hash) {
            return Some(user);
        }
        return None;
    }
    if let Some(token) = value.strip_prefix("Bearer ") {
        let claims = state.tokens.verify_access(token).ok()?;
        return UserRepository::new(state.db.clone())
            .by_id(&claims.sub)
            .await
            .ok()?;
    }
    None
}

pub(crate) async fn require_auth(
    state: &DistributionState,
    headers: &HeaderMap,
) -> Result<User, DistributionError> {
    authenticate(state, headers)
        .await
        .ok_or_else(DistributionError::unauthorized)
}

fn base64_decode(encoded: &str) -> Option<Vec<u8>> {
    use base64::Engine;
    base64::engine::general_purpose::STANDARD
        .decode(encoded.trim())
        .ok()
}

async fn catalog(state: &DistributionState, uri: &Uri) -> Result<Response, DistributionError> {
    let repositories = sigma_dal::repo::RepositoryRepository::new(state.db.clone());
    let pagination = pagination_from_uri(uri);
    let page = repositories
        .list_all(&pagination)
        .await
        .map_err(DistributionError::internal)?;
    let names: Vec<String> = page.items.into_iter().map(|repo| repo.name).collect();
    Ok(Json(json!({ "repositories": names })).into_response())
}

async fn tags_list(
    state: &DistributionState,
    name: &str,
    uri: &Uri,
) -> Result<Response, DistributionError> {
    let (namespace_name, repository_name) = split_name(name);
    let namespaces = sigma_dal::repo::NamespaceRepository::new(state.db.clone());
    let Some(namespace) = namespaces
        .by_name(namespace_name)
        .await
        .map_err(DistributionError::internal)?
    else {
        return Err(DistributionError::manifest_unknown("namespace not found"));
    };
    let repositories = sigma_dal::repo::RepositoryRepository::new(state.db.clone());
    let Some(repository) = repositories
        .by_name(&namespace.id, repository_name)
        .await
        .map_err(DistributionError::internal)?
    else {
        return Err(DistributionError::manifest_unknown("repository not found"));
    };
    let tags = sigma_dal::repo::TagRepository::new(state.db.clone());
    let page = tags
        .list(&repository.id, &pagination_from_uri(uri))
        .await
        .map_err(DistributionError::internal)?;
    Ok(Json(json!({
        "name": name,
        "tags": page.items.into_iter().map(|tag| tag.name).collect::<Vec<_>>(),
    }))
    .into_response())
}

async fn referrers(
    state: &DistributionState,
    name: &str,
    digest: &str,
) -> Result<Response, DistributionError> {
    sigma_core::utils::validate_digest(digest).map_err(DistributionError::digest_invalid)?;
    let (namespace_name, repository_name) = split_name(name);
    let namespaces = sigma_dal::repo::NamespaceRepository::new(state.db.clone());
    let Some(namespace) = namespaces
        .by_name(namespace_name)
        .await
        .map_err(DistributionError::internal)?
    else {
        return Err(DistributionError::manifest_unknown("namespace not found"));
    };
    let repositories = sigma_dal::repo::RepositoryRepository::new(state.db.clone());
    let Some(repository) = repositories
        .by_name(&namespace.id, repository_name)
        .await
        .map_err(DistributionError::internal)?
    else {
        return Ok(Json(json!({
            "schemaVersion": 2,
            "mediaType": "application/vnd.oci.image.index.v1+json",
            "manifests": [],
        }))
        .into_response());
    };
    let artifacts = sigma_dal::repo::ArtifactRepository::new(state.db.clone());
    let referrers = artifacts
        .referrers(&repository.id, digest)
        .await
        .map_err(DistributionError::internal)?;
    let manifests: Vec<_> = referrers
        .into_iter()
        .map(|artifact| {
            json!({
                "mediaType": artifact.content_type,
                "digest": artifact.digest,
                "size": artifact.size,
            })
        })
        .collect();
    Ok(Json(json!({
        "schemaVersion": 2,
        "mediaType": "application/vnd.oci.image.index.v1+json",
        "manifests": manifests,
    }))
    .into_response())
}

pub(crate) fn pagination_from_uri(uri: &Uri) -> sigma_core::model::Pagination {
    let mut pagination = sigma_core::model::Pagination::default();
    if let Some(query) = uri.query() {
        for pair in query.split('&') {
            let (key, value) = pair.split_once('=').unwrap_or((pair, ""));
            match key {
                "n" => pagination.limit = value.parse().ok(),
                // OCI uses `last` as a cursor; the scaffold treats it as a
                // page offset hint.
                "last" => {}
                _ => {}
            }
        }
    }
    pagination
}

pub(crate) fn header<'a>(headers: &'a HeaderMap, name: &str) -> Option<&'a str> {
    headers.get(name).and_then(|value| value.to_str().ok())
}

pub(crate) fn blob_path(digest: &str) -> String {
    let hex = digest.strip_prefix("sha256:").unwrap_or(digest);
    format!("blobs/sha256/{hex}")
}

pub(crate) fn manifest_path(repository_id: &str, digest: &str) -> String {
    let hex = digest.strip_prefix("sha256:").unwrap_or(digest);
    format!("manifests/{repository_id}/sha256/{hex}")
}

pub(crate) async fn ensure_repository(
    state: &DistributionState,
    name: &str,
) -> Result<(sigma_core::model::Namespace, sigma_core::model::Repository), DistributionError> {
    let (namespace_name, repository_name) = split_name(name);
    let namespaces = sigma_dal::repo::NamespaceRepository::new(state.db.clone());
    let Some(namespace) = namespaces
        .by_name(namespace_name)
        .await
        .map_err(DistributionError::internal)?
    else {
        return Err(DistributionError::new(
            StatusCode::NOT_FOUND,
            "NAME_UNKNOWN",
            format!("namespace {namespace_name:?} does not exist"),
        ));
    };
    let repositories = sigma_dal::repo::RepositoryRepository::new(state.db.clone());
    let existed = repositories
        .by_name(&namespace.id, repository_name)
        .await
        .map_err(DistributionError::internal)?
        .is_some();
    let repository = repositories
        .ensure(&namespace.id, repository_name)
        .await
        .map_err(DistributionError::internal)?;
    if !existed {
        let _ = namespaces.adjust_counts(&namespace.id, 1, 0, 0).await;
    }
    Ok((namespace, repository))
}

pub(crate) async fn find_repository(
    state: &DistributionState,
    name: &str,
) -> Result<Option<sigma_core::model::Repository>, DistributionError> {
    let (namespace_name, repository_name) = split_name(name);
    let namespaces = sigma_dal::repo::NamespaceRepository::new(state.db.clone());
    let Some(namespace) = namespaces
        .by_name(namespace_name)
        .await
        .map_err(DistributionError::internal)?
    else {
        return Ok(None);
    };
    sigma_dal::repo::RepositoryRepository::new(state.db.clone())
        .by_name(&namespace.id, repository_name)
        .await
        .map_err(DistributionError::internal)
}

/// Blob row lookup used by GET/HEAD/DELETE.
pub(crate) async fn find_blob(
    state: &DistributionState,
    digest: &str,
) -> Result<Option<sigma_core::model::Blob>, DistributionError> {
    BlobRepository::new(state.db.clone())
        .by_digest(digest)
        .await
        .map_err(DistributionError::internal)
}

pub(crate) fn set_digest_headers(response: &mut Response, digest: &str) {
    if let Ok(value) = HeaderValue::from_str(digest) {
        response.headers_mut().insert(
            header::HeaderName::from_static("docker-content-digest"),
            value,
        );
    }
}

pub(crate) fn content_type_or_default(content_type: &str) -> HeaderValue {
    HeaderValue::from_str(content_type)
        .unwrap_or_else(|_| HeaderValue::from_static("application/octet-stream"))
}
