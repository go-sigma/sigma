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

package cmd

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/config"
)

func TestApplyLogLevelOverride(t *testing.T) {
	previous := logLevel
	t.Cleanup(func() { logLevel = previous })

	cfg := &config.Configuration{Log: config.ConfigurationLog{Level: enums.LogLevelInfo}}

	logLevel = ""
	require.NoError(t, applyLogLevelOverride(cfg))
	require.Equal(t, enums.LogLevelInfo, cfg.Log.Level)

	logLevel = " DEBUG "
	require.NoError(t, applyLogLevelOverride(cfg))
	require.Equal(t, enums.LogLevelDebug, cfg.Log.Level)

	logLevel = "invalid"
	require.Error(t, applyLogLevelOverride(cfg))
	require.Equal(t, enums.LogLevelDebug, cfg.Log.Level)
}
