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

// AuditFilter holds shared audit query filters.
type AuditFilter struct {
	Username   *string `json:"username" query:"username" example:"sigma"`
	HTTPMethod *string `json:"http_method" query:"http_method" example:"POST"`
	StatusCode *int    `json:"status_code" query:"status_code" example:"201"`
	StartAt    *int64  `json:"start_at" query:"start_at" example:"1700000000000"`
	EndAt      *int64  `json:"end_at" query:"end_at" example:"1700086400000"`
}

// ListAuditRequest is the request for listing global audit records.
type ListAuditRequest struct {
	Pagination
	Sortable
	AuditFilter

	NamespaceID *string `json:"namespace_id" query:"namespace_id" example:"01ARZ3NDEKTSV4RRFFQ69G5FAV"`
}

// ListNamespaceAuditRequest is the request for listing audit records of a namespace.
type ListNamespaceAuditRequest struct {
	Pagination
	Sortable
	AuditFilter

	NamespaceID string `json:"namespace_id" param:"namespace_id" validate:"required"`
}

// AuditItem is one audit record returned by the API.
type AuditItem struct {
	ID          string  `json:"id"`
	UserID      string  `json:"user_id"`
	Username    string  `json:"username"`
	UserRole    string  `json:"user_role"`
	NamespaceID *string `json:"namespace_id,omitempty"`
	Method      string  `json:"method"`
	Path        string  `json:"path"`
	Route       string  `json:"route"`
	Query       string  `json:"query"`
	StatusCode  int     `json:"status_code"`
	ClientIP    string  `json:"client_ip"`
	UserAgent   string  `json:"user_agent"`
	LatencyMs   int64   `json:"latency_ms"`
	CreatedAt   string  `json:"created_at"`
}

// AuditListResponse is the response for listing audit records.
type AuditListResponse struct {
	Total int64       `json:"total"`
	Items []AuditItem `json:"items"`
}
