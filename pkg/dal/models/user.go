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

// User is the model for the user table.
type User struct {
	CreatedAt int64                 `gorm:"autoCreateTime:milli"`
	UpdatedAt int64                 `gorm:"autoUpdateTime:milli"`
	DeletedAt soft_delete.DeletedAt `gorm:"softDelete:milli"`
	ID        ulid.ID               `gorm:"primaryKey"`

	Username string
	Password *string
	Email    *string
	Avatar   *string
	// PasswordChangeRequired marks an account created with an auto-generated password: the login
	// page asks the user to choose a new one before entering the app.
	PasswordChangeRequired bool             `gorm:"default:false"`
	LastLogin              int64            `gorm:"autoCreateTime:milli"`
	Status                 enums.UserStatus `gorm:"default:Active"`
	Role                   enums.UserRole   `gorm:"default:User"`
	NamespaceLimit         int64            `gorm:"default:0"`
	NamespaceCount         int64            `gorm:"default:0"`
}

// User3rdParty stores a third-party (e.g. GitHub, GitLab) account linked to a User, together with the last code-repository sync status.
//
// It is an identity binding only: OAuth access tokens are no longer persisted here,
// because they expire and were never refreshed. SCM credentials live in
// CodeRepositoryCloneCredential.
type User3rdParty struct {
	CreatedAt int64                 `gorm:"autoCreateTime:milli"`
	UpdatedAt int64                 `gorm:"autoUpdateTime:milli"`
	DeletedAt soft_delete.DeletedAt `gorm:"softDelete:milli"`
	ID        ulid.ID               `gorm:"primaryKey"`

	UserID    ulid.ID
	Provider  enums.Provider
	AccountID *string

	// CrLastUpdateTimestamp must only be written by the sync flow: without the
	// autoUpdateTime tag, unrelated updates no longer fake a sync.
	CrLastUpdateTimestamp int64                  `gorm:"column:cr_last_update_timestamp"`
	CrLastUpdateStatus    enums.TaskCommonStatus `gorm:"default:Doing"`
	CrLastUpdateMessage   *string

	User User
}

// TableName overrides the GORM table name for User3rdParty to "user_3rdparty".
func (User3rdParty) TableName() string {
	return "user_3rdparty"
}
