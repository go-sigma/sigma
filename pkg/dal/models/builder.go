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

// Builder represents a builder
type Builder struct {
	CreatedAt int64                 `gorm:"autoCreateTime:milli"`
	UpdatedAt int64                 `gorm:"autoUpdateTime:milli"`
	DeletedAt soft_delete.DeletedAt `gorm:"softDelete:milli"`
	ID        ulid.ID               `gorm:"primaryKey"`

	RepositoryID ulid.ID

	// CreatorID is the user that configured this builder. The home dashboard uses it to
	// attribute builds started by cron or webhook, which have no acting user.
	CreatorID *ulid.ID `gorm:""`

	Source enums.BuilderSource

	// source CodeRepository
	CodeRepositoryID *ulid.ID
	// source Dockerfile
	Dockerfile []byte
	// source SelfCodeRepository
	// ScmToken, ScmSshKey and ScmPassword are sealed with the credential master
	// key (see pkg/service/credential) before they are stored.
	ScmRepository     *string
	ScmCredentialType *enums.ScmCredentialType
	ScmToken          *string
	ScmSshKey         *string
	ScmUsername       *string
	ScmPassword       *string

	// common settings
	ScmBranch    *string // for SelfCodeRepository and CodeRepository
	ScmDepth     *int
	ScmSubmodule *bool

	// cron settings
	CronRule        *string
	CronBranch      *string
	CronTagTemplate *string
	CronNextTrigger *int64

	// webhook settings
	WebhookBranchName        *string
	WebhookBranchTagTemplate *string
	WebhookTagTagTemplate    *string

	// buildkit settings
	BuildkitInsecureRegistries string
	BuildkitContext            *string
	BuildkitDockerfile         *string
	BuildkitPlatforms          string `gorm:"default:linux/amd64"`
	BuildkitBuildArgs          *string
	// BuildkitCacheEnabled exports the buildkit registry cache to the buildcache
	// tag of the repository and imports it again on the next build.
	BuildkitCacheEnabled bool

	Repository     *Repository
	CodeRepository *CodeRepository
}

// BuilderRunner represents a builder runner
type BuilderRunner struct {
	CreatedAt int64                 `gorm:"autoCreateTime:milli"`
	UpdatedAt int64                 `gorm:"autoUpdateTime:milli"`
	DeletedAt soft_delete.DeletedAt `gorm:"softDelete:milli"`
	ID        ulid.ID               `gorm:"primaryKey"`

	BuilderID ulid.ID
	// TriggeredBy is the user that started this build. Cron and webhook triggers leave it empty.
	TriggeredBy   *ulid.ID `gorm:""`
	Log           []byte
	Status        enums.BuildStatus `gorm:"default:Pending"`
	StatusMessage *string

	Tag         *string
	RawTag      string
	Description *string
	ScmBranch   *string

	StartedAt *int64
	EndedAt   *int64

	Builder Builder
}
