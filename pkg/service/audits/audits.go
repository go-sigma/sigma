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

package audits

import (
	"context"

	"go.uber.org/dig"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/dal/models"
	repoaudit "github.com/go-sigma/sigma/pkg/dal/repository/audit"
)

//go:generate go tool mockgen -mock_names Service=MockAuditService -destination=mocks/audit_mocks.go -package=mocks github.com/go-sigma/sigma/pkg/service/audits Service

// Service provides audit log queries.
type Service interface {
	List(ctx context.Context, filter api.AuditFilter, namespaceID *string, pagination api.Pagination, sort api.Sortable) ([]*models.Audit, int64, error)
	ListAll(ctx context.Context, filter api.AuditFilter, namespaceID *string) ([]*models.Audit, error)
}

type service struct {
	dig.In

	RepoAudit repoaudit.Audit
}

func NewService(params service) Service {
	return &params
}

func (s *service) List(ctx context.Context, filter api.AuditFilter, namespaceID *string, pagination api.Pagination, sort api.Sortable) ([]*models.Audit, int64, error) {
	return s.RepoAudit.List(ctx, filter, namespaceID, pagination, sort)
}

func (s *service) ListAll(ctx context.Context, filter api.AuditFilter, namespaceID *string) ([]*models.Audit, error) {
	return s.RepoAudit.ListAll(ctx, filter, namespaceID)
}
