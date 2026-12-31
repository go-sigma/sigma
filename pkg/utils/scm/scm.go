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

	"github.com/google/go-github/v94/github"
)

// DefaultGithubBaseURL is the base URL of the hosted GitHub service.
const DefaultGithubBaseURL = "https://github.com"

// NormalizeBaseURL trims whitespace and trailing slashes from a provider base URL.
func NormalizeBaseURL(baseURL string) string {
	return strings.TrimRight(strings.TrimSpace(baseURL), "/")
}

// NewGitHubClient builds a GitHub API client with the provided options, pointing it at the
// GitHub Enterprise API when baseURL is not the hosted github.com endpoint.
func NewGitHubClient(baseURL string, opts ...github.ClientOptionsFunc) (*github.Client, error) {
	baseURL = NormalizeBaseURL(baseURL)
	if baseURL != "" && baseURL != DefaultGithubBaseURL {
		opts = append(opts, github.WithEnterpriseURLs(baseURL, baseURL))
	}
	return github.NewClient(opts...)
}

// GitHubOAuthURLs returns the OAuth authorize and token endpoints for baseURL.
func GitHubOAuthURLs(baseURL string) (authorizeURL, tokenURL string) {
	baseURL = NormalizeBaseURL(baseURL)
	if baseURL == "" {
		baseURL = DefaultGithubBaseURL
	}
	return baseURL + "/login/oauth/authorize", baseURL + "/login/oauth/access_token"
}
