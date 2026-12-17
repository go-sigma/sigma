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

package utils_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-sigma/sigma/pkg/utils"
)

func TestRedactEnv(t *testing.T) {
	env := []string{
		"PATH=/usr/bin",
		"AUTHORIZATION=sealed-token",
		"SIGNING_PRIVATE_KEY=sealed-key",
		"SCM_TOKEN=sealed-scm-token",
		"SCM_PASSWORD=sealed-password",
		"SCM_SSH_KEY=sealed-ssh-key",
		"OCI_REGISTRY_PASSWORD=sealed-registry-password",
		"SYFT_REGISTRY_AUTH_TOKEN=registry-token",
		"COSIGN_PASSWORD=",
		"SCM_CREDENTIAL_TYPE=token",
		"BROKEN",
	}

	redacted := utils.RedactEnv(env)

	require.Equal(t, []string{
		"PATH=/usr/bin",
		"AUTHORIZATION=***",
		"SIGNING_PRIVATE_KEY=***",
		"SCM_TOKEN=***",
		"SCM_PASSWORD=***",
		"SCM_SSH_KEY=***",
		"OCI_REGISTRY_PASSWORD=***",
		"SYFT_REGISTRY_AUTH_TOKEN=***",
		"COSIGN_PASSWORD=***",
		"SCM_CREDENTIAL_TYPE=token",
		"BROKEN",
	}, redacted)
	require.Equal(t, "AUTHORIZATION=sealed-token", env[1], "the input slice must not be mutated")
	require.Nil(t, utils.RedactEnv(nil))
}
