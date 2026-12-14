//! Route table and OpenAPI document.

mod daemons;
mod namespaces;
mod repositories;
mod systems;
mod users;

use axum::Router;
use axum::routing::{get, post, put};
use serde_json::{Value, json};

use crate::AppState;

/// `/api/v1` router.
pub fn router() -> Router<AppState> {
    Router::new()
        .route("/systems/version", get(systems::version))
        .route("/systems/endpoint", get(systems::endpoint))
        .route("/systems/config", get(systems::config))
        .route("/users/login", post(users::login))
        .route("/users/logout", post(users::logout))
        .route("/users/self", get(users::self_get).put(users::self_update))
        .route(
            "/users/self/reset-password",
            put(users::self_reset_password),
        )
        .route("/users", get(users::list))
        .route("/users/", get(users::list))
        .route(
            "/namespaces",
            get(namespaces::list).post(namespaces::create),
        )
        .route(
            "/namespaces/",
            get(namespaces::list).post(namespaces::create),
        )
        .route("/namespaces/hot", get(namespaces::hot))
        .route(
            "/namespaces/{namespace_id}",
            get(namespaces::get)
                .put(namespaces::update)
                .delete(namespaces::delete),
        )
        .route(
            "/namespaces/{namespace_id}/members",
            get(namespaces::list_members).post(namespaces::add_member),
        )
        .route(
            "/namespaces/{namespace_id}/members/",
            get(namespaces::list_members).post(namespaces::add_member),
        )
        .route(
            "/namespaces/{namespace_id}/members/self",
            get(namespaces::member_self),
        )
        .route(
            "/namespaces/{namespace_id}/members/{user_id}",
            put(namespaces::update_member).delete(namespaces::delete_member),
        )
        .route(
            "/namespaces/{namespace_id}/repositories",
            get(repositories::list).post(repositories::create),
        )
        .route(
            "/namespaces/{namespace_id}/repositories/",
            get(repositories::list).post(repositories::create),
        )
        .route(
            "/namespaces/{namespace_id}/repositories/{repository_id}",
            get(repositories::get)
                .put(repositories::update)
                .delete(repositories::delete),
        )
        .route(
            "/namespaces/{namespace_id}/repositories/{repository_id}/tags",
            get(repositories::list_tags),
        )
        .route(
            "/namespaces/{namespace_id}/repositories/{repository_id}/tags/",
            get(repositories::list_tags),
        )
        .route(
            "/namespaces/{namespace_id}/repositories/{repository_id}/tags/{tag_id}",
            get(repositories::get_tag).delete(repositories::delete_tag),
        )
        .route("/daemons", get(daemons::list))
        .route("/daemons/", get(daemons::list))
        .route("/daemons/{kind}/{namespace_id}", put(daemons::update_rule))
        .route("/daemons/{kind}/{namespace_id}/", put(daemons::update_rule))
        .route(
            "/daemons/{kind}/{namespace_id}/runners",
            get(daemons::list_runners).post(daemons::trigger_runner),
        )
        .route(
            "/daemons/{kind}/{namespace_id}/runners/",
            get(daemons::list_runners).post(daemons::trigger_runner),
        )
        .route(
            "/daemons/{kind}/{namespace_id}/runners/{runner_id}/records",
            get(daemons::list_records),
        )
        .route(
            "/daemons/{kind}/{namespace_id}/runners/{runner_id}/records/",
            get(daemons::list_records),
        )
}

/// Minimal OpenAPI document covering the implemented surface.
pub fn openapi() -> Value {
    let mut paths = serde_json::Map::new();
    for (path, methods) in [
        ("/systems/version", vec!["get"]),
        ("/systems/endpoint", vec!["get"]),
        ("/systems/config", vec!["get"]),
        ("/users/login", vec!["post"]),
        ("/users/self", vec!["get", "put"]),
        ("/namespaces/", vec!["get", "post"]),
        ("/namespaces/{namespace_id}", vec!["get", "put", "delete"]),
        ("/namespaces/{namespace_id}/members/", vec!["get", "post"]),
        (
            "/namespaces/{namespace_id}/repositories/",
            vec!["get", "post"],
        ),
        (
            "/namespaces/{namespace_id}/repositories/{repository_id}/tags/",
            vec!["get"],
        ),
        ("/daemons/", vec!["get"]),
        ("/daemons/{kind}/{namespace_id}/", vec!["put"]),
        (
            "/daemons/{kind}/{namespace_id}/runners/",
            vec!["get", "post"],
        ),
        (
            "/daemons/{kind}/{namespace_id}/runners/{runner_id}/records/",
            vec!["get"],
        ),
    ] {
        let mut item = serde_json::Map::new();
        for method in methods {
            item.insert(
                method.to_string(),
                json!({
                    "responses": {
                        "200": {"description": "ok"},
                        "401": {"description": "unauthorized"},
                        "404": {"description": "not found"}
                    }
                }),
            );
        }
        paths.insert(path.to_string(), Value::Object(item));
    }
    json!({
        "swagger": "2.0",
        "info": {
            "title": "sigma",
            "version": sigma_core::consts::VERSION,
            "description": "sigma OCI registry API (Rust implementation)"
        },
        "basePath": "/api/v1",
        "schemes": ["http", "https"],
        "securityDefinitions": {
            "BasicAuth": {"type": "basic"},
            "BearerAuth": {"type": "apiKey", "name": "Authorization", "in": "header"}
        },
        "paths": paths
    })
}
