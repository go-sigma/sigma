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

package manifest

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/authz"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	manifestmocks "github.com/go-sigma/sigma/pkg/service/distribution/manifest/mocks"
	svcproxy "github.com/go-sigma/sigma/pkg/service/proxy"
	proxymocks "github.com/go-sigma/sigma/pkg/service/proxy/mocks"
)

func TestHeadManifestNamespaceProxyUsesRemoteRepository(t *testing.T) {
	requestedPath := ""
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/v2/busybox/manifests/"+testTagName, func(w http.ResponseWriter, r *http.Request) {
		requestedPath = r.URL.Path
		w.Header().Set(consts.HeaderContentType, testManifestContentType)
		w.WriteHeader(http.StatusOK)
	})
	upstream := httptest.NewServer(mux)
	defer upstream.Close()

	ctrl := gomock.NewController(t)
	svc := manifestmocks.NewMockDistributionManifestService(ctrl)
	authorizer := authz.NewMockAuthorizer(ctrl)
	proxySvc := proxymocks.NewMockProxyService(ctrl)

	namespace := &models.Namespace{ID: testNamespaceID, Name: testNamespaceName, ProxyEnabled: true}
	svc.EXPECT().GetNamespaceByName(gomock.Any(), testNamespaceName).Return(namespace, nil)
	authorizer.EXPECT().Namespace(gomock.Any(), gomock.Any(), testNamespaceID, enums.AuthRead).Return(true, nil)
	svc.EXPECT().HeadManifest(gomock.Any(), testNamespaceID, testRepositoryName, testTagName).
		Return(nil, "", nil, errcode.DSErrCodeManifestUnknown)
	proxySvc.EXPECT().Resolve(gomock.Any(), testNamespaceID, testRepositoryName).Return(&svcproxy.Resolved{
		Config: &config.ConfigurationProxy{
			Enabled:  true,
			Endpoint: upstream.URL,
		},
		RemoteRepository: "busybox",
	}, nil)

	h := &handler{
		Config:      &config.Configuration{},
		ManifestSvc: svc,
		Authorizer:  authorizer,
		ProxySvc:    proxySvc,
	}
	recorder, c := newManifestContext(t, http.MethodHead, "/v2/"+testRepositoryName+"/manifests/"+testTagName, nil)
	h.HeadManifest(c)
	c.Writer.WriteHeaderNow()

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, "/v2/busybox/manifests/latest", requestedPath)
}
