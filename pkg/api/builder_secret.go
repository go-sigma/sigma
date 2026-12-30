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

package api

// PostBuilderSecretRequest exchanges a one-time builder token for the runtime secrets of a runner.
type PostBuilderSecretRequest struct {
	RunnerID string `json:"runner_id" validate:"required" example:"01ARZ3NDEKTSV4RRFFQ69G5FAV"`
	Token    string `json:"token" validate:"required"`
}

// BuilderSecretResponse contains the secrets delivered to a builder runner.
type BuilderSecretResponse struct {
	Authorization       string   `json:"authorization"`
	SigningPrivateKey   string   `json:"signing_private_key"`
	ScmSshKey           *string  `json:"scm_ssh_key,omitempty"`
	ScmToken            *string  `json:"scm_token,omitempty"`
	ScmPassword         *string  `json:"scm_password,omitempty"`
	OciRegistryPassword []string `json:"oci_registry_password,omitempty"`
}
