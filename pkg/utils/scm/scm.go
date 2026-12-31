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

// Package scm contains helpers shared by the Git hosting provider integrations.
package scm

import (
	"strings"

	"github.com/google/go-github/v74/github"
)

// DefaultGithubBaseURL is the base URL of the hosted GitHub service.
const DefaultGithubBaseURL = "https://github.com"

// NormalizeBaseURL trims whitespace and trailing slashes from a provider base URL.
func NormalizeBaseURL(baseURL string) string {
	return strings.TrimRight(strings.TrimSpace(baseURL), "/")
}

// NewGitHubClient points the client at the GitHub Enterprise API when baseURL is not
// the hosted github.com endpoint. The client is returned unchanged for the default host.
func NewGitHubClient(client *github.Client, baseURL string) (*github.Client, error) {
	baseURL = NormalizeBaseURL(baseURL)
	if baseURL == "" || baseURL == DefaultGithubBaseURL {
		return client, nil
	}
	return client.WithEnterpriseURLs(baseURL, baseURL)
}

// GitHubOAuthURLs returns the OAuth authorize and token endpoints for baseURL.
func GitHubOAuthURLs(baseURL string) (authorizeURL, tokenURL string) {
	baseURL = NormalizeBaseURL(baseURL)
	if baseURL == "" {
		baseURL = DefaultGithubBaseURL
	}
	return baseURL + "/login/oauth/authorize", baseURL + "/login/oauth/access_token"
}
