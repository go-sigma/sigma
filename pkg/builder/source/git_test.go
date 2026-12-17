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

package source

import (
	"bytes"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRedactRepositoryURL(t *testing.T) {
	require.Equal(t, "https://redacted@github.com/tosone/demo.git",
		redactRepositoryURL("https://ghp_secret@github.com/tosone/demo.git"))
	require.Equal(t, "https://redacted:redacted@github.com/tosone/demo.git",
		redactRepositoryURL("https://user:password@github.com/tosone/demo.git"))
	require.Equal(t, "https://github.com/tosone/demo.git",
		redactRepositoryURL("https://github.com/tosone/demo.git"))
	require.Equal(t, "not a url", redactRepositoryURL("not a url"))
}

func TestRedactedCommandHidesRepositoryCredentials(t *testing.T) {
	const token = "ghp_secret"
	repository := "https://" + token + "@github.com/tosone/demo.git"
	cmd := exec.Command("/usr/bin/git", "clone", "--branch", "main", repository, "/code")

	command := redactedCommand(cmd, repository)
	require.NotContains(t, command, token)
	require.Contains(t, command, "https://redacted@github.com/tosone/demo.git")
	require.Contains(t, command, "/code")
}

func TestRedactingWriterHidesSecrets(t *testing.T) {
	const token = "ghp_secret"
	var out bytes.Buffer
	writer := newRedactingWriter(&out, "https://"+token+"@github.com/tosone/demo.git", "https://redacted@github.com/tosone/demo.git", token, redactedSecret)

	_, err := writer.Write([]byte("fatal: unable to access 'https://" + token + "@github.com/tosone/demo.git': " + token))
	require.NoError(t, err)
	require.NotContains(t, out.String(), token)
	require.Contains(t, out.String(), "https://redacted@github.com/tosone/demo.git")
}
