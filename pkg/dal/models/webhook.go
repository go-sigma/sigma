// Copyright 2023 sigma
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

// Webhook stores an HTTP endpoint that receives notifications for the selected events, optionally scoped to a namespace.
type Webhook struct {
	CreatedAt int64                 `gorm:"autoCreateTime:milli"`
	UpdatedAt int64                 `gorm:"autoUpdateTime:milli"`
	DeletedAt soft_delete.DeletedAt `gorm:"softDelete:milli"`
	ID        ulid.ID               `gorm:"primaryKey"`

	NamespaceID *ulid.ID
	Namespace   *Namespace

	URL               string
	Secret            *string
	SslVerify         bool
	RetryTimes        int
	RetryDuration     int
	Enable            bool
	EventNamespace    *bool
	EventRepository   bool
	EventTag          bool
	EventArtifact     bool
	EventMember       bool
	EventDaemonTaskGc bool
}

// WebhookLog stores the request/response payloads and status code of one webhook delivery attempt.
type WebhookLog struct {
	CreatedAt int64                 `gorm:"autoCreateTime:milli"`
	UpdatedAt int64                 `gorm:"autoUpdateTime:milli"`
	DeletedAt soft_delete.DeletedAt `gorm:"softDelete:milli"`
	ID        ulid.ID               `gorm:"primaryKey"`

	WebhookID ulid.ID
	Webhook   Webhook

	ResourceType enums.WebhookResourceType
	Action       enums.WebhookAction
	StatusCode   int
	TraceContext []byte
	ReqHeader    []byte
	ReqBody      []byte
	RespHeader   []byte
	RespBody     []byte
}
