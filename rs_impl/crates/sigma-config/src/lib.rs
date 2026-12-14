//! Configuration model, defaults and loading.
//!
//! The schema mirrors `conf/config.yaml` of the Go implementation. Every leaf
//! can be overridden through a `SIGMA_` environment variable, e.g.
//! `daemon.builder.tlsVerify` is `SIGMA_DAEMON_BUILDER_TLSVERIFY`. Structured
//! lists (`namespace.initialize`, `http.static.immutablePrefixes`) remain
//! YAML-only, matching the Go behaviour.

use std::collections::BTreeMap;
use std::fmt;
use std::path::{Path, PathBuf};
use std::time::Duration;

use serde::de::{self, Visitor};
use serde::{Deserialize, Deserializer, Serialize, Serializer};
use serde_json::Value;

/// Errors produced while loading or validating configuration.
#[derive(Debug, thiserror::Error)]
pub enum ConfigError {
    #[error("read config {path}: {source}")]
    Io {
        path: PathBuf,
        #[source]
        source: std::io::Error,
    },
    #[error("parse yaml: {0}")]
    Yaml(#[from] serde_yaml::Error),
    #[error("parse json: {0}")]
    Json(#[from] serde_json::Error),
    #[error("invalid duration {0:?}")]
    Duration(String),
    #[error("invalid value for {key}: {value}")]
    Value { key: String, value: String },
    #[error("invalid configuration: {0}")]
    Invalid(String),
}

/// A duration that is written as a human readable string in YAML (`30s`, `1h`).
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct HumanDuration(pub Duration);

impl Default for HumanDuration {
    fn default() -> Self {
        Self(Duration::ZERO)
    }
}

impl HumanDuration {
    pub const fn from_secs(secs: u64) -> Self {
        Self(Duration::from_secs(secs))
    }

    pub fn as_std(&self) -> Duration {
        self.0
    }

    pub fn as_secs(&self) -> u64 {
        self.0.as_secs()
    }
}

impl From<HumanDuration> for Duration {
    fn from(value: HumanDuration) -> Self {
        value.0
    }
}

impl Serialize for HumanDuration {
    fn serialize<S: Serializer>(&self, serializer: S) -> Result<S::Ok, S::Error> {
        serializer.serialize_str(&format_duration(self.0))
    }
}

impl<'de> Deserialize<'de> for HumanDuration {
    fn deserialize<D: Deserializer<'de>>(deserializer: D) -> Result<Self, D::Error> {
        struct DurationVisitor;

        impl Visitor<'_> for DurationVisitor {
            type Value = HumanDuration;

            fn expecting(&self, formatter: &mut fmt::Formatter<'_>) -> fmt::Result {
                formatter.write_str("a duration string such as 30s, 5m, 72h")
            }

            fn visit_str<E: de::Error>(self, value: &str) -> Result<Self::Value, E> {
                parse_duration(value).map(HumanDuration).map_err(E::custom)
            }

            fn visit_u64<E: de::Error>(self, value: u64) -> Result<Self::Value, E> {
                Ok(HumanDuration(Duration::from_secs(value)))
            }

            fn visit_i64<E: de::Error>(self, value: i64) -> Result<Self::Value, E> {
                if value < 0 {
                    return Err(E::custom("duration must not be negative"));
                }
                Ok(HumanDuration(Duration::from_secs(value as u64)))
            }
        }

        deserializer.deserialize_any(DurationVisitor)
    }
}

/// Parse `30s`, `500ms`, `5m`, `72h`, `7d` or a bare number of seconds.
pub fn parse_duration(raw: &str) -> Result<Duration, ConfigError> {
    let raw = raw.trim();
    if raw.is_empty() {
        return Err(ConfigError::Duration(raw.to_string()));
    }
    let split = raw
        .find(|c: char| c.is_ascii_alphabetic())
        .unwrap_or(raw.len());
    let (number, unit) = raw.split_at(split);
    let value: f64 = number
        .trim()
        .parse()
        .map_err(|_| ConfigError::Duration(raw.to_string()))?;
    let factor = match unit.trim().to_ascii_lowercase().as_str() {
        "" | "s" => 1.0,
        "ms" => 0.001,
        "us" => 0.000_001,
        "m" => 60.0,
        "h" => 3_600.0,
        "d" => 86_400.0,
        "w" => 604_800.0,
        _ => return Err(ConfigError::Duration(raw.to_string())),
    };
    let secs = value * factor;
    if secs < 0.0 || !secs.is_finite() {
        return Err(ConfigError::Duration(raw.to_string()));
    }
    Ok(Duration::from_secs_f64(secs))
}

fn format_duration(duration: Duration) -> String {
    let secs = duration.as_secs();
    if duration.subsec_millis() > 0 && secs == 0 {
        return format!("{}ms", duration.subsec_millis());
    }
    if secs == 0 {
        return "0s".to_string();
    }
    if secs.is_multiple_of(86_400) {
        format!("{}d", secs / 86_400)
    } else if secs.is_multiple_of(3_600) {
        format!("{}h", secs / 3_600)
    } else if secs.is_multiple_of(60) {
        format!("{}m", secs / 60)
    } else {
        format!("{secs}s")
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct Config {
    pub log: LogConfig,
    pub database: DatabaseConfig,
    pub deploy: String,
    pub redis: RedisConfig,
    pub cache: CacheConfig,
    pub workqueue: WorkqueueConfig,
    pub locker: LockerConfig,
    pub namespace: NamespaceConfig,
    pub http: HttpConfig,
    pub storage: StorageConfig,
    pub proxy: ProxyConfig,
    pub daemon: DaemonConfig,
    pub auth: AuthConfig,
    pub audit: AuditConfig,
    pub trace: TraceConfig,
}

impl Default for Config {
    fn default() -> Self {
        Self {
            log: LogConfig::default(),
            database: DatabaseConfig::default(),
            deploy: "single".to_string(),
            redis: RedisConfig::default(),
            cache: CacheConfig::default(),
            workqueue: WorkqueueConfig::default(),
            locker: LockerConfig::default(),
            namespace: NamespaceConfig::default(),
            http: HttpConfig::default(),
            storage: StorageConfig::default(),
            proxy: ProxyConfig::default(),
            daemon: DaemonConfig::default(),
            auth: AuthConfig::default(),
            audit: AuditConfig::default(),
            trace: TraceConfig::default(),
        }
    }
}

impl Config {
    /// Load a YAML file and apply `SIGMA_*` environment overrides.
    pub fn load(path: impl AsRef<Path>) -> Result<Self, ConfigError> {
        let path = path.as_ref();
        let raw = std::fs::read_to_string(path).map_err(|source| ConfigError::Io {
            path: path.to_path_buf(),
            source,
        })?;
        Self::load_from_str(&raw)
    }

    /// Load from YAML text, then apply process environment overrides.
    pub fn load_from_str(raw: &str) -> Result<Self, ConfigError> {
        let mut config: Config = serde_yaml::from_str(raw)?;
        config.apply_env(std::env::vars())?;
        config.validate()?;
        Ok(config)
    }

    /// Apply overrides for every `SIGMA_`-prefixed variable.
    ///
    /// The mapping ignores case and underscores, so both
    /// `SIGMA_DAEMON_BUILDER_TLSVERIFY` and
    /// `SIGMA_daemon_builder_tlsVerify` reach `daemon.builder.tlsVerify`.
    pub fn apply_env<I>(&mut self, vars: I) -> Result<(), ConfigError>
    where
        I: IntoIterator<Item = (String, String)>,
    {
        let mut value = serde_json::to_value(&*self)?;
        let mut leaves = Vec::new();
        flatten("", &value, &mut leaves);
        let index: BTreeMap<String, (Vec<String>, Value)> = leaves
            .into_iter()
            .map(|(key, path, current)| (key, (path, current)))
            .collect();

        for (name, raw) in vars {
            let Some(suffix) = name.strip_prefix("SIGMA_") else {
                continue;
            };
            let needle = normalize(suffix);
            let Some((path, current)) = index.get(&needle) else {
                continue;
            };
            let parsed = coerce(current, &name, &raw)?;
            set_path(&mut value, path, parsed);
        }

        *self = serde_json::from_value(value)?;
        Ok(())
    }

    /// Fail fast on values the implementation cannot honour.
    pub fn validate(&self) -> Result<(), ConfigError> {
        match self.database.kind.as_str() {
            "sqlite3" | "turso" => {}
            other => {
                return Err(ConfigError::Invalid(format!(
                    "database.type {other:?} is not supported by this build (sqlite3 and turso share the SQLite driver)"
                )));
            }
        }
        match self.storage.kind.as_str() {
            "filesystem" | "s3" | "cos" | "oss" => {}
            other => {
                return Err(ConfigError::Invalid(format!(
                    "storage.type {other:?} is not supported"
                )));
            }
        }
        if self.auth.jwt.ttl.as_secs() == 0 {
            return Err(ConfigError::Invalid("auth.jwt.ttl must be > 0".into()));
        }
        if self.http.body_limit.enabled && self.http.body_limit.default == 0 {
            return Err(ConfigError::Invalid(
                "http.bodyLimit.default must be > 0 when the limit is enabled".into(),
            ));
        }
        Ok(())
    }

    pub fn database_path(&self) -> PathBuf {
        match self.database.kind.as_str() {
            "turso" => PathBuf::from(&self.database.turso.dsn),
            _ => PathBuf::from(&self.database.sqlite3.path),
        }
    }

    pub fn storage_root(&self) -> PathBuf {
        PathBuf::from(&self.storage.filesystem.path)
    }

    pub fn http_endpoint(&self) -> String {
        self.http
            .endpoint
            .clone()
            .filter(|value| !value.is_empty())
            .unwrap_or_else(|| "http://127.0.0.1:3000".to_string())
    }
}

fn flatten(prefix: &str, value: &Value, out: &mut Vec<(String, Vec<String>, Value)>) {
    match value {
        Value::Object(map) => {
            for (key, child) in map {
                let path = if prefix.is_empty() {
                    key.clone()
                } else {
                    format!("{prefix}.{key}")
                };
                flatten(&path, child, out);
            }
        }
        Value::Array(_) => {}
        leaf => out.push((
            normalize(prefix),
            prefix.split('.').map(ToString::to_string).collect(),
            leaf.clone(),
        )),
    }
}

fn normalize(raw: &str) -> String {
    raw.chars()
        .filter(|c| *c != '_' && *c != '-' && *c != '.')
        .flat_map(char::to_lowercase)
        .collect()
}

fn coerce(current: &Value, name: &str, raw: &str) -> Result<Value, ConfigError> {
    match current {
        Value::Bool(_) => match raw.trim().to_ascii_lowercase().as_str() {
            "1" | "true" | "yes" | "on" => Ok(Value::Bool(true)),
            "0" | "false" | "no" | "off" => Ok(Value::Bool(false)),
            _ => Err(ConfigError::Value {
                key: name.to_string(),
                value: raw.to_string(),
            }),
        },
        Value::Number(number) => {
            if number.is_f64() {
                raw.trim()
                    .parse::<f64>()
                    .map(Value::from)
                    .map_err(|_| ConfigError::Value {
                        key: name.to_string(),
                        value: raw.to_string(),
                    })
            } else {
                raw.trim()
                    .parse::<i64>()
                    .map(Value::from)
                    .map_err(|_| ConfigError::Value {
                        key: name.to_string(),
                        value: raw.to_string(),
                    })
            }
        }
        Value::Null => Ok(Value::String(raw.to_string())),
        _ => Ok(Value::String(raw.to_string())),
    }
}

fn set_path(root: &mut Value, path: &[String], value: Value) {
    let Some((head, tail)) = path.split_first() else {
        return;
    };
    let Value::Object(map) = root else {
        return;
    };
    if tail.is_empty() {
        map.insert(head.clone(), value);
        return;
    }
    if let Some(child) = map.get_mut(head) {
        set_path(child, tail, value);
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct LogConfig {
    pub level: String,
    pub proxy_level: String,
}

impl Default for LogConfig {
    fn default() -> Self {
        Self {
            level: "info".to_string(),
            proxy_level: "info".to_string(),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct DatabaseConfig {
    #[serde(rename = "type")]
    pub kind: String,
    pub max_open_conns: u32,
    pub max_idle_conns: u32,
    pub conn_max_lifetime: HumanDuration,
    pub conn_max_idle_time: HumanDuration,
    pub sqlite3: SqliteConfig,
    pub turso: TursoConfig,
    pub mysql: MysqlConfig,
    pub postgresql: PostgresqlConfig,
}

impl Default for DatabaseConfig {
    fn default() -> Self {
        Self {
            kind: "sqlite3".to_string(),
            max_open_conns: 50,
            max_idle_conns: 10,
            conn_max_lifetime: HumanDuration(Duration::from_secs(3_600)),
            conn_max_idle_time: HumanDuration(Duration::from_secs(600)),
            sqlite3: SqliteConfig::default(),
            turso: TursoConfig::default(),
            mysql: MysqlConfig::default(),
            postgresql: PostgresqlConfig::default(),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct SqliteConfig {
    pub path: String,
}

impl Default for SqliteConfig {
    fn default() -> Self {
        Self {
            path: "/var/lib/sigma/sigma.db".to_string(),
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct TursoConfig {
    pub dsn: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct MysqlConfig {
    pub host: String,
    pub port: u16,
    pub username: String,
    pub password: String,
    pub database: String,
}

impl Default for MysqlConfig {
    fn default() -> Self {
        Self {
            host: "localhost".to_string(),
            port: 3306,
            username: "sigma".to_string(),
            password: "sigma".to_string(),
            database: "sigma".to_string(),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct PostgresqlConfig {
    pub host: String,
    pub port: u16,
    pub username: String,
    pub password: String,
    pub database: String,
    pub ssl_mode: String,
}

impl Default for PostgresqlConfig {
    fn default() -> Self {
        Self {
            host: "localhost".to_string(),
            port: 5432,
            username: "sigma".to_string(),
            password: "sigma".to_string(),
            database: "sigma".to_string(),
            ssl_mode: "disable".to_string(),
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct RedisConfig {
    #[serde(rename = "type")]
    pub kind: String,
    pub url: Option<String>,
    pub addrs: Vec<String>,
    pub username: String,
    pub password: String,
    pub db: i64,
    pub master_name: Option<String>,
    pub pool_size: u32,
    pub min_idle_conns: u32,
    pub max_retries: u32,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct CacheConfig {
    #[serde(rename = "type")]
    pub kind: String,
    pub prefix: String,
    pub ttl: HumanDuration,
    pub negative_ttl: HumanDuration,
    pub inmemory: CacheInMemoryConfig,
    pub redis: CacheRedisConfig,
    pub prewarm: CachePrewarmConfig,
}

impl Default for CacheConfig {
    fn default() -> Self {
        Self {
            kind: "inmemory".to_string(),
            prefix: "sigma-cache".to_string(),
            ttl: HumanDuration(Duration::from_secs(72 * 3_600)),
            negative_ttl: HumanDuration(Duration::from_secs(300)),
            inmemory: CacheInMemoryConfig::default(),
            redis: CacheRedisConfig::default(),
            prewarm: CachePrewarmConfig::default(),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct CacheInMemoryConfig {
    pub size: u64,
}

impl Default for CacheInMemoryConfig {
    fn default() -> Self {
        Self { size: 10_240 }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct CacheRedisConfig {
    pub ttl: HumanDuration,
}

impl Default for CacheRedisConfig {
    fn default() -> Self {
        Self {
            ttl: HumanDuration(Duration::from_secs(72 * 3_600)),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct CachePrewarmConfig {
    pub enabled: bool,
    pub limit: u64,
    pub timeout: HumanDuration,
}

impl Default for CachePrewarmConfig {
    fn default() -> Self {
        Self {
            enabled: true,
            limit: 1_000,
            timeout: HumanDuration(Duration::from_secs(10)),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct WorkqueueConfig {
    #[serde(rename = "type")]
    pub kind: String,
    pub redis: WorkqueueRedisConfig,
    pub database: WorkqueueDatabaseConfig,
    pub inmemory: WorkqueueInMemoryConfig,
}

impl Default for WorkqueueConfig {
    fn default() -> Self {
        Self {
            kind: "inmemory".to_string(),
            redis: WorkqueueRedisConfig::default(),
            database: WorkqueueDatabaseConfig::default(),
            inmemory: WorkqueueInMemoryConfig::default(),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct WorkqueueRedisConfig {
    pub concurrency: u32,
    pub max_backlog: u64,
}

impl Default for WorkqueueRedisConfig {
    fn default() -> Self {
        Self {
            concurrency: 10,
            max_backlog: 0,
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct WorkqueueDatabaseConfig {}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct WorkqueueInMemoryConfig {
    pub concurrency: u32,
    pub max_backlog: u64,
}

impl Default for WorkqueueInMemoryConfig {
    fn default() -> Self {
        Self {
            concurrency: 1_024,
            max_backlog: 1_000,
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct LockerConfig {
    #[serde(rename = "type")]
    pub kind: String,
    pub prefix: String,
    pub inmemory: LockerInMemoryConfig,
    pub redis: LockerRedisConfig,
}

impl Default for LockerConfig {
    fn default() -> Self {
        Self {
            kind: "inmemory".to_string(),
            prefix: "sigma-locker".to_string(),
            inmemory: LockerInMemoryConfig::default(),
            redis: LockerRedisConfig::default(),
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct LockerInMemoryConfig {}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct LockerRedisConfig {}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct NamespaceConfig {
    pub visibility: String,
    pub initialize: Vec<NamespaceInitialize>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct NamespaceInitialize {
    pub name: String,
    #[serde(default)]
    pub visibility: Option<String>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct HttpConfig {
    pub endpoint: Option<String>,
    pub internal_endpoint: Option<String>,
    pub internal_distribution_endpoint: Option<String>,
    pub timeout: HttpTimeoutConfig,
    pub body_limit: HttpBodyLimitConfig,
    #[serde(rename = "static")]
    pub static_: HttpStaticConfig,
    pub tls: HttpTlsConfig,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct HttpTimeoutConfig {
    pub read_header: HumanDuration,
    pub read: HumanDuration,
    pub write: HumanDuration,
    pub idle: HumanDuration,
}

impl Default for HttpTimeoutConfig {
    fn default() -> Self {
        Self {
            read_header: HumanDuration(Duration::from_secs(30)),
            read: HumanDuration(Duration::from_secs(3_600)),
            write: HumanDuration(Duration::from_secs(3_600)),
            idle: HumanDuration(Duration::from_secs(120)),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct HttpBodyLimitConfig {
    pub enabled: bool,
    pub default: usize,
    pub manifest: usize,
    pub blob: usize,
}

impl Default for HttpBodyLimitConfig {
    fn default() -> Self {
        Self {
            enabled: true,
            default: 10 * 1_024 * 1_024,
            manifest: 100 * 1_024 * 1_024,
            blob: 10 * 1_024 * 1_024 * 1_024,
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct HttpStaticConfig {
    pub enabled: bool,
    pub dir: String,
    pub spa: bool,
    pub cache_control: String,
    pub immutable_prefixes: Vec<String>,
    pub immutable_cache_control: String,
}

impl Default for HttpStaticConfig {
    fn default() -> Self {
        Self {
            enabled: false,
            dir: "./web/dist".to_string(),
            spa: true,
            cache_control: "no-cache".to_string(),
            immutable_prefixes: vec!["/assets/".to_string()],
            immutable_cache_control: "public, max-age=31536000, immutable".to_string(),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct HttpTlsConfig {
    pub enabled: bool,
    pub certificate: String,
    pub key: String,
}

impl Default for HttpTlsConfig {
    fn default() -> Self {
        Self {
            enabled: false,
            certificate: "./conf/server.crt".to_string(),
            key: "./conf/server.key".to_string(),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct StorageConfig {
    pub rootdirectory: String,
    pub redirect: bool,
    pub capacity: i64,
    #[serde(rename = "type")]
    pub kind: String,
    pub filesystem: StorageFilesystemConfig,
    pub s3: StorageS3Config,
    pub cos: StorageCosConfig,
    pub oss: StorageOssConfig,
}

impl Default for StorageConfig {
    fn default() -> Self {
        Self {
            rootdirectory: "./storage".to_string(),
            redirect: false,
            capacity: 0,
            kind: "filesystem".to_string(),
            filesystem: StorageFilesystemConfig::default(),
            s3: StorageS3Config::default(),
            cos: StorageCosConfig::default(),
            oss: StorageOssConfig::default(),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct StorageFilesystemConfig {
    pub path: String,
}

impl Default for StorageFilesystemConfig {
    fn default() -> Self {
        Self {
            path: "/var/lib/sigma/oci/".to_string(),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct StorageS3Config {
    pub ak: String,
    pub sk: String,
    pub endpoint: String,
    pub region: String,
    pub bucket: String,
    pub force_path_style: bool,
}

impl Default for StorageS3Config {
    fn default() -> Self {
        Self {
            ak: String::new(),
            sk: String::new(),
            endpoint: String::new(),
            region: "cn-north-1".to_string(),
            bucket: "sigma".to_string(),
            force_path_style: true,
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct StorageCosConfig {
    pub ak: String,
    pub sk: String,
    pub endpoint: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct StorageOssConfig {
    pub ak: String,
    pub sk: String,
    pub endpoint: String,
    pub force_path_style: bool,
}

impl Default for StorageOssConfig {
    fn default() -> Self {
        Self {
            ak: String::new(),
            sk: String::new(),
            endpoint: String::new(),
            force_path_style: true,
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct ProxyConfig {
    pub enabled: bool,
    pub endpoint: String,
    pub tls_verify: bool,
    pub username: String,
    pub password: String,
}

impl Default for ProxyConfig {
    fn default() -> Self {
        Self {
            enabled: false,
            endpoint: "https://registry-1.docker.io".to_string(),
            tls_verify: true,
            username: String::new(),
            password: String::new(),
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct DaemonConfig {
    pub gc: DaemonGcConfig,
    pub builder: DaemonBuilderConfig,
    pub vulnerability: DaemonVulnerabilityConfig,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct DaemonGcConfig {
    pub batch_size: i64,
    pub worker_count: u32,
    pub record_batch_size: i64,
    pub lock_expire: HumanDuration,
    pub lock_wait_timeout: HumanDuration,
    pub cleanup: DaemonGcCleanupConfig,
}

impl Default for DaemonGcConfig {
    fn default() -> Self {
        Self {
            batch_size: 100,
            worker_count: 2,
            record_batch_size: 100,
            lock_expire: HumanDuration(Duration::from_secs(30)),
            lock_wait_timeout: HumanDuration(Duration::from_secs(5)),
            cleanup: DaemonGcCleanupConfig::default(),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct DaemonGcCleanupConfig {
    pub interval: HumanDuration,
    pub retention: HumanDuration,
    pub batch_size: i64,
}

impl Default for DaemonGcCleanupConfig {
    fn default() -> Self {
        Self {
            interval: HumanDuration(Duration::from_secs(6 * 3_600)),
            retention: HumanDuration(Duration::from_secs(7 * 24 * 3_600)),
            batch_size: 1_000,
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct DaemonBuilderConfig {
    pub enabled: bool,
    pub image: String,
    #[serde(rename = "type")]
    pub kind: String,
    pub tls_verify: bool,
    pub docker: BuilderDockerConfig,
    pub kubernetes: BuilderKubernetesConfig,
    pub podman: BuilderPodmanConfig,
}

impl Default for DaemonBuilderConfig {
    fn default() -> Self {
        Self {
            enabled: false,
            image: "ghcr.io/go-sigma/sigma-builder:nightly".to_string(),
            kind: "docker".to_string(),
            tls_verify: true,
            docker: BuilderDockerConfig::default(),
            kubernetes: BuilderKubernetesConfig::default(),
            podman: BuilderPodmanConfig::default(),
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct BuilderDockerConfig {
    pub sock: Option<String>,
    pub network: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct BuilderKubernetesConfig {
    pub kubeconfig: Option<String>,
    pub namespace: String,
}

impl Default for BuilderKubernetesConfig {
    fn default() -> Self {
        Self {
            kubeconfig: None,
            namespace: "sigma-builder".to_string(),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct BuilderPodmanConfig {
    pub uri: String,
}

impl Default for BuilderPodmanConfig {
    fn default() -> Self {
        Self {
            uri: "unix:///run/podman/podman.sock".to_string(),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct DaemonVulnerabilityConfig {
    pub stale_timeout: HumanDuration,
    pub grype: GrypeConfig,
}

impl Default for DaemonVulnerabilityConfig {
    fn default() -> Self {
        Self {
            stale_timeout: HumanDuration(Duration::from_secs(6 * 3_600)),
            grype: GrypeConfig::default(),
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct GrypeConfig {
    pub db_cache_dir: Option<String>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct AuthConfig {
    pub anonymous: AuthAnonymousConfig,
    pub admin: AuthAdminConfig,
    pub token: AuthTokenConfig,
    pub jwt: AuthJwtConfig,
    pub oauth2: AuthOauth2Config,
    pub login_rate_limit: AuthLoginRateLimitConfig,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct AuthAnonymousConfig {
    pub enabled: bool,
}

impl Default for AuthAnonymousConfig {
    fn default() -> Self {
        Self { enabled: true }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct AuthAdminConfig {
    pub username: String,
    pub password: String,
    pub email: String,
}

impl Default for AuthAdminConfig {
    fn default() -> Self {
        Self {
            username: "sigma".to_string(),
            password: String::new(),
            email: "sigma@sigma.io".to_string(),
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct AuthTokenConfig {
    pub realm: String,
    pub service: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct AuthJwtConfig {
    pub ttl: HumanDuration,
    pub refresh_ttl: HumanDuration,
    pub private_key: String,
}

impl Default for AuthJwtConfig {
    fn default() -> Self {
        Self {
            ttl: HumanDuration(Duration::from_secs(6 * 3_600)),
            refresh_ttl: HumanDuration(Duration::from_secs(72 * 3_600)),
            private_key: String::new(),
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct AuthOauth2Config {
    pub github: Oauth2ProviderConfig,
    pub gitlab: Oauth2ProviderConfig,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct Oauth2ProviderConfig {
    pub enabled: bool,
    pub client_id: String,
    pub client_secret: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct AuthLoginRateLimitConfig {
    pub enabled: bool,
    pub max_failures: u32,
    pub window: HumanDuration,
    pub delay: HumanDuration,
}

impl Default for AuthLoginRateLimitConfig {
    fn default() -> Self {
        Self {
            enabled: true,
            max_failures: 5,
            window: HumanDuration(Duration::from_secs(300)),
            delay: HumanDuration(Duration::from_secs(1)),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct AuditConfig {
    pub enabled: bool,
    pub record_list_get: bool,
    pub cleanup: AuditCleanupConfig,
}

impl Default for AuditConfig {
    fn default() -> Self {
        Self {
            enabled: true,
            record_list_get: false,
            cleanup: AuditCleanupConfig::default(),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct AuditCleanupConfig {
    pub soft_delete_after_months: i64,
    pub hard_delete_after_months: i64,
    pub interval: HumanDuration,
    pub batch_size: i64,
}

impl Default for AuditCleanupConfig {
    fn default() -> Self {
        Self {
            soft_delete_after_months: 3,
            hard_delete_after_months: 6,
            interval: HumanDuration(Duration::from_secs(168 * 3_600)),
            batch_size: 1_000,
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct TraceConfig {
    pub enabled: bool,
    pub endpoint: String,
    pub protocol: String,
    pub insecure: bool,
    pub sample_ratio: f64,
    pub service_name: String,
}

impl Default for TraceConfig {
    fn default() -> Self {
        Self {
            enabled: false,
            endpoint: String::new(),
            protocol: "grpc".to_string(),
            insecure: true,
            sample_ratio: 1.0,
            service_name: "sigma".to_string(),
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_human_durations() {
        assert_eq!(parse_duration("30s").unwrap(), Duration::from_secs(30));
        assert_eq!(parse_duration("5m").unwrap(), Duration::from_secs(300));
        assert_eq!(parse_duration("1h").unwrap(), Duration::from_secs(3_600));
        assert_eq!(parse_duration("7d").unwrap(), Duration::from_secs(604_800));
        assert_eq!(parse_duration("250ms").unwrap(), Duration::from_millis(250));
        assert_eq!(parse_duration("45").unwrap(), Duration::from_secs(45));
        assert!(parse_duration("nope").is_err());
    }

    #[test]
    fn loads_yaml_with_defaults() {
        let config = Config::load_from_str(
            r#"
log:
  level: debug
database:
  type: sqlite3
  sqlite3:
    path: ./sigma-test.db
auth:
  jwt:
    ttl: 1h
"#,
        )
        .unwrap();
        assert_eq!(config.log.level, "debug");
        assert_eq!(config.database.kind, "sqlite3");
        assert_eq!(config.auth.jwt.ttl.as_secs(), 3_600);
        assert_eq!(config.cache.kind, "inmemory");
        assert_eq!(config.workqueue.inmemory.concurrency, 1_024);
    }

    #[test]
    fn applies_env_overrides_without_underscores() {
        let mut config = Config::default();
        config
            .apply_env([
                ("SIGMA_LOG_LEVEL".to_string(), "debug".to_string()),
                (
                    "SIGMA_DAEMON_BUILDER_TLSVERIFY".to_string(),
                    "false".to_string(),
                ),
                ("SIGMA_HTTP_STATIC_ENABLED".to_string(), "true".to_string()),
                (
                    "SIGMA_DATABASE_SQLITE3_PATH".to_string(),
                    "/tmp/x.db".to_string(),
                ),
                ("SIGMA_UNKNOWN_KEY".to_string(), "ignored".to_string()),
            ])
            .unwrap();
        assert_eq!(config.log.level, "debug");
        assert!(!config.daemon.builder.tls_verify);
        assert!(config.http.static_.enabled);
        assert_eq!(config.database.sqlite3.path, "/tmp/x.db");
    }

    #[test]
    fn rejects_unsupported_database() {
        let config = Config {
            database: DatabaseConfig {
                kind: "oracle".to_string(),
                ..Default::default()
            },
            ..Default::default()
        };
        assert!(config.validate().is_err());
    }
}
