//! Daemon GC rule endpoints.

use axum::Extension;
use axum::Json;
use axum::extract::{Path, Query, State};
use axum::http::StatusCode;
use serde::Deserialize;
use serde_json::json;

use sigma_core::authz::Action;
use sigma_core::error::{ApiError, Result, codes};
use sigma_core::model::{GcRuleType, Pagination, RetentionRuleType, SortMethod, User};

use super::namespaces::ListQuery;
use crate::dto::{DaemonGcRuleItem, ListRulesResponse, RecordItem, RunnerItem};
use crate::{
    AppState, CurrentUser, authorize_namespace, map_daemon, map_dal, namespace_by_id, require_user,
};

fn parse_kind(raw: &str) -> Result<GcRuleType> {
    match raw {
        "gc-repository" => Ok(GcRuleType::Repository),
        "gc-artifact" => Ok(GcRuleType::Artifact),
        "gc-blob" => Ok(GcRuleType::Blob),
        "gc-tag" => Ok(GcRuleType::Tag),
        other => Err(ApiError::not_found(
            codes::RULE_NOT_FOUND,
            format!("unknown daemon task type {other:?}"),
        )),
    }
}

/// `""`, `"0"` and `"global"` select the global scope; anything else is a
/// namespace id. Global rules are administrator-only.
async fn resolve_scope(
    state: &AppState,
    raw: &str,
    user: &User,
    action: Action,
) -> Result<Option<String>> {
    let raw = raw.trim();
    if raw.is_empty() || raw == "0" || raw == "global" {
        if !user.is_admin() {
            return Err(ApiError::forbidden(
                "global daemon tasks require the administrator role",
            ));
        }
        return Ok(None);
    }
    let namespace = namespace_by_id(state, raw).await?;
    authorize_namespace(state, user, &namespace, action).await?;
    Ok(Some(namespace.id))
}

#[derive(Debug, Deserialize, Default)]
pub struct ListRulesQuery {
    pub namespace_id: Option<String>,
}

pub async fn list(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Query(query): Query<ListRulesQuery>,
) -> Result<Json<ListRulesResponse>> {
    let user = require_user(user)?;
    let scope = resolve_scope(
        &state,
        query.namespace_id.as_deref().unwrap_or(""),
        &user,
        Action::Read,
    )
    .await?;
    let rules = state
        .gc
        .list_rules(scope.as_deref())
        .await
        .map_err(map_daemon)?;
    let items = rules
        .into_iter()
        .map(|(rule, latest)| DaemonGcRuleItem::from_rule(rule, latest))
        .collect();
    Ok(Json(ListRulesResponse { items }))
}

#[derive(Debug, Deserialize, Default)]
pub struct UpdateGcRuleRequest {
    #[serde(default)]
    pub retention_day: i64,
    #[serde(default)]
    pub cron_enabled: bool,
    pub cron_rule: Option<String>,
    pub retention_rule_type: Option<RetentionRuleType>,
    pub retention_rule_amount: Option<i64>,
    pub retention_pattern: Option<String>,
}

pub async fn update_rule(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Path((kind, namespace_id)): Path<(String, String)>,
    Json(request): Json<UpdateGcRuleRequest>,
) -> Result<Json<DaemonGcRuleItem>> {
    let user = require_user(user)?;
    let kind = parse_kind(&kind)?;
    let scope = resolve_scope(&state, &namespace_id, &user, Action::ManageDaemons).await?;
    let rule = state
        .gc
        .update_rule(
            kind,
            scope.as_deref(),
            request.retention_day,
            request.cron_enabled,
            request.cron_rule.as_deref(),
            request
                .retention_rule_type
                .unwrap_or(RetentionRuleType::Day),
            request.retention_rule_amount.unwrap_or(0),
            request.retention_pattern.as_deref(),
        )
        .await
        .map_err(map_daemon)?;
    Ok(Json(DaemonGcRuleItem::from_rule(rule, None)))
}

pub async fn trigger_runner(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Path((kind, namespace_id)): Path<(String, String)>,
) -> Result<(StatusCode, Json<RunnerItem>)> {
    let user = require_user(user)?;
    let kind = parse_kind(&kind)?;
    let scope = resolve_scope(&state, &namespace_id, &user, Action::ManageDaemons).await?;
    let runner = state
        .gc
        .trigger(kind, scope.as_deref())
        .await
        .map_err(map_daemon)?;
    Ok((StatusCode::CREATED, Json(runner.into())))
}

pub async fn list_runners(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Path((kind, namespace_id)): Path<(String, String)>,
    Query(query): Query<ListQuery>,
) -> Result<Json<serde_json::Value>> {
    let user = require_user(user)?;
    let kind = parse_kind(&kind)?;
    let scope = resolve_scope(&state, &namespace_id, &user, Action::Read).await?;
    let Some(rule) = state
        .gc
        .state()
        .rules()
        .get_rule(kind, scope.as_deref())
        .await
        .map_err(map_dal)?
    else {
        return Ok(Json(json!({ "total": 0, "items": [] })));
    };
    let page = state
        .gc
        .list_runners(&rule.id, &pagination(&query))
        .await
        .map_err(map_daemon)?;
    let items: Vec<RunnerItem> = page.items.into_iter().map(Into::into).collect();
    Ok(Json(json!({ "total": page.total, "items": items })))
}

pub async fn list_records(
    State(state): State<AppState>,
    user: Option<Extension<CurrentUser>>,
    Path((kind, namespace_id, runner_id)): Path<(String, String, String)>,
    Query(query): Query<ListQuery>,
) -> Result<Json<serde_json::Value>> {
    let user = require_user(user)?;
    let kind = parse_kind(&kind)?;
    let scope = resolve_scope(&state, &namespace_id, &user, Action::Read).await?;
    let rules = state.gc.state().rules();
    let runner = rules
        .get_runner(&runner_id)
        .await
        .map_err(map_dal)?
        .ok_or_else(|| ApiError::not_found(codes::RUNNER_NOT_FOUND, "daemon runner not found"))?;
    let rules_for_scope = state
        .gc
        .list_rules(scope.as_deref())
        .await
        .map_err(map_daemon)?;
    if !rules_for_scope
        .iter()
        .any(|(rule, _)| rule.id == runner.rule_id && rule.kind == kind)
    {
        return Err(ApiError::not_found(
            codes::RUNNER_NOT_FOUND,
            "daemon runner does not belong to this scope",
        ));
    }
    let page = state
        .gc
        .list_records(&runner_id, &pagination(&query))
        .await
        .map_err(map_daemon)?;
    let items: Vec<RecordItem> = page.items.into_iter().map(Into::into).collect();
    Ok(Json(json!({ "total": page.total, "items": items })))
}

fn pagination(query: &ListQuery) -> Pagination {
    Pagination {
        page: query.page,
        limit: query.limit,
        sort: query.sort.clone(),
        method: query.method.as_deref().and_then(|method| match method {
            "asc" => Some(SortMethod::Asc),
            "desc" => Some(SortMethod::Desc),
            _ => None,
        }),
    }
}
