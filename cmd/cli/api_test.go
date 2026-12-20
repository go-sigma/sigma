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

package main

import (
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAPICommandGet(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "/api/v1/users/", r.URL.Path)
		require.Equal(t, "5", r.URL.Query().Get("limit"))
		require.Equal(t, "application/json", r.Header.Get("Accept"))
		require.Equal(t, "value", r.Header.Get("X-Test"))
		username, password, ok := r.BasicAuth()
		require.True(t, ok)
		require.Equal(t, "sigma", username)
		require.Equal(t, "secret", password)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Response", "ok")
		_, err := w.Write([]byte(`{"status":"ok"}`))
		require.NoError(t, err)
	}))
	t.Cleanup(server.Close)

	opts := &options{client: newClient(server.URL, "sigma", "secret", time.Second, false)}
	output := executeCommand(t, newAPICmd(opts), "/api/v1/users/?limit=5", "-H", "X-Test: value")

	require.Equal(t, "{\n  \"status\": \"ok\"\n}\n", output)
}

func TestAPICommandFields(t *testing.T) {
	descriptionFile := filepath.Join(t.TempDir(), "description.txt")
	require.NoError(t, os.WriteFile(descriptionFile, []byte("from file"), 0o600))

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/api/v1/namespaces/", r.URL.Path)
		require.Equal(t, "application/json", r.Header.Get("Content-Type"))
		var body map[string]any
		require.NoError(t, json.UnmarshalRead(r.Body, &body))
		require.Equal(t, "library", body["name"])
		require.Equal(t, true, body["public"])
		require.Equal(t, float64(10), body["limit"])
		require.Contains(t, body, "empty")
		require.Nil(t, body["empty"])
		require.Equal(t, "from file", body["description"])
		_, err := w.Write([]byte(`{"status":"ok"}`))
		require.NoError(t, err)
	}))
	t.Cleanup(server.Close)

	opts := &options{client: newClient(server.URL, "sigma", "secret", time.Second, false)}
	output := executeCommand(t, newAPICmd(opts),
		"api/v1/namespaces/",
		"-f", "name=library",
		"-F", "public=true",
		"-F", "limit=10",
		"-F", "empty=null",
		"-F", "description=@"+descriptionFile,
	)

	require.Contains(t, output, `"status": "ok"`)
}

func TestAPICommandFieldsAsQuery(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "/api/v1/users/", r.URL.Path)
		require.Equal(t, "sigma", r.URL.Query().Get("name"))
		require.Equal(t, "true", r.URL.Query().Get("admin"))
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.Empty(t, body)
		_, err = w.Write([]byte(`{}`))
		require.NoError(t, err)
	}))
	t.Cleanup(server.Close)

	opts := &options{client: newClient(server.URL, "sigma", "secret", time.Second, false)}
	executeCommand(t, newAPICmd(opts),
		"/api/v1/users/",
		"-X", http.MethodGet,
		"-f", "name=sigma",
		"-F", "admin=true",
	)
}

func TestAPICommandInput(t *testing.T) {
	inputFile := filepath.Join(t.TempDir(), "request.json")
	require.NoError(t, os.WriteFile(inputFile, []byte(`{"name":"library"}`), 0o600))

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/api/v1/namespaces/", r.URL.Path)
		require.Equal(t, "true", r.URL.Query().Get("dry_run"))
		require.Equal(t, "application/json", r.Header.Get("Content-Type"))
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.Equal(t, `{"name":"library"}`, string(body))
		_, err = w.Write([]byte(`{}`))
		require.NoError(t, err)
	}))
	t.Cleanup(server.Close)

	opts := &options{client: newClient(server.URL, "sigma", "secret", time.Second, false)}
	executeCommand(t, newAPICmd(opts),
		"/api/v1/namespaces/",
		"--input", inputFile,
		"-f", "dry_run=true",
	)
}

func TestAPICommandIncludeAndSilent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Response", "ok")
		_, err := w.Write([]byte(`{"status":"ok"}`))
		require.NoError(t, err)
	}))
	t.Cleanup(server.Close)

	opts := &options{client: newClient(server.URL, "sigma", "secret", time.Second, false)}

	output := executeCommand(t, newAPICmd(opts), "/api/v1/test", "--include")
	require.Contains(t, output, "HTTP/1.1 200 OK\r\n")
	require.Contains(t, output, "X-Response: ok\r\n")
	require.Contains(t, output, `"status": "ok"`)

	output = executeCommand(t, newAPICmd(opts), "/api/v1/test", "--silent")
	require.Empty(t, output)

	output = executeCommand(t, newAPICmd(opts), "/api/v1/test", "--include", "--silent")
	require.Contains(t, output, "HTTP/1.1 200 OK\r\n")
	require.NotContains(t, output, `"status"`)
}

func TestAPICommandErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, err := w.Write([]byte(`{"message":"not found"}`))
		require.NoError(t, err)
	}))
	t.Cleanup(server.Close)

	opts := &options{client: newClient(server.URL, "sigma", "secret", time.Second, false)}

	err := executeCommandError(newAPICmd(opts), "/api/v1/missing")
	require.ErrorContains(t, err, "GET /api/v1/missing: HTTP 404")
	require.ErrorContains(t, err, `"message": "not found"`)

	err = executeCommandError(newAPICmd(opts), "https://example.test/api/v1/users/")
	require.ErrorContains(t, err, "relative to the server URL")

	err = executeCommandError(newAPICmd(opts), "/api/v1/users/", "-f", "invalid")
	require.ErrorContains(t, err, "key=value")

	err = executeCommandError(newAPICmd(opts), "/api/v1/users/", "-F", "value=@")
	require.ErrorContains(t, err, "missing file path")

	err = executeCommandError(newAPICmd(opts), "/api/v1/users/", "-H", "invalid")
	require.ErrorContains(t, err, "key:value")

	err = executeCommandError(newAPICmd(opts), "/api/v1/users/", "--input", filepath.Join(t.TempDir(), "missing.json"))
	require.ErrorContains(t, err, "read input file")

	err = executeCommandError(newAPICmd(opts), "/api/v1/users/", "-X", "GE T")
	require.ErrorContains(t, err, "invalid HTTP method")
}
