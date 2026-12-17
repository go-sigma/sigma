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

package cosign

import (
	"os/exec"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRedactedCommandHidesRegistryToken(t *testing.T) {
	const token = "temporary-registry-token"
	cmd := exec.Command("cosign", "sign", "--key", "/tmp/key", "--registry-token", token, "registry/image:tag")

	command := redactedCommand(cmd, token)
	require.NotContains(t, command, token)
	require.Contains(t, command, "--registry-token ***")
	require.Contains(t, command, "registry/image:tag")
}

func TestRedactedCommandKeepsOtherArguments(t *testing.T) {
	cmd := exec.Command("cosign", "sign", "--registry-token", "token", "registry/image:tag")
	require.Equal(t, "cosign sign --registry-token token registry/image:tag", redactedCommand(cmd, ""))
}
