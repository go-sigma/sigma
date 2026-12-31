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

package scm

import (
	"testing"

	"github.com/google/go-github/v74/github"
	"github.com/stretchr/testify/require"
)

func TestGitHubOAuthURLs(t *testing.T) {
	authorizeURL, tokenURL := GitHubOAuthURLs("https://github.example.com/")
	require.Equal(t, "https://github.example.com/login/oauth/authorize", authorizeURL)
	require.Equal(t, "https://github.example.com/login/oauth/access_token", tokenURL)

	authorizeURL, tokenURL = GitHubOAuthURLs("")
	require.Equal(t, "https://github.com/login/oauth/authorize", authorizeURL)
	require.Equal(t, "https://github.com/login/oauth/access_token", tokenURL)
}

func TestNewGitHubClient(t *testing.T) {
	client, err := NewGitHubClient(github.NewClient(nil), "https://github.com/")
	require.NoError(t, err)
	require.Equal(t, "https://api.github.com/", client.BaseURL.String())

	client, err = NewGitHubClient(github.NewClient(nil), "https://github.example.com/")
	require.NoError(t, err)
	require.Equal(t, "https://github.example.com/api/v3/", client.BaseURL.String())
}
