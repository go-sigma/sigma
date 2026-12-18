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

package podman

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"path"
	"reflect"
	"strings"
	"sync"

	"go.podman.io/podman/v6/pkg/bindings"
	"go.podman.io/podman/v6/pkg/bindings/containers"
	"go.podman.io/podman/v6/pkg/specgen"

	"github.com/go-sigma/sigma/pkg/background/build"
	"github.com/go-sigma/sigma/pkg/background/build/runtime"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/consts"
	repobuilder "github.com/go-sigma/sigma/pkg/dal/repository/builder"
)

func init() {
	runtime.DriverFactories[path.Base(reflect.TypeFor[factory]().PkgPath())] = &factory{}
}

type factory struct{}

var _ runtime.Factory = factory{}

type instance struct {
	conn        context.Context
	config      *config.Configuration
	repoBuilder repobuilder.Builder
	coordinator build.Coordinator

	logMu     sync.Mutex
	logTasks  map[string]chan struct{} // done channel of the log store task per container
	completed map[string]struct{}      // containers whose completion has been recorded
	stopping  map[string]struct{}      // containers stopped by the user
}

var _ runtime.Builder = &instance{}

// New returns a new podman runtime.
func (f factory) New(config *config.Configuration, coordinator build.Coordinator) (runtime.Builder, error) {
	ctx, err := bindings.NewConnection(context.Background(), config.Daemon.Builder.Podman.URI)
	if err != nil {
		return nil, fmt.Errorf("create podman connection failed: %v", err)
	}

	i := &instance{
		conn:        ctx,
		config:      config,
		repoBuilder: repobuilder.NewBuilder(),
		coordinator: coordinator,
		logTasks:    make(map[string]chan struct{}),
		completed:   make(map[string]struct{}),
		stopping:    make(map[string]struct{}),
	}
	err = i.cacheList(ctx)
	if err != nil {
		return nil, err
	}
	go i.informer(ctx)
	return i, nil
}

// withContext derives a cancelable context that keeps the podman connection stored in i.conn.
func (i *instance) withContext(ctx context.Context) (context.Context, context.CancelFunc) {
	connCtx, cancel := context.WithCancel(i.conn)
	stop := context.AfterFunc(ctx, cancel)
	return connCtx, func() {
		stop()
		cancel()
	}
}

// Start start a container to build oci image and push to registry
func (i *instance) Start(ctx context.Context, builderConfig runtime.Config) error {
	envs, err := runtime.BuildEnvMap(builderConfig)
	if err != nil {
		return err
	}
	s := specgen.NewSpecGenerator(i.config.Daemon.Builder.Image, false)
	s.Env = envs
	// An empty slice would be omitted by JSON serialization, making podman fall back to the
	// image entrypoint (rootlesskit buildkitd). [""] is podman's way to explicitly clear it.
	s.Entrypoint = []string{""}
	s.Command = runtime.BuilderCommand()
	s.Labels = runtime.BuilderLabels(builderConfig.BuilderID, builderConfig.RunnerID)
	// buildkit launches nested rootless namespaces inside this container; without privileged
	// mode a rootless podman container cannot mount proc/sys for the nested buildkit sandbox.
	s.Privileged = new(true)
	if len(builderConfig.ExtraHosts) > 0 {
		s.HostAdd = builderConfig.ExtraHosts
	}
	name, err := runtime.GenContainerName(s)
	if err != nil {
		return fmt.Errorf("generate container name failed: %v", err)
	}
	s.Name = name
	reqCtx, cancel := i.withContext(ctx)
	defer cancel()

	createResponse, err := containers.CreateWithSpec(reqCtx, s, nil)
	if err != nil {
		return fmt.Errorf("create container failed: %v", err)
	}
	err = i.coordinator.MarkBuilding(reqCtx, builderConfig.BuilderID, builderConfig.RunnerID)
	if err != nil {
		ignore := true
		force := true
		if _, removeErr := containers.Remove(reqCtx, createResponse.ID, &containers.RemoveOptions{Ignore: &ignore, Force: &force}); removeErr != nil {
			slog.Error("remove container failed", "err", removeErr, "id", createResponse.ID)
		}
		return fmt.Errorf("update runner status failed: %v", err)
	}
	err = containers.Start(reqCtx, createResponse.ID, nil)
	if err != nil {
		ignore := true
		force := true
		if _, removeErr := containers.Remove(reqCtx, createResponse.ID, &containers.RemoveOptions{Ignore: &ignore, Force: &force}); removeErr != nil {
			slog.Error("remove container failed", "err", removeErr, "id", createResponse.ID)
		}
		return fmt.Errorf("start container failed: %v", err)
	}
	return nil
}

func (i *instance) findContainer(ctx context.Context, builderID, runnerID string) (string, error) {
	list, err := containers.List(ctx, new(containers.ListOptions).
		WithAll(true).
		WithFilters(map[string][]string{
			"label": {fmt.Sprintf("%s=%s", runtime.LabelManagedBy, consts.AppName)},
		}))
	if err != nil {
		return "", err
	}
	for _, ctr := range list {
		if ctr.Labels[runtime.LabelBuilderID] == builderID && ctr.Labels[runtime.LabelRunnerID] == runnerID {
			return ctr.ID, nil
		}
	}
	return "", fmt.Errorf("no such container for builder %s runner %s", builderID, runnerID)
}

// Stop stop the container
func (i *instance) Stop(ctx context.Context, builderID, runnerID string) error {
	var err error
	defer func() {
		if e := i.coordinator.MarkStopped(ctx, builderID, runnerID, err, isExpectedStopError); e != nil {
			slog.Error("update runner status failed", "err", e)
		}
	}()

	reqCtx, cancel := i.withContext(ctx)
	defer cancel()
	containerID, err := i.findContainer(reqCtx, builderID, runnerID)
	if err != nil {
		if isExpectedStopError(err) {
			slog.Info("container is not running or container does not exist", "builder", builderID, "runner", runnerID)
			return nil
		}
		return fmt.Errorf("find container failed: %v", err)
	}
	// Suppress the completion monitor so a user stop is reported as stopped instead of failed.
	i.markStopping(containerID)
	signal := "SIGKILL"
	err = containers.Kill(reqCtx, containerID, &containers.KillOptions{Signal: &signal})
	if err != nil {
		if isExpectedStopError(err) {
			slog.Info("container is not running or container does not exist", "id", containerID)
			return nil
		}
		return fmt.Errorf("kill container failed: %v", err)
	}
	ignore := true
	rmReports, err := containers.Remove(reqCtx, containerID, &containers.RemoveOptions{Ignore: &ignore})
	if err != nil {
		return fmt.Errorf("remove container failed: %v", err)
	}
	for _, rmReport := range rmReports {
		if rmReport.Err != nil {
			err = rmReport.Err
			return fmt.Errorf("remove container failed: %v", err)
		}
	}
	return nil
}

func isExpectedStopError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such container") ||
		strings.Contains(msg, "is not running") ||
		strings.Contains(msg, "no container with name or id")
}

// Restart wrap stop and start
func (i *instance) Restart(ctx context.Context, builderConfig runtime.Config) error {
	err := i.Stop(ctx, builderConfig.BuilderID, builderConfig.RunnerID)
	if err != nil {
		return err
	}
	return i.Start(ctx, builderConfig)
}

// LogStream get the real time log stream
func (i *instance) LogStream(ctx context.Context, builderID, runnerID string, writer io.Writer) error {
	reqCtx, cancel := i.withContext(ctx)
	defer cancel()
	containerID, err := i.findContainer(reqCtx, builderID, runnerID)
	if err != nil {
		return fmt.Errorf("find container failed: %v", err)
	}
	return i.streamLogs(reqCtx, containerID, writer)
}

// streamLogs merges stdout and stderr from the container into writer.
func (i *instance) streamLogs(ctx context.Context, nameOrID string, writer io.Writer) error {
	ch := make(chan string, 64)
	var err error
	var wg sync.WaitGroup
	wg.Go(func() {
		defer close(ch)
		follow := true
		stderr := true
		stdout := true
		err = containers.Logs(ctx, nameOrID, &containers.LogOptions{
			Follow: &follow,
			Stderr: &stderr,
			Stdout: &stdout,
		}, ch, ch)
		if err != nil {
			err = fmt.Errorf("get container(%s) log stream failed: %v", nameOrID, err)
		}
	})
	for s := range ch {
		if _, writeErr := writer.Write([]byte(s)); writeErr != nil {
			slog.Error("write container log failed", "err", writeErr, "name", nameOrID)
		}
	}
	wg.Wait()
	return err
}
