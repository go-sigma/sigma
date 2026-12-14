//! Repository and tag endpoints.

use axum::Extension;
use axum::Json;
use axum::extract::{Path, Query, State};
use axum::http::StatusCode;
use serde::Deserialize;
use serde_json::json;

use sigma_core::authz::Action;
use sigma_core::error::{ApiError, Result, codes};
use sigma_core::model::{Namespace, Repository};
use sigma_core::utils::validate_repository;
use sigma_dal::repo::PatchRepository;

use super::namespaces::ListQuery;
use crate::dto::{IdResponse, RepositoryItem, TagItem, repository_item};
use crate::{AppState, CurrentUser, authorize_namespace, map_dal, namespace_by_id, require_user};

async fn repository_by_id(
    state: &AppState,
    namespace: &Namespace,
    repository_id: &str,
) -> Result<Repository> {
    let repository = sigma_dal::repo::RepositoryRepository::new(state.db.clone())
        .by_id(repository_id)
        .await
        .map_err(map_dal)?
        .ok_or_else(|| ApiError::not_found(codes::REPOSITORY_NOT_FOUND, "repository not found"))?;
    if repository.namespace_id != namespace.id {
        return Err(ApiError::not_found(
            codes::REPOSITORY_NOT_FOUND,
            "repository does not belong to this namespace",
        ));
    }
    Ok(repository)
}

pub async fn list(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Path(namespace_id): Path<String>,
    Query(query): Query<ListQuery>,
) -> Result<Json<serde_json::Value>> {
    let user = require_user(user)?;
    let namespace = namespace_by_id(&state, &namespace_id).await?;
    authorize_namespace(&state, &user, &namespace, Action::Read).await?;
    let page = sigma_dal::repo::RepositoryRepository::new(state.db.clone())
        .list(&namespace.id, query.name.as_deref(), &query.pagination())
        .await
        .map_err(map_dal)?;
    let items: Vec<RepositoryItem> = page
        .items
        .into_iter()
        .map(|repository| repository_item(repository, namespace.visibility))
        .collect();
    Ok(Json(json!({ "total": page.total, "items": items })))
}

#[derive(Debug, Deserialize)]
pub struct CreateRepositoryRequest {
    pub name: String,
    pub description: Option<String>,
    pub size_limit: Option<i64>,
    pub tag_limit: Option<i64>,
}

pub async fn create(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Path(namespace_id): Path<String>,
    Json(request): Json<CreateRepositoryRequest>,
) -> Result<(StatusCode, Json<IdResponse>)> {
    let user = require_user(user)?;
    let namespace = namespace_by_id(&state, &namespace_id).await?;
    authorize_namespace(&state, &user, &namespace, Action::Write).await?;
    validate_repository(&request.name)
        .map_err(|error| ApiError::bad_request(codes::INVALID_ARGUMENT, error))?;
    let repository = sigma_dal::repo::RepositoryRepository::new(state.db.clone())
        .create(
            &namespace.id,
            &request.name,
            request.description.as_deref(),
            request.size_limit.unwrap_or(0),
            request.tag_limit.unwrap_or(0),
        )
        .await
        .map_err(map_dal)?;
    state
        .namespaces()
        .adjust_counts(&namespace.id, 1, 0, 0)
        .await
        .map_err(map_dal)?;
    Ok((StatusCode::CREATED, Json(IdResponse { id: repository.id })))
}

pub async fn get(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Path((namespace_id, repository_id)): Path<(String, String)>,
) -> Result<Json<RepositoryItem>> {
    let user = require_user(user)?;
    let namespace = namespace_by_id(&state, &namespace_id).await?;
    authorize_namespace(&state, &user, &namespace, Action::Read).await?;
    let repository = repository_by_id(&state, &namespace, &repository_id).await?;
    Ok(Json(repository_item(repository, namespace.visibility)))
}

#[derive(Debug, Deserialize)]
pub struct UpdateRepositoryRequest {
    pub description: Option<String>,
    pub overview: Option<String>,
    pub size_limit: Option<i64>,
    pub tag_limit: Option<i64>,
}

pub async fn update(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Path((namespace_id, repository_id)): Path<(String, String)>,
    Json(request): Json<UpdateRepositoryRequest>,
) -> Result<StatusCode> {
    let user = require_user(user)?;
    let namespace = namespace_by_id(&state, &namespace_id).await?;
    authorize_namespace(&state, &user, &namespace, Action::Write).await?;
    let repository = repository_by_id(&state, &namespace, &repository_id).await?;
    sigma_dal::repo::RepositoryRepository::new(state.db.clone())
        .update(
            &repository.id,
            &PatchRepository {
                description: request.description,
                overview: request.overview,
                size_limit: request.size_limit,
                tag_limit: request.tag_limit,
            },
        )
        .await
        .map_err(map_dal)?;
    Ok(StatusCode::NO_CONTENT)
}

pub async fn delete(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Path((namespace_id, repository_id)): Path<(String, String)>,
) -> Result<StatusCode> {
    let user = require_user(user)?;
    let namespace = namespace_by_id(&state, &namespace_id).await?;
    authorize_namespace(&state, &user, &namespace, Action::Delete).await?;
    let repository = repository_by_id(&state, &namespace, &repository_id).await?;
    sigma_dal::repo::RepositoryRepository::new(state.db.clone())
        .soft_delete(&repository.id)
        .await
        .map_err(map_dal)?;
    state
        .namespaces()
        .adjust_counts(&namespace.id, -1, -repository.tag_count, -repository.size)
        .await
        .map_err(map_dal)?;
    Ok(StatusCode::NO_CONTENT)
}

pub async fn list_tags(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Path((namespace_id, repository_id)): Path<(String, String)>,
    Query(query): Query<ListQuery>,
) -> Result<Json<serde_json::Value>> {
    let user = require_user(user)?;
    let namespace = namespace_by_id(&state, &namespace_id).await?;
    authorize_namespace(&state, &user, &namespace, Action::Read).await?;
    let repository = repository_by_id(&state, &namespace, &repository_id).await?;
    let page = sigma_dal::repo::TagRepository::new(state.db.clone())
        .list(&repository.id, &query.pagination())
        .await
        .map_err(map_dal)?;
    let items: Vec<TagItem> = page.items.into_iter().map(Into::into).collect();
    Ok(Json(json!({ "total": page.total, "items": items })))
}

pub async fn get_tag(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Path((namespace_id, repository_id, tag_id)): Path<(String, String, String)>,
) -> Result<Json<TagItem>> {
    let user = require_user(user)?;
    let namespace = namespace_by_id(&state, &namespace_id).await?;
    authorize_namespace(&state, &user, &namespace, Action::Read).await?;
    let repository = repository_by_id(&state, &namespace, &repository_id).await?;
    let tag = sigma_dal::repo::TagRepository::new(state.db.clone())
        .by_id(&tag_id)
        .await
        .map_err(map_dal)?
        .filter(|tag| tag.repository_id == repository.id)
        .ok_or_else(|| ApiError::not_found(codes::TAG_NOT_FOUND, "tag not found"))?;
    Ok(Json(tag.into()))
}

pub async fn delete_tag(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Path((namespace_id, repository_id, tag_id)): Path<(String, String, String)>,
) -> Result<StatusCode> {
    let user = require_user(user)?;
    let namespace = namespace_by_id(&state, &namespace_id).await?;
    authorize_namespace(&state, &user, &namespace, Action::Delete).await?;
    let repository = repository_by_id(&state, &namespace, &repository_id).await?;
    let tag = sigma_dal::repo::TagRepository::new(state.db.clone())
        .by_id(&tag_id)
        .await
        .map_err(map_dal)?
        .filter(|tag| tag.repository_id == repository.id)
        .ok_or_else(|| ApiError::not_found(codes::TAG_NOT_FOUND, "tag not found"))?;
    sigma_dal::repo::TagRepository::new(state.db.clone())
        .soft_delete(&tag.id)
        .await
        .map_err(map_dal)?;
    sigma_dal::repo::RepositoryRepository::new(state.db.clone())
        .adjust_counts(&repository.id, -1, 0)
        .await
        .map_err(map_dal)?;
    state
        .namespaces()
        .adjust_counts(&namespace.id, 0, -1, 0)
        .await
        .map_err(map_dal)?;
    Ok(StatusCode::NO_CONTENT)
}
