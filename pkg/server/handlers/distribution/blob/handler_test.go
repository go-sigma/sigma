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
	"go.uber.org/dig"

	"github.com/go-sigma/sigma/pkg/authz"
	"github.com/go-sigma/sigma/pkg/config"
	repoaudit "github.com/go-sigma/sigma/pkg/dal/repository/audit"
	reponamespace "github.com/go-sigma/sigma/pkg/dal/repository/namespace"
	reporegistry "github.com/go-sigma/sigma/pkg/dal/repository/registry"
	"github.com/go-sigma/sigma/pkg/server/handlers/distribution"
	svcblob "github.com/go-sigma/sigma/pkg/service/distribution/blob"
	"github.com/go-sigma/sigma/pkg/storage"
)

func TestFactory(t *testing.T) {
	digCon := dig.New()
	require.NoError(t, digCon.Provide(func() *config.Configuration { return &config.Configuration{} }))
	require.NoError(t, digCon.Provide(func() authz.Authorizer { return nil }))
	require.NoError(t, digCon.Provide(func() repoaudit.Audit { return nil }))
	require.NoError(t, digCon.Provide(func() reponamespace.Namespace { return nil }))
	require.NoError(t, digCon.Provide(func() reporegistry.Repository { return nil }))
	require.NoError(t, digCon.Provide(func() reporegistry.Blob { return nil }))
	require.NoError(t, digCon.Provide(func() svcblob.Service { return nil }))
	require.NoError(t, digCon.Provide(func() storage.StorageDriver { return nil }))
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/v2/test-none-exist", nil)
	f := &factory{}
	require.NoError(t, f.Prepare(digCon))
	require.Equal(t, distribution.ErrNext, f.Initialize(c))
}

const testBlobDigest = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// TestFactoryBlobRequestsWithQuery ensures blob routes match on the URL path and ignore
// query parameters. Without a user in the context each dispatched handler answers 401,
// which distinguishes a matched route from the 405 returned when no route matches.
func TestFactoryBlobRequestsWithQuery(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		t.Run(method, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(method, "/v2/library/alpine/blobs/"+testBlobDigest+"?foo=bar", nil)

			f := &factory{}
			require.NoError(t, f.Initialize(c))
			c.Writer.WriteHeaderNow()

			require.Equal(t, http.StatusUnauthorized, recorder.Code)
		})
	}
}

func TestFactoryDeleteBlobIsNotExposed(t *testing.T) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodDelete, "/v2/library/alpine/blobs/"+testBlobDigest, nil)

	f := &factory{}
	require.NoError(t, f.Initialize(c))
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusMethodNotAllowed, recorder.Code)
}
