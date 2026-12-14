//! Domain models mirroring the database schema and the JSON wire format.

use std::fmt;
use std::str::FromStr;

use serde::{Deserialize, Serialize};

/// Pagination and sorting parameters accepted by list endpoints.
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
pub struct Pagination {
    pub page: Option<i64>,
    pub limit: Option<i64>,
    pub sort: Option<String>,
    pub method: Option<SortMethod>,
}

impl Pagination {
    pub fn page(&self) -> i64 {
        self.page.unwrap_or(1).max(1)
    }

    pub fn limit(&self) -> i64 {
        self.limit
            .unwrap_or(crate::consts::DEFAULT_PAGE_SIZE)
            .clamp(1, crate::consts::MAX_PAGE_SIZE)
    }

    pub fn offset(&self) -> i64 {
        (self.page() - 1) * self.limit()
    }
}

/// Sort direction.
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq, Serialize, Deserialize)]
pub enum SortMethod {
    #[serde(rename = "asc")]
    Asc,
    #[default]
    #[serde(rename = "desc")]
    Desc,
}

impl SortMethod {
    pub fn as_sql(self) -> &'static str {
        match self {
            SortMethod::Asc => "ASC",
            SortMethod::Desc => "DESC",
        }
    }
}

/// A page of results.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Paged<T> {
    pub total: i64,
    pub items: Vec<T>,
}

impl<T> Paged<T> {
    pub fn empty() -> Self {
        Self {
            total: 0,
            items: Vec::new(),
        }
    }
}

/// Namespace / repository visibility.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Default, Serialize, Deserialize)]
pub enum Visibility {
    #[serde(rename = "public")]
    Public,
    #[default]
    #[serde(rename = "private")]
    Private,
}

impl Visibility {
    pub fn as_str(self) -> &'static str {
        match self {
            Visibility::Public => "public",
            Visibility::Private => "private",
        }
    }
}

impl FromStr for Visibility {
    type Err = String;

    fn from_str(value: &str) -> Result<Self, Self::Err> {
        match value {
            "public" => Ok(Visibility::Public),
            "private" => Ok(Visibility::Private),
            other => Err(format!("invalid visibility {other:?}")),
        }
    }
}

/// Global user role.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Default, Serialize, Deserialize)]
pub enum UserRole {
    #[serde(rename = "Admin")]
    Admin,
    #[default]
    #[serde(rename = "User")]
    User,
}

impl UserRole {
    pub fn as_str(self) -> &'static str {
        match self {
            UserRole::Admin => "Admin",
            UserRole::User => "User",
        }
    }
}

impl FromStr for UserRole {
    type Err = String;

    fn from_str(value: &str) -> Result<Self, Self::Err> {
        match value {
            "Admin" => Ok(UserRole::Admin),
            "User" => Ok(UserRole::User),
            other => Err(format!("invalid user role {other:?}")),
        }
    }
}

/// User account status.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Default, Serialize, Deserialize)]
pub enum UserStatus {
    #[default]
    #[serde(rename = "Active")]
    Active,
    #[serde(rename = "Inactive")]
    Inactive,
}

impl UserStatus {
    pub fn as_str(self) -> &'static str {
        match self {
            UserStatus::Active => "Active",
            UserStatus::Inactive => "Inactive",
        }
    }
}

/// Namespace membership role.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
pub enum NamespaceRole {
    #[serde(rename = "NamespaceAdmin")]
    Admin,
    #[serde(rename = "namespace_manager")]
    Manager,
    #[serde(rename = "NamespaceReader")]
    Reader,
}

impl NamespaceRole {
    pub fn as_str(self) -> &'static str {
        match self {
            NamespaceRole::Admin => "NamespaceAdmin",
            NamespaceRole::Manager => "namespace_manager",
            NamespaceRole::Reader => "NamespaceReader",
        }
    }
}

impl FromStr for NamespaceRole {
    type Err = String;

    fn from_str(value: &str) -> Result<Self, Self::Err> {
        match value {
            "NamespaceAdmin" | "namespace_owner" | "owner" => Ok(NamespaceRole::Admin),
            "namespace_manager" | "namespace_maintainer" | "maintainer" => {
                Ok(NamespaceRole::Manager)
            }
            "NamespaceReader" | "namespace_reader" | "reader" => Ok(NamespaceRole::Reader),
            other => Err(format!("invalid namespace role {other:?}")),
        }
    }
}

/// Daemon GC rule type.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
pub enum GcRuleType {
    #[serde(rename = "GcRepository")]
    Repository,
    #[serde(rename = "GcArtifact")]
    Artifact,
    #[serde(rename = "GcBlob")]
    Blob,
    #[serde(rename = "GcTag")]
    Tag,
}

impl GcRuleType {
    pub fn as_str(self) -> &'static str {
        match self {
            GcRuleType::Repository => "GcRepository",
            GcRuleType::Artifact => "GcArtifact",
            GcRuleType::Blob => "GcBlob",
            GcRuleType::Tag => "GcTag",
        }
    }
}

impl FromStr for GcRuleType {
    type Err = String;

    fn from_str(value: &str) -> Result<Self, Self::Err> {
        match value {
            "GcRepository" => Ok(GcRuleType::Repository),
            "GcArtifact" => Ok(GcRuleType::Artifact),
            "GcBlob" => Ok(GcRuleType::Blob),
            "GcTag" => Ok(GcRuleType::Tag),
            other => Err(format!("invalid gc rule type {other:?}")),
        }
    }
}

/// Retention policy flavour.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Default, Serialize, Deserialize)]
pub enum RetentionRuleType {
    #[default]
    #[serde(rename = "Day")]
    Day,
    #[serde(rename = "Quantity")]
    Quantity,
}

impl RetentionRuleType {
    pub fn as_str(self) -> &'static str {
        match self {
            RetentionRuleType::Day => "Day",
            RetentionRuleType::Quantity => "Quantity",
        }
    }
}

/// Status shared by every background task.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Default, Serialize, Deserialize)]
pub enum TaskStatus {
    #[default]
    #[serde(rename = "Pending")]
    Pending,
    #[serde(rename = "Doing")]
    Doing,
    #[serde(rename = "Success")]
    Success,
    #[serde(rename = "Failed")]
    Failed,
}

impl TaskStatus {
    pub fn as_str(self) -> &'static str {
        match self {
            TaskStatus::Pending => "Pending",
            TaskStatus::Doing => "Doing",
            TaskStatus::Success => "Success",
            TaskStatus::Failed => "Failed",
        }
    }

    pub fn is_terminal(self) -> bool {
        matches!(self, TaskStatus::Success | TaskStatus::Failed)
    }
}

impl FromStr for TaskStatus {
    type Err = String;

    fn from_str(value: &str) -> Result<Self, Self::Err> {
        match value {
            "Pending" => Ok(TaskStatus::Pending),
            "Doing" => Ok(TaskStatus::Doing),
            "Success" => Ok(TaskStatus::Success),
            "Failed" => Ok(TaskStatus::Failed),
            other => Err(format!("invalid task status {other:?}")),
        }
    }
}

/// Per-resource GC record status.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Default, Serialize, Deserialize)]
pub enum GcRecordStatus {
    #[default]
    #[serde(rename = "Success")]
    Success,
    #[serde(rename = "Failed")]
    Failed,
}

impl GcRecordStatus {
    pub fn as_str(self) -> &'static str {
        match self {
            GcRecordStatus::Success => "Success",
            GcRecordStatus::Failed => "Failed",
        }
    }
}

/// Artifact media type bucket.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Default, Serialize, Deserialize)]
pub enum ArtifactType {
    #[default]
    #[serde(rename = "Unknown")]
    Unknown,
    #[serde(rename = "Image")]
    Image,
    #[serde(rename = "Chart")]
    Chart,
    #[serde(rename = "Cnab")]
    Cnab,
    #[serde(rename = "Wasm")]
    Wasm,
}

impl ArtifactType {
    pub fn as_str(self) -> &'static str {
        match self {
            ArtifactType::Unknown => "Unknown",
            ArtifactType::Image => "Image",
            ArtifactType::Chart => "Chart",
            ArtifactType::Cnab => "Cnab",
            ArtifactType::Wasm => "Wasm",
        }
    }
}

/// A sigma user.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct User {
    pub id: String,
    pub username: String,
    pub password: Option<String>,
    pub email: Option<String>,
    pub password_change_required: bool,
    pub last_login: i64,
    pub status: UserStatus,
    pub role: UserRole,
    pub namespace_limit: i64,
    pub namespace_count: i64,
    pub created_at: i64,
    pub updated_at: i64,
}

impl User {
    pub fn is_admin(&self) -> bool {
        self.role == UserRole::Admin
    }

    pub fn display_email(&self) -> String {
        self.email.clone().unwrap_or_default()
    }
}

/// A namespace.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Namespace {
    pub id: String,
    pub name: String,
    pub description: Option<String>,
    pub overview: Option<String>,
    pub visibility: Visibility,
    pub size_limit: i64,
    pub size: i64,
    pub repository_limit: i64,
    pub repository_count: i64,
    pub tag_limit: i64,
    pub tag_count: i64,
    pub created_at: i64,
    pub updated_at: i64,
}

/// Namespace membership entry.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct NamespaceMember {
    pub id: String,
    pub user_id: String,
    pub namespace_id: String,
    pub role: NamespaceRole,
    pub created_at: i64,
    pub updated_at: i64,
}

/// A repository inside a namespace.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Repository {
    pub id: String,
    pub namespace_id: String,
    pub name: String,
    pub description: Option<String>,
    pub overview: Option<String>,
    pub visibility: Visibility,
    pub size_limit: i64,
    pub size: i64,
    pub tag_limit: i64,
    pub tag_count: i64,
    pub created_at: i64,
    pub updated_at: i64,
}

/// A tag pointing at an artifact.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Tag {
    pub id: String,
    pub repository_id: String,
    pub artifact_id: String,
    pub name: String,
    pub pushed_at: i64,
    pub last_pull: Option<i64>,
    pub pull_times: i64,
    pub created_at: i64,
    pub updated_at: i64,
}

/// An artifact (manifest) stored in a repository.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Artifact {
    pub id: String,
    pub namespace_id: String,
    pub repository_id: String,
    pub digest: String,
    pub size: i64,
    pub blobs_size: i64,
    pub content_type: String,
    pub kind: ArtifactType,
    pub pushed_at: i64,
    pub last_pull: Option<i64>,
    pub referrer_id: Option<String>,
    pub referrer_digest: Option<String>,
    pub pull_times: i64,
    pub created_at: i64,
    pub updated_at: i64,
}

/// A content-addressed blob.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Blob {
    pub id: String,
    pub digest: String,
    pub size: i64,
    pub content_type: String,
    pub pushed_at: i64,
    pub last_pull: Option<i64>,
    pub pull_times: i64,
    pub created_at: i64,
    pub updated_at: i64,
}

/// Audit log entry.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct AuditLog {
    pub id: String,
    pub user_id: String,
    pub username: String,
    pub user_role: String,
    pub namespace_id: Option<String>,
    pub method: String,
    pub path: String,
    pub route: String,
    pub query: Option<String>,
    pub status_code: i64,
    pub client_ip: String,
    pub user_agent: String,
    pub latency_ms: i64,
    pub created_at: i64,
    pub updated_at: i64,
}

/// Key/value setting.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Setting {
    pub id: String,
    pub key: String,
    pub value: Option<String>,
    pub created_at: i64,
    pub updated_at: i64,
}

/// Daemon GC rule.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct DaemonGcRule {
    pub id: String,
    pub namespace_id: Option<String>,
    pub kind: GcRuleType,
    pub is_running: bool,
    pub retention_day: i64,
    pub cron_enabled: bool,
    pub cron_rule: Option<String>,
    pub cron_next_trigger: Option<i64>,
    pub retention_rule_type: RetentionRuleType,
    pub retention_rule_amount: i64,
    pub retention_pattern: Option<String>,
    pub created_at: i64,
    pub updated_at: i64,
}

/// Latest run summary embedded in the daemon rule list.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct DaemonGcLatestRunner {
    pub id: String,
    pub status: TaskStatus,
    pub started_at: Option<i64>,
    pub ended_at: Option<i64>,
    pub success_count: i64,
    pub failed_count: i64,
    pub created_at: i64,
}

/// A daemon GC run.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct DaemonGcRunner {
    pub id: String,
    pub rule_id: String,
    pub status: TaskStatus,
    pub message: Option<String>,
    pub started_at: Option<i64>,
    pub ended_at: Option<i64>,
    pub duration: Option<i64>,
    pub success_count: i64,
    pub failed_count: i64,
    pub created_at: i64,
    pub updated_at: i64,
}

/// A per-resource outcome recorded by a GC run.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct DaemonGcRecord {
    pub id: String,
    pub runner_id: String,
    pub resource: String,
    pub status: GcRecordStatus,
    pub message: Option<String>,
    pub created_at: i64,
    pub updated_at: i64,
}

impl fmt::Display for GcRuleType {
    fn fmt(&self, formatter: &mut fmt::Formatter<'_>) -> fmt::Result {
        formatter.write_str(self.as_str())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn pagination_clamps_limits() {
        let pagination = Pagination {
            page: Some(0),
            limit: Some(10_000),
            ..Default::default()
        };
        assert_eq!(pagination.page(), 1);
        assert_eq!(pagination.limit(), crate::consts::MAX_PAGE_SIZE);
        assert_eq!(pagination.offset(), 0);
    }

    #[test]
    fn enums_use_go_wire_names() {
        assert_eq!(
            serde_json::to_string(&RetentionRuleType::Quantity).unwrap(),
            "\"Quantity\""
        );
        assert_eq!(
            serde_json::to_string(&GcRuleType::Repository).unwrap(),
            "\"GcRepository\""
        );
        assert_eq!(
            serde_json::to_string(&TaskStatus::Doing).unwrap(),
            "\"Doing\""
        );
        assert_eq!(
            serde_json::to_string(&Visibility::Public).unwrap(),
            "\"public\""
        );
    }
}
