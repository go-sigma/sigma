//! JSON response shapes. Field names and formats follow the Go DTOs so the
//! existing web front end keeps working.

use serde::{Deserialize, Serialize};
use sigma_core::model::{
    DaemonGcLatestRunner, DaemonGcRecord, DaemonGcRule, DaemonGcRunner, Namespace, Repository, Tag,
    User, Visibility,
};
use sigma_core::utils::format_timestamp;
use sigma_dal::repo::MemberRecord;

/// `2006-01-02 15:04:05` or empty for absent timestamps.
pub fn ts(value: i64) -> String {
    format_timestamp(value)
}

pub fn opt_ts(value: Option<i64>) -> Option<String> {
    value.map(format_timestamp)
}

#[derive(Debug, Serialize)]
pub struct LoginResponse {
    pub refresh_token: String,
    pub token: String,
    pub id: String,
    pub email: String,
    pub username: String,
    pub password_change_required: bool,
}

#[derive(Debug, Deserialize)]
pub struct LoginRequest {
    pub username: String,
    pub password: String,
}

#[derive(Debug, Serialize)]
pub struct SelfResponse {
    pub id: String,
    pub email: String,
    pub username: String,
    pub role: String,
    pub password_change_required: bool,
    pub namespace_limit: i64,
    pub namespace_count: i64,
    pub created_at: String,
    pub updated_at: String,
}

impl From<User> for SelfResponse {
    fn from(user: User) -> Self {
        Self {
            id: user.id,
            email: user.email.clone().unwrap_or_default(),
            username: user.username,
            role: user.role.as_str().to_string(),
            password_change_required: user.password_change_required,
            namespace_limit: user.namespace_limit,
            namespace_count: user.namespace_count,
            created_at: ts(user.created_at),
            updated_at: ts(user.updated_at),
        }
    }
}

#[derive(Debug, Serialize)]
pub struct NamespaceItem {
    pub id: String,
    pub name: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub overview: Option<String>,
    pub visibility: Visibility,
    pub repository_limit: i64,
    pub repository_count: i64,
    pub tag_limit: i64,
    pub tag_count: i64,
    pub size: i64,
    pub size_limit: i64,
    pub created_at: String,
    pub updated_at: String,
}

impl From<Namespace> for NamespaceItem {
    fn from(namespace: Namespace) -> Self {
        Self {
            id: namespace.id,
            name: namespace.name,
            description: namespace.description,
            overview: namespace.overview,
            visibility: namespace.visibility,
            repository_limit: namespace.repository_limit,
            repository_count: namespace.repository_count,
            tag_limit: namespace.tag_limit,
            tag_count: namespace.tag_count,
            size: namespace.size,
            size_limit: namespace.size_limit,
            created_at: ts(namespace.created_at),
            updated_at: ts(namespace.updated_at),
        }
    }
}

#[derive(Debug, Serialize)]
pub struct RepositoryItem {
    pub id: String,
    pub namespace_id: String,
    pub name: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub overview: Option<String>,
    pub visibility: Visibility,
    pub tag_count: i64,
    pub tag_limit: i64,
    pub size_limit: i64,
    pub size: i64,
    pub builder: Option<serde_json::Value>,
    pub created_at: String,
    pub updated_at: String,
}

pub fn repository_item(mut repository: Repository, visibility: Visibility) -> RepositoryItem {
    repository.visibility = visibility;
    RepositoryItem {
        id: repository.id,
        namespace_id: repository.namespace_id,
        name: repository.name,
        description: repository.description,
        overview: repository.overview,
        visibility,
        tag_count: repository.tag_count,
        tag_limit: repository.tag_limit,
        size_limit: repository.size_limit,
        size: repository.size,
        builder: None,
        created_at: ts(repository.created_at),
        updated_at: ts(repository.updated_at),
    }
}

#[derive(Debug, Serialize)]
pub struct TagItem {
    pub id: String,
    pub repository_id: String,
    pub artifact_id: String,
    pub name: String,
    pub size: i64,
    pub pushed_at: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub last_pull: Option<String>,
    pub pull_times: i64,
    pub created_at: String,
    pub updated_at: String,
}

impl From<Tag> for TagItem {
    fn from(tag: Tag) -> Self {
        Self {
            id: tag.id,
            repository_id: tag.repository_id,
            artifact_id: tag.artifact_id,
            name: tag.name,
            // The size lives on the artifact; list endpoints can join later.
            size: 0,
            pushed_at: ts(tag.pushed_at),
            last_pull: opt_ts(tag.last_pull),
            pull_times: tag.pull_times,
            created_at: ts(tag.created_at),
            updated_at: ts(tag.updated_at),
        }
    }
}

#[derive(Debug, Serialize)]
pub struct MemberItem {
    pub id: String,
    pub user_id: String,
    pub username: String,
    pub role: String,
    pub created_at: String,
    pub updated_at: String,
}

impl From<MemberRecord> for MemberItem {
    fn from(record: MemberRecord) -> Self {
        Self {
            id: record.member.id,
            user_id: record.member.user_id,
            username: record.username,
            role: record.member.role.as_str().to_string(),
            created_at: ts(record.member.created_at),
            updated_at: ts(record.member.updated_at),
        }
    }
}

#[derive(Debug, Serialize)]
pub struct LatestRunnerItem {
    pub id: String,
    pub status: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub started_at: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ended_at: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub success_count: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub failed_count: Option<i64>,
    pub created_at: String,
}

impl From<DaemonGcLatestRunner> for LatestRunnerItem {
    fn from(runner: DaemonGcLatestRunner) -> Self {
        Self {
            id: runner.id,
            status: runner.status.as_str().to_string(),
            started_at: opt_ts(runner.started_at),
            ended_at: opt_ts(runner.ended_at),
            success_count: Some(runner.success_count),
            failed_count: Some(runner.failed_count),
            created_at: ts(runner.created_at),
        }
    }
}

#[derive(Debug, Serialize)]
pub struct DaemonGcRuleItem {
    #[serde(rename = "type")]
    pub kind: String,
    pub is_running: bool,
    pub retention_day: i64,
    pub cron_enabled: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cron_rule: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cron_next_trigger: Option<String>,
    pub retention_rule_type: String,
    pub retention_rule_amount: i64,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub retention_pattern: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub latest_runner: Option<LatestRunnerItem>,
    pub created_at: String,
    pub updated_at: String,
}

impl DaemonGcRuleItem {
    pub fn from_rule(rule: DaemonGcRule, latest: Option<DaemonGcLatestRunner>) -> Self {
        Self {
            kind: rule.kind.as_str().to_string(),
            is_running: rule.is_running,
            retention_day: rule.retention_day,
            cron_enabled: rule.cron_enabled,
            cron_rule: rule.cron_rule,
            cron_next_trigger: opt_ts(rule.cron_next_trigger),
            retention_rule_type: rule.retention_rule_type.as_str().to_string(),
            retention_rule_amount: rule.retention_rule_amount,
            retention_pattern: rule.retention_pattern,
            latest_runner: latest.map(Into::into),
            created_at: ts(rule.created_at),
            updated_at: ts(rule.updated_at),
        }
    }
}

#[derive(Debug, Serialize)]
pub struct RunnerItem {
    pub id: String,
    pub status: String,
    pub message: String,
    pub success_count: Option<i64>,
    pub failed_count: Option<i64>,
    pub started_at: Option<String>,
    pub ended_at: Option<String>,
    pub raw_duration: Option<i64>,
    pub duration: Option<String>,
    pub created_at: String,
    pub updated_at: String,
}

impl From<DaemonGcRunner> for RunnerItem {
    fn from(runner: DaemonGcRunner) -> Self {
        Self {
            id: runner.id,
            status: runner.status.as_str().to_string(),
            message: runner.message.unwrap_or_default(),
            success_count: Some(runner.success_count),
            failed_count: Some(runner.failed_count),
            started_at: opt_ts(runner.started_at),
            ended_at: opt_ts(runner.ended_at),
            raw_duration: runner.duration,
            duration: runner.duration.map(format_duration),
            created_at: ts(runner.created_at),
            updated_at: ts(runner.updated_at),
        }
    }
}

fn format_duration(millis: i64) -> String {
    let seconds = (millis / 1_000).max(0);
    if seconds >= 3_600 {
        format!("{}h", seconds / 3_600)
    } else if seconds >= 60 {
        format!("{}m", seconds / 60)
    } else {
        format!("{seconds}s")
    }
}

#[derive(Debug, Serialize)]
pub struct RecordItem {
    pub id: String,
    pub resource: String,
    /// The Go DTO exposes the resource under `digest` for tag records; keep
    /// both keys so existing clients keep working.
    pub digest: String,
    pub status: String,
    pub message: String,
    pub created_at: String,
    pub updated_at: String,
}

impl From<DaemonGcRecord> for RecordItem {
    fn from(record: DaemonGcRecord) -> Self {
        Self {
            id: record.id,
            resource: record.resource.clone(),
            digest: record.resource,
            status: record.status.as_str().to_string(),
            message: record.message.unwrap_or_default(),
            created_at: ts(record.created_at),
            updated_at: ts(record.updated_at),
        }
    }
}

#[derive(Debug, Serialize)]
pub struct ListRulesResponse {
    pub items: Vec<DaemonGcRuleItem>,
}

#[derive(Debug, Serialize)]
pub struct IdResponse {
    pub id: String,
}

#[derive(Debug, Serialize)]
pub struct MessageResponse {
    pub message: String,
}
