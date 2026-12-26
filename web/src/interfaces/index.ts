/**
 * Copyright 2024 sigma
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

import { NamespaceRole, UserRole, WebhookAction, WebhookResourceType } from "./enums";

export interface INotification {
  level?: string;
  title: string;
  message: string;
  autoClose?: number;
}

export interface IHTTPError {
  code: number;
  title: string;
  description: string;
}

export interface IUserItem {
  id: number;
  username: string;
  email: string;
  avatar?: string;
  status: string;
  last_login: string;
  namespace_count: number;
  namespace_limit: number;
  role: string;
  created_at: string;
  updated_at: string;
}

export interface IUserList {
  items: IUserItem[];
  total: number;
}

export interface IUserSelf {
  id: number;
  username: string;
  email: string;
  avatar?: string;
  role: UserRole;
  password_change_required?: boolean;
}

export interface IOauth2ClientID {
  client_id: string;
  state: string;
}

export interface IUserLoginResponse {
  id: number;
  username: string;
  email: string;
  token: string;
  refresh_token: string;
  // password_change_required is true when the account still uses its generated password.
  password_change_required?: boolean;
}

export interface INamespaceItem {
  // Entity ids are ULID strings: never parse them as numbers.
  id: string;
  name: string;
  description: string;
  avatar?: string;
  overview: string;
  size: number;
  size_limit: number;
  repository_count: number;
  repository_limit: number;
  tag_count: number;
  tag_limit: number;
  visibility: string;
  role?: NamespaceRole;
  proxy_enabled?: boolean;
  registry_endpoints?: Array<{ endpoint_id: string; prefix?: string }>;
  created_at: string;
  updated_at: string;
}

export interface INamespaceList {
  items: INamespaceItem[];
  total: number;
}

export interface IRepositoryItem {
  id: string;
  namespace_id: string;
  name: string;
  description: string;
  overview: string;
  tag_count: number;
  tag_limit: number;
  size_limit: number;
  size: number;
  created_at: string;
  updated_at: string;

  builder?: IBuilderItem;
}

export interface IRepositoryList {
  items: IRepositoryItem[];
  total: number;
}

export interface IArtifactList {
  items: IArtifact[];
  total: number;
}

export interface IArtifact {
  id: number;
  digest: string;
  media_type: string;
  raw: string;
  config_media_type: string;
  config_raw: string;
  type: string;
  size: number;
  blob_size: number;
  last_pull: string;
  pushed_at: string;
  pull_times: number;
  vulnerability: string;
  sbom: string;
  created_at: string;
  updated_at: string;
}

export interface ITagItem {
  id: number;
  name: string;
  artifact: IArtifact;
  artifacts: IArtifact[];
  pull_times: number;
  pushed_at: string;
  created_at: string;
  updated_at: string;
}

export interface ITagList {
  items: ITagItem[];
  total: number;
}

export enum IOrder {
  Asc = "asc",
  Desc = "desc",
  None = "none",
}

export interface ISizeWithUnit {
  unit: string;
  size: number;
}

export interface IVuln {
  critical: string;
  high: string;
  medium: string;
  low: string;
}

export interface IDistro {
  name: string;
  version: string;
}

export interface ISbom {
  distro: IDistro;
  os: string;
  architecture: string;
}

export interface IImageConfig {
  architecture: string;
  os: string;
}

export interface IEndpoint {
  endpoint: string;
}

export interface IArtifactLayer {
  index: number;
  digest: string;
  diff_id: string;
  media_type: string;
  size: number;
  command: string;
  created_at: string;
}

export interface IArtifactLayers {
  id: string;
  digest: string;
  media_type: string;
  repository: string;
  size: number;
  blob_size: number;
  os: string;
  architecture: string;
  distro: string;
  pushed_at: string;
  pull_times: number;
  annotations?: Record<string, string>;
  config_labels?: Record<string, string>;
  layers: IArtifactLayer[];
}

export interface IArtifactVulnerability {
  id: string;
  severity: string;
  package: string;
  package_version: string;
  package_type: string;
  package_language: string;
  purl: string;
  fix_state: string;
  fix_versions: string[];
  fix_date: string;
  suggested_version: string;
  description: string;
  data_source: string;
  namespace: string;
  urls: string[];
  cvss_version: string;
  cvss_vector: string;
  cvss_score: number;
  epss_score: number;
  epss_percentile: number;
  cwes: string[];
  known_exploited: string;
  layers: string[];
  paths: string[];
}

export interface IArtifactVulnerabilities {
  status: string;
  scanned_at: string;
  db_built_at: string;
  total: number;
  critical: number;
  high: number;
  medium: number;
  low: number;
  negligible: number;
  unknown: number;
  items: IArtifactVulnerability[];
}

export interface ICodeRepositoryOwnerItem {
  id: string;
  owner_id: string;
  owner: string;
  is_org: boolean;
  created_at: string;
  updated_at: string;
}

export interface ICodeRepositoryOwnerList {
  items: ICodeRepositoryOwnerItem[];
  total: number;
}

export interface ICodeRepositoryItem {
  id: string;
  repository_id: string;
  name: string;
  owner_id: string;
  owner: string;
  is_org: boolean;
  clone_url: string;
  ssh_url: string;
  oci_repo_count: number;
  pushed_at: string;
  created_at: string;
  updated_at: string;
}

export interface ICodeRepositoryList {
  items: ICodeRepositoryItem[];
  total: number;
}

export interface ICodeRepositoryBranchItem {
  name: string;
}

export interface ICodeRepositoryBranchList {
  items: ICodeRepositoryBranchItem[];
  total: number;
}

export interface ICodeRepositoryProviderItem {
  provider: string;
  display_name: string;
  base_url: string;
  oauth_enabled: boolean;
  linked: boolean;
  account_id?: string;
  credential_type: string;
  has_credential: boolean;
  cr_last_update_timestamp: string;
  cr_last_update_status: string;
  cr_last_update_message?: string;
}

export interface ICodeRepositoryCredential {
  type: string;
  token?: string;
  username?: string;
  has_ssh_key: boolean;
  has_password: boolean;
  created_at: string;
  updated_at: string;
}

export interface ICodeRepositoryCredentialPayload {
  type: string;
  token?: string;
  ssh_key?: string;
  username?: string;
  password?: string;
}

export interface ICodeRepositoryCredentialValidation {
  provider: string;
  type: string;
  account_id: string;
  username: string;
  validated: boolean;
}

export interface ICodeRepositoryProviderList {
  items: ICodeRepositoryProviderItem[];
  total: number;
}

export interface ICodeRepositoryUser3rdParty {
  id: number;
  account_id: string;
  cr_last_update_timestamp: string;
  cr_last_update_status: string;
  cr_last_update_message: string;
  created_at: string;
  updated_at: string;
}

export interface IBuilderItem {
  id: string;
  repository_id: string;
  source: string;

  code_repository_id?: string;

  dockerfile?: string;

  scm_repository?: string;
  scm_credential_type?: string;
  scm_ssh_key?: string;
  scm_token?: string;
  scm_username?: string;
  scm_password?: string;
  scm_provider?: string;

  scm_branch?: string;

  scm_depth?: number;
  scm_submodule?: boolean;

  cron_rule?: string;
  cron_branch?: string;
  cron_tag_template?: string;

  webhook_branch_name?: string;
  webhook_branch_tag_template?: string;
  webhook_tag_tag_template?: string;

  buildkit_insecure_registry?: string[];
  buildkit_context?: string;
  buildkit_dockerfile?: string;
  buildkit_platforms: string[];
  buildkit_cache_enabled: boolean;
}

export interface IBuilderRunnerList {
  items: IBuilderRunnerItem[];
  total: number;
}

export interface IBuilderRunnerItem {
  id: string;
  builder_id: string;
  status: string;
  status_message?: string;
  tag?: string;
  raw_tag: string;
  description?: string;
  scm_branch?: string;

  started_at?: number;
  ended_at?: number;

  created_at: string;
  updated_at: string;
}

export interface IRunOrRerunRunnerResponse {
  runner_id: string;
}

export interface IVersion {
  version: string;
  git_hash: string;
  build_date: string;
}

export interface IGcRepositoryRule {
  is_running: boolean;
  cron_enabled: boolean;
  cron_rule?: string;
  cron_next_trigger?: string;
  retention_day: number;
  created_at: string;
  updated_at: string;
}

export interface IGcArtifactRule {
  is_running: boolean;
  cron_enabled: boolean;
  cron_rule?: string;
  cron_next_trigger?: string;
  retention_day: number;
  created_at: string;
  updated_at: string;
}

export interface IGcTagRule {
  is_running: boolean;
  cron_enabled: boolean;
  cron_rule?: string;
  cron_next_trigger?: string;
  retention_rule_type: string;
  retention_rule_amount: number;
  retention_pattern?: string;
  created_at: string;
  updated_at: string;
}

export interface IGcBlobRule {
  is_running: boolean;
  cron_enabled: boolean;
  cron_rule?: string;
  cron_next_trigger?: string;
  retention_day: number;
  created_at: string;
  updated_at: string;
}

export interface IDaemonGcLatestRunner {
  id?: string;
  status?: string;
  started_at?: string;
  ended_at?: string;
  success_count?: number;
  failed_count?: number;
  created_at?: string;
}

export interface IDaemonGcRuleItem {
  type: string;
  is_running: boolean;
  retention_day: number;
  cron_enabled: boolean;
  cron_rule?: string;
  cron_next_trigger?: string;
  retention_rule_type?: string;
  retention_rule_amount?: number;
  retention_pattern?: string;
  latest_runner?: IDaemonGcLatestRunner;
  created_at: string;
  updated_at: string;
}

export interface IDaemonGcRuleList {
  items: IDaemonGcRuleItem[];
}

export interface IGcRepositoryRunnerItem {
  id: number;
  status: string;
  message: string;
  success_count?: number;
  failed_count?: number;
  started_at?: string;
  ended_at?: string;
  raw_duration?: number;
  duration?: string;
  created_at: string;
  updated_at: string;
}

export interface IGcTagRunnerItem {
  id: number;
  status: string;
  message: string;
  success_count?: number;
  failed_count?: number;
  started_at?: string;
  ended_at?: string;
  raw_duration?: number;
  duration?: string;
  created_at: string;
  updated_at: string;
}

export interface IGcArtifactRunnerItem {
  id: number;
  status: string;
  message: string;
  success_count?: number;
  failed_count?: number;
  started_at?: string;
  ended_at?: string;
  raw_duration?: number;
  duration?: string;
  created_at: string;
  updated_at: string;
}

export interface IGcBlobRunnerItem {
  id: number;
  status: string;
  message: string;
  success_count?: number;
  failed_count?: number;
  started_at?: string;
  ended_at?: string;
  raw_duration?: number;
  duration?: string;
  created_at: string;
  updated_at: string;
}

export interface IGcRepositoryRunnerList {
  items: IGcRepositoryRunnerItem[];
  total: number;
}

export interface IGcTagRunnerList {
  items: IGcTagRunnerItem[];
  total: number;
}

export interface IGcArtifactRunnerList {
  items: IGcArtifactRunnerItem[];
  total: number;
}

export interface IGcArtifactRunnerList {
  items: IGcArtifactRunnerItem[];
  total: number;
}

export interface IGcBlobRunnerList {
  items: IGcBlobRunnerItem[];
  total: number;
}

export interface IGcRepositoryRecordItem {
  id: number;
  repository: string;
  status: string;
  message: string;
  created_at: string;
  updated_at: string;
}

export interface IGcTagRecordItem {
  id: number;
  tag: string;
  status: string;
  message: string;
  created_at: string;
  updated_at: string;
}

export interface IGcArtifactRecordItem {
  id: number;
  digest: string;
  status: string;
  message: string;
  created_at: string;
  updated_at: string;
}

export interface IGcBlobRecordItem {
  id: number;
  digest: string;
  status: string;
  message: string;
  created_at: string;
  updated_at: string;
}

export interface IGcRepositoryRecordList {
  items: IGcRepositoryRecordItem[];
  total: number;
}

export interface IGcTagRecordList {
  items: IGcTagRecordItem[];
  total: number;
}

export interface IGcArtifactRecordList {
  items: IGcArtifactRecordItem[];
  total: number;
}

export interface IGcBlobRecordList {
  items: IGcBlobRecordItem[];
  total: number;
}

export interface INamespaceRoleList {
  items: INamespaceRoleItem[];
  total: number;
}

export interface INamespaceRoleItem {
  id: number;
  username: string;
  user_id: number;
  role: string;
  created_at: string;
  updated_at: string;
}

export interface ISystemConfig {
  daemon: {
    builder: boolean;
  };
  anonymous: boolean;
  oauth2: {
    github: boolean;
    gitlab: boolean;
  };
}

export interface IWebhookItem {
  id: number;
  namespace_id?: number;
  url: string;
  secret?: string;
  ssl_verify: boolean;
  retry_times: number;
  retry_duration: number;
  enable: boolean;
  event_namespace?: boolean;
  event_repository: boolean;
  event_tag: boolean;
  event_artifact: boolean;
  event_member: boolean;
  created_at: string;
  updated_at: string;
}

export interface IWebhookList {
  items: IWebhookItem[];
  total: number;
}

export interface IWebhookLogItem {
  id: number;
  resource_type: WebhookResourceType;
  action: WebhookAction;
  status_code: number;
  req_header: string;
  req_body: string;
  resp_header: string;
  resp_body: string;
  created_at: string;
  updated_at: string;
}

export interface IWebhookLogList {
  items: IWebhookLogItem[];
  total: number;
}

export interface IOverviewNamespace {
  id: string;
  name: string;
  visibility: string;
  repositories: number;
  tags: number;
  size: number;
  size_limit: number;
}

export interface IOverview {
  scope: "global" | "self";
  storage: { used: number; capacity: number };
  counts: { namespaces: number; repositories: number; tags: number };
  activity: { push: number; pull: number; push_delta: number; pull_delta: number };
  namespaces: IOverviewNamespace[];
}

export interface IDailyActivity {
  date: string;
  push_count: number;
  pull_count: number;
}

export interface IDailyActivityList {
  items: IDailyActivity[];
}

export interface IDailyBuildCount {
  date: string;
  success: number;
  failed: number;
}

export interface IBuildSummary {
  success: number;
  failed: number;
  success_rate: number;
  fastest: number;
  slowest: number;
}

export interface IDailyBuildList {
  items: IDailyBuildCount[];
  summary: IBuildSummary;
}

export interface IRegistryEndpointItem {
  id: string;
  name: string;
  endpoint: string;
  username?: string;
  has_password: boolean;
  has_token: boolean;
  tls_verify: boolean;
  retry_count: number;
  created_at: string;
  updated_at: string;
}

export interface IRegistryEndpointList {
  total: number;
  items: IRegistryEndpointItem[];
}

export interface IRegistryEndpointAvailable {
  id: string;
  name: string;
  endpoint: string;
}

export type ReplicationTriggerMode = "manual" | "scheduled" | "event";

export type ReplicationRunStatus = "Pending" | "Doing" | "Success" | "PartialFailed" | "Failed";

export type ReplicationAction = "push" | "delete";

export interface IReplicationRuleItem {
  id: string;
  name: string;
  namespace_id: string;
  source_endpoint_id?: string;
  dest_endpoint_id: string;
  trigger_mode: ReplicationTriggerMode;
  cron?: string;
  filter_repo?: string;
  filter_tag?: string;
  filter_labels?: string;
  override: boolean;
  prune: boolean;
  enabled: boolean;
  last_run_id?: string;
  last_run_at?: number;
  created_at: string;
  updated_at: string;
}

export interface IReplicationRuleList {
  total: number;
  items: IReplicationRuleItem[];
}

export interface IReplicationRunItem {
  id: string;
  rule_id: string;
  trigger: ReplicationTriggerMode;
  status: ReplicationRunStatus;
  message?: string;
  operator?: string;
  started_at?: number;
  ended_at?: number;
  duration?: number;
  success_count: number;
  failed_count: number;
  created_at: string;
  updated_at: string;
}

export interface IReplicationRunList {
  total: number;
  items: IReplicationRunItem[];
}

export interface IReplicationTaskItem {
  id: string;
  run_id: string;
  action: ReplicationAction;
  repository: string;
  digest: string;
  tag: string;
  status: "Pending" | "Doing" | "Success" | "Failed";
  message?: string;
  attempts: number;
  created_at: string;
  updated_at: string;
}

export interface IReplicationTaskList {
  total: number;
  items: IReplicationTaskItem[];
}

export interface INamespaceHourlyMetric {
  hour: string;
  push_count: number;
  pull_count: number;
  size_delta: number;
  tag_delta: number;
}

export interface INamespaceHourlyMetricList {
  items: INamespaceHourlyMetric[];
}

export interface IAuditItem {
  id: string;
  user_id: string;
  username: string;
  user_role: string;
  namespace_id?: string;
  method: string;
  path: string;
  route: string;
  query: string;
  status_code: number;
  client_ip: string;
  user_agent: string;
  latency_ms: number;
  created_at: string;
}

export interface IAuditList {
  total: number;
  items: IAuditItem[];
}
