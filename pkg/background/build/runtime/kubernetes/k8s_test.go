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

package kubernetes

import (
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/validation"
)

func TestGenPodName(t *testing.T) {
	name := genPodName("01a283bf-5d57-7bcf-9579-0cd5d0a0948e", "01a283bf-c2a9-78bb-b79d-286fcdf277da")
	require.Equal(t, "sigma-builder-01a283bf-5d57-7bcf-9579-0cd5d0a0948e-01a283bf-c2a9-78bb-b79d-286fcdf277da", name)
	require.Empty(t, validation.IsDNS1123Subdomain(name))
}

func TestPodExitStatus(t *testing.T) {
	tests := []struct {
		name        string
		pod         *corev1.Pod
		wantCode    int
		wantMessage string
	}{
		{
			name: "succeeded",
			pod: &corev1.Pod{
				Status: corev1.PodStatus{
					Phase: corev1.PodSucceeded,
					ContainerStatuses: []corev1.ContainerStatus{{
						State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 0}},
					}},
				},
			},
			wantCode: 0,
		},
		{
			name: "failed with exit code",
			pod: &corev1.Pod{
				Status: corev1.PodStatus{
					Phase: corev1.PodFailed,
					ContainerStatuses: []corev1.ContainerStatus{{
						State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 137, Reason: "OOMKilled"}},
					}},
				},
			},
			wantCode:    137,
			wantMessage: "builder pod exited with code 137: OOMKilled",
		},
		{
			name:        "failed without container status",
			pod:         &corev1.Pod{Status: corev1.PodStatus{Phase: corev1.PodFailed, Message: "boom"}},
			wantCode:    1,
			wantMessage: "builder pod failed: boom",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, message := podExitStatus(tt.pod)
			require.Equal(t, tt.wantCode, code)
			require.Equal(t, tt.wantMessage, message)
		})
	}
}
