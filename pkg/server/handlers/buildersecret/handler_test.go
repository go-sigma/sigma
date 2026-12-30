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

package buildersecret

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/dig"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/server"
	svcbuildersecret "github.com/go-sigma/sigma/pkg/service/buildersecret"
	"github.com/go-sigma/sigma/pkg/testkit"
)

type fakeService struct {
	secrets *api.BuilderSecretResponse
	err     error
}

func (f fakeService) Store(_ context.Context, _ string, _ api.BuilderSecretResponse) (string, error) {
	return "", nil
}

func (f fakeService) Consume(_ context.Context, _ string, _ string) (*api.BuilderSecretResponse, error) {
	return f.secrets, f.err
}

func TestInitialize(t *testing.T) {
	digCon := dig.New()
	require.NoError(t, digCon.Provide(func() svcbuildersecret.Service { return fakeService{} }))
	require.NoError(t, digCon.Provide(testkit.NewGin))
	require.NoError(t, digCon.Invoke(Initialize))
	require.NoError(t, digCon.Invoke(func(engine *gin.Engine) {
		require.Len(t, engine.Routes(), 1)
		require.Equal(t, http.MethodPost, engine.Routes()[0].Method)
		require.Equal(t, "/api/v1/builder/secrets", engine.Routes()[0].Path)
	}))
}

func TestPostBuilderSecret(t *testing.T) {
	tests := []struct {
		name       string
		service    fakeService
		wantStatus int
	}{
		{
			name:       "success",
			service:    fakeService{secrets: &api.BuilderSecretResponse{Authorization: "auth", SigningPrivateKey: "key"}},
			wantStatus: http.StatusOK,
		},
		{
			name:       "invalid token",
			service:    fakeService{err: svcbuildersecret.ErrInvalidToken},
			wantStatus: http.StatusUnauthorized,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine := testkit.NewGin()
			h := &handler{BuilderSecretSvc: tt.service}
			engine.POST("/api/v1/builder/secrets", server.WrapRequest(h.PostBuilderSecret))

			req := httptest.NewRequest(http.MethodPost, "/api/v1/builder/secrets", bytes.NewBufferString(`{"runner_id":"runner-1","token":"token"}`))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, req)
			require.Equal(t, tt.wantStatus, rec.Code)
		})
	}
}
