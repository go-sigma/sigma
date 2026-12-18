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
	"strings"
	"time"

	dockerEvents "github.com/moby/moby/api/types/events"
	"go.podman.io/podman/v6/libpod/define"
	"go.podman.io/podman/v6/pkg/bindings/containers"
	"go.podman.io/podman/v6/pkg/bindings/system"
	podmantypes "go.podman.io/podman/v6/pkg/domain/entities/types"

	"github.com/go-sigma/sigma/pkg/background/build/runtime"
	"github.com/go-sigma/sigma/pkg/consts"
)

const actionDied dockerEvents.Action = "died"

func containerKey(name string) string {
	return strings.TrimPrefix(name, "/")
}

func (i *instance) informer(ctx context.Context) {
	for {
		err := i.watchEvents(ctx)
		if ctx.Err() != nil {
			return
		}
		slog.Error("podman event stream error", "err", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func (i *instance) watchEvents(ctx context.Context) error {
	eventCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	eventChan := make(chan podmantypes.Event)
	cancelChan := make(chan bool)
	go func() {
		<-eventCtx.Done()
		close(cancelChan)
	}()

	options := new(system.EventsOptions).WithFilters(map[string][]string{
		"label": {fmt.Sprintf("oci-image-builder=%s", consts.AppName)},
	})
	if err := system.Events(eventCtx, eventChan, cancelChan, options); err != nil {
		return fmt.Errorf("subscribe podman events failed: %v", err)
	}
	for evt := range eventChan {
		i.handleEvent(ctx, evt)
	}
	return fmt.Errorf("podman event stream closed")
}

func isBuilderContainer(inspect *define.InspectContainerData) bool {
	if inspect.Config != nil && inspect.Config.Labels != nil {
		if inspect.Config.Labels["oci-image-builder"] != consts.AppName ||
			inspect.Config.Labels["builder-id"] == "" ||
			inspect.Config.Labels["runner-id"] == "" {
			return false
		}
	}
	return true
}

func (i *instance) handleEvent(ctx context.Context, evt podmantypes.Event) {
	if evt.Type != dockerEvents.ContainerEventType {
		return
	}
	slog.Debug("got a new podman event", "type", string(evt.Type), "action", string(evt.Action))
	switch evt.Action { // nolint: gocritic
	case dockerEvents.ActionStart:
		inspect, err := containers.Inspect(ctx, evt.Actor.ID, nil)
		if err != nil {
			slog.Error("inspect container failed", "err", err, "id", evt.Actor.ID)
			return
		}
		if !isBuilderContainer(inspect) {
			slog.Debug("container not controlled by sigma", "id", evt.Actor.ID, "name", inspect.Name)
			return
		}
		if inspect.State == nil {
			return
		}
		if !inspect.State.Running &&
			inspect.State.Status != "running" &&
			inspect.State.Status != "exited" &&
			inspect.State.Status != "stopped" {
			return
		}
		slog.Info("builder container started", "id", evt.Actor.ID, "name", inspect.Name)
		builderID, runnerID, err := runtime.ParseContainerID(containerKey(inspect.Name))
		if err != nil {
			slog.Error("parse builder task id failed", "err", err, "container", inspect.Name)
			return
		}
		i.startLogTask(ctx, inspect.ID, builderID, runnerID)
	case dockerEvents.ActionDie, actionDied:
		inspect, err := containers.Inspect(ctx, evt.Actor.ID, nil)
		if err != nil {
			slog.Error("inspect container failed", "err", err, "id", evt.Actor.ID)
			return
		}
		if !isBuilderContainer(inspect) {
			slog.Debug("container not controlled by sigma", "id", evt.Actor.ID, "name", inspect.Name)
			return
		}
		builderID, runnerID, err := runtime.ParseContainerID(containerKey(inspect.Name))
		if err != nil {
			slog.Error("parse builder task id failed", "err", err, "container", inspect.Name)
			return
		}
		// Completion waits for the log store task so the stored log is ready
		// before the runner is reported as finished.
		go i.completeContainer(ctx, inspect.ID, builderID, runnerID)
	case dockerEvents.ActionDestroy, dockerEvents.ActionRemove:
		i.forgetContainer(evt.Actor.ID)
	}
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
			slog.Error("store builder container log failed", "err", err, "id", containerID)
		}
	}()
	return done
}

func (i *instance) markStopping(containerID string) {
	i.logMu.Lock()
	i.stopping[containerID] = struct{}{}
	i.logMu.Unlock()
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
	_, completed := i.completed[containerID]
	_, stopping := i.stopping[containerID]
	if completed || stopping {
		i.logMu.Unlock()
		return
	}
	i.completed[containerID] = struct{}{}
	i.logMu.Unlock()

	inspect, err := containers.Inspect(ctx, containerID, nil)
	if err != nil {
		slog.Error("inspect container failed", "err", err, "id", containerID)
		if markErr := i.coordinator.MarkFailed(ctx, builderID, runnerID); markErr != nil {
			slog.Error("update runner failed", "err", markErr)
		}
		return
	}

	if inspect.State != nil {
		exitCode := int(inspect.State.ExitCode)
		var message string
		if exitCode == 0 {
			slog.Info("builder container succeed", "id", containerID, "name", inspect.Name)
		} else {
			message = exitCodeStatusMessage(exitCode)
			slog.Error("builder container exited",
				"ExitCode", exitCode,
				"Error", inspect.State.Error,
				"OOMKilled", inspect.State.OOMKilled,
				"message", message,
				"name", inspect.Name)
		}
		err = i.coordinator.MarkCompleted(ctx, builderID, runnerID, exitCode, message)
	} else {
		err = i.coordinator.MarkFailed(ctx, builderID, runnerID)
	}
	if err != nil {
		slog.Error("update runner failed", "err", err)
	}

	ignore := true
	force := true
	_, err = containers.Remove(ctx, containerID, &containers.RemoveOptions{Ignore: &ignore, Force: &force})
	if err != nil {
		slog.Error("remove container failed", "err", err, "container", containerID, "builder", builderID, "runner", runnerID)
		return
	}
	i.forgetContainer(containerID)
}

func (i *instance) logStore(ctx context.Context, containerID, builderID, runnerID string) error {
	return i.coordinator.StoreLogs(builderID, runnerID, func(stdout, _ io.Writer) error {
		return i.streamLogs(ctx, containerID, stdout)
	})
}

func exitCodeStatusMessage(exitCode int) string {
	return fmt.Sprintf("builder container exited with code %d", exitCode)
}

func (i *instance) cacheList(ctx context.Context) error {
	list, err := containers.List(ctx, new(containers.ListOptions).
		WithAll(true).
		WithFilters(map[string][]string{
			"label": {fmt.Sprintf("oci-image-builder=%s", consts.AppName)},
		}))
	if err != nil {
		slog.Error("list containers failed", "err", err)
		return err
	}
	for _, ctr := range list {
		if len(ctr.Names) == 0 {
			continue
		}
		name := containerKey(ctr.Names[0])
		builderID, runnerID, err := runtime.ParseContainerID(name)
		if err != nil {
			slog.Error("parse builder task id failed", "err", err, "container", name)
			continue
		}
		go i.completeContainer(ctx, ctr.ID, builderID, runnerID)
	}
	return nil
}
