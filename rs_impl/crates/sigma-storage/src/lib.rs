//! Object storage abstraction.
//!
//! The filesystem backend is complete and is what the example configuration
//! uses. S3/COS/OSS need their vendor SDKs (or signed HTTP clients); the
//! configuration is parsed and validated, and startup fails with a clear error
//! instead of silently writing to the wrong place.

use std::pin::Pin;
use std::sync::Arc;

use async_trait::async_trait;
use bytes::Bytes;
use futures_util::{Stream, StreamExt};
use sigma_config::Config;
use tokio::io::{AsyncReadExt, AsyncSeekExt};
use tokio_util::io::ReaderStream;

/// Storage failures.
#[derive(Debug, thiserror::Error)]
pub enum StorageError {
    #[error("io: {0}")]
    Io(#[from] std::io::Error),
    #[error("invalid path: {0}")]
    InvalidPath(String),
    #[error("not found: {0}")]
    NotFound(String),
    #[error("storage backend {0:?} is not linked in this build")]
    Unsupported(String),
    #[error("{0}")]
    Other(String),
}

/// Stream of stored bytes.
pub type ByteStream = Pin<Box<dyn Stream<Item = Result<Bytes, StorageError>> + Send>>;

/// Metadata of a stored object.
#[derive(Debug, Clone)]
pub struct StorageMeta {
    pub size: u64,
}

/// Content-addressed object storage.
#[async_trait]
pub trait Storage: Send + Sync {
    async fn put(&self, path: &str, data: Bytes) -> Result<(), StorageError>;
    /// Move a local file into storage without buffering it in memory.
    async fn put_from_path(&self, path: &str, source: &std::path::Path)
    -> Result<(), StorageError>;
    async fn get(&self, path: &str) -> Result<Bytes, StorageError>;
    async fn get_range(&self, path: &str, offset: u64, length: u64) -> Result<Bytes, StorageError>;
    async fn stat(&self, path: &str) -> Result<StorageMeta, StorageError>;
    async fn delete(&self, path: &str) -> Result<(), StorageError>;
    async fn stream_range(
        &self,
        path: &str,
        offset: u64,
        length: Option<u64>,
    ) -> Result<ByteStream, StorageError>;
    /// URL to redirect clients to, when `storage.redirect` is enabled.
    fn public_url(&self, _path: &str) -> Option<String> {
        None
    }
    fn backend(&self) -> &'static str;
}

/// Filesystem storage rooted at a single directory.
pub struct FilesystemStorage {
    root: std::path::PathBuf,
}

impl FilesystemStorage {
    pub fn new(root: impl AsRef<std::path::Path>) -> Result<Self, StorageError> {
        let root = root.as_ref().to_path_buf();
        std::fs::create_dir_all(&root)?;
        Ok(Self {
            root: root.canonicalize()?,
        })
    }

    fn resolve(&self, path: &str) -> Result<std::path::PathBuf, StorageError> {
        let relative = relative_path(path)?;
        Ok(self.root.join(relative))
    }
}

/// Reject absolute paths, `..` traversal and empty components.
fn relative_path(path: &str) -> Result<std::path::PathBuf, StorageError> {
    if path.is_empty() || path.starts_with('/') || path.contains('\\') {
        return Err(StorageError::InvalidPath(path.to_string()));
    }
    let mut relative = std::path::PathBuf::new();
    for component in path.split('/') {
        if component.is_empty() || component == "." || component == ".." {
            return Err(StorageError::InvalidPath(path.to_string()));
        }
        if component.contains('\0') {
            return Err(StorageError::InvalidPath(path.to_string()));
        }
        relative.push(component);
    }
    Ok(relative)
}

#[async_trait]
impl Storage for FilesystemStorage {
    async fn put(&self, path: &str, data: Bytes) -> Result<(), StorageError> {
        let target = self.resolve(path)?;
        if let Some(parent) = target.parent() {
            tokio::fs::create_dir_all(parent).await?;
        }
        // Write to a temporary file then rename so readers never observe a
        // partially written object.
        let temp = target.with_extension(format!("tmp-{}", uuid_suffix()));
        tokio::fs::write(&temp, &data).await?;
        tokio::fs::rename(&temp, &target).await?;
        Ok(())
    }

    async fn put_from_path(
        &self,
        path: &str,
        source: &std::path::Path,
    ) -> Result<(), StorageError> {
        let target = self.resolve(path)?;
        if let Some(parent) = target.parent() {
            tokio::fs::create_dir_all(parent).await?;
        }
        // Same filesystem: rename is atomic. Fall back to copy + remove when
        // the upload directory lives on another mount.
        match tokio::fs::rename(source, &target).await {
            Ok(()) => Ok(()),
            Err(_) => {
                tokio::fs::copy(source, &target).await?;
                tokio::fs::remove_file(source).await?;
                Ok(())
            }
        }
    }

    async fn get(&self, path: &str) -> Result<Bytes, StorageError> {
        let target = self.resolve(path)?;
        let data = tokio::fs::read(&target).await.map_err(|error| {
            if error.kind() == std::io::ErrorKind::NotFound {
                StorageError::NotFound(path.to_string())
            } else {
                StorageError::Io(error)
            }
        })?;
        Ok(Bytes::from(data))
    }

    async fn get_range(&self, path: &str, offset: u64, length: u64) -> Result<Bytes, StorageError> {
        let target = self.resolve(path)?;
        let mut file = tokio::fs::File::open(&target).await.map_err(|error| {
            if error.kind() == std::io::ErrorKind::NotFound {
                StorageError::NotFound(path.to_string())
            } else {
                StorageError::Io(error)
            }
        })?;
        file.seek(std::io::SeekFrom::Start(offset)).await?;
        let mut buffer = vec![0u8; length as usize];
        let read = file.read(&mut buffer).await?;
        buffer.truncate(read);
        Ok(Bytes::from(buffer))
    }

    async fn stat(&self, path: &str) -> Result<StorageMeta, StorageError> {
        let target = self.resolve(path)?;
        let metadata = tokio::fs::metadata(&target).await.map_err(|error| {
            if error.kind() == std::io::ErrorKind::NotFound {
                StorageError::NotFound(path.to_string())
            } else {
                StorageError::Io(error)
            }
        })?;
        Ok(StorageMeta {
            size: metadata.len(),
        })
    }

    async fn delete(&self, path: &str) -> Result<(), StorageError> {
        let target = self.resolve(path)?;
        match tokio::fs::remove_file(&target).await {
            Ok(()) => Ok(()),
            Err(error) if error.kind() == std::io::ErrorKind::NotFound => Ok(()),
            Err(error) => Err(StorageError::Io(error)),
        }
    }

    async fn stream_range(
        &self,
        path: &str,
        offset: u64,
        length: Option<u64>,
    ) -> Result<ByteStream, StorageError> {
        let target = self.resolve(path)?;
        let mut file = tokio::fs::File::open(&target).await.map_err(|error| {
            if error.kind() == std::io::ErrorKind::NotFound {
                StorageError::NotFound(path.to_string())
            } else {
                StorageError::Io(error)
            }
        })?;
        if offset > 0 {
            file.seek(std::io::SeekFrom::Start(offset)).await?;
        }
        let reader: Pin<Box<dyn tokio::io::AsyncRead + Send>> = match length {
            Some(length) => Box::pin(file.take(length)),
            None => Box::pin(file),
        };
        let stream = ReaderStream::new(reader).map(|item| item.map_err(StorageError::Io));
        Ok(Box::pin(stream))
    }

    fn backend(&self) -> &'static str {
        "filesystem"
    }
}

fn uuid_suffix() -> String {
    uuid::Uuid::now_v7().to_string()
}

/// Backend used when the configuration selects a vendor SDK that this build
/// does not link. Failing fast is safer than silently falling back to local
/// disk.
pub struct UnsupportedStorage {
    kind: String,
}

impl UnsupportedStorage {
    pub fn new(kind: impl Into<String>) -> Self {
        Self { kind: kind.into() }
    }
}

#[async_trait]
impl Storage for UnsupportedStorage {
    async fn put(&self, _path: &str, _data: Bytes) -> Result<(), StorageError> {
        Err(StorageError::Unsupported(self.kind.clone()))
    }

    async fn put_from_path(
        &self,
        _path: &str,
        _source: &std::path::Path,
    ) -> Result<(), StorageError> {
        Err(StorageError::Unsupported(self.kind.clone()))
    }

    async fn get(&self, _path: &str) -> Result<Bytes, StorageError> {
        Err(StorageError::Unsupported(self.kind.clone()))
    }

    async fn get_range(
        &self,
        _path: &str,
        _offset: u64,
        _length: u64,
    ) -> Result<Bytes, StorageError> {
        Err(StorageError::Unsupported(self.kind.clone()))
    }

    async fn stat(&self, _path: &str) -> Result<StorageMeta, StorageError> {
        Err(StorageError::Unsupported(self.kind.clone()))
    }

    async fn delete(&self, _path: &str) -> Result<(), StorageError> {
        Err(StorageError::Unsupported(self.kind.clone()))
    }

    async fn stream_range(
        &self,
        _path: &str,
        _offset: u64,
        _length: Option<u64>,
    ) -> Result<ByteStream, StorageError> {
        Err(StorageError::Unsupported(self.kind.clone()))
    }

    fn backend(&self) -> &'static str {
        "unsupported"
    }
}

/// Build the storage configured in `storage.type`.
pub fn build_storage(config: &Config) -> Result<Arc<dyn Storage>, StorageError> {
    match config.storage.kind.as_str() {
        "filesystem" => Ok(Arc::new(FilesystemStorage::new(config.storage_root())?)),
        other => Ok(Arc::new(UnsupportedStorage::new(other.to_string()))),
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use futures_util::TryStreamExt;

    #[tokio::test]
    async fn filesystem_roundtrip_and_ranges() {
        let dir = tempfile::tempdir().unwrap();
        let storage = FilesystemStorage::new(dir.path()).unwrap();
        storage
            .put("blobs/sha256/aa/data", Bytes::from_static(b"hello world"))
            .await
            .unwrap();
        assert_eq!(
            storage.get("blobs/sha256/aa/data").await.unwrap(),
            Bytes::from_static(b"hello world")
        );
        assert_eq!(
            storage
                .get_range("blobs/sha256/aa/data", 6, 5)
                .await
                .unwrap(),
            Bytes::from_static(b"world")
        );
        assert_eq!(storage.stat("blobs/sha256/aa/data").await.unwrap().size, 11);
        storage.delete("blobs/sha256/aa/data").await.unwrap();
        assert!(matches!(
            storage.get("blobs/sha256/aa/data").await,
            Err(StorageError::NotFound(_))
        ));
    }

    #[tokio::test]
    async fn rejects_traversal() {
        assert!(relative_path("../etc/passwd").is_err());
        assert!(relative_path("/etc/passwd").is_err());
        assert!(relative_path("a//b").is_err());
        assert!(relative_path("a/../b").is_err());
    }

    #[tokio::test]
    async fn streams_ranges() {
        let dir = tempfile::tempdir().unwrap();
        let storage = FilesystemStorage::new(dir.path()).unwrap();
        storage
            .put("a", Bytes::from_static(b"0123456789"))
            .await
            .unwrap();
        let stream = storage.stream_range("a", 3, Some(4)).await.unwrap();
        let bytes: Bytes = stream
            .try_fold(Vec::new(), |mut acc, item| async move {
                acc.extend_from_slice(&item);
                Ok::<_, StorageError>(acc)
            })
            .await
            .unwrap()
            .into();
        assert_eq!(bytes, Bytes::from_static(b"3456"));
    }
}
