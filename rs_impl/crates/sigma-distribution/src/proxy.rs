//! Upstream registry proxy.
//!
//! When `proxy.enabled` is set, a missing manifest is fetched from the
//! configured upstream and stored locally. Docker Hub's anonymous token flow
//! is handled explicitly; other upstreams use the configured basic auth.

use bytes::Bytes;
use serde_json::Value;

use crate::DistributionState;
use crate::reference::DistributionError;

const ACCEPT: &str = "application/vnd.oci.image.index.v1+json,application/vnd.oci.image.manifest.v1+json,application/vnd.docker.distribution.manifest.list.v2+json,application/vnd.docker.distribution.manifest.v2+json,application/vnd.oci.artifact.manifest.v1+json";

pub async fn fetch_manifest(
    state: &DistributionState,
    name: &str,
    reference: &str,
    accept: Option<&str>,
) -> Result<Option<(Bytes, String)>, DistributionError> {
    if !state.config.proxy.enabled {
        return Ok(None);
    }
    let endpoint = state.config.proxy.endpoint.trim_end_matches('/');
    if endpoint.is_empty() {
        return Ok(None);
    }
    let url = format!("{endpoint}/v2/{name}/manifests/{reference}");
    let accept = accept.unwrap_or(ACCEPT);

    let mut response = request(state, &url, accept, None).await?;
    if response.status() == reqwest::StatusCode::UNAUTHORIZED
        && state.config.proxy.username.is_empty()
        && endpoint.contains("docker.io")
        && let Some(token) = docker_hub_token(state, name).await?
    {
        response = request(state, &url, accept, Some(&token)).await?;
    }

    match response.status() {
        reqwest::StatusCode::OK => {
            let content_type = response
                .headers()
                .get(reqwest::header::CONTENT_TYPE)
                .and_then(|value| value.to_str().ok())
                .unwrap_or("application/vnd.oci.image.manifest.v1+json")
                .to_string();
            let bytes = response
                .bytes()
                .await
                .map_err(DistributionError::internal)?;
            Ok(Some((bytes, content_type)))
        }
        reqwest::StatusCode::NOT_FOUND => Ok(None),
        status => Err(DistributionError::new(
            axum::http::StatusCode::BAD_GATEWAY,
            "UNKNOWN",
            format!("upstream registry returned {status}"),
        )),
    }
}

async fn request(
    state: &DistributionState,
    url: &str,
    accept: &str,
    bearer: Option<&str>,
) -> Result<reqwest::Response, DistributionError> {
    let mut request = state.http.get(url).header(reqwest::header::ACCEPT, accept);
    if let Some(token) = bearer {
        request = request.bearer_auth(token);
    } else if !state.config.proxy.username.is_empty() {
        request = request.basic_auth(
            &state.config.proxy.username,
            Some(&state.config.proxy.password),
        );
    }
    request.send().await.map_err(DistributionError::internal)
}

/// Anonymous pull token for Docker Hub.
async fn docker_hub_token(
    state: &DistributionState,
    name: &str,
) -> Result<Option<String>, DistributionError> {
    let url = format!(
        "https://auth.docker.io/token?service=registry.docker.io&scope=repository:{name}:pull"
    );
    let response = state
        .http
        .get(url)
        .send()
        .await
        .map_err(DistributionError::internal)?;
    if !response.status().is_success() {
        return Ok(None);
    }
    let value: Value = response.json().await.map_err(DistributionError::internal)?;
    Ok(value
        .get("token")
        .and_then(Value::as_str)
        .map(ToString::to_string))
}
