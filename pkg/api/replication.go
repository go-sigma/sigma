// Copyright 2026 sigma
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package api

import "github.com/go-sigma/sigma/pkg/api/enums"

// DaemonReplicationEventPayload is emitted after a replicated tag event commits.
type DaemonReplicationEventPayload struct {
	Action       enums.ReplicationAction `json:"action"`
	RepositoryID string                  `json:"repository_id"`
	Tag          string                  `json:"tag"`
	Digest       string                  `json:"digest"`
	OriginHost   string                  `json:"origin_host,omitempty"`
}

// DaemonReplicationTaskPayload identifies a pending replication task.
type DaemonReplicationTaskPayload struct {
	TaskID string `json:"task_id"`
}

// ReplicationRuleItem is a replication rule returned by the API.
type ReplicationRuleItem struct {
	ID               string                       `json:"id"`
	Name             string                       `json:"name"`
	NamespaceID      string                       `json:"namespace_id"`
	SourceEndpointID *string                      `json:"source_endpoint_id,omitempty"`
	DestEndpointID   string                       `json:"dest_endpoint_id"`
	TriggerMode      enums.ReplicationTriggerMode `json:"trigger_mode"`
	Cron             *string                      `json:"cron,omitempty"`
	FilterRepo       *string                      `json:"filter_repo,omitempty"`
	FilterTag        *string                      `json:"filter_tag,omitempty"`
	FilterLabels     *string                      `json:"filter_labels,omitempty"`
	Override         bool                         `json:"override"`
	Prune            bool                         `json:"prune"`
	Enabled          bool                         `json:"enabled"`
	LastRunID        *string                      `json:"last_run_id,omitempty"`
	LastRunAt        *int64                       `json:"last_run_at,omitempty"`
	CreatedAt        string                       `json:"created_at"`
	UpdatedAt        string                       `json:"updated_at"`
}

// ReplicationRuleListResponse is the response for listing replication rules.
type ReplicationRuleListResponse struct {
	Total int64                 `json:"total"`
	Items []ReplicationRuleItem `json:"items"`
}

// ListReplicationRuleRequest lists replication rules.
type ListReplicationRuleRequest struct {
	Pagination
	Sortable
	Name *string `json:"name" query:"name"`
}

// PostReplicationRuleRequest creates a replication rule.
type PostReplicationRuleRequest struct {
	Name             string                       `json:"name" validate:"required,min=2,max=64"`
	NamespaceID      string                       `json:"namespace_id" validate:"required"`
	SourceEndpointID *string                      `json:"source_endpoint_id,omitempty"`
	DestEndpointID   string                       `json:"dest_endpoint_id" validate:"required"`
	TriggerMode      enums.ReplicationTriggerMode `json:"trigger_mode" validate:"required,is_valid_replication_trigger_mode"`
	Cron             *string                      `json:"cron,omitempty" validate:"omitempty,max=128"`
	FilterRepo       *string                      `json:"filter_repo,omitempty" validate:"omitempty,max=512"`
	FilterTag        *string                      `json:"filter_tag,omitempty" validate:"omitempty,max=512"`
	FilterLabels     *string                      `json:"filter_labels,omitempty" validate:"omitempty,max=512"`
	Override         *bool                        `json:"override,omitempty"`
	Prune            *bool                        `json:"prune,omitempty"`
	Enabled          *bool                        `json:"enabled,omitempty"`
}

// PostReplicationRuleResponse is the response returned after creating a rule.
type PostReplicationRuleResponse struct {
	ID string `json:"id"`
}

// PutReplicationRuleRequest updates a replication rule.
type PutReplicationRuleRequest struct {
	ID               string                        `json:"id" param:"id" validate:"required" swaggerignore:"true"`
	Name             *string                       `json:"name,omitempty" validate:"omitempty,min=2,max=64"`
	NamespaceID      *string                       `json:"namespace_id,omitempty"`
	SourceEndpointID *string                       `json:"source_endpoint_id,omitempty"`
	DestEndpointID   *string                       `json:"dest_endpoint_id,omitempty"`
	TriggerMode      *enums.ReplicationTriggerMode `json:"trigger_mode,omitempty" validate:"omitempty,is_valid_replication_trigger_mode"`
	Cron             *string                       `json:"cron,omitempty" validate:"omitempty,max=128"`
	FilterRepo       *string                       `json:"filter_repo,omitempty" validate:"omitempty,max=512"`
	FilterTag        *string                       `json:"filter_tag,omitempty" validate:"omitempty,max=512"`
	FilterLabels     *string                       `json:"filter_labels,omitempty" validate:"omitempty,max=512"`
	Override         *bool                         `json:"override,omitempty"`
	Prune            *bool                         `json:"prune,omitempty"`
	Enabled          *bool                         `json:"enabled,omitempty"`
}

// DeleteReplicationRuleRequest deletes a replication rule.
type DeleteReplicationRuleRequest struct {
	ID string `json:"id" param:"id" validate:"required"`
}

// TriggerReplicationRuleRequest manually triggers a replication rule.
type TriggerReplicationRuleRequest struct {
	ID string `json:"id" param:"id" validate:"required"`
}

// ReplicationRunItem is a replication run returned by the API.
type ReplicationRunItem struct {
	ID           string                       `json:"id"`
	RuleID       string                       `json:"rule_id"`
	Trigger      enums.ReplicationTriggerMode `json:"trigger"`
	Status       enums.ReplicationRunStatus   `json:"status"`
	Message      *string                      `json:"message,omitempty"`
	Operator     *string                      `json:"operator,omitempty"`
	StartedAt    *int64                       `json:"started_at,omitempty"`
	EndedAt      *int64                       `json:"ended_at,omitempty"`
	Duration     *int64                       `json:"duration,omitempty"`
	SuccessCount int64                        `json:"success_count"`
	FailedCount  int64                        `json:"failed_count"`
	CreatedAt    string                       `json:"created_at"`
	UpdatedAt    string                       `json:"updated_at"`
}

// ReplicationRunListResponse is the response for listing runs.
type ReplicationRunListResponse struct {
	Total int64                `json:"total"`
	Items []ReplicationRunItem `json:"items"`
}

// ListReplicationRunRequest lists replication runs.
type ListReplicationRunRequest struct {
	Pagination
	Sortable
	RuleID *string `json:"rule_id" query:"rule_id"`
}

// GetReplicationRunRequest gets a replication run.
type GetReplicationRunRequest struct {
	ID string `json:"id" param:"id" validate:"required"`
}

// ReplicationTaskItem is a replication task returned by the API.
type ReplicationTaskItem struct {
	ID         string                  `json:"id"`
	RunID      string                  `json:"run_id"`
	Action     enums.ReplicationAction `json:"action"`
	Repository string                  `json:"repository"`
	Digest     string                  `json:"digest"`
	Tag        string                  `json:"tag"`
	Status     enums.TaskCommonStatus  `json:"status"`
	Message    *string                 `json:"message,omitempty"`
	Attempts   int                     `json:"attempts"`
	CreatedAt  string                  `json:"created_at"`
	UpdatedAt  string                  `json:"updated_at"`
}

// ReplicationTaskListResponse is the response for listing tasks.
type ReplicationTaskListResponse struct {
	Total int64                 `json:"total"`
	Items []ReplicationTaskItem `json:"items"`
}

// ListReplicationTaskRequest lists tasks for a run.
type ListReplicationTaskRequest struct {
	Pagination
	Sortable
	RunID string `json:"run_id" param:"id" validate:"required"`
}

// RetryReplicationTaskRequest retries a failed replication task.
type RetryReplicationTaskRequest struct {
	ID string `json:"id" param:"id" validate:"required"`
}
