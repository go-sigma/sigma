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

package endpoint

import (
	"context"

	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	"github.com/go-sigma/sigma/pkg/utils"
	"github.com/go-sigma/sigma/pkg/utils/ptr"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

//go:generate go tool mockgen -destination=mocks/endpoint_mocks.go -package=mocks github.com/go-sigma/sigma/pkg/dal/repository/endpoint Endpoint

// Endpoint defines registry endpoint repository operations.
type Endpoint interface {
	List(ctx context.Context, name *string, pagination api.Pagination, sort api.Sortable) ([]*models.RegistryEndpoint, int64, error)
	ListAll(ctx context.Context) ([]*models.RegistryEndpoint, error)
	Get(ctx context.Context, id string) (*models.RegistryEndpoint, error)
	GetByName(ctx context.Context, name string) (*models.RegistryEndpoint, error)
	Create(ctx context.Context, endpoint *models.RegistryEndpoint) error
	UpdateByID(ctx context.Context, id string, updates map[string]any) error
	DeleteByID(ctx context.Context, id string) error
	CountNamespaceReferences(ctx context.Context, endpointID string) (int64, error)
	CountReplicationReferences(ctx context.Context, endpointID string) (int64, error)
	ListNamespaceEndpoints(ctx context.Context, namespaceID string) ([]*models.NamespaceRegistryEndpoint, error)
	ListNamespaceEndpointsByNamespaceIDs(ctx context.Context, namespaceIDs []string) (map[string][]*models.NamespaceRegistryEndpoint, error)
	DeleteNamespaceEndpoints(ctx context.Context, namespaceID string) error
	CreateNamespaceEndpoints(ctx context.Context, items []*models.NamespaceRegistryEndpoint) error
}

type endpointRepository struct {
	tx *query.Query
}

// NewEndpoint creates a new registry endpoint repository with the optional query transaction.
func NewEndpoint(txs ...*query.Query) Endpoint {
	tx := query.Q
	if len(txs) > 0 {
		tx = txs[0]
	}
	return &endpointRepository{tx: tx}
}

// List lists registry endpoints with pagination and sorting.
func (s *endpointRepository) List(ctx context.Context, name *string, pagination api.Pagination, sort api.Sortable) ([]*models.RegistryEndpoint, int64, error) {
	pagination = utils.NormalizePagination(pagination)
	q := s.tx.RegistryEndpoint.WithContext(ctx)
	if name != nil && *name != "" {
		q = q.Where(s.tx.RegistryEndpoint.Name.Like("%" + *name + "%"))
	}
	field, ok := s.tx.RegistryEndpoint.GetFieldByName(ptr.To(sort.Sort))
	if ok {
		switch ptr.To(sort.Method) {
		case enums.SortMethodDesc:
			q = q.Order(field.Desc())
		case enums.SortMethodAsc:
			q = q.Order(field)
		default:
			q = q.Order(s.tx.RegistryEndpoint.CreatedAt.Desc())
		}
	} else {
		q = q.Order(s.tx.RegistryEndpoint.CreatedAt.Desc())
	}
	return q.FindByPage(ptr.To(pagination.Limit)*(ptr.To(pagination.Page)-1), ptr.To(pagination.Limit))
}

// ListAll lists all registry endpoints ordered by name.
func (s *endpointRepository) ListAll(ctx context.Context) ([]*models.RegistryEndpoint, error) {
	return s.tx.RegistryEndpoint.WithContext(ctx).Order(s.tx.RegistryEndpoint.Name).Find()
}

// Get gets a registry endpoint by ID.
func (s *endpointRepository) Get(ctx context.Context, id string) (*models.RegistryEndpoint, error) {
	return s.tx.RegistryEndpoint.WithContext(ctx).Where(s.tx.RegistryEndpoint.ID.Eq(ulid.ID(id))).First()
}

// GetByName gets a registry endpoint by name.
func (s *endpointRepository) GetByName(ctx context.Context, name string) (*models.RegistryEndpoint, error) {
	return s.tx.RegistryEndpoint.WithContext(ctx).Where(s.tx.RegistryEndpoint.Name.Eq(name)).First()
}

// Create creates a registry endpoint.
func (s *endpointRepository) Create(ctx context.Context, endpoint *models.RegistryEndpoint) error {
	return s.tx.RegistryEndpoint.WithContext(ctx).Create(endpoint)
}

// UpdateByID updates a registry endpoint.
func (s *endpointRepository) UpdateByID(ctx context.Context, id string, updates map[string]any) error {
	if len(updates) == 0 {
		return nil
	}
	matched, err := s.tx.RegistryEndpoint.WithContext(ctx).Where(s.tx.RegistryEndpoint.ID.Eq(ulid.ID(id))).Updates(updates)
	if err != nil {
		return err
	}
	if matched.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// DeleteByID deletes a registry endpoint.
func (s *endpointRepository) DeleteByID(ctx context.Context, id string) error {
	matched, err := s.tx.RegistryEndpoint.WithContext(ctx).Where(s.tx.RegistryEndpoint.ID.Eq(ulid.ID(id))).Delete()
	if err != nil {
		return err
	}
	if matched.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// CountNamespaceReferences counts namespaces that reference the endpoint.
func (s *endpointRepository) CountNamespaceReferences(ctx context.Context, endpointID string) (int64, error) {
	return s.tx.NamespaceRegistryEndpoint.WithContext(ctx).
		Where(s.tx.NamespaceRegistryEndpoint.EndpointID.Eq(ulid.ID(endpointID))).
		Count()
}

// CountReplicationReferences counts replication rules that reference the endpoint.
func (s *endpointRepository) CountReplicationReferences(ctx context.Context, endpointID string) (int64, error) {
	id := ulid.ID(endpointID)
	destCount, err := s.tx.ReplicationRule.WithContext(ctx).
		Where(s.tx.ReplicationRule.DestEndpointID.Eq(id)).
		Count()
	if err != nil {
		return 0, err
	}
	sourceCount, err := s.tx.ReplicationRule.WithContext(ctx).
		Where(s.tx.ReplicationRule.SourceEndpointID.Eq(id)).
		Count()
	if err != nil {
		return 0, err
	}
	return destCount + sourceCount, nil
}

// ListNamespaceEndpoints lists proxy routes of a namespace.
func (s *endpointRepository) ListNamespaceEndpoints(ctx context.Context, namespaceID string) ([]*models.NamespaceRegistryEndpoint, error) {
	return s.tx.NamespaceRegistryEndpoint.WithContext(ctx).
		Where(s.tx.NamespaceRegistryEndpoint.NamespaceID.Eq(ulid.ID(namespaceID))).
		Order(s.tx.NamespaceRegistryEndpoint.Prefix).
		Find()
}

// ListNamespaceEndpointsByNamespaceIDs lists proxy routes grouped by namespace ID.
func (s *endpointRepository) ListNamespaceEndpointsByNamespaceIDs(ctx context.Context, namespaceIDs []string) (map[string][]*models.NamespaceRegistryEndpoint, error) {
	result := make(map[string][]*models.NamespaceRegistryEndpoint, len(namespaceIDs))
	if len(namespaceIDs) == 0 {
		return result, nil
	}
	items, err := s.tx.NamespaceRegistryEndpoint.WithContext(ctx).
		Where(s.tx.NamespaceRegistryEndpoint.NamespaceID.In(ulid.Values(namespaceIDs)...)).
		Order(s.tx.NamespaceRegistryEndpoint.Prefix).
		Find()
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		key := string(item.NamespaceID)
		result[key] = append(result[key], item)
	}
	return result, nil
}

// DeleteNamespaceEndpoints removes all proxy routes of a namespace.
func (s *endpointRepository) DeleteNamespaceEndpoints(ctx context.Context, namespaceID string) error {
	_, err := s.tx.NamespaceRegistryEndpoint.WithContext(ctx).
		Where(s.tx.NamespaceRegistryEndpoint.NamespaceID.Eq(ulid.ID(namespaceID))).
		Delete()
	return err
}

// CreateNamespaceEndpoints creates proxy routes for a namespace.
func (s *endpointRepository) CreateNamespaceEndpoints(ctx context.Context, items []*models.NamespaceRegistryEndpoint) error {
	if len(items) == 0 {
		return nil
	}
	return s.tx.NamespaceRegistryEndpoint.WithContext(ctx).Create(items...)
}
