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

// RegistryEndpointItem is a registry endpoint returned by the admin API.
type RegistryEndpointItem struct {
	ID          string `json:"id" example:"01ARZ3NDEKTSV4RRFFQ69G5FAV"`
	Name        string `json:"name" example:"dockerhub"`
	Endpoint    string `json:"endpoint" example:"https://registry-1.docker.io"`
	Username    string `json:"username,omitempty" example:"robot"`
	HasPassword bool   `json:"has_password" example:"true"`
	HasToken    bool   `json:"has_token" example:"false"`
	TLSVerify   bool   `json:"tls_verify" example:"true"`
	RetryCount  int    `json:"retry_count" example:"3"`
	CreatedAt   string `json:"created_at" example:"2006-01-02 15:04:05"`
	UpdatedAt   string `json:"updated_at" example:"2006-01-02 15:04:05"`
}

// RegistryEndpointListResponse is the response for listing registry endpoints.
type RegistryEndpointListResponse struct {
	Total int64                  `json:"total"`
	Items []RegistryEndpointItem `json:"items"`
}

// RegistryEndpointAvailableItem is the sanitized endpoint entry used when configuring namespace proxy or replication.
type RegistryEndpointAvailableItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Endpoint string `json:"endpoint"`
}

// ListRegistryEndpointRequest is the request for listing registry endpoints.
type ListRegistryEndpointRequest struct {
	Pagination
	Sortable

	Name *string `json:"name" query:"name" example:"docker"`
}

// PostRegistryEndpointRequest is the request for creating a registry endpoint.
type PostRegistryEndpointRequest struct {
	Name       string  `json:"name" validate:"required,min=2,max=64" example:"dockerhub"`
	Endpoint   string  `json:"endpoint" validate:"required,max=512" example:"https://registry-1.docker.io"`
	Username   *string `json:"username,omitempty" validate:"omitempty,max=256"`
	Password   *string `json:"password,omitempty" validate:"omitempty,max=1024"`
	Token      *string `json:"token,omitempty" validate:"omitempty,max=2048"`
	TLSVerify  *bool   `json:"tls_verify,omitempty" example:"true"`
	RetryCount *int    `json:"retry_count,omitempty" validate:"omitempty,gte=0,lte=10" example:"3"`
}

// PostRegistryEndpointResponse is the response returned after creating a registry endpoint.
type PostRegistryEndpointResponse struct {
	ID string `json:"id"`
}

// PutRegistryEndpointRequest is the request for updating a registry endpoint.
type PutRegistryEndpointRequest struct {
	ID string `json:"id" param:"id" validate:"required" swaggerignore:"true"`

	Name       *string `json:"name,omitempty" validate:"omitempty,min=2,max=64"`
	Endpoint   *string `json:"endpoint,omitempty" validate:"omitempty,max=512"`
	Username   *string `json:"username,omitempty" validate:"omitempty,max=256"`
	Password   *string `json:"password,omitempty" validate:"omitempty,max=1024"`
	Token      *string `json:"token,omitempty" validate:"omitempty,max=2048"`
	TLSVerify  *bool   `json:"tls_verify,omitempty"`
	RetryCount *int    `json:"retry_count,omitempty" validate:"omitempty,gte=0,lte=10"`
}

// DeleteRegistryEndpointRequest is the request for deleting a registry endpoint.
type DeleteRegistryEndpointRequest struct {
	ID string `json:"id" param:"id" validate:"required"`
}

// TestRegistryEndpointRequest is the request for testing a registry endpoint connection.
type TestRegistryEndpointRequest struct {
	ID string `json:"id" param:"id" validate:"required"`
}
