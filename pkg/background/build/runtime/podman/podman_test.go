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

package podman

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	dockerEvents "github.com/moby/moby/api/types/events"
	"github.com/stretchr/testify/require"
	"go.podman.io/podman/v6/pkg/bindings"
	podmantypes "go.podman.io/podman/v6/pkg/domain/entities/types"

	"github.com/go-sigma/sigma/pkg/background/build"
	"github.com/go-sigma/sigma/pkg/background/build/runtime"
	"github.com/go-sigma/sigma/pkg/config"
)

func newTestInstance(t *testing.T, handler http.Handler) *instance {
	t.Helper()
	dir, err := os.MkdirTemp("", "podman-test-*")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "podman.sock")
	ln, err := net.Listen("unix", sock)
	require.NoError(t, err)
	srv := &http.Server{
		ReadHeaderTimeout: time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/_ping") {
				w.WriteHeader(http.StatusOK)
				return
			}
			handler.ServeHTTP(w, r)
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() {
		_ = srv.Close()
		_ = ln.Close()
	})
	conn, err := bindings.NewConnection(context.Background(), "unix://"+sock)
	require.NoError(t, err)
	return &instance{
		conn:      conn,
		logTasks:  make(map[string]chan struct{}),
		completed: make(map[string]struct{}),
		stopping:  make(map[string]struct{}),
		logMu:     sync.Mutex{},
	}
}

func TestFactoryNewInvalidURI(t *testing.T) {
	cfg := &config.Configuration{}
	cfg.Daemon.Builder.Podman.URI = "://invalid"
	_, err := (factory{}).New(cfg, build.Coordinator{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "create podman connection failed")
}

func TestWithContextCancel(t *testing.T) {
	i := &instance{conn: context.Background()}
	parent, cancel := context.WithCancel(context.Background())
	ctx, stop := i.withContext(parent)
	defer stop()
	require.NoError(t, ctx.Err())

	cancel()
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("derived context was not cancelled")
	}
}

func TestIsExpectedStopError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nil", err: nil, want: false},
		{name: "no such container", err: errors.New("Error: No such container"), want: true},
		{name: "not running", err: errors.New("container is not running"), want: true},
		{name: "no container with name or id", err: errors.New("no container with name or id foo found"), want: true},
		{name: "other error", err: errors.New("permission denied"), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, isExpectedStopError(tt.err))
		})
	}
}

func TestExitCodeStatusMessage(t *testing.T) {
	require.Equal(t, "builder container exited with code 1", exitCodeStatusMessage(1))
	require.Equal(t, "builder container exited with code 137", exitCodeStatusMessage(137))
}

func TestFindContainer(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/containers/json") {
			http.NotFound(w, r)
			return
		}
		if !strings.Contains(r.URL.Query().Get("filters"), runtime.LabelManagedBy) {
			t.Errorf("unexpected filters query: %s", r.URL.Query().Get("filters"))
		}
		_ = json.NewEncoder(w).Encode([]podmantypes.ListContainer{
			{ID: "other", Labels: runtime.BuilderLabels("builder-1", "runner-2")},
			{ID: "target", Labels: runtime.BuilderLabels("builder-1", "runner-1")},
		})
	})
	i := newTestInstance(t, mux)

	id, err := i.findContainer(i.conn, "builder-1", "runner-1")
	require.NoError(t, err)
	require.Equal(t, "target", id)

	_, err = i.findContainer(i.conn, "builder-1", "missing")
	require.ErrorContains(t, err, "no such container")
}

func TestFindContainerListError(t *testing.T) {
	i := newTestInstance(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "list failed", http.StatusInternalServerError)
	}))
	_, err := i.findContainer(i.conn, "builder-1", "runner-1")
	require.Error(t, err)
}

func writeLogFrame(w io.Writer, fd byte, data string) error {
	header := make([]byte, 8)
	header[0] = fd
	binary.BigEndian.PutUint32(header[4:], uint32(len(data))) //nolint:gosec // test payload length fits uint32
	if _, err := w.Write(header); err != nil {
		return err
	}
	_, err := io.WriteString(w, data)
	return err
}

func TestStreamLogs(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/containers/target/logs") {
			http.NotFound(w, r)
			return
		}
		if err := writeLogFrame(w, 1, "hello "); err != nil {
			return
		}
		_ = writeLogFrame(w, 2, "world")
	})
	i := newTestInstance(t, mux)

	var buf bytes.Buffer
	err := i.streamLogs(i.conn, "target", &buf)
	require.NoError(t, err)
	require.Equal(t, "hello world", buf.String())
}

func TestHandleEventRemoveForgetsContainer(t *testing.T) {
	i := &instance{
		logTasks:  map[string]chan struct{}{"cid": make(chan struct{})},
		completed: map[string]struct{}{"cid": {}},
		stopping:  map[string]struct{}{"cid": {}},
	}
	i.handleEvent(context.Background(), podmantypes.Event{
		Type:   dockerEvents.ImageEventType,
		Action: dockerEvents.ActionRemove,
		Actor:  dockerEvents.Actor{ID: "cid"},
	})
	require.Contains(t, i.logTasks, "cid")

	i.handleEvent(context.Background(), podmantypes.Event{
		Type:   dockerEvents.ContainerEventType,
		Action: dockerEvents.ActionRemove,
		Actor:  dockerEvents.Actor{ID: "cid"},
	})
	require.NotContains(t, i.logTasks, "cid")
	require.NotContains(t, i.completed, "cid")
	require.Contains(t, i.stopping, "cid")
}

func TestStartLogTaskDeduplicates(t *testing.T) {
	i := &instance{
		logTasks:  make(map[string]chan struct{}),
		completed: make(map[string]struct{}),
		stopping:  make(map[string]struct{}),
	}
	done1 := i.startLogTask(context.Background(), "cid", "builder-1", "runner-1")
	done2 := i.startLogTask(context.Background(), "cid", "builder-1", "runner-1")
	require.Equal(t, done1, done2)

	select {
	case <-done1:
	case <-time.After(time.Second):
		t.Fatal("log task did not finish")
	}
}

func TestMarkStopping(t *testing.T) {
	i := &instance{
		logTasks:  make(map[string]chan struct{}),
		completed: make(map[string]struct{}),
		stopping:  make(map[string]struct{}),
	}
	i.markStopping("cid")
	require.Contains(t, i.stopping, "cid")
}
