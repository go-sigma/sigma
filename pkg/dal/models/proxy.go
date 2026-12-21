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

	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

// ProxyUpstream is a remote OCI registry that namespaces can proxy pull from.
type ProxyUpstream struct {
	CreatedAt int64                 `gorm:"autoCreateTime:milli"`
	UpdatedAt int64                 `gorm:"autoUpdateTime:milli"`
	DeletedAt soft_delete.DeletedAt `gorm:"softDelete:milli"`
	ID        ulid.ID               `gorm:"primaryKey"`

	Name       string `gorm:"uniqueIndex"`
	Endpoint   string
	Username   *string
	Password   *string
	Token      *string
	TLSVerify  bool
	RetryCount int
	Enabled    bool
}

// NamespaceProxyUpstream binds a namespace proxy route prefix to a proxy upstream.
type NamespaceProxyUpstream struct {
	CreatedAt int64 `gorm:"autoCreateTime:milli"`
	UpdatedAt int64 `gorm:"autoUpdateTime:milli"`

	ID          ulid.ID `gorm:"primaryKey"`
	NamespaceID ulid.ID `gorm:"uniqueIndex:namespace_proxy_upstreams_unique_prefix,priority:1;index"`
	UpstreamID  ulid.ID `gorm:"index"`
	Prefix      string  `gorm:"size:256;uniqueIndex:namespace_proxy_upstreams_unique_prefix,priority:2"`
}
