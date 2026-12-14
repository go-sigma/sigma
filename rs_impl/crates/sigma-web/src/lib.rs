//! Static web UI.
//!
//! Serves the Vite build from `http.static.dir` with the same caching rules as
//! the Go implementation: `index.html` revalidates, fingerprinted `/assets/`
//! files are immutable, unknown extension-less routes fall back to the SPA,
//! and `/swagger/` is never treated as an SPA route.

use std::path::{Path, PathBuf};
use std::sync::Arc;

use axum::Router;
use axum::extract::{Request, State};
use axum::http::{HeaderValue, Method, StatusCode, header};
use axum::response::{IntoResponse, Response};
use axum::routing::any;
use percent_encoding::percent_decode_str;
use sigma_config::Config;

/// Static handler configuration.
#[derive(Debug, Clone)]
pub struct WebServer {
    root: PathBuf,
    spa: bool,
    cache_control: String,
    immutable_prefixes: Vec<String>,
    immutable_cache_control: String,
}

impl WebServer {
    pub fn new(config: &Config) -> Self {
        Self {
            root: PathBuf::from(&config.http.static_.dir),
            spa: config.http.static_.spa,
            cache_control: config.http.static_.cache_control.clone(),
            immutable_prefixes: config.http.static_.immutable_prefixes.clone(),
            immutable_cache_control: config.http.static_.immutable_cache_control.clone(),
        }
    }

    fn is_immutable(&self, path: &str) -> bool {
        self.immutable_prefixes
            .iter()
            .any(|prefix| path.starts_with(prefix))
    }

    fn cache_control_for(&self, path: &str) -> &str {
        if self.is_immutable(path) {
            &self.immutable_cache_control
        } else {
            &self.cache_control
        }
    }

    fn resolve(&self, raw: &str) -> Option<PathBuf> {
        let decoded = percent_decode_str(raw).decode_utf8().ok()?;
        let trimmed = decoded.trim_start_matches('/');
        if trimmed.contains('\\') || trimmed.contains('\0') {
            return None;
        }
        let mut path = self.root.clone();
        if trimmed.is_empty() {
            path.push("index.html");
            return Some(path);
        }
        for component in trimmed.split('/') {
            if component.is_empty() || component == "." || component == ".." {
                return None;
            }
            path.push(component);
        }
        Some(path)
    }
}

/// Build the static router. It is intended to be merged as the fallback of the
/// main application router.
pub fn router(config: &Config) -> Router {
    Router::new()
        .fallback(any(serve))
        .with_state(Arc::new(WebServer::new(config)))
}

async fn serve(State(server): State<Arc<WebServer>>, request: Request) -> Response {
    if request.method() != Method::GET && request.method() != Method::HEAD {
        return StatusCode::METHOD_NOT_ALLOWED.into_response();
    }
    let path = request.uri().path().to_string();
    let head = request.method() == Method::HEAD;
    let Some(file) = server.resolve(&path) else {
        return StatusCode::BAD_REQUEST.into_response();
    };
    match read_file(&file).await {
        Ok(bytes) => {
            let cache = server.cache_control_for(&path).to_string();
            file_response(&file, bytes, &cache, head)
        }
        Err(_) if server.spa && is_spa_route(&path) => {
            let index = server.root.join("index.html");
            match read_file(&index).await {
                Ok(bytes) => file_response(&index, bytes, &server.cache_control, head),
                Err(_) => StatusCode::NOT_FOUND.into_response(),
            }
        }
        Err(_) => StatusCode::NOT_FOUND.into_response(),
    }
}

async fn read_file(path: &Path) -> std::io::Result<Vec<u8>> {
    let metadata = tokio::fs::metadata(path).await?;
    if !metadata.is_file() {
        return Err(std::io::Error::new(
            std::io::ErrorKind::NotFound,
            "not a file",
        ));
    }
    tokio::fs::read(path).await
}

/// Unknown routes with a file extension are 404s; `/swagger/` never falls back.
fn is_spa_route(path: &str) -> bool {
    if path.starts_with("/swagger") {
        return false;
    }
    let last = path.rsplit('/').next().unwrap_or_default();
    !last.contains('.')
}

fn file_response(path: &Path, bytes: Vec<u8>, cache_control: &str, head: bool) -> Response {
    let content_type = mime_guess::from_path(path)
        .first_or_octet_stream()
        .to_string();
    let length = bytes.len();
    let body = if head {
        axum::body::Body::empty()
    } else {
        axum::body::Body::from(bytes)
    };
    let mut response = Response::new(body);
    *response.status_mut() = StatusCode::OK;
    if let Ok(value) = HeaderValue::from_str(&content_type) {
        response.headers_mut().insert(header::CONTENT_TYPE, value);
    }
    if let Ok(value) = HeaderValue::from_str(cache_control) {
        response.headers_mut().insert(header::CACHE_CONTROL, value);
    }
    response
        .headers_mut()
        .insert(header::CONTENT_LENGTH, length.into());
    response
}

/// Whether the static UI is configured to be served in-process.
pub fn enabled(config: &Config) -> bool {
    config.http.static_.enabled
}

#[cfg(test)]
mod tests {
    use super::*;
    use axum::body::Body;
    use axum::http::Request as HttpRequest;
    use tower::ServiceExt;

    fn config(dir: &Path) -> Config {
        let mut config = Config::default();
        config.http.static_.enabled = true;
        config.http.static_.dir = dir.display().to_string();
        config
    }

    #[tokio::test]
    async fn serves_assets_and_spa_fallback() {
        let dir = tempfile::tempdir().unwrap();
        std::fs::create_dir_all(dir.path().join("assets")).unwrap();
        std::fs::write(dir.path().join("index.html"), "<html>app</html>").unwrap();
        std::fs::write(dir.path().join("assets/app-123.js"), "console.log(1)").unwrap();
        let app = router(&config(dir.path()));

        let response = app
            .clone()
            .oneshot(
                HttpRequest::builder()
                    .uri("/assets/app-123.js")
                    .body(Body::empty())
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::OK);
        assert_eq!(
            response.headers().get(header::CACHE_CONTROL).unwrap(),
            "public, max-age=31536000, immutable"
        );

        let response = app
            .clone()
            .oneshot(
                HttpRequest::builder()
                    .uri("/namespaces/1")
                    .body(Body::empty())
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::OK);

        let response = app
            .oneshot(
                HttpRequest::builder()
                    .uri("/swagger/missing.css")
                    .body(Body::empty())
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::NOT_FOUND);
    }

    #[test]
    fn rejects_traversal() {
        let server = WebServer::new(&config(Path::new("/srv")));
        assert!(server.resolve("/../etc/passwd").is_none());
        assert!(server.resolve("/a//b").is_none());
        assert!(server.resolve("/assets/%2e%2e/x").is_none());
    }
}
