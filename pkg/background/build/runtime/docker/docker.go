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

package docker

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"path"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"github.com/go-sigma/sigma/pkg/background/build"
	"github.com/go-sigma/sigma/pkg/background/build/runtime"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/utils/ptr"
)

func init() {
	runtime.DriverFactories[path.Base(reflect.TypeFor[factory]().PkgPath())] = &factory{}
}

type factory struct{}

var _ runtime.Factory = factory{}

// New returns a new docker runtime.
func (f factory) New(config *config.Configuration, coordinator build.Coordinator) (runtime.Builder, error) {
	opts := []client.Opt{client.FromEnv}
	// An explicit socket wins over DOCKER_HOST so the daemon can be pointed at another
	// engine (docker, OrbStack, Colima, a remote host) without changing the environment.
	if sock := ptr.To(config.Daemon.Builder.Docker.Sock); sock != "" {
		opts = append(opts, client.WithHost(dockerHost(sock)))
	}
	cli, err := client.New(opts...)
	if err != nil {
		return nil, fmt.Errorf("create docker client failed: %v", err)
	}
	i := &instance{
		config:      config,
		client:      cli,
		coordinator: coordinator,
		logTasks:    make(map[string]chan struct{}),
		completed:   make(map[string]struct{}),
	}
	err = i.cacheList(context.Background())
	if err != nil {
		return nil, err
	}

	go i.informer(context.Background())

	return i, nil
}

type instance struct {
	config      *config.Configuration
	client      *client.Client
	coordinator build.Coordinator

	logMu     sync.Mutex
	logTasks  map[string]chan struct{} // done channel of the log store task per container
	completed map[string]struct{}      // containers whose completion has been recorded
}

var _ runtime.Builder = &instance{}

// dockerHost turns the configured socket into a docker host URL. A bare path is treated as a
// unix socket, so both /var/run/docker.sock and unix:///var/run/docker.sock work.
func dockerHost(sock string) string {
	if strings.Contains(sock, "://") {
		return sock
	}
	return "unix://" + sock
}

// Start start a container to build oci image and push to registry
func (i *instance) Start(ctx context.Context, builderConfig runtime.Config) error {
	envs, err := runtime.BuildEnv(builderConfig)
	if err != nil {
		return err
	}

	containerConfig := &container.Config{
		Image:      i.config.Daemon.Builder.Image,
		Entrypoint: []string{},
		Cmd:        runtime.BuilderCommand(),
		Env:        envs,
		Labels: map[string]string{
			"oci-image-builder": consts.AppName,
			"builder-id":        builderConfig.BuilderID,
			"runner-id":         builderConfig.RunnerID,
		},
	}
	hostConfig := &container.HostConfig{
		SecurityOpt: []string{"seccomp=unconfined", "apparmor=unconfined"},
		NetworkMode: container.NetworkMode(i.config.Daemon.Builder.Docker.Network),
		ExtraHosts:  builderConfig.ExtraHosts,
	}
	_, err = i.client.ContainerCreate(ctx, client.ContainerCreateOptions{
		Config:     containerConfig,
		HostConfig: hostConfig,
		Name:       runtime.GenContainerID(builderConfig.BuilderID, builderConfig.RunnerID),
	})

	if err != nil {
		return fmt.Errorf("create container failed: %v", err)
	}

	// Record the build start before launching the container so a failure to persist it can never
	// leave a successful run without started_at.
	err = i.coordinator.MarkBuilding(ctx, builderConfig.BuilderID, builderConfig.RunnerID)
	if err != nil {
		if _, removeErr := i.client.ContainerRemove(ctx, runtime.GenContainerID(builderConfig.BuilderID, builderConfig.RunnerID), client.ContainerRemoveOptions{}); removeErr != nil {
			slog.Error("remove container failed", "err", removeErr, "id", runtime.GenContainerID(builderConfig.BuilderID, builderConfig.RunnerID))
		}
		return fmt.Errorf("update runner status failed: %v", err)
	}
	_, err = i.client.ContainerStart(
		ctx,
		runtime.GenContainerID(builderConfig.BuilderID, builderConfig.RunnerID),
		client.ContainerStartOptions{},
	)
	if err != nil {
		if _, removeErr := i.client.ContainerRemove(ctx, runtime.GenContainerID(builderConfig.BuilderID, builderConfig.RunnerID), client.ContainerRemoveOptions{}); removeErr != nil {
			slog.Error("remove container failed", "err", removeErr, "id", runtime.GenContainerID(builderConfig.BuilderID, builderConfig.RunnerID))
		}
		return fmt.Errorf("start container failed: %v", err)
	}
	return nil
}

const (
	retryMax      = 10
	retryDuration = time.Second
)

// Stop stop the container
func (i *instance) Stop(ctx context.Context, builderID, runnerID string) error {
	var err error
	defer func() {
		if e := i.coordinator.MarkStopped(ctx, builderID, runnerID, err, isExpectedStopError); e != nil {
			slog.Error("update runner status failed", "err", e)
		}
	}()

	_, err = i.client.ContainerKill(
		ctx,
		runtime.GenContainerID(builderID, runnerID),
		client.ContainerKillOptions{Signal: "SIGKILL"},
	)
	if err != nil {
		if strings.Contains(err.Error(), "No such container") || strings.Contains(err.Error(), "is not running") {
			slog.Info("container is not running or container is not exist", "id", runtime.GenContainerID(builderID, runnerID))
			return nil
		}

		slog.Error("kill container failed", "err", err, "id", runtime.GenContainerID(builderID, runnerID))

		return fmt.Errorf("kill container failed: %v", err)
	}

	_, err = i.client.ContainerRemove(
		ctx,
		runtime.GenContainerID(builderID, runnerID),
		client.ContainerRemoveOptions{},
	)
	if err != nil {
		slog.Error("remove container failed", "err", err, "id", runtime.GenContainerID(builderID, runnerID))
		return fmt.Errorf("remove container failed: %v", err)
	}

	for range retryMax {
		_, err = i.client.ContainerInspect(
			ctx,
			runtime.GenContainerID(builderID, runnerID),
			client.ContainerInspectOptions{},
		)
		if err != nil {
			if strings.Contains(err.Error(), fmt.Sprintf("No such container: %s", runtime.GenContainerID(builderID, runnerID))) {
				return nil
			}
			return fmt.Errorf("inspect container with error: %v", err)
		}

		<-time.After(retryDuration)
	}

	return fmt.Errorf("container %s still exists after %d retries", runtime.GenContainerID(builderID, runnerID), retryMax)
}

func isExpectedStopError(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "No such container") || strings.Contains(err.Error(), "is not running")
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
	reader, err := i.client.ContainerLogs(ctx, runtime.GenContainerID(builderID, runnerID),
		client.ContainerLogsOptions{
			ShowStdout: true,
			ShowStderr: true,
			Follow:     true,
		})
	if err != nil {
		return fmt.Errorf("get container logs failed: %v", err)
	}
	defer func() {
		if closeErr := reader.Close(); closeErr != nil {
			slog.Error("close container logs failed", "err", closeErr)
		}
	}()
	// Build tools such as cosign write progress to stderr; merge both streams just like the
	// persisted log so the live stream does not end early at the last stdout line.
	_, err = stdcopy.StdCopy(writer, writer, reader)
	return err
}
