//! In-process infrastructure implementations.
//!
//! `cache`, `locker` and `workqueue` are traits so the Redis-backed
//! implementations can be added without touching call sites. This build ships
//! the in-memory variants, which are what `conf/config.yaml` uses by default.

use std::collections::VecDeque;
use std::sync::Arc;
use std::time::Duration;

use async_trait::async_trait;
use dashmap::DashMap;
use moka::future::Cache as MokaCache;
use parking_lot::Mutex;
use sigma_config::Config;
use tokio::sync::Notify;

/// Infrastructure construction failures.
#[derive(Debug, thiserror::Error)]
pub enum InfraError {
    #[error(
        "{0} backend is not linked in this build; use the inmemory backend or enable the redis feature"
    )]
    Unsupported(&'static str),
}

/// Key/value cache.
#[async_trait]
pub trait Cache: Send + Sync {
    async fn get(&self, key: &str) -> Option<Vec<u8>>;
    async fn set(&self, key: &str, value: Vec<u8>, ttl: Duration);
    async fn remove(&self, key: &str);
    fn backend(&self) -> &'static str;
}

#[derive(Clone)]
struct CacheEntry {
    value: Vec<u8>,
    expires_at: Option<std::time::Instant>,
}
/// Moka-backed cache with per-entry expiry.
pub struct InMemoryCache {
    inner: MokaCache<String, CacheEntry>,
    prefix: String,
}

impl InMemoryCache {
    pub fn new(size: u64, prefix: impl Into<String>) -> Self {
        Self {
            inner: MokaCache::builder().max_capacity(size.max(1)).build(),
            prefix: prefix.into(),
        }
    }

    fn key(&self, key: &str) -> String {
        format!("{}:{}", self.prefix, key)
    }
}

#[async_trait]
impl Cache for InMemoryCache {
    async fn get(&self, key: &str) -> Option<Vec<u8>> {
        let key = self.key(key);
        let entry = self.inner.get(&key).await?;
        if entry
            .expires_at
            .is_some_and(|expires_at| expires_at <= std::time::Instant::now())
        {
            self.inner.invalidate(&key).await;
            return None;
        }
        Some(entry.value)
    }

    async fn set(&self, key: &str, value: Vec<u8>, ttl: Duration) {
        let expires_at = (!ttl.is_zero()).then(|| std::time::Instant::now() + ttl);
        self.inner
            .insert(self.key(key), CacheEntry { value, expires_at })
            .await;
    }

    async fn remove(&self, key: &str) {
        self.inner.invalidate(&self.key(key)).await;
    }

    fn backend(&self) -> &'static str {
        "inmemory"
    }
}

/// Distributed lock.
#[async_trait]
pub trait Locker: Send + Sync {
    async fn try_lock(&self, key: &str, ttl: Duration) -> bool;
    async fn unlock(&self, key: &str);
    async fn is_locked(&self, key: &str) -> bool;
    fn backend(&self) -> &'static str;
}

/// In-process lock store. TTLs guard against a leaked lock.
pub struct InMemoryLocker {
    locks: DashMap<String, std::time::Instant>,
    prefix: String,
}

impl InMemoryLocker {
    pub fn new(prefix: impl Into<String>) -> Self {
        Self {
            locks: DashMap::new(),
            prefix: prefix.into(),
        }
    }

    fn key(&self, key: &str) -> String {
        format!("{}:{}", self.prefix, key)
    }

    fn alive(&self, key: &str) -> bool {
        let key = self.key(key);
        match self.locks.get(&key) {
            Some(expires_at) if *expires_at > std::time::Instant::now() => true,
            Some(_) => {
                drop(self.locks.remove(&key));
                false
            }
            None => false,
        }
    }
}

#[async_trait]
impl Locker for InMemoryLocker {
    async fn try_lock(&self, key: &str, ttl: Duration) -> bool {
        if self.alive(key) {
            return false;
        }
        self.locks.insert(
            self.key(key),
            std::time::Instant::now() + ttl.max(Duration::from_secs(1)),
        );
        true
    }

    async fn unlock(&self, key: &str) {
        self.locks.remove(&self.key(key));
    }

    async fn is_locked(&self, key: &str) -> bool {
        self.alive(key)
    }

    fn backend(&self) -> &'static str {
        "inmemory"
    }
}

/// Bounded work queue.
#[derive(Debug, thiserror::Error)]
pub enum QueueError {
    #[error("work queue is full")]
    Full,
}

#[async_trait]
pub trait WorkQueue<T: Send + Sync + 'static>: Send + Sync {
    async fn push(&self, item: T) -> Result<(), QueueError>;
    async fn pop(&self) -> T;
    fn try_pop(&self) -> Option<T>;
    fn len(&self) -> usize;
    fn capacity(&self) -> usize;

    fn is_empty(&self) -> bool {
        self.len() == 0
    }
}

/// In-memory bounded queue with a notification for waiting consumers.
pub struct InMemoryWorkQueue<T> {
    items: Mutex<VecDeque<T>>,
    notify: Notify,
    capacity: usize,
}

impl<T> InMemoryWorkQueue<T> {
    pub fn new(capacity: usize) -> Self {
        Self {
            items: Mutex::new(VecDeque::new()),
            notify: Notify::new(),
            capacity: capacity.max(1),
        }
    }
}

#[async_trait]
impl<T: Send + Sync + 'static> WorkQueue<T> for InMemoryWorkQueue<T> {
    async fn push(&self, item: T) -> Result<(), QueueError> {
        {
            let mut items = self.items.lock();
            if items.len() >= self.capacity {
                return Err(QueueError::Full);
            }
            items.push_back(item);
        }
        self.notify.notify_one();
        Ok(())
    }

    async fn pop(&self) -> T {
        loop {
            if let Some(item) = self.items.lock().pop_front() {
                return item;
            }
            self.notify.notified().await;
        }
    }

    fn try_pop(&self) -> Option<T> {
        self.items.lock().pop_front()
    }

    fn len(&self) -> usize {
        self.items.lock().len()
    }

    fn capacity(&self) -> usize {
        self.capacity
    }
}

/// Build the configured cache.
pub fn build_cache(config: &Config) -> Result<Arc<dyn Cache>, InfraError> {
    match config.cache.kind.as_str() {
        "inmemory" => Ok(Arc::new(InMemoryCache::new(
            config.cache.inmemory.size,
            &config.cache.prefix,
        ))),
        "redis" => Err(InfraError::Unsupported("redis cache")),
        _ => Err(InfraError::Unsupported("unknown cache")),
    }
}

/// Build the configured locker.
pub fn build_locker(config: &Config) -> Result<Arc<dyn Locker>, InfraError> {
    match config.locker.kind.as_str() {
        "inmemory" => Ok(Arc::new(InMemoryLocker::new(&config.locker.prefix))),
        "redis" => Err(InfraError::Unsupported("redis locker")),
        _ => Err(InfraError::Unsupported("unknown locker")),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[tokio::test]
    async fn cache_roundtrip_and_expiry() {
        let cache = InMemoryCache::new(16, "test");
        cache.set("a", b"1".to_vec(), Duration::from_secs(60)).await;
        assert_eq!(cache.get("a").await, Some(b"1".to_vec()));
        cache
            .set("b", b"2".to_vec(), Duration::from_millis(1))
            .await;
        tokio::time::sleep(Duration::from_millis(5)).await;
        assert_eq!(cache.get("b").await, None);
        cache.remove("a").await;
        assert_eq!(cache.get("a").await, None);
    }

    #[tokio::test]
    async fn locker_is_exclusive() {
        let locker = InMemoryLocker::new("test");
        assert!(locker.try_lock("a", Duration::from_secs(60)).await);
        assert!(!locker.try_lock("a", Duration::from_secs(60)).await);
        locker.unlock("a").await;
        assert!(locker.try_lock("a", Duration::from_secs(60)).await);
    }

    #[tokio::test]
    async fn queue_is_bounded() {
        let queue = InMemoryWorkQueue::new(1);
        queue.push(1u8).await.unwrap();
        assert!(queue.push(2u8).await.is_err());
        assert_eq!(queue.pop().await, 1);
    }
}
