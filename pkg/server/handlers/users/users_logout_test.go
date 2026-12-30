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

package users

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	usersmocks "github.com/go-sigma/sigma/pkg/service/users/mocks"
)

func TestLogout(t *testing.T) {
	ctrl := gomock.NewController(t)
	service := usersmocks.NewMockUserService(ctrl)
	exp := time.Now().Add(time.Hour)
	service.EXPECT().Logout(gomock.Any(), []string{"access-token", "refresh-token"}, "jti-1", exp).Return(nil)
	recorder, c := newUserContext()
	c.Set(consts.ContextJti, "jti-1")
	c.Set(consts.ContextTokenExp, exp)

	(&handler{UserSvc: service}).Logout(c, &api.PostUserLogoutRequest{
		Tokens: []string{"access-token", "refresh-token"},
	})
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusNoContent, recorder.Code)
}

func TestSelfResetPassword(t *testing.T) {
	ctrl := gomock.NewController(t)
	service := usersmocks.NewMockUserService(ctrl)
	service.EXPECT().SelfResetPassword(gomock.Any(), "user-1", "OldPass1", "NewPass1").Return(nil)
	recorder, c := newUserContext()
	c.Set(consts.ContextUser, &models.User{ID: "user-1"})

	(&handler{UserSvc: service}).SelfResetPassword(c, &api.PutUserSelfResetPasswordRequest{
		CurrentPassword: "OldPass1",
		Password:        "NewPass1",
	})
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusNoContent, recorder.Code)
}

func TestLogoutWithoutJTI(t *testing.T) {
	recorder, c := newUserContext()

	(&handler{}).Logout(c, &api.PostUserLogoutRequest{Tokens: []string{"access-token"}})
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusUnauthorized, recorder.Code)
}
