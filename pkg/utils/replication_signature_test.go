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

package utils

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/go-sigma/sigma/pkg/consts"
)

func TestReplicationSignature(t *testing.T) {
	secret := "shared-secret"
	origin := "sigma-a.example.com"
	now := time.Unix(1767000000, 0)
	header := http.Header{}
	SetReplicationHeaders(header, secret, http.MethodPut, "/v2/team/app/manifests/latest", origin, now)
	require.Equal(t, origin, header.Get(consts.HeaderReplicationOrigin))
	require.NotEmpty(t, header.Get(consts.HeaderReplicationTimestamp))
	require.NotEmpty(t, header.Get(consts.HeaderReplicationSignature))

	require.Equal(t, origin, VerifiedReplicationOrigin(secret, http.MethodPut, "/v2/team/app/manifests/latest", header, now))
	require.Equal(t, origin, VerifiedReplicationOrigin(secret, "put", "/v2/team/app/manifests/latest", header, now.Add(time.Minute)))
	require.Empty(t, VerifiedReplicationOrigin("other-secret", http.MethodPut, "/v2/team/app/manifests/latest", header, now))
	require.Empty(t, VerifiedReplicationOrigin(secret, http.MethodDelete, "/v2/team/app/manifests/latest", header, now))
	require.Empty(t, VerifiedReplicationOrigin(secret, http.MethodPut, "/v2/team/app/manifests/other", header, now))
	require.Empty(t, VerifiedReplicationOrigin(secret, http.MethodPut, "/v2/team/app/manifests/latest", header, now.Add(6*time.Minute)))

	tampered := header.Clone()
	tampered.Set(consts.HeaderReplicationOrigin, "evil.example.com")
	require.Empty(t, VerifiedReplicationOrigin(secret, http.MethodPut, "/v2/team/app/manifests/latest", tampered, now))

	require.Empty(t, VerifiedReplicationOrigin("", http.MethodPut, "/v2/team/app/manifests/latest", header, now))
	require.Empty(t, VerifiedReplicationOrigin(secret, http.MethodPut, "/v2/team/app/manifests/latest", nil, now))
}

func TestWithVerifiedReplicationOrigin(t *testing.T) {
	secret := "shared-secret"
	now := time.Unix(1767000000, 0)
	req := httptest.NewRequest(http.MethodPut, "/v2/team/app/manifests/latest", nil)
	req.Header.Set(consts.HeaderReplicationOrigin, "evil.example.com")
	ctx := WithVerifiedReplicationOrigin(context.Background(), secret, req, now)
	require.Empty(t, ReplicationOrigin(ctx))

	SetReplicationHeaders(req.Header, secret, http.MethodPut, "/v2/team/app/manifests/latest", "sigma-a.example.com", now)
	ctx = WithVerifiedReplicationOrigin(context.Background(), secret, req, now)
	require.Equal(t, "sigma-a.example.com", ReplicationOrigin(ctx))
}
