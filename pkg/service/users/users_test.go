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

package users

import (
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	repouser "github.com/go-sigma/sigma/pkg/dal/repository/user"
	repousermocks "github.com/go-sigma/sigma/pkg/dal/repository/user/mocks"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	svcpassword "github.com/go-sigma/sigma/pkg/service/password"
	passwordmocks "github.com/go-sigma/sigma/pkg/service/password/mocks"
	tokenmocks "github.com/go-sigma/sigma/pkg/service/token/mocks"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestListUsers(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoUser := repousermocks.NewMockUser(ctrl)
	items := []*models.User{{ID: "user-1"}}
	repoUser.EXPECT().
		ListWithoutUsername(gomock.Any(), []string{"admin"}, true, nil, api.Pagination{}, api.Sortable{}).
		Return(items, int64(1), nil)

	got, total, err := (&service{RepoUser: repoUser}).ListUsers(
		t.Context(), []string{"admin"}, true, nil, api.Pagination{}, api.Sortable{},
	)
	require.NoError(t, err)
	require.Equal(t, items, got)
	require.Equal(t, int64(1), total)
}

func TestLogoutSkipsExpiredTokensAndRevokesUniqueIDs(t *testing.T) {
	ctrl := gomock.NewController(t)
	tokenSvc := tokenmocks.NewMockService(ctrl)
	service := &service{SvcToken: tokenSvc}

	validExp := time.Now().Add(time.Hour)
	requestExp := time.Now().Add(2 * time.Hour)
	tokenSvc.EXPECT().Validate(gomock.Any(), "expired").Return("", "", time.Time{}, jwt.ErrTokenExpired)
	tokenSvc.EXPECT().Validate(gomock.Any(), "valid").Return("token-jti", "user-1", validExp, nil)
	tokenSvc.EXPECT().Revoke(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, id string, exp time.Time) error {
		if id == "token-jti" {
			require.Equal(t, validExp, exp)
		} else {
			require.Equal(t, "request-jti", id)
			require.Equal(t, requestExp, exp)
		}
		return nil
	}).Times(2)

	err := service.Logout(t.Context(), []string{"", "expired", "valid"}, "request-jti", requestExp)
	require.NoError(t, err)
}

func TestLogoutRequiresJTIAndMapsValidationFailure(t *testing.T) {
	ctrl := gomock.NewController(t)
	tokenSvc := tokenmocks.NewMockService(ctrl)
	service := &service{SvcToken: tokenSvc}

	err := service.Logout(t.Context(), nil, "", time.Time{})
	code, ok := errcode.AsType[errcode.ErrCode](err)
	require.True(t, ok)
	require.Equal(t, "UNAUTHORIZED", code.Code)

	tokenSvc.EXPECT().Validate(gomock.Any(), "invalid").Return("", "", time.Time{}, errors.New("invalid signature"))
	err = service.Logout(t.Context(), []string{"invalid"}, "request-jti", time.Time{})
	code, ok = errcode.AsType[errcode.ErrCode](err)
	require.True(t, ok)
	require.Equal(t, "INTERNAL_ERROR", code.Code)
}

func TestSelfResetPasswordRequiresCurrentPasswordAndRevokesTokens(t *testing.T) {
	require.NotNil(t, testkit.InitRepository(t))
	ctx := t.Context()
	ctrl := gomock.NewController(t)
	tokenSvc := tokenmocks.NewMockService(ctrl)
	passwordSvc := svcpassword.New(4)
	repoUser := repouser.NewUser()
	userID := ulid.NewString()
	oldHash, err := passwordSvc.Hash("OldPass1")
	require.NoError(t, err)
	require.NoError(t, repoUser.Create(ctx, &models.User{
		ID:                     userID,
		Username:               "alice",
		Password:               new(oldHash),
		PasswordChangeRequired: true,
	}))
	svc := &service{RepoUser: repoUser, SvcPassword: passwordSvc, SvcToken: tokenSvc}

	err = svc.SelfResetPassword(ctx, string(userID), "WrongPass1", "NewPass1")
	code, ok := errcode.AsType[errcode.ErrCode](err)
	require.True(t, ok)
	require.Equal(t, "UNAUTHORIZED", code.Code)

	tokenSvc.EXPECT().RevokeUser(gomock.Any(), string(userID), gomock.Any()).Return(nil)
	require.NoError(t, svc.SelfResetPassword(ctx, string(userID), "OldPass1", "NewPass1"))

	updated, err := repoUser.Get(ctx, string(userID))
	require.NoError(t, err)
	require.False(t, updated.PasswordChangeRequired)
	require.True(t, passwordSvc.Verify("NewPass1", *updated.Password))
	require.False(t, passwordSvc.Verify("OldPass1", *updated.Password))
}

func TestSignupUsesAccessAndRefreshTTL(t *testing.T) {
	ctrl := gomock.NewController(t)
	repoUser := repousermocks.NewMockUser(ctrl)
	passwordSvc := passwordmocks.NewMockService(ctrl)
	tokenSvc := tokenmocks.NewMockService(ctrl)
	service := &service{
		RepoUser:    repoUser,
		SvcPassword: passwordSvc,
		SvcToken:    tokenSvc,
	}
	request := api.PostUserSignupRequest{
		Username: "sigma",
		Password: "password",
		Email:    "sigma@example.test",
	}
	accessTTL := time.Minute
	refreshTTL := time.Hour

	passwordSvc.EXPECT().Hash(request.Password).Return("hashed", nil)
	repoUser.EXPECT().
		GetByUsername(gomock.Any(), request.Username).
		Return(nil, gorm.ErrRecordNotFound)
	repoUser.EXPECT().Create(gomock.Any(), gomock.Any()).Return(nil)
	tokenSvc.EXPECT().New(gomock.Any(), accessTTL).Return("access-token", nil)
	tokenSvc.EXPECT().New(gomock.Any(), refreshTTL).Return("refresh-token", nil)

	user, accessToken, refreshToken, err := service.Signup(
		t.Context(), request, accessTTL, refreshTTL,
	)
	require.NoError(t, err)
	require.Equal(t, request.Username, user.Username)
	require.Equal(t, "access-token", accessToken)
	require.Equal(t, "refresh-token", refreshToken)
}

func TestUpdateUserRevokesTokensOnStatusChange(t *testing.T) {
	require.NotNil(t, testkit.InitRepository(t))
	ctx := t.Context()
	ctrl := gomock.NewController(t)
	tokenSvc := tokenmocks.NewMockService(ctrl)
	repoUser := repouser.NewUser()
	userID := ulid.NewString()
	require.NoError(t, repoUser.Create(ctx, &models.User{
		ID:       userID,
		Username: "bob",
		Status:   enums.UserStatusActive,
	}))
	svc := &service{RepoUser: repoUser, SvcToken: tokenSvc}

	inactive := enums.UserStatusInactive
	tokenSvc.EXPECT().RevokeUser(gomock.Any(), string(userID), gomock.Any()).Return(nil)
	require.NoError(t, svc.UpdateUser(ctx, string(userID), api.PutUserRequest{Status: &inactive}))

	updated, err := repoUser.Get(ctx, string(userID))
	require.NoError(t, err)
	require.Equal(t, enums.UserStatusInactive, updated.Status)
}

func TestUpdateUserStatusFailsClosedWhenRevocationFails(t *testing.T) {
	require.NotNil(t, testkit.InitRepository(t))
	ctx := t.Context()
	ctrl := gomock.NewController(t)
	tokenSvc := tokenmocks.NewMockService(ctrl)
	repoUser := repouser.NewUser()
	userID := ulid.NewString()
	require.NoError(t, repoUser.Create(ctx, &models.User{
		ID:       userID,
		Username: "carol",
		Status:   enums.UserStatusActive,
	}))
	svc := &service{RepoUser: repoUser, SvcToken: tokenSvc}

	inactive := enums.UserStatusInactive
	tokenSvc.EXPECT().RevokeUser(gomock.Any(), string(userID), gomock.Any()).Return(errors.New("revocation store unavailable"))
	err := svc.UpdateUser(ctx, string(userID), api.PutUserRequest{Status: &inactive})
	require.Error(t, err)

	updated, err := repoUser.Get(ctx, string(userID))
	require.NoError(t, err)
	require.Equal(t, enums.UserStatusActive, updated.Status)
}
