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

package models

import (
	"gorm.io/plugin/soft_delete"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

// ReplicationRule describes how tags are replicated from a local namespace to a destination endpoint.
type ReplicationRule struct {
	CreatedAt int64                 `gorm:"autoCreateTime:milli"`
	UpdatedAt int64                 `gorm:"autoUpdateTime:milli"`
	DeletedAt soft_delete.DeletedAt `gorm:"softDelete:milli"`
	ID        ulid.ID               `gorm:"primaryKey"`

	Name             string `gorm:"uniqueIndex"`
	NamespaceID      ulid.ID
	SourceEndpointID *ulid.ID
	DestEndpointID   ulid.ID

	TriggerMode enums.ReplicationTriggerMode
	Cron        *string

	FilterRepo   *string
	FilterTag    *string
	FilterLabels *string

	Override bool `gorm:"default:false"`
	Prune    bool `gorm:"default:false"`
	Enabled  bool `gorm:"default:true"`

	LastRunID *ulid.ID
	LastRunAt *int64
}

// ReplicationRun records one execution of a replication rule.
type ReplicationRun struct {
	CreatedAt int64                 `gorm:"autoCreateTime:milli"`
	UpdatedAt int64                 `gorm:"autoUpdateTime:milli"`
	DeletedAt soft_delete.DeletedAt `gorm:"softDelete:milli"`
	ID        ulid.ID               `gorm:"primaryKey"`

	RuleID   ulid.ID
	Trigger  enums.ReplicationTriggerMode
	Status   enums.ReplicationRunStatus `gorm:"default:Pending"`
	Message  *string
	Operator *ulid.ID

	StartedAt    *int64
	EndedAt      *int64
	Duration     *int64
	SuccessCount int64 `gorm:"default:0"`
	FailedCount  int64 `gorm:"default:0"`
}

// ReplicationTask records one tag push or delete operation in a run.
type ReplicationTask struct {
	CreatedAt int64                 `gorm:"autoCreateTime:milli"`
	UpdatedAt int64                 `gorm:"autoUpdateTime:milli"`
	DeletedAt soft_delete.DeletedAt `gorm:"softDelete:milli"`
	ID        ulid.ID               `gorm:"primaryKey"`

	RunID      ulid.ID `gorm:"index"`
	Action     enums.ReplicationAction
	Repository string
	Digest     string
	Tag        string
	Status     enums.TaskCommonStatus `gorm:"default:Pending"`
	Message    *string
	Attempts   int `gorm:"default:0"`
}
