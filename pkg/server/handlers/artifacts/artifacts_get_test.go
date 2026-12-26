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

package artifacts

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	artifactsmocks "github.com/go-sigma/sigma/pkg/service/artifacts/mocks"
)

func TestGetArtifact(t *testing.T) {
	ctrl := gomock.NewController(t)
	service := artifactsmocks.NewMockArtifactService(ctrl)
	service.EXPECT().ResolveRepository(gomock.Any(), "library", "library/alpine").
		Return(&models.Repository{ID: "repository-1"}, nil)
	service.EXPECT().GetArtifact(gomock.Any(), "repository-1", "sha256:abc").Return(&models.Artifact{
		ID:     "artifact-1",
		Digest: "sha256:abc",
		Size:   123,
	}, nil)
	recorder, c := newArtifactContext()

	(&handler{
		ArtifactSvc: service,
		Authorizer: fakeAuthorizer{repository: func(_ context.Context, _ models.User, _ string, auth enums.Auth) (bool, error) {
			return auth == enums.AuthRead, nil
		}},
	}).GetArtifact(c, &api.GetArtifactRequest{
		Namespace:  "library",
		Repository: "library/alpine",
		Digest:     "sha256:abc",
	})
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), `"id":"artifact-1"`)
	require.Contains(t, recorder.Body.String(), `"digest":"sha256:abc"`)
}

func TestGetServiceError(t *testing.T) {
	ctrl := gomock.NewController(t)
	service := artifactsmocks.NewMockArtifactService(ctrl)
	service.EXPECT().ResolveRepository(gomock.Any(), "library", "library/alpine").
		Return(&models.Repository{ID: "repository-1"}, nil)
	service.EXPECT().GetArtifact(gomock.Any(), "repository-1", "sha256:abc").Return(nil, errors.New("failed"))
	recorder, c := newArtifactContext()

	(&handler{
		ArtifactSvc: service,
		Authorizer:  fakeAuthorizer{repository: func(context.Context, models.User, string, enums.Auth) (bool, error) { return true, nil }},
	}).GetArtifact(c, &api.GetArtifactRequest{
		Namespace:  "library",
		Repository: "library/alpine",
		Digest:     "sha256:abc",
	})
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusInternalServerError, recorder.Code)
}

func TestGetArtifactUnauthorized(t *testing.T) {
	ctrl := gomock.NewController(t)
	service := artifactsmocks.NewMockArtifactService(ctrl)
	service.EXPECT().ResolveRepository(gomock.Any(), "library", "library/alpine").
		Return(&models.Repository{ID: "repository-1"}, nil)
	recorder, c := newArtifactContext()

	(&handler{ArtifactSvc: service, Authorizer: fakeAuthorizer{}}).GetArtifact(c, &api.GetArtifactRequest{
		Namespace:  "library",
		Repository: "library/alpine",
		Digest:     "sha256:abc",
	})
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusUnauthorized, recorder.Code)
}

func newArtifactContext() (*httptest.ResponseRecorder, *gin.Context) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	c.Set(consts.ContextUser, &models.User{ID: "user-1"})
	return recorder, c
}
