//! User endpoints.

use axum::Extension;
use axum::Json;
use axum::body::Body;
use axum::extract::{Query, State};
use axum::http::StatusCode;
use axum::response::IntoResponse;
use serde::Deserialize;
use serde_json::json;

use sigma_core::auth::{hash_password, validate_password, verify_password};
use sigma_core::error::{ApiError, codes};
use sigma_core::model::Pagination;
use sigma_core::utils::validate_username;

use crate::dto::{LoginRequest, LoginResponse, MessageResponse, SelfResponse, ts};
use crate::{AppState, CurrentUser, map_dal, read_json, require_user};

#[derive(Debug, Deserialize, Default)]
pub struct PageQuery {
    pub page: Option<i64>,
    pub limit: Option<i64>,
}

impl PageQuery {
    fn pagination(&self) -> Pagination {
        Pagination {
            page: self.page,
            limit: self.limit,
            ..Default::default()
        }
    }
}

pub async fn login(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    body: Body,
) -> Result<Json<LoginResponse>, ApiError> {
    let user = match user {
        Some(Extension(CurrentUser(user))) => user,
        None => {
            let limit = state.config.http.body_limit.default.max(1);
            let request: LoginRequest = read_json(body, limit).await?;
            let Some(user) = state
                .users()
                .by_username(&request.username)
                .await
                .map_err(map_dal)?
            else {
                return Err(ApiError::unauthorized("invalid username or password"));
            };
            let Some(hash) = user.password.as_deref() else {
                return Err(ApiError::unauthorized("invalid username or password"));
            };
            if !verify_password(&request.password, hash) {
                return Err(ApiError::unauthorized("invalid username or password"));
            }
            let _ = state.users().touch_login(&user.id).await;
            user
        }
    };
    let pair = state.tokens.issue(&user).map_err(ApiError::internal)?;
    Ok(Json(LoginResponse {
        refresh_token: pair.refresh_token,
        token: pair.token,
        id: user.id.clone(),
        email: user.display_email(),
        username: user.username.clone(),
        password_change_required: user.password_change_required,
    }))
}

pub async fn logout() -> Json<MessageResponse> {
    Json(MessageResponse {
        message: "logged out".to_string(),
    })
}

pub async fn self_get(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
) -> Result<Json<SelfResponse>, ApiError> {
    let user = require_user(user)?;
    let fresh = state
        .users()
        .by_id(&user.id)
        .await
        .map_err(map_dal)?
        .ok_or_else(|| ApiError::not_found(codes::USER_NOT_FOUND, "user not found"))?;
    Ok(Json(fresh.into()))
}

#[derive(Debug, Deserialize)]
pub struct SelfUpdateRequest {
    pub username: Option<String>,
    pub email: Option<String>,
}

pub async fn self_update(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Json(request): Json<SelfUpdateRequest>,
) -> Result<Json<SelfResponse>, ApiError> {
    let user = require_user(user)?;
    if let Some(username) = &request.username {
        validate_username(username)
            .map_err(|error| ApiError::bad_request(codes::INVALID_ARGUMENT, error))?;
    }
    state
        .users()
        .update_profile(
            &user.id,
            request.username.as_deref(),
            request.email.as_deref(),
        )
        .await
        .map_err(map_dal)?;
    let fresh = state
        .users()
        .by_id(&user.id)
        .await
        .map_err(map_dal)?
        .expect("user exists");
    Ok(Json(fresh.into()))
}

#[derive(Debug, Deserialize)]
pub struct ResetPasswordRequest {
    pub password: String,
}

pub async fn self_reset_password(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Json(request): Json<ResetPasswordRequest>,
) -> Result<impl IntoResponse, ApiError> {
    let user = require_user(user)?;
    validate_password(&request.password)
        .map_err(|error| ApiError::bad_request(codes::INVALID_ARGUMENT, error))?;
    let hash = hash_password(&request.password).map_err(ApiError::internal)?;
    state
        .users()
        .update_password(&user.id, &hash)
        .await
        .map_err(map_dal)?;
    Ok((
        StatusCode::OK,
        Json(MessageResponse {
            message: "password updated".to_string(),
        }),
    ))
}

#[derive(Debug, serde::Serialize)]
struct UserItem {
    id: String,
    username: String,
    email: String,
    role: String,
    status: String,
    created_at: String,
    updated_at: String,
}

pub async fn list(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Query(query): Query<PageQuery>,
) -> Result<Json<serde_json::Value>, ApiError> {
    let user = require_user(user)?;
    if !user.is_admin() {
        return Err(ApiError::forbidden("administrator role required"));
    }
    let page = state
        .users()
        .list(&query.pagination())
        .await
        .map_err(map_dal)?;
    let items: Vec<UserItem> = page
        .items
        .into_iter()
        .map(|user| UserItem {
            email: user.display_email(),
            id: user.id,
            username: user.username,
            role: user.role.as_str().to_string(),
            status: user.status.as_str().to_string(),
            created_at: ts(user.created_at),
            updated_at: ts(user.updated_at),
        })
        .collect();
    Ok(Json(json!({ "total": page.total, "items": items })))
}
