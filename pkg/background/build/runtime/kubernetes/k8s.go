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
	"path"
	"reflect"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	restclient "k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"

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

// New returns a new kubernetes runtime.
func (f factory) New(config *config.Configuration, coordinator build.Coordinator) (runtime.Builder, error) {
	i := &instance{
		config:      config,
		coordinator: coordinator,
		logTasks:    make(map[string]chan struct{}),
		completed:   make(map[string]struct{}),
	}

	var err error
	var restConfig *restclient.Config
	if strings.TrimSpace(ptr.To(config.Daemon.Builder.Kubernetes.Kubeconfig)) != "" {
		cfg := clientcmdapi.NewConfig()
		err := yaml.Unmarshal([]byte(ptr.To(config.Daemon.Builder.Kubernetes.Kubeconfig)), &cfg)
		if err != nil {
			return nil, fmt.Errorf("decode kubeconfig failed: %v", err)
		}
		clientConfig := clientcmd.NewDefaultClientConfig(ptr.To(cfg), &clientcmd.ConfigOverrides{})
		restConfig, err = clientConfig.ClientConfig()
		if err != nil {
			return nil, fmt.Errorf("get k8s rest config failed: %v", err)
		}
	} else {
		restConfig, err = restclient.InClusterConfig()
		if err != nil {
			return nil, fmt.Errorf("get k8s client in cluster failed: %v", err)
		}
	}

	i.client, err = kubernetes.NewForConfig(restConfig)
	if err != nil {
		return nil, fmt.Errorf("create kubernetes client failed: %v", err)
	}

	go i.informer(context.Background())

	return i, nil
}

type instance struct {
	config      *config.Configuration
	client      *kubernetes.Clientset
	coordinator build.Coordinator

	logMu     sync.Mutex
	logTasks  map[string]chan struct{}
	completed map[string]struct{}
}

const builderContainerName = "builder"

// Start start a container to build oci image and push to registry
func (i *instance) Start(ctx context.Context, builderConfig runtime.Config) error {
	envs, err := runtime.BuildK8sEnv(builderConfig)
	if err != nil {
		return err
	}
	pod := &corev1.Pod{
		Labels: runtime.BuilderLabels(builderConfig.BuilderID, builderConfig.RunnerID),
		Spec: corev1.PodSpec{
			HostAliases: buildHostAliases(builderConfig.ExtraHosts),
			Containers: []corev1.Container{
				{
					Name:    builderContainerName,
					Image:   i.config.Daemon.Builder.Image,
					Command: runtime.BuilderCommand(),
					Env:     envs,
				},
			},
			RestartPolicy: corev1.RestartPolicyNever,
		},
	}
	podName, err := runtime.GenContainerName(pod)
	if err != nil {
		return fmt.Errorf("generate pod name failed: %v", err)
	}
	pod.Name = podName
	_, err = i.client.CoreV1().Pods(i.config.Daemon.Builder.Kubernetes.Namespace).Create(ctx, pod, metav1.CreateOptions{})
	if err != nil {
		return fmt.Errorf("create pod failed: %v", err)
	}
	err = i.coordinator.MarkBuilding(ctx, builderConfig.BuilderID, builderConfig.RunnerID)
	if err != nil {
		if deleteErr := i.client.CoreV1().Pods(i.config.Daemon.Builder.Kubernetes.Namespace).Delete(ctx, podName, metav1.DeleteOptions{}); deleteErr != nil && !apierrors.IsNotFound(deleteErr) {
			slog.Error("delete builder pod after mark building failed", "err", deleteErr, "pod", podName)
		}
		return fmt.Errorf("update runner status failed: %v", err)
	}
	return nil
}

func (i *instance) podLabelSelector(builderID, runnerID string) string {
	return fmt.Sprintf("%s=%s,%s=%s,%s=%s",
		runtime.LabelManagedBy, consts.AppName,
		runtime.LabelBuilderID, builderID,
		runtime.LabelRunnerID, runnerID)
}

func (i *instance) findPod(ctx context.Context, builderID, runnerID string) (*corev1.Pod, error) {
	pods, err := i.client.CoreV1().Pods(i.config.Daemon.Builder.Kubernetes.Namespace).
		List(ctx, metav1.ListOptions{LabelSelector: i.podLabelSelector(builderID, runnerID)})
	if err != nil {
		return nil, err
	}
	if len(pods.Items) == 0 {
		return nil, fmt.Errorf("no such pod for builder %s runner %s", builderID, runnerID)
	}
	return &pods.Items[0], nil
}

// Stop stop the container
func (i *instance) Stop(ctx context.Context, builderID, runnerID string) error {
	var err error
	defer func() {
		if e := i.coordinator.MarkStopped(ctx, builderID, runnerID, err, isExpectedStopError); e != nil {
			slog.Error("update runner status failed", "err", e)
		}
	}()

	pod, err := i.findPod(ctx, builderID, runnerID)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "no such pod") {
			slog.Info("builder pod is not exist", "builder", builderID, "runner", runnerID)
			err = nil
			return nil
		}
		return fmt.Errorf("find pod failed: %v", err)
	}
	err = i.client.CoreV1().Pods(i.config.Daemon.Builder.Kubernetes.Namespace).
		Delete(ctx, pod.Name, metav1.DeleteOptions{})
	if apierrors.IsNotFound(err) {
		slog.Info("builder pod is not exist", "pod", pod.Name)
		err = nil
		return nil
	}
	if err != nil {
		slog.Error("delete builder pod failed", "err", err, "pod", pod.Name)
		return fmt.Errorf("delete pod failed: %v", err)
	}
	return nil
}

func isExpectedStopError(err error) bool {
	return apierrors.IsNotFound(err)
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
	pod, err := i.findPod(ctx, builderID, runnerID)
	if err != nil {
		return fmt.Errorf("find pod failed: %v", err)
	}
	reader, err := i.client.CoreV1().Pods(i.config.Daemon.Builder.Kubernetes.Namespace).
		GetLogs(pod.Name, &corev1.PodLogOptions{
			Container: builderContainerName,
			Follow:    true,
		}).Stream(ctx)
	if err != nil {
		return err
	}
	_, err = io.Copy(writer, reader)
	if err != nil {
		return err
	}
	return nil
}

// buildHostAliases 将 ["hostname:ip"] 格式的 ExtraHosts 转换为 Kubernetes HostAlias
func buildHostAliases(extraHosts []string) []corev1.HostAlias {
	if len(extraHosts) == 0 {
		return nil
	}
	var aliases []corev1.HostAlias
	for _, host := range extraHosts {
		parts := strings.SplitN(host, ":", 2)
		if len(parts) != 2 {
			continue
		}
		aliases = append(aliases, corev1.HostAlias{
			IP:        parts[1],
			Hostnames: []string{parts[0]},
		})
	}
	return aliases
}
