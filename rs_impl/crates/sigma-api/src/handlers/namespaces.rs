//! Namespace and membership endpoints.

use axum::Extension;
use axum::Json;
use axum::extract::{Path, Query, State};
use axum::http::StatusCode;
use serde::Deserialize;
use serde_json::json;

use sigma_core::authz::Action;
use sigma_core::error::{ApiError, Result, codes};
use sigma_core::model::{NamespaceRole, Pagination, SortMethod, Visibility};
use sigma_core::utils::validate_namespace;
use sigma_dal::repo::{NewNamespace, PatchNamespace};

use crate::dto::{IdResponse, MemberItem, NamespaceItem};
use crate::{AppState, CurrentUser, authorize_namespace, map_dal, namespace_by_id, require_user};

#[derive(Debug, Deserialize, Default)]
pub struct ListQuery {
    pub page: Option<i64>,
    pub limit: Option<i64>,
    pub sort: Option<String>,
    pub method: Option<String>,
    pub name: Option<String>,
}

impl ListQuery {
    pub(crate) fn pagination(&self) -> Pagination {
        Pagination {
            page: self.page,
            limit: self.limit,
            sort: self.sort.clone(),
            method: self.method.as_deref().and_then(|method| match method {
                "asc" => Some(SortMethod::Asc),
                "desc" => Some(SortMethod::Desc),
                _ => None,
            }),
        }
    }
}

#[derive(Debug, Deserialize)]
pub struct CreateNamespaceRequest {
    pub name: String,
    pub description: Option<String>,
    pub size_limit: Option<i64>,
    pub repository_limit: Option<i64>,
    pub tag_limit: Option<i64>,
    pub visibility: Option<Visibility>,
}

#[derive(Debug, Deserialize)]
pub struct UpdateNamespaceRequest {
    pub description: Option<String>,
    pub overview: Option<String>,
    pub size_limit: Option<i64>,
    pub repository_limit: Option<i64>,
    pub tag_limit: Option<i64>,
    pub visibility: Option<Visibility>,
}

pub async fn list(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Query(query): Query<ListQuery>,
) -> Result<Json<serde_json::Value>> {
    let user = require_user(user)?;
    let page = state
        .namespaces()
        .list(query.name.as_deref(), &query.pagination())
        .await
        .map_err(map_dal)?;
    let mut items = Vec::new();
    for namespace in page.items {
        let visible = namespace.visibility == Visibility::Public
            || user.is_admin()
            || state
                .namespaces()
                .member_role(&namespace.id, &user.id)
                .await
                .map_err(map_dal)?
                .is_some();
        if visible {
            items.push(NamespaceItem::from(namespace));
        }
    }
    Ok(Json(json!({ "total": page.total, "items": items })))
}

pub async fn hot(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
) -> Result<Json<serde_json::Value>> {
    let _ = require_user(user)?;
    let page = state
        .namespaces()
        .list(
            None,
            &Pagination {
                limit: Some(10),
                ..Default::default()
            },
        )
        .await
        .map_err(map_dal)?;
    let items: Vec<NamespaceItem> = page
        .items
        .into_iter()
        .filter(|namespace| namespace.visibility == Visibility::Public)
        .map(Into::into)
        .collect();
    Ok(Json(json!({ "items": items })))
}

pub async fn create(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Json(request): Json<CreateNamespaceRequest>,
) -> Result<(StatusCode, Json<IdResponse>)> {
    let user = require_user(user)?;
    validate_namespace(&request.name)
        .map_err(|error| ApiError::bad_request(codes::INVALID_ARGUMENT, error))?;
    let visibility = request.visibility.unwrap_or_else(|| {
        state
            .config
            .namespace
            .visibility
            .parse()
            .unwrap_or(Visibility::Public)
    });
    let namespace = state
        .namespaces()
        .create(NewNamespace {
            name: request.name,
            description: request.description,
            visibility,
            size_limit: request.size_limit.unwrap_or(0),
            repository_limit: request.repository_limit.unwrap_or(0),
            tag_limit: request.tag_limit.unwrap_or(0),
        })
        .await
        .map_err(map_dal)?;
    state
        .namespaces()
        .add_member(&namespace.id, &user.id, NamespaceRole::Admin)
        .await
        .map_err(map_dal)?;
    Ok((StatusCode::CREATED, Json(IdResponse { id: namespace.id })))
}

pub async fn get(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Path(namespace_id): Path<String>,
) -> Result<Json<NamespaceItem>> {
    let user = require_user(user)?;
    let namespace = namespace_by_id(&state, &namespace_id).await?;
    authorize_namespace(&state, &user, &namespace, Action::Read).await?;
    Ok(Json(namespace.into()))
}

pub async fn update(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Path(namespace_id): Path<String>,
    Json(request): Json<UpdateNamespaceRequest>,
) -> Result<StatusCode> {
    let user = require_user(user)?;
    let namespace = namespace_by_id(&state, &namespace_id).await?;
    authorize_namespace(&state, &user, &namespace, Action::Write).await?;
    state
        .namespaces()
        .update(
            &namespace.id,
            &PatchNamespace {
                description: request.description,
                overview: request.overview,
                visibility: request.visibility,
                size_limit: request.size_limit,
                repository_limit: request.repository_limit,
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
    Path(namespace_id): Path<String>,
) -> Result<StatusCode> {
    let user = require_user(user)?;
    let namespace = namespace_by_id(&state, &namespace_id).await?;
    authorize_namespace(&state, &user, &namespace, Action::ManageMembers).await?;
    state
        .namespaces()
        .soft_delete(&namespace.id)
        .await
        .map_err(map_dal)?;
    Ok(StatusCode::NO_CONTENT)
}

pub async fn list_members(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Path(namespace_id): Path<String>,
    Query(query): Query<ListQuery>,
) -> Result<Json<serde_json::Value>> {
    let user = require_user(user)?;
    let namespace = namespace_by_id(&state, &namespace_id).await?;
    authorize_namespace(&state, &user, &namespace, Action::Read).await?;
    let page = state
        .namespaces()
        .list_members(&namespace.id, &query.pagination())
        .await
        .map_err(map_dal)?;
    let items: Vec<MemberItem> = page.items.into_iter().map(Into::into).collect();
    Ok(Json(json!({ "total": page.total, "items": items })))
}

#[derive(Debug, Deserialize)]
pub struct AddMemberRequest {
    pub user_id: String,
    pub role: NamespaceRole,
}

pub async fn add_member(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Path(namespace_id): Path<String>,
    Json(request): Json<AddMemberRequest>,
) -> Result<(StatusCode, Json<IdResponse>)> {
    let user = require_user(user)?;
    let namespace = namespace_by_id(&state, &namespace_id).await?;
    authorize_namespace(&state, &user, &namespace, Action::ManageMembers).await?;
    let target = state
        .users()
        .by_id(&request.user_id)
        .await
        .map_err(map_dal)?
        .ok_or_else(|| ApiError::not_found(codes::USER_NOT_FOUND, "user not found"))?;
    state
        .namespaces()
        .add_member(&namespace.id, &target.id, request.role)
        .await
        .map_err(map_dal)?;
    Ok((StatusCode::CREATED, Json(IdResponse { id: target.id })))
}

#[derive(Debug, Deserialize)]
pub struct UpdateMemberRequest {
    pub role: NamespaceRole,
}

pub async fn update_member(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Path((namespace_id, user_id)): Path<(String, String)>,
    Json(request): Json<UpdateMemberRequest>,
) -> Result<StatusCode> {
    let user = require_user(user)?;
    let namespace = namespace_by_id(&state, &namespace_id).await?;
    authorize_namespace(&state, &user, &namespace, Action::ManageMembers).await?;
    state
        .namespaces()
        .add_member(&namespace.id, &user_id, request.role)
        .await
        .map_err(map_dal)?;
    Ok(StatusCode::NO_CONTENT)
}

pub async fn delete_member(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Path((namespace_id, user_id)): Path<(String, String)>,
) -> Result<StatusCode> {
    let user = require_user(user)?;
    let namespace = namespace_by_id(&state, &namespace_id).await?;
    authorize_namespace(&state, &user, &namespace, Action::ManageMembers).await?;
    state
        .namespaces()
        .remove_member(&namespace.id, &user_id)
        .await
        .map_err(map_dal)?;
    Ok(StatusCode::NO_CONTENT)
}

pub async fn member_self(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Path(namespace_id): Path<String>,
) -> Result<Json<serde_json::Value>> {
    let user = require_user(user)?;
    let namespace = namespace_by_id(&state, &namespace_id).await?;
    let role = state
        .namespaces()
        .member_role(&namespace.id, &user.id)
        .await
        .map_err(map_dal)?;
    Ok(Json(json!({
        "namespace_id": namespace.id,
        "user_id": user.id,
        "role": role.map(|role| role.as_str().to_string()),
    })))
}
