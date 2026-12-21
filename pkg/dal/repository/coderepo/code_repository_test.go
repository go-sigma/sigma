// Copyright 2024 sigma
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

package coderepo_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	repocoderepo "github.com/go-sigma/sigma/pkg/dal/repository/coderepo"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/ptr"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestNewCodeRepositoryRepository(t *testing.T) {
	require.NotNil(t, repocoderepo.NewCodeRepository())
	require.NotNil(t, repocoderepo.NewCodeRepository(query.Q))
}

func TestCodeRepositoryRepository(t *testing.T) {
	testkit.InitRepository(t)

	ctx := t.Context()
	repoCodeRepository := repocoderepo.NewCodeRepository()
	password := "password"
	accountID := "account-1"
	userObj := &models.User{
		ID:       ulid.NewString(),
		Username: "coderepo-user",
		Password: &password,
	}
	user3rdPartyObj := &models.User3rdParty{
		ID:        ulid.NewString(),
		UserID:    userObj.ID,
		Provider:  enums.ProviderGithub,
		AccountID: &accountID,
	}
	require.NoError(t, query.Q.User.WithContext(ctx).Create(userObj))
	require.NoError(t, query.Q.User3rdParty.WithContext(ctx).Create(user3rdPartyObj))

	repoOne := &models.CodeRepository{
		ID:             ulid.NewString(),
		RepositoryID:   "1001",
		User3rdPartyID: user3rdPartyObj.ID,
		OwnerID:        "owner-1",
		Owner:          "sigma",
		Name:           "sigma/api",
		SshUrl:         "git@github.com:go-sigma/sigma-api.git",
		CloneUrl:       "https://github.com/go-sigma/sigma-api.git",
	}
	repoTwo := &models.CodeRepository{
		ID:             ulid.NewString(),
		RepositoryID:   "1002",
		User3rdPartyID: user3rdPartyObj.ID,
		OwnerID:        "owner-1",
		Owner:          "sigma",
		Name:           "sigma/worker",
		SshUrl:         "git@github.com:go-sigma/sigma-worker.git",
		CloneUrl:       "https://github.com/go-sigma/sigma-worker.git",
	}
	require.NoError(t, repoCodeRepository.CreateInBatches(ctx, []*models.CodeRepository{repoOne, repoTwo}))

	ownerObj := &models.CodeRepositoryOwner{
		ID:             ulid.NewString(),
		User3rdPartyID: user3rdPartyObj.ID,
		OwnerID:        "owner-1",
		Owner:          "sigma",
		IsOrg:          true,
	}
	require.NoError(t, repoCodeRepository.CreateOwnersInBatches(ctx, []*models.CodeRepositoryOwner{ownerObj}))

	repositories, err := repoCodeRepository.ListAll(ctx, string(user3rdPartyObj.ID))
	require.NoError(t, err)
	require.Len(t, repositories, 2)

	got, err := repoCodeRepository.Get(ctx, string(repoOne.ID))
	require.NoError(t, err)
	require.Equal(t, user3rdPartyObj.ID, got.User3rdParty.ID)

	owners, err := repoCodeRepository.ListOwnersAll(ctx, string(user3rdPartyObj.ID))
	require.NoError(t, err)
	require.Len(t, owners, 1)
	require.Equal(t, "sigma", owners[0].Owner)

	method := enums.SortMethodAsc
	name := "api"
	owner := "sigma"
	page := 1
	limit := 10
	sortBy := "name"
	repositories, total, err := repoCodeRepository.ListWithPagination(ctx, string(userObj.ID), enums.ProviderGithub, &owner, &name, api.Pagination{
		Page:  &page,
		Limit: &limit,
	}, api.Sortable{Sort: &sortBy, Method: &method})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, repositories, 1)
	require.Equal(t, repoOne.ID, repositories[0].ID)

	ownerFilter := "sig"
	owners, total, err = repoCodeRepository.ListOwnerWithoutPagination(ctx, string(userObj.ID), enums.ProviderGithub, &ownerFilter)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, owners, 1)

	repoOne.Owner = "go-sigma"
	repoOne.Name = "go-sigma/api"
	repoOne.SshUrl = "git@github.com:go-sigma/api.git"
	repoOne.CloneUrl = "https://github.com/go-sigma/api.git"
	require.NoError(t, repoCodeRepository.UpdateInBatches(ctx, []*models.CodeRepository{repoOne}))

	got, err = repoCodeRepository.Get(ctx, string(repoOne.ID))
	require.NoError(t, err)
	require.Equal(t, "go-sigma/api", got.Name)

	ownerObj.Owner = "go-sigma"
	ownerObj.IsOrg = false
	require.NoError(t, repoCodeRepository.UpdateOwnersInBatches(ctx, []*models.CodeRepositoryOwner{ownerObj}))

	owners, err = repoCodeRepository.ListOwnersAll(ctx, string(user3rdPartyObj.ID))
	require.NoError(t, err)
	require.Equal(t, "go-sigma", owners[0].Owner)
	require.False(t, owners[0].IsOrg)

	require.NoError(t, repoCodeRepository.DeleteOwnerInBatches(ctx, []string{string(ownerObj.ID)}))
	owners, err = repoCodeRepository.ListOwnersAll(ctx, string(user3rdPartyObj.ID))
	require.NoError(t, err)
	require.Empty(t, owners)

	require.NoError(t, repoCodeRepository.DeleteInBatches(ctx, []string{string(repoOne.ID), string(repoTwo.ID)}))
	repositories, err = repoCodeRepository.ListAll(ctx, string(user3rdPartyObj.ID))
	require.NoError(t, err)
	require.Empty(t, repositories)
}

func TestCodeRepositoryCloneCredential(t *testing.T) {
	testkit.InitRepository(t)

	ctx := t.Context()
	repoCodeRepository := repocoderepo.NewCodeRepository()
	user3rdPartyID := ulid.NewString()
	token := "token"
	credential := &models.CodeRepositoryCloneCredential{
		ID:             ulid.NewString(),
		User3rdPartyID: user3rdPartyID,
		Type:           enums.ScmCredentialTypeToken,
		Token:          &token,
	}
	require.NoError(t, query.Q.CodeRepositoryCloneCredential.WithContext(ctx).Create(credential))

	got, err := repoCodeRepository.GetCloneCredential(ctx, string(user3rdPartyID))
	require.NoError(t, err)
	require.Equal(t, credential.ID, got.ID)
	require.Equal(t, "token", ptr.To(got.Token))
}

func TestCodeRepositoryUpsertCredential(t *testing.T) {
	testkit.InitRepository(t)

	ctx := t.Context()
	repoCodeRepository := repocoderepo.NewCodeRepository()
	user3rdPartyID := ulid.NewString()

	firstToken := "first-token"
	require.NoError(t, repoCodeRepository.UpsertCredential(ctx, &models.CodeRepositoryCloneCredential{
		ID:             ulid.NewString(),
		User3rdPartyID: user3rdPartyID,
		Type:           enums.ScmCredentialTypeToken,
		Token:          &firstToken,
	}))

	got, err := repoCodeRepository.GetCloneCredential(ctx, string(user3rdPartyID))
	require.NoError(t, err)
	require.Equal(t, firstToken, ptr.To(got.Token))

	// Upserting again replaces the live row instead of creating a second one.
	secondPassword := "second-password"
	username := "sigma"
	require.NoError(t, repoCodeRepository.UpsertCredential(ctx, &models.CodeRepositoryCloneCredential{
		ID:             ulid.NewString(),
		User3rdPartyID: user3rdPartyID,
		Type:           enums.ScmCredentialTypeUsername,
		Username:       &username,
		Password:       &secondPassword,
	}))

	got, err = repoCodeRepository.GetCloneCredential(ctx, string(user3rdPartyID))
	require.NoError(t, err)
	require.Equal(t, enums.ScmCredentialTypeUsername, got.Type)
	require.Equal(t, secondPassword, ptr.To(got.Password))
	require.Nil(t, got.Token)

	rows, err := query.Q.CodeRepositoryCloneCredential.WithContext(ctx).
		Where(query.Q.CodeRepositoryCloneCredential.User3rdPartyID.Eq(user3rdPartyID)).Find()
	require.NoError(t, err)
	require.Len(t, rows, 1)

	require.NoError(t, repoCodeRepository.DeleteCredential(ctx, string(user3rdPartyID)))
	_, err = repoCodeRepository.GetCloneCredential(ctx, string(user3rdPartyID))
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}
