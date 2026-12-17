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

package config

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestParseByteSize(t *testing.T) {
	tests := []struct {
		raw  string
		want int64
	}{
		{raw: "0", want: 0},
		{raw: "4096", want: 4096},
		{raw: "4GiB", want: 4 << 30},
		{raw: "4 GiB", want: 4 << 30},
		{raw: "512MiB", want: 512 << 20},
		{raw: "2GB", want: 2_000_000_000},
	}
	for _, tt := range tests {
		got, err := ParseByteSize(tt.raw)
		require.NoError(t, err, tt.raw)
		require.Equal(t, tt.want, got.Bytes(), tt.raw)
	}

	_, err := ParseByteSize("not-a-size")
	require.Error(t, err)
	_, err = ParseByteSize("")
	require.Error(t, err)
}

func TestConfigurationStorageCapacityUnmarshal(t *testing.T) {
	var cfg Configuration
	err := yaml.Unmarshal([]byte(`
storage:
  capacity: 4GiB
`), &cfg)
	require.NoError(t, err)
	require.Equal(t, int64(4<<30), cfg.Storage.Capacity.Bytes())

	err = yaml.Unmarshal([]byte(`
storage:
  capacity: 4096
`), &cfg)
	require.NoError(t, err)
	require.Equal(t, int64(4096), cfg.Storage.Capacity.Bytes())
}

func TestConfigurationStorageCapacityEnvOverride(t *testing.T) {
	var cfg Configuration
	err := cfg.applyEnvOverrides([]string{"SIGMA_STORAGE_CAPACITY=4GiB"})
	require.NoError(t, err)
	require.Equal(t, int64(4<<30), cfg.Storage.Capacity.Bytes())

	err = cfg.applyEnvOverrides([]string{"SIGMA_STORAGE_CAPACITY=bad"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "SIGMA_STORAGE_CAPACITY (storage.capacity)")
}
