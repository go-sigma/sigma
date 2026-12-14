//! Blob upload, download and deletion.

use std::path::{Path, PathBuf};

use axum::body::Body;
use axum::http::{HeaderMap, HeaderValue, StatusCode, Uri, header};
use axum::response::{IntoResponse, Response};
use futures_util::StreamExt;
use percent_encoding::percent_decode_str;
use sha2::{Digest, Sha256};
use sigma_core::utils::{now_millis, uuid_v7, validate_digest};
use sigma_dal::repo::BlobRepository;
use tokio::io::{AsyncReadExt, AsyncWriteExt};

use crate::reference::DistributionError;
use crate::{
    DistributionState, UploadSession, blob_path, content_type_or_default, ensure_repository,
    find_blob, require_auth, set_digest_headers,
};

pub async fn get(
    state: &DistributionState,
    headers: &HeaderMap,
    _name: &str,
    digest: &str,
    head: bool,
) -> Result<Response, DistributionError> {
    validate_digest(digest).map_err(DistributionError::digest_invalid)?;
    let Some(blob) = find_blob(state, digest).await? else {
        return Err(DistributionError::blob_unknown(format!(
            "blob {digest} not found"
        )));
    };
    let path = blob_path(digest);
    let metadata = state
        .storage
        .stat(&path)
        .await
        .map_err(|error| DistributionError::blob_unknown(error.to_string()))?;
    let size = metadata.size;
    let range = crate::parse_range(
        headers
            .get(header::RANGE)
            .and_then(|value| value.to_str().ok()),
        size,
    );
    let (status, start, end) = match range {
        Some((start, end)) => (StatusCode::PARTIAL_CONTENT, start, end),
        None => (StatusCode::OK, 0, size.saturating_sub(1)),
    };
    let length = if size == 0 { 0 } else { end - start + 1 };
    let body = if head {
        Body::empty()
    } else {
        let stream = state
            .storage
            .stream_range(&path, start, Some(length))
            .await
            .map_err(|error| DistributionError::blob_unknown(error.to_string()))?;
        Body::from_stream(stream)
    };
    let mut response = Response::new(body);
    *response.status_mut() = status;
    response.headers_mut().insert(
        header::CONTENT_TYPE,
        content_type_or_default(&blob.content_type),
    );
    response
        .headers_mut()
        .insert(header::CONTENT_LENGTH, length.into());
    response
        .headers_mut()
        .insert(header::ACCEPT_RANGES, HeaderValue::from_static("bytes"));
    if status == StatusCode::PARTIAL_CONTENT {
        response.headers_mut().insert(
            header::CONTENT_RANGE,
            format!("bytes {start}-{end}/{size}")
                .parse()
                .map_err(|_| DistributionError::internal("invalid range"))?,
        );
    }
    set_digest_headers(&mut response, digest);
    Ok(response)
}

pub async fn delete(
    state: &DistributionState,
    headers: &HeaderMap,
    _name: &str,
    digest: &str,
) -> Result<Response, DistributionError> {
    let _user = require_auth(state, headers).await?;
    validate_digest(digest).map_err(DistributionError::digest_invalid)?;
    let Some(blob) = find_blob(state, digest).await? else {
        return Err(DistributionError::blob_unknown("blob not found"));
    };
    BlobRepository::new(state.db.clone())
        .soft_delete(&blob.id)
        .await
        .map_err(DistributionError::internal)?;
    if let Err(error) = state.storage.delete(&blob_path(digest)).await {
        tracing::warn!(%error, digest, "delete blob object");
    }
    Ok(StatusCode::ACCEPTED.into_response())
}

pub async fn start_upload(
    state: &DistributionState,
    headers: &HeaderMap,
    name: &str,
) -> Result<Response, DistributionError> {
    let _user = require_auth(state, headers).await?;
    ensure_repository(state, name).await?;
    let uuid = uuid_v7();
    let path = upload_path(&uuid);
    if let Some(parent) = path.parent() {
        tokio::fs::create_dir_all(parent)
            .await
            .map_err(DistributionError::internal)?;
    }
    tokio::fs::write(&path, [])
        .await
        .map_err(DistributionError::internal)?;
    state.uploads.insert(
        uuid.clone(),
        UploadSession {
            name: name.to_string(),
            path,
        },
    );
    Ok(upload_response(StatusCode::ACCEPTED, name, &uuid, 0))
}

pub async fn append_upload(
    state: &DistributionState,
    headers: &HeaderMap,
    uuid: &str,
    body: Body,
) -> Result<Response, DistributionError> {
    let _user = require_auth(state, headers).await?;
    let session = session(state, uuid)?;
    let size = append(&session.path, body).await?;
    Ok(upload_response(
        StatusCode::ACCEPTED,
        &session.name,
        uuid,
        size,
    ))
}

pub async fn finish_upload(
    state: &DistributionState,
    headers: &HeaderMap,
    uuid: &str,
    uri: &Uri,
    body: Body,
) -> Result<Response, DistributionError> {
    let _user = require_auth(state, headers).await?;
    let session = session(state, uuid)?;
    let expected = digest_from_query(uri)
        .ok_or_else(|| DistributionError::digest_invalid("missing digest query parameter"))?;
    validate_digest(&expected).map_err(DistributionError::digest_invalid)?;
    append(&session.path, body).await?;
    let (size, actual) = hash_file(&session.path)
        .await
        .map_err(DistributionError::internal)?;
    if actual != expected {
        let _ = tokio::fs::remove_file(&session.path).await;
        state.uploads.remove(uuid);
        return Err(DistributionError::digest_invalid(format!(
            "digest mismatch: expected {expected}, got {actual}"
        )));
    }
    let (_namespace, _repository) = ensure_repository(state, &session.name).await?;
    BlobRepository::new(state.db.clone())
        .upsert(
            &actual,
            size as i64,
            "application/octet-stream",
            now_millis(),
        )
        .await
        .map_err(DistributionError::internal)?;
    state
        .storage
        .put_from_path(&blob_path(&actual), &session.path)
        .await
        .map_err(DistributionError::internal)?;
    state.uploads.remove(uuid);
    let mut response = StatusCode::CREATED.into_response();
    response.headers_mut().insert(
        header::LOCATION,
        format!("/v2/{}/blobs/{actual}", session.name)
            .parse()
            .map_err(|_| DistributionError::internal("invalid location"))?,
    );
    set_digest_headers(&mut response, &actual);
    Ok(response)
}

pub async fn upload_status(
    state: &DistributionState,
    uuid: &str,
) -> Result<Response, DistributionError> {
    let session = session(state, uuid)?;
    let size = tokio::fs::metadata(&session.path)
        .await
        .map(|metadata| metadata.len())
        .unwrap_or(0);
    let mut response = StatusCode::NO_CONTENT.into_response();
    response.headers_mut().insert(
        header::RANGE,
        format!("0-{}", size.saturating_sub(1))
            .parse()
            .map_err(|_| DistributionError::internal("invalid range"))?,
    );
    response.headers_mut().insert(
        header::HeaderName::from_static("docker-upload-uuid"),
        uuid.parse()
            .map_err(|_| DistributionError::internal("invalid uuid"))?,
    );
    Ok(response)
}

pub async fn cancel_upload(
    state: &DistributionState,
    uuid: &str,
) -> Result<Response, DistributionError> {
    if let Some((_, session)) = state.uploads.remove(uuid) {
        let _ = tokio::fs::remove_file(&session.path).await;
    }
    Ok(StatusCode::NO_CONTENT.into_response())
}

fn session(state: &DistributionState, uuid: &str) -> Result<UploadSession, DistributionError> {
    state
        .uploads
        .get(uuid)
        .map(|entry| entry.clone())
        .ok_or_else(|| DistributionError::blob_unknown("upload session not found"))
}

fn upload_path(uuid: &str) -> PathBuf {
    std::env::temp_dir()
        .join("sigma-uploads")
        .join(format!("{uuid}.upload"))
}

fn upload_response(status: StatusCode, name: &str, uuid: &str, size: u64) -> Response {
    let mut response = status.into_response();
    response.headers_mut().insert(
        header::LOCATION,
        format!("/v2/{name}/blobs/uploads/{uuid}")
            .parse()
            .unwrap_or_else(|_| HeaderValue::from_static("/")),
    );
    response.headers_mut().insert(
        header::RANGE,
        format!("0-{}", size.saturating_sub(1))
            .parse()
            .unwrap_or_else(|_| HeaderValue::from_static("0-0")),
    );
    response.headers_mut().insert(
        header::HeaderName::from_static("docker-upload-uuid"),
        uuid.parse()
            .unwrap_or_else(|_| HeaderValue::from_static("")),
    );
    response
}

async fn append(path: &Path, body: Body) -> Result<u64, DistributionError> {
    let mut file = tokio::fs::OpenOptions::new()
        .append(true)
        .open(path)
        .await
        .map_err(DistributionError::internal)?;
    let mut stream = body.into_data_stream();
    while let Some(chunk) = stream.next().await {
        let chunk = chunk.map_err(|error| DistributionError::internal(error.to_string()))?;
        file.write_all(&chunk)
            .await
            .map_err(DistributionError::internal)?;
    }
    file.flush().await.map_err(DistributionError::internal)?;
    tokio::fs::metadata(path)
        .await
        .map(|metadata| metadata.len())
        .map_err(DistributionError::internal)
}

async fn hash_file(path: &Path) -> std::io::Result<(u64, String)> {
    let mut file = tokio::fs::File::open(path).await?;
    let mut hasher = Sha256::new();
    let mut buffer = vec![0u8; 64 * 1_024];
    let mut size = 0u64;
    loop {
        let read = file.read(&mut buffer).await?;
        if read == 0 {
            break;
        }
        hasher.update(&buffer[..read]);
        size += read as u64;
    }
    Ok((size, format!("sha256:{}", hex::encode(hasher.finalize()))))
}

fn digest_from_query(uri: &Uri) -> Option<String> {
    let query = uri.query()?;
    for pair in query.split('&') {
        let (key, value) = pair.split_once('=')?;
        if key == "digest" {
            return percent_decode_str(value)
                .decode_utf8()
                .ok()
                .map(|v| v.into());
        }
    }
    None
}

/// Verify that a byte buffer matches its digest.
#[cfg(test)]
pub fn verify_digest(bytes: &[u8], expected: &str) -> bool {
    sigma_core::utils::sha256_digest(bytes) == expected
}

#[cfg(test)]
mod tests {
    use super::*;
    use bytes::Bytes;

    #[test]
    fn verifies_digests() {
        let digest = sigma_core::utils::sha256_digest(b"hello");
        assert!(verify_digest(b"hello", &digest));
        assert!(!verify_digest(b"world", &digest));
    }

    #[test]
    fn builds_bodies() {
        let _ = Body::from(Bytes::from_static(b"x"));
    }
}
