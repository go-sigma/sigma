// Copyright 2024 sigma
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

package runtime

import (
	"testing"

	"github.com/stretchr/testify/require"

	buildlogger "github.com/go-sigma/sigma/pkg/background/build/logger"
	"github.com/go-sigma/sigma/pkg/config"
)

func TestGenContainerName(t *testing.T) {
	type createConfig struct {
		Image  string
		Env    []string
		Labels map[string]string
	}
	cfg := createConfig{
		Image:  "sigma-builder:latest",
		Env:    []string{"RUNNER_ID=runner-1"},
		Labels: BuilderLabels("builder-1", "runner-1"),
	}

	name1, err := GenContainerName(cfg)
	require.NoError(t, err)
	require.Regexp(t, `^sigma-builder-[a-z0-9]{10}-[a-z0-9]{5}$`, name1)

	name2, err := GenContainerName(cfg)
	require.NoError(t, err)
	require.Regexp(t, `^sigma-builder-[a-z0-9]{10}-[a-z0-9]{5}$`, name2)
	// The hash prefix is derived from the create config; only the 5-char suffix changes.
	require.Equal(t, name1[:len(name1)-ContainerNameSuffixLength], name2[:len(name2)-ContainerNameSuffixLength])

	other, err := GenContainerName(createConfig{
		Image:  "sigma-builder:latest",
		Env:    []string{"RUNNER_ID=runner-2"},
		Labels: BuilderLabels("builder-1", "runner-2"),
	})
	require.NoError(t, err)
	require.NotEqual(t, name1[:len(name1)-ContainerNameSuffixLength], other[:len(other)-ContainerNameSuffixLength])

	_, err = GenContainerName(make(chan int))
	require.ErrorContains(t, err, "marshal container create config failed")
}

func TestBuilderLabels(t *testing.T) {
	labels := BuilderLabels("builder-1", "runner-1")
	require.Equal(t, map[string]string{
		LabelManagedBy: "sigma",
		LabelBuilderID: "builder-1",
		LabelRunnerID:  "runner-1",
	}, labels)

	builderID, runnerID, ok := BuilderLabelsFrom(labels)
	require.True(t, ok)
	require.Equal(t, "builder-1", builderID)
	require.Equal(t, "runner-1", runnerID)
}

func TestBuilderLabelsFromInvalid(t *testing.T) {
	tests := []struct {
		name   string
		labels map[string]string
	}{
		{name: "nil labels", labels: nil},
		{name: "missing managed-by", labels: map[string]string{LabelBuilderID: "b", LabelRunnerID: "r"}},
		{name: "wrong managed-by", labels: map[string]string{LabelManagedBy: "other", LabelBuilderID: "b", LabelRunnerID: "r"}},
		{name: "missing builder id", labels: map[string]string{LabelManagedBy: "sigma", LabelRunnerID: "r"}},
		{name: "missing runner id", labels: map[string]string{LabelManagedBy: "sigma", LabelBuilderID: "b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builderID, runnerID, ok := BuilderLabelsFrom(tt.labels)
			require.False(t, ok)
			require.Empty(t, builderID)
			require.Empty(t, runnerID)
		})
	}
}

func TestBuilderCommand(t *testing.T) {
	require.Equal(t, []string{"sigma", "builder"}, BuilderCommand())
}

func TestInitializeLogStoreDisabled(t *testing.T) {
	previous := buildlogger.LogStoreDriver
	buildlogger.LogStoreDriver = nil
	t.Cleanup(func() { buildlogger.LogStoreDriver = previous })

	require.NoError(t, InitializeLogStore(&config.Configuration{}))
	require.Nil(t, buildlogger.LogStoreDriver)
}

func TestInitializeDisabled(t *testing.T) {
	previous := Driver
	Driver = nil
	t.Cleanup(func() { Driver = previous })

	require.NoError(t, Initialize(&config.Configuration{}))
	require.Nil(t, Driver)
}

func TestInitializeUnknownDriver(t *testing.T) {
	previous := Driver
	Driver = nil
	t.Cleanup(func() { Driver = previous })

	cfg := &config.Configuration{}
	cfg.Daemon.Builder.Enabled = true
	cfg.Daemon.Builder.Type = "unknown"
	err := Initialize(cfg)
	require.ErrorContains(t, err, "builder driver unknown not registered")
	require.Nil(t, Driver)
}
