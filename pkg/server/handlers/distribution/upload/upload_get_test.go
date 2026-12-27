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

package upload

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/authz"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	uploadmocks "github.com/go-sigma/sigma/pkg/service/distribution/upload/mocks"
)

func TestGetUpload(t *testing.T) {
	tests := []struct {
		name       string
		serviceErr error
		wantStatus int
	}{
		{name: "gets upload status", wantStatus: http.StatusNoContent},
		{name: "maps service failure", serviceErr: errors.New("get failed"), wantStatus: http.StatusInternalServerError},
		{name: "hides upload in another repository", serviceErr: errcode.DSErrCodeBlobUploadUnknown, wantStatus: http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			svc := uploadmocks.NewMockDistributionUploadService(ctrl)
			authorizer := authz.NewMockAuthorizer(ctrl)
			svc.EXPECT().GetNamespaceByName(gomock.Any(), "library").Return(&models.Namespace{ID: "namespace-1"}, nil)
			authorizer.EXPECT().Namespace(gomock.Any(), gomock.Any(), "namespace-1", enums.AuthManage).Return(true, nil)
			svc.EXPECT().GetUpload(gomock.Any(), "upload-1", "library/alpine").Return(nil, tt.serviceErr)
			path := "/v2/library/alpine/blobs/uploads/upload-1"
			recorder, c := newUploadContext(t, http.MethodGet, path, nil)
			c.Set(consts.ContextUser, &models.User{ID: "user-1"})

			(&handler{UploadSvc: svc, Authorizer: authorizer}).GetUpload(c)
			c.Writer.WriteHeaderNow()

			require.Equal(t, tt.wantStatus, recorder.Code)
			require.Equal(t, "upload-1", recorder.Header().Get(consts.UploadUUID))
			require.Equal(t, path, recorder.Header().Get(consts.HeaderLocation))
		})
	}
}

func TestGetUploadAuthorization(t *testing.T) {
	recorder, c := newUploadContext(t, http.MethodGet, "/v2/library/alpine/blobs/uploads/upload-1", nil)
	(&handler{}).GetUpload(c)
	c.Writer.WriteHeaderNow()
	require.Equal(t, http.StatusUnauthorized, recorder.Code)

	ctrl := gomock.NewController(t)
	svc := uploadmocks.NewMockDistributionUploadService(ctrl)
	authorizer := authz.NewMockAuthorizer(ctrl)
	svc.EXPECT().GetNamespaceByName(gomock.Any(), "library").Return(&models.Namespace{ID: "namespace-1"}, nil)
	authorizer.EXPECT().Namespace(gomock.Any(), gomock.Any(), "namespace-1", enums.AuthManage).Return(false, nil)
	recorder, c = newUploadContext(t, http.MethodGet, "/v2/library/alpine/blobs/uploads/upload-1", nil)
	c.Set(consts.ContextUser, &models.User{ID: "user-1"})
	(&handler{UploadSvc: svc, Authorizer: authorizer}).GetUpload(c)
	c.Writer.WriteHeaderNow()
	require.Equal(t, http.StatusForbidden, recorder.Code)
}
