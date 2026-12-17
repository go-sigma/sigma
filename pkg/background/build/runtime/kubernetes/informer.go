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

package kubernetes

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/tools/cache"

	"github.com/go-sigma/sigma/pkg/consts"
)

func (i *instance) informer(ctx context.Context) {
	informerFactory := informers.NewSharedInformerFactoryWithOptions(i.client, time.Second*30,
		informers.WithNamespace(i.config.Daemon.Builder.Kubernetes.Namespace),
		informers.WithTweakListOptions(func(opts *metav1.ListOptions) {
			opts.LabelSelector = fmt.Sprintf("oci-image-builder=%s", consts.AppName)
		}))
	podInformer := informerFactory.Core().V1().Pods().Informer()
	podEventHandler := cache.ResourceEventHandlerFuncs{
		AddFunc: func(obj any) {
			if pod, ok := obj.(*corev1.Pod); ok {
				i.handlePod(ctx, pod)
			}
		},
		UpdateFunc: func(_, newObj any) {
			if pod, ok := newObj.(*corev1.Pod); ok {
				i.handlePod(ctx, pod)
			}
		},
		DeleteFunc: func(obj any) {
			pod, ok := obj.(*corev1.Pod)
			if !ok {
				if tombstone, ok := obj.(cache.DeletedFinalStateUnknown); ok {
					pod, _ = tombstone.Obj.(*corev1.Pod)
				}
			}
			if pod != nil {
				i.forgetPod(pod.Name)
			}
		},
	}
	_, err := podInformer.AddEventHandler(podEventHandler)
	if err != nil {
		slog.Error("informer add event handler failed", "err", err)
	}

	stopChan := make(chan struct{})
	podInformer.Run(stopChan)
}

func (i *instance) handlePod(ctx context.Context, pod *corev1.Pod) {
	if pod.Labels["oci-image-builder"] != consts.AppName || pod.DeletionTimestamp != nil {
		return
	}
	builderID := pod.Labels["builder-id"]
	runnerID := pod.Labels["runner-id"]
	if builderID == "" || runnerID == "" {
		return
	}
	switch pod.Status.Phase {
	case corev1.PodRunning:
		if podContainerStarted(pod) {
			i.startLogTask(ctx, pod.Namespace, pod.Name, builderID, runnerID)
		}
	case corev1.PodSucceeded, corev1.PodFailed:
		go i.completePod(ctx, pod.Namespace, pod.Name, builderID, runnerID)
	}
}

func podContainerStarted(pod *corev1.Pod) bool {
	for _, status := range pod.Status.ContainerStatuses {
		if status.State.Running != nil || status.State.Terminated != nil {
			return true
		}
	}
	return false
}

func (i *instance) startLogTask(ctx context.Context, namespace, podName, builderID, runnerID string) <-chan struct{} {
	i.logMu.Lock()
	if done, ok := i.logTasks[podName]; ok {
		i.logMu.Unlock()
		return done
	}
	done := make(chan struct{})
	i.logTasks[podName] = done
	i.logMu.Unlock()

	go func() {
		defer close(done)
		if err := i.logStore(ctx, namespace, podName, builderID, runnerID); err != nil {
			slog.Error("get builder pod log failed", "err", err, "pod", podName)
		}
	}()
	return done
}

func (i *instance) forgetPod(podName string) {
	i.logMu.Lock()
	delete(i.logTasks, podName)
	delete(i.completed, podName)
	i.logMu.Unlock()
}

// completePod waits for the log store task, then records the final runner status and
// deletes the completed pod.
func (i *instance) completePod(ctx context.Context, namespace, podName, builderID, runnerID string) {
	done := i.startLogTask(ctx, namespace, podName, builderID, runnerID)
	<-done

	i.logMu.Lock()
	if _, ok := i.completed[podName]; ok {
		i.logMu.Unlock()
		return
	}
	i.completed[podName] = struct{}{}
	i.logMu.Unlock()

	pod, err := i.client.CoreV1().Pods(namespace).Get(ctx, podName, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			i.forgetPod(podName)
			return
		}
		slog.Error("get builder pod failed", "err", err, "pod", podName)
		return
	}

	exitCode, message := podExitStatus(pod)
	if exitCode == 0 && pod.Status.Phase == corev1.PodSucceeded {
		slog.Info("builder pod succeed", "pod", podName)
	} else {
		slog.Error("builder pod failed", "pod", podName, "exitCode", exitCode, "message", message)
	}
	if err := i.coordinator.MarkCompleted(ctx, builderID, runnerID, exitCode, message); err != nil {
		slog.Error("update runner failed", "err", err, "builder", builderID, "runner", runnerID)
	}
	if err := i.client.CoreV1().Pods(namespace).Delete(ctx, podName, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		slog.Error("delete completed builder pod failed", "err", err, "pod", podName)
		return
	}
	i.forgetPod(podName)
}

func podExitStatus(pod *corev1.Pod) (int, string) {
	if len(pod.Status.ContainerStatuses) > 0 {
		if terminated := pod.Status.ContainerStatuses[0].State.Terminated; terminated != nil {
			if terminated.ExitCode == 0 {
				return 0, ""
			}
			message := fmt.Sprintf("builder pod exited with code %d", terminated.ExitCode)
			if terminated.Message != "" {
				message += ": " + terminated.Message
			} else if terminated.Reason != "" {
				message += ": " + terminated.Reason
			}
			return int(terminated.ExitCode), message
		}
	}
	if pod.Status.Phase == corev1.PodFailed {
		message := "builder pod failed"
		if pod.Status.Message != "" {
			message += ": " + pod.Status.Message
		}
		return 1, message
	}
	return 0, ""
}

func (i *instance) logStore(ctx context.Context, namespace, podName, builderID, runnerID string) error {
	return i.coordinator.StoreLogs(builderID, runnerID, func(stdout, _ io.Writer) error {
		reader, err := i.client.CoreV1().Pods(namespace).
			GetLogs(podName, &corev1.PodLogOptions{
				Container: builderContainerName,
				Follow:    true,
			}).Stream(ctx)
		if err != nil {
			return fmt.Errorf("get builder pod logs failed: %v", err)
		}
		defer func() {
			if closeErr := reader.Close(); closeErr != nil {
				slog.Error("close builder pod logs failed", "err", closeErr, "pod", podName)
			}
		}()
		if _, err := io.Copy(stdout, reader); err != nil {
			return fmt.Errorf("copy builder pod logs failed: %v", err)
		}
		return nil
	})
}
