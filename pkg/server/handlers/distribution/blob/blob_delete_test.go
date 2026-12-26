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

package blob

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/authz"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	blobmocks "github.com/go-sigma/sigma/pkg/service/distribution/blob/mocks"
)

func TestDeleteBlob(t *testing.T) {
	ctrl := gomock.NewController(t)
	svc := blobmocks.NewMockDistributionBlobService(ctrl)
	authorizer := authz.NewMockAuthorizer(ctrl)
	svc.EXPECT().GetNamespaceByName(gomock.Any(), "library").Return(&models.Namespace{ID: "namespace-1"}, nil)
	authorizer.EXPECT().Namespace(gomock.Any(), gomock.Any(), "namespace-1", enums.AuthManage).Return(true, nil)
	svc.EXPECT().DeleteBlob(gomock.Any(), "namespace-1", blobDigest, "user-1").Return(nil)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodDelete, "/v2/library/alpine/blobs/"+blobDigest, nil)
	c.Set(consts.ContextUser, &models.User{ID: "user-1"})

	(&handler{BlobSvc: svc, Authorizer: authorizer}).DeleteBlob(c)
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusAccepted, recorder.Code)
}

func TestDeleteBlobDenied(t *testing.T) {
	ctrl := gomock.NewController(t)
	svc := blobmocks.NewMockDistributionBlobService(ctrl)
	authorizer := authz.NewMockAuthorizer(ctrl)
	svc.EXPECT().GetNamespaceByName(gomock.Any(), "library").Return(&models.Namespace{ID: "namespace-1"}, nil)
	authorizer.EXPECT().Namespace(gomock.Any(), gomock.Any(), "namespace-1", enums.AuthManage).Return(false, nil)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodDelete, "/v2/library/alpine/blobs/"+blobDigest, nil)
	c.Set(consts.ContextUser, &models.User{ID: "user-1"})

	(&handler{BlobSvc: svc, Authorizer: authorizer}).DeleteBlob(c)
	c.Writer.WriteHeaderNow()

	require.Equal(t, errcode.DSErrCodeDenied.HTTPStatusCode, recorder.Code)
}
