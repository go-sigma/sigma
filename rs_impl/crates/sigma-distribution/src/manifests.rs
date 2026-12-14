//! Manifest GET/HEAD/PUT/DELETE.

use axum::body::{Body, to_bytes};
use axum::http::{HeaderMap, StatusCode, header};
use axum::response::{IntoResponse, Response};
use bytes::Bytes;
use serde_json::Value;
use sigma_core::utils::{sha256_digest, validate_digest};
use sigma_dal::repo::{ArtifactRepository, BlobRepository, TagRepository};

use crate::reference::{DistributionError, Reference};
use crate::{
    DistributionState, content_type_or_default, ensure_repository, find_repository,
    header as header_str, manifest_path, require_auth, set_digest_headers,
};

pub async fn get(
    state: &DistributionState,
    headers: &HeaderMap,
    name: &str,
    raw_reference: &str,
    head: bool,
) -> Result<Response, DistributionError> {
    let reference = Reference::parse(raw_reference)?;
    let Some(repository) = find_repository(state, name).await? else {
        return Err(DistributionError::manifest_unknown("repository not found"));
    };
    let artifacts = ArtifactRepository::new(state.db.clone());
    let artifact = match &reference {
        Reference::Digest(digest) => artifacts
            .by_digest(&repository.id, digest)
            .await
            .map_err(DistributionError::internal)?,
        Reference::Tag(tag) => {
            let tags = TagRepository::new(state.db.clone());
            match tags
                .by_name(&repository.id, tag)
                .await
                .map_err(DistributionError::internal)?
            {
                Some(tag) => artifacts
                    .by_id(&tag.artifact_id)
                    .await
                    .map_err(DistributionError::internal)?,
                None => None,
            }
        }
    };

    let Some(artifact) = artifact else {
        // Fall back to the configured upstream proxy.
        if state.config.proxy.enabled
            && let Some((bytes, content_type)) = crate::proxy::fetch_manifest(
                state,
                name,
                raw_reference,
                header_str(headers, "accept"),
            )
            .await?
        {
            return proxy_response(bytes, content_type, head);
        }
        return Err(DistributionError::manifest_unknown(format!(
            "manifest {raw_reference} not found"
        )));
    };

    let path = manifest_path(&repository.id, &artifact.digest);
    let bytes = state
        .storage
        .get(&path)
        .await
        .map_err(|error| DistributionError::manifest_unknown(error.to_string()))?;
    let digest = artifact.digest.clone();
    let content_type = artifact.content_type.clone();
    Ok(manifest_response(bytes, &content_type, &digest, head))
}

fn proxy_response(
    bytes: Bytes,
    content_type: String,
    head: bool,
) -> Result<Response, DistributionError> {
    let digest = sha256_digest(&bytes);
    Ok(manifest_response(bytes, &content_type, &digest, head))
}

fn manifest_response(bytes: Bytes, content_type: &str, digest: &str, head: bool) -> Response {
    let length = bytes.len();
    let body = if head {
        Body::empty()
    } else {
        Body::from(bytes)
    };
    let mut response = Response::new(body);
    *response.status_mut() = StatusCode::OK;
    response
        .headers_mut()
        .insert(header::CONTENT_TYPE, content_type_or_default(content_type));
    response
        .headers_mut()
        .insert(header::CONTENT_LENGTH, length.into());
    set_digest_headers(&mut response, digest);
    if let Ok(value) = axum::http::HeaderValue::from_str(digest) {
        response.headers_mut().insert(header::ETAG, value);
    }
    response
}

pub async fn put(
    state: &DistributionState,
    headers: &HeaderMap,
    name: &str,
    raw_reference: &str,
    body: Body,
) -> Result<Response, DistributionError> {
    let _user = require_auth(state, headers).await?;
    let reference = Reference::parse(raw_reference)?;
    let limit = state.config.http.body_limit.manifest.max(1);
    let bytes = to_bytes(body, limit)
        .await
        .map_err(|error| DistributionError::name_invalid(error.to_string()))?;
    let digest = sha256_digest(&bytes);
    if let Reference::Digest(expected) = &reference
        && expected != &digest
    {
        return Err(DistributionError::digest_invalid(format!(
            "manifest digest mismatch: expected {expected}, got {digest}"
        )));
    }
    validate_digest(&digest).map_err(DistributionError::digest_invalid)?;
    let (_namespace, repository) = ensure_repository(state, name).await?;
    let content_type = header_str(headers, "content-type")
        .unwrap_or("application/vnd.oci.image.manifest.v1+json")
        .to_string();
    let size = bytes.len() as i64;
    let artifacts = ArtifactRepository::new(state.db.clone());
    let artifact = artifacts
        .upsert_manifest(
            &repository.namespace_id,
            &repository.id,
            &digest,
            &content_type,
            size,
            size,
        )
        .await
        .map_err(DistributionError::internal)?;

    // Referrer / subject relationships and blob links.
    if let Ok(manifest) = serde_json::from_slice::<Value>(&bytes) {
        if let Some(subject_digest) = manifest
            .get("subject")
            .and_then(|subject| subject.get("digest"))
            .and_then(Value::as_str)
        {
            let subject = artifacts
                .by_digest(&repository.id, subject_digest)
                .await
                .map_err(DistributionError::internal)?;
            artifacts
                .set_referrer(
                    &artifact.id,
                    subject.as_ref().map(|artifact| artifact.id.as_str()),
                    subject_digest,
                )
                .await
                .map_err(DistributionError::internal)?;
        }
        let blobs = BlobRepository::new(state.db.clone());
        let mut layer_digests = Vec::new();
        if let Some(config_digest) = manifest
            .get("config")
            .and_then(|config| config.get("digest"))
            .and_then(Value::as_str)
        {
            layer_digests.push(config_digest);
        }
        if let Some(layers) = manifest.get("layers").and_then(Value::as_array) {
            for layer in layers {
                if let Some(layer_digest) = layer.get("digest").and_then(Value::as_str) {
                    layer_digests.push(layer_digest);
                }
            }
        }
        for layer_digest in layer_digests {
            if let Some(blob) = blobs
                .by_digest(layer_digest)
                .await
                .map_err(DistributionError::internal)?
            {
                artifacts
                    .link_blob(&artifact.id, &blob.id)
                    .await
                    .map_err(DistributionError::internal)?;
            }
        }
    }

    let path = manifest_path(&repository.id, &digest);
    state
        .storage
        .put(&path, bytes)
        .await
        .map_err(DistributionError::internal)?;

    if let Some(tag) = reference.as_tag() {
        let tags = TagRepository::new(state.db.clone());
        let created = tags
            .by_name(&repository.id, tag)
            .await
            .map_err(DistributionError::internal)?
            .is_none();
        tags.upsert(&repository.id, &artifact.id, tag, artifact.pushed_at)
            .await
            .map_err(DistributionError::internal)?;
        if created {
            sigma_dal::repo::RepositoryRepository::new(state.db.clone())
                .adjust_counts(&repository.id, 1, size)
                .await
                .map_err(DistributionError::internal)?;
            sigma_dal::repo::NamespaceRepository::new(state.db.clone())
                .adjust_counts(&repository.namespace_id, 0, 1, size)
                .await
                .map_err(DistributionError::internal)?;
        }
    }

    let mut response = StatusCode::CREATED.into_response();
    response.headers_mut().insert(
        header::LOCATION,
        format!("/v2/{name}/manifests/{digest}")
            .parse()
            .map_err(|_| DistributionError::internal("invalid location"))?,
    );
    set_digest_headers(&mut response, &digest);
    Ok(response)
}

pub async fn delete(
    state: &DistributionState,
    headers: &HeaderMap,
    name: &str,
    raw_reference: &str,
) -> Result<Response, DistributionError> {
    let _user = require_auth(state, headers).await?;
    let reference = Reference::parse(raw_reference)?;
    let Some(repository) = find_repository(state, name).await? else {
        return Err(DistributionError::manifest_unknown("repository not found"));
    };
    let artifacts = ArtifactRepository::new(state.db.clone());
    let artifact = match &reference {
        Reference::Digest(digest) => artifacts
            .by_digest(&repository.id, digest)
            .await
            .map_err(DistributionError::internal)?,
        Reference::Tag(tag) => {
            let tags = TagRepository::new(state.db.clone());
            match tags
                .by_name(&repository.id, tag)
                .await
                .map_err(DistributionError::internal)?
            {
                Some(tag) => artifacts
                    .by_id(&tag.artifact_id)
                    .await
                    .map_err(DistributionError::internal)?,
                None => None,
            }
        }
    };
    let Some(artifact) = artifact else {
        return Err(DistributionError::manifest_unknown("manifest not found"));
    };
    let tags = TagRepository::new(state.db.clone());
    for tag in tags
        .by_artifact(&artifact.id)
        .await
        .map_err(DistributionError::internal)?
    {
        tags.soft_delete(&tag.id)
            .await
            .map_err(DistributionError::internal)?;
    }
    artifacts
        .soft_delete(&artifact.id)
        .await
        .map_err(DistributionError::internal)?;
    let path = manifest_path(&repository.id, &artifact.digest);
    if let Err(error) = state.storage.delete(&path).await {
        tracing::warn!(%error, path, "delete manifest object");
    }
    Ok(StatusCode::ACCEPTED.into_response())
}
