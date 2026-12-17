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
	"strings"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/events"
	"github.com/moby/moby/client"

	"github.com/go-sigma/sigma/pkg/background/build/runtime"
	"github.com/go-sigma/sigma/pkg/consts"
)

func (i *instance) informer(ctx context.Context) {
	go func(ctx context.Context) {
		eventsResult := i.client.Events(ctx, client.EventsListOptions{
			Filters: make(client.Filters).Add("label", fmt.Sprintf("oci-image-builder=%s", consts.AppName)),
		})
		evts := eventsResult.Messages
		errs := eventsResult.Err
		for {
			select {
			case <-ctx.Done():
				return
			case evt := <-evts:
				switch evt.Type { // nolint: gocritic
				case events.ContainerEventType:
					slog.Debug("got a new docker event", "type", string(evt.Type), "action", string(evt.Action))
					switch evt.Action {
					case events.ActionStart:
						inspectResult, err := i.client.ContainerInspect(ctx, evt.Actor.ID, client.ContainerInspectOptions{})
						if err != nil {
							slog.Error("inspect container failed", "err", err, "id", evt.Actor.ID)
							continue
						}
						container := inspectResult.Container
						if container.Config != nil && container.Config.Labels != nil {
							if container.Config.Labels["oci-image-builder"] != consts.AppName ||
								container.Config.Labels["builder-id"] == "" ||
								container.Config.Labels["runner-id"] == "" {
								slog.Debug(fmt.Sprintf("Container not controlled by %s", consts.AppName))
								continue
							}
						}
						if container.State != nil &&
							(container.State.Running ||
								container.State.Status == "running" ||
								container.State.Status == "exited") {
							slog.Info("builder container started", "id", evt.Actor.ID, "name", container.Name)
							builderID, runnerID, err := runtime.ParseContainerID(container.Name)
							if err != nil {
								slog.Error("parse builder task id failed", "err", err, "container", container.Name)
								continue
							}
							i.startLogTask(ctx, evt.Actor.ID, builderID, runnerID)
						}
					case events.ActionDie:
						inspectResult, err := i.client.ContainerInspect(ctx, evt.Actor.ID, client.ContainerInspectOptions{})
						if err != nil {
							slog.Error("inspect container failed", "err", err, "id", evt.Actor.ID)
							continue
						}
						container := inspectResult.Container
						if container.State == nil {
							slog.Debug("container state is nil, skipping", "id", evt.Actor.ID)
							continue
						}
						if container.Config != nil && container.Config.Labels != nil {
							if container.Config.Labels["oci-image-builder"] != consts.AppName ||
								container.Config.Labels["builder-id"] == "" ||
								container.Config.Labels["runner-id"] == "" {
								slog.Debug(fmt.Sprintf("Container not controlled by %s", consts.AppName))
								continue
							}
						}

						builderID, runnerID, err := runtime.ParseContainerID(container.Name)
						if err != nil {
							slog.Error("parse builder task id failed", "err", err, "container", container.Name)
							continue
						}

						// Completion waits for the log store task so the stored log is ready
						// before the runner is reported as finished.
						go i.completeContainer(ctx, evt.Actor.ID, builderID, runnerID)
					case events.ActionDestroy:
						i.forgetContainer(evt.Actor.ID)
					}
				}
			case err := <-errs:
				slog.Error("docker event error", "err", err)
			}
		}
	}(ctx)
}

func (i *instance) startLogTask(ctx context.Context, containerID, builderID, runnerID string) <-chan struct{} {
	i.logMu.Lock()
	if done, ok := i.logTasks[containerID]; ok {
		i.logMu.Unlock()
		return done
	}
	done := make(chan struct{})
	i.logTasks[containerID] = done
	i.logMu.Unlock()

	go func() {
		defer close(done)
		if err := i.logStore(ctx, containerID, builderID, runnerID); err != nil {
			slog.Error("get container log failed", "err", err, "id", containerID)
		}
	}()
	return done
}

func (i *instance) forgetContainer(containerID string) {
	i.logMu.Lock()
	delete(i.logTasks, containerID)
	delete(i.completed, containerID)
	i.logMu.Unlock()
}

// completeContainer waits until the container logs are stored, then records the final runner
// status and removes the container. The log-before-status order guarantees that clients reading
// the stored log after the status flips to a terminal state see the complete log.
func (i *instance) completeContainer(ctx context.Context, containerID, builderID, runnerID string) {
	done := i.startLogTask(ctx, containerID, builderID, runnerID)
	<-done

	i.logMu.Lock()
	if _, ok := i.completed[containerID]; ok {
		i.logMu.Unlock()
		return
	}
	i.completed[containerID] = struct{}{}
	i.logMu.Unlock()

	inspectResult, err := i.client.ContainerInspect(ctx, containerID, client.ContainerInspectOptions{})
	if err != nil {
		slog.Error("inspect container failed", "err", err, "id", containerID)
		return
	}
	container := inspectResult.Container

	if container.State != nil {
		var message string
		if container.State.ExitCode == 0 {
			slog.Info("builder container succeed", "id", containerID, "name", container.Name)
		} else {
			message = exitCodeStatusMessage(container.State.ExitCode)
			slog.Error("builder container exited",
				"ExitCode", container.State.ExitCode,
				"Error", container.State.Error,
				"OOMKilled", container.State.OOMKilled,
				"message", message)
		}
		err = i.coordinator.MarkCompleted(ctx, builderID, runnerID, container.State.ExitCode, message)
	} else {
		err = i.coordinator.MarkFailed(ctx, builderID, runnerID)
	}
	if err != nil {
		slog.Error("update runner failed", "err", err)
	}

	_, err = i.client.ContainerRemove(ctx, containerID, client.ContainerRemoveOptions{})
	if err != nil {
		slog.Error("remove container failed", "err", err, "container", containerID, "builder", builderID, "runner", runnerID)
		return
	}
	i.forgetContainer(containerID)
}

func (i *instance) logStore(ctx context.Context, containerID, builderID, runnerID string) error {
	return i.coordinator.StoreLogs(builderID, runnerID, func(stdout, stderr io.Writer) error {
		reader, err := i.client.ContainerLogs(ctx, containerID, client.ContainerLogsOptions{
			ShowStdout: true,
			ShowStderr: true,
			Follow:     true,
		})
		if err != nil {
			return fmt.Errorf("get container logs failed: %v", err)
		}
		defer func() {
			if closeErr := reader.Close(); closeErr != nil {
				slog.Error("close container logs failed", "err", closeErr, "container", containerID)
			}
		}()
		_, err = stdcopy.StdCopy(stdout, stderr, reader)
		if err != nil {
			return fmt.Errorf("copy container logs failed: %v", err)
		}
		return nil
	})
}

// exitCodeStatusMessage is the reason stored on a failed runner: the runs list shows it instead
// of leaving the status message empty.
func exitCodeStatusMessage(exitCode int) string {
	return fmt.Sprintf("builder container exited with code %d", exitCode)
}

func (i *instance) cacheList(ctx context.Context) error {
	listResult, err := i.client.ContainerList(ctx, client.ContainerListOptions{
		All:     true,
		Filters: make(client.Filters).Add("label", fmt.Sprintf("oci-image-builder=%s", consts.AppName)),
	})
	if err != nil {
		slog.Error("list containers failed", "err", err)
		return err
	}
	for _, ctr := range listResult.Items {
		var name string
		if len(ctr.Names) > 0 {
			name = strings.TrimPrefix(ctr.Names[0], "/")
		} else {
			continue
		}
		builderID, runnerID, err := runtime.ParseContainerID(name)
		if err != nil {
			slog.Error("parse builder task id failed", "err", err)
			continue
		}
		go i.completeContainer(ctx, ctr.ID, builderID, runnerID)
	}
	return nil
}
