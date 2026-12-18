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
	"sync"

	"go.podman.io/podman/v6/pkg/bindings/containers"

	"github.com/go-sigma/sigma/pkg/background/build/runtime"
	"github.com/go-sigma/sigma/pkg/consts"
)

func containerKey(name string) string {
	return strings.TrimPrefix(name, "/")
}

// streamLogs merges stdout and stderr from the container into writer.
func (i *instance) streamLogs(ctx context.Context, name string, writer io.Writer) error {
	ch := make(chan string, 64)
	var err error
	var wg sync.WaitGroup
	wg.Go(func() {
		defer close(ch)
		follow := true
		stderr := true
		stdout := true
		err = containers.Logs(ctx, name, &containers.LogOptions{
			Follow: &follow,
			Stderr: &stderr,
			Stdout: &stdout,
		}, ch, ch)
		if err != nil {
			err = fmt.Errorf("get container(%s) log stream failed: %v", name, err)
		}
	})
	for s := range ch {
		if _, writeErr := writer.Write([]byte(s)); writeErr != nil {
			slog.Error("write container log failed", "err", writeErr, "name", name)
		}
	}
	wg.Wait()
	return err
}

func (i *instance) logStore(ctx context.Context, name, builderID, runnerID string) error {
	return i.coordinator.StoreLogs(builderID, runnerID, func(stdout, _ io.Writer) error {
		return i.streamLogs(ctx, name, stdout)
	})
}

func (i *instance) startLogTask(ctx context.Context, name, builderID, runnerID string) <-chan struct{} {
	key := containerKey(name)
	i.logMu.Lock()
	if done, ok := i.logTasks[key]; ok {
		i.logMu.Unlock()
		return done
	}
	done := make(chan struct{})
	i.logTasks[key] = done
	i.logMu.Unlock()

	go func() {
		defer close(done)
		if err := i.logStore(ctx, key, builderID, runnerID); err != nil {
			slog.Error("store builder container log failed", "err", err, "name", name)
		}
	}()
	return done
}

func (i *instance) markCompleted(name string) {
	key := containerKey(name)
	i.logMu.Lock()
	i.completed[key] = struct{}{}
	i.logMu.Unlock()
}

func (i *instance) forgetContainer(name string) {
	key := containerKey(name)
	i.logMu.Lock()
	delete(i.logTasks, key)
	delete(i.completed, key)
	i.logMu.Unlock()
}

// monitor waits for the container to exit and its logs to be stored, records the final
// runner status, and removes the container.
func (i *instance) monitor(ctx context.Context, name, builderID, runnerID string) {
	key := containerKey(name)
	done := i.startLogTask(ctx, key, builderID, runnerID)
	<-done

	i.logMu.Lock()
	if _, ok := i.completed[key]; ok {
		i.logMu.Unlock()
		return
	}
	i.completed[key] = struct{}{}
	i.logMu.Unlock()

	inspect, err := containers.Inspect(ctx, key, nil)
	if err != nil {
		slog.Error("inspect container failed", "err", err, "name", name)
		if markErr := i.coordinator.MarkFailed(ctx, builderID, runnerID); markErr != nil {
			slog.Error("update runner failed", "err", markErr)
		}
		return
	}

	if inspect.State != nil {
		exitCode := int(inspect.State.ExitCode)
		var message string
		if exitCode == 0 {
			slog.Info("builder container succeed", "id", inspect.ID, "name", name)
		} else {
			message = exitCodeStatusMessage(exitCode)
			slog.Error("builder container exited",
				"ExitCode", exitCode,
				"Error", inspect.State.Error,
				"OOMKilled", inspect.State.OOMKilled,
				"message", message,
				"name", name)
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
	_, err = containers.Remove(ctx, key, &containers.RemoveOptions{Ignore: &ignore, Force: &force})
	if err != nil {
		slog.Error("remove container failed", "err", err, "container", name, "builder", builderID, "runner", runnerID)
		return
	}
	i.forgetContainer(key)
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
		go i.monitor(ctx, name, builderID, runnerID)
	}
	return nil
}
