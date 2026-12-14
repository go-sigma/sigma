//! Process-wide constants. Listening ports are fixed exactly like the Go
//! implementation; they are intentionally not configurable.

/// Application name used in logs, traces and swagger.
pub const APP_NAME: &str = "sigma";

/// Build version injected at compile time.
pub const VERSION: &str = env!("CARGO_PKG_VERSION");

/// API prefix for sigma's own JSON API.
pub const API_V1: &str = "/api/v1";

/// OCI distribution API prefix.
pub const API_V2: &str = "/v2";

/// Main server port.
pub const SERVER_PORT: u16 = 3000;
/// Background worker health/metrics port.
pub const WORKER_PORT: u16 = 3001;
/// Distribution-only process port.
pub const DISTRIBUTION_PORT: u16 = 3002;
/// Static web front end port.
pub const WEB_PORT: u16 = 8080;

/// Default page size for list endpoints.
pub const DEFAULT_PAGE_SIZE: i64 = 10;
/// Maximum page size accepted by list endpoints.
pub const MAX_PAGE_SIZE: i64 = 1_000;

/// Header carrying the OCI distribution API version.
pub const DOCKER_DISTRIBUTION_API_VERSION: &str = "registry/2.0";

/// Well known setting key for the persisted JWT secret.
pub const SETTING_JWT_SECRET: &str = "auth.jwt.secret";

/// Well known setting key for the persisted initial admin password.
pub const SETTING_INITIAL_PASSWORD: &str = "auth.admin.initial_password";
