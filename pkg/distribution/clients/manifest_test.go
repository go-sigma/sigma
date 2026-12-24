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

package clients

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/opencontainers/go-digest"
	"github.com/stretchr/testify/require"

	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/consts"
)

func newTestClient(t *testing.T, handler http.Handler) Clients {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/" {
			w.WriteHeader(http.StatusOK)
			return
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	cli, err := NewClientsFactory().New(t.Context(), &config.Configuration{
		Proxy: config.ConfigurationProxy{Endpoint: srv.URL, TlsVerify: true, RetryCount: 0},
	})
	require.NoError(t, err)
	return cli
}

func TestGetManifestRaw(t *testing.T) {
	body := []byte(`{"schemaVersion":2}`)
	cli := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "/v2/mirror/app/manifests/latest", r.URL.Path)
		w.Header().Set(consts.HeaderContentType, "application/vnd.oci.image.manifest.v1+json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	}))
	raw, mediaType, err := cli.GetManifestRaw(t.Context(), "mirror/app", "latest")
	require.NoError(t, err)
	require.Equal(t, body, raw)
	require.Equal(t, "application/vnd.oci.image.manifest.v1+json", mediaType)

	failCli := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	_, _, err = failCli.GetManifestRaw(t.Context(), "mirror/app", "latest")
	require.Error(t, err)
}

func TestPutManifest(t *testing.T) {
	body := []byte(`{"schemaVersion":2}`)
	var gotHeader http.Header
	cli := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPut, r.Method)
		require.Equal(t, "/v2/mirror/app/manifests/latest", r.URL.Path)
		gotHeader = r.Header.Clone()
		got, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.Equal(t, body, got)
		w.WriteHeader(http.StatusCreated)
	}))
	header := http.Header{}
	header.Set(consts.HeaderReplicationOrigin, "sigma.local")
	require.NoError(t, cli.PutManifest(t.Context(), "mirror/app", "latest", "application/vnd.oci.image.manifest.v1+json", body, header))
	require.Equal(t, "application/vnd.oci.image.manifest.v1+json", gotHeader.Get(consts.HeaderContentType))
	require.Equal(t, "sigma.local", gotHeader.Get(consts.HeaderReplicationOrigin))

	okCli := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	require.NoError(t, okCli.PutManifest(t.Context(), "mirror/app", "latest", "application/vnd.oci.image.manifest.v1+json", body, nil))

	failCli := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	require.Error(t, failCli.PutManifest(t.Context(), "mirror/app", "latest", "application/vnd.oci.image.manifest.v1+json", body, nil))
}

func TestDeleteManifest(t *testing.T) {
	var gotHeader http.Header
	cli := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodDelete, r.Method)
		require.Equal(t, "/v2/mirror/app/manifests/latest", r.URL.Path)
		gotHeader = r.Header.Clone()
		w.WriteHeader(http.StatusAccepted)
	}))
	header := http.Header{}
	header.Set(consts.HeaderReplicationOrigin, "sigma.local")
	require.NoError(t, cli.DeleteManifest(t.Context(), "mirror/app", "latest", header))
	require.Equal(t, "sigma.local", gotHeader.Get(consts.HeaderReplicationOrigin))

	notFoundCli := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	require.NoError(t, notFoundCli.DeleteManifest(t.Context(), "mirror/app", "latest", nil))

	failCli := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	require.Error(t, failCli.DeleteManifest(t.Context(), "mirror/app", "latest", nil))
}

func TestGetReferrers(t *testing.T) {
	refDigest := digest.FromString("referrer")
	body := []byte(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[{"mediaType":"application/vnd.oci.image.manifest.v1+json","digest":"` + refDigest.String() + `","size":12}]}`)
	cli := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "/v2/mirror/app/referrers/sha256:subject", r.URL.Path)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	}))
	refs, err := cli.GetReferrers(t.Context(), "mirror/app", "sha256:subject")
	require.NoError(t, err)
	require.Len(t, refs, 1)
	require.Equal(t, refDigest, refs[0].Digest)

	notFoundCli := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	refs, err = notFoundCli.GetReferrers(t.Context(), "mirror/app", "sha256:subject")
	require.NoError(t, err)
	require.Empty(t, refs)

	failCli := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	_, err = failCli.GetReferrers(t.Context(), "mirror/app", "sha256:subject")
	require.Error(t, err)

	badJSONCli := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("{"))
	}))
	_, err = badJSONCli.GetReferrers(t.Context(), "mirror/app", "sha256:subject")
	require.Error(t, err)
}

func TestPutBlob(t *testing.T) {
	blobData := []byte("blob-data")
	blobDigest := digest.FromBytes(blobData)
	cli := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v2/mirror/app/blobs/uploads":
			w.Header().Set(consts.HeaderLocation, "/v2/mirror/app/blobs/uploads/1")
			w.WriteHeader(http.StatusAccepted)
		case r.Method == http.MethodPut && r.URL.Path == "/v2/mirror/app/blobs/uploads/1":
			require.Equal(t, blobDigest.String(), r.URL.Query().Get("digest"))
			got, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			require.Equal(t, blobData, got)
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	require.NoError(t, cli.PutBlob(t.Context(), "mirror/app", blobDigest, io.NopCloser(bytes.NewReader(blobData))))

	initFailCli := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	require.Error(t, initFailCli.PutBlob(t.Context(), "mirror/app", blobDigest, io.NopCloser(bytes.NewReader(blobData))))

	putFailCli := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.Header().Set(consts.HeaderLocation, "/v2/mirror/app/blobs/uploads/1")
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	require.Error(t, putFailCli.PutBlob(t.Context(), "mirror/app", blobDigest, io.NopCloser(bytes.NewReader(blobData))))
}
