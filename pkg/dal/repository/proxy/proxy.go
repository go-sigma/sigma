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

package proxy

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

//go:generate go tool mockgen -destination=mocks/proxy_mocks.go -package=mocks github.com/go-sigma/sigma/pkg/dal/repository/proxy Proxy

// Proxy defines proxy upstream repository operations.
type Proxy interface {
	List(ctx context.Context, name *string, pagination api.Pagination, sort api.Sortable) ([]*models.ProxyUpstream, int64, error)
	ListEnabled(ctx context.Context) ([]*models.ProxyUpstream, error)
	Get(ctx context.Context, id string) (*models.ProxyUpstream, error)
	GetByName(ctx context.Context, name string) (*models.ProxyUpstream, error)
	Create(ctx context.Context, upstream *models.ProxyUpstream) error
	UpdateByID(ctx context.Context, id string, updates map[string]any) error
	DeleteByID(ctx context.Context, id string) error
	CountNamespaceReferences(ctx context.Context, upstreamID string) (int64, error)
	ListNamespaceUpstreams(ctx context.Context, namespaceID string) ([]*models.NamespaceProxyUpstream, error)
	ListNamespaceUpstreamsByNamespaceIDs(ctx context.Context, namespaceIDs []string) (map[string][]*models.NamespaceProxyUpstream, error)
	DeleteNamespaceUpstreams(ctx context.Context, namespaceID string) error
	CreateNamespaceUpstreams(ctx context.Context, items []*models.NamespaceProxyUpstream) error
}

type proxyRepository struct {
	tx *query.Query
}

// NewProxy creates a new proxy upstream repository with the optional query transaction.
func NewProxy(txs ...*query.Query) Proxy {
	tx := query.Q
	if len(txs) > 0 {
		tx = txs[0]
	}
	return &proxyRepository{tx: tx}
}

// List lists proxy upstreams with pagination and sorting.
func (s *proxyRepository) List(ctx context.Context, name *string, pagination api.Pagination, sort api.Sortable) ([]*models.ProxyUpstream, int64, error) {
	pagination = utils.NormalizePagination(pagination)
	q := s.tx.ProxyUpstream.WithContext(ctx)
	if name != nil && *name != "" {
		q = q.Where(s.tx.ProxyUpstream.Name.Like("%" + *name + "%"))
	}
	field, ok := s.tx.ProxyUpstream.GetFieldByName(ptr.To(sort.Sort))
	if ok {
		switch ptr.To(sort.Method) {
		case enums.SortMethodDesc:
			q = q.Order(field.Desc())
		case enums.SortMethodAsc:
			q = q.Order(field)
		default:
			q = q.Order(s.tx.ProxyUpstream.CreatedAt.Desc())
		}
	} else {
		q = q.Order(s.tx.ProxyUpstream.CreatedAt.Desc())
	}
	return q.FindByPage(ptr.To(pagination.Limit)*(ptr.To(pagination.Page)-1), ptr.To(pagination.Limit))
}

// ListEnabled lists all enabled proxy upstreams.
func (s *proxyRepository) ListEnabled(ctx context.Context) ([]*models.ProxyUpstream, error) {
	return s.tx.ProxyUpstream.WithContext(ctx).Where(s.tx.ProxyUpstream.Enabled.Is(true)).Order(s.tx.ProxyUpstream.Name).Find()
}

// Get gets a proxy upstream by ID.
func (s *proxyRepository) Get(ctx context.Context, id string) (*models.ProxyUpstream, error) {
	return s.tx.ProxyUpstream.WithContext(ctx).Where(s.tx.ProxyUpstream.ID.Eq(ulid.ID(id))).First()
}

// GetByName gets a proxy upstream by name.
func (s *proxyRepository) GetByName(ctx context.Context, name string) (*models.ProxyUpstream, error) {
	return s.tx.ProxyUpstream.WithContext(ctx).Where(s.tx.ProxyUpstream.Name.Eq(name)).First()
}

// Create creates a proxy upstream.
func (s *proxyRepository) Create(ctx context.Context, upstream *models.ProxyUpstream) error {
	return s.tx.ProxyUpstream.WithContext(ctx).Create(upstream)
}

// UpdateByID updates a proxy upstream.
func (s *proxyRepository) UpdateByID(ctx context.Context, id string, updates map[string]any) error {
	if len(updates) == 0 {
		return nil
	}
	matched, err := s.tx.ProxyUpstream.WithContext(ctx).Where(s.tx.ProxyUpstream.ID.Eq(ulid.ID(id))).Updates(updates)
	if err != nil {
		return err
	}
	if matched.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// DeleteByID deletes a proxy upstream.
func (s *proxyRepository) DeleteByID(ctx context.Context, id string) error {
	matched, err := s.tx.ProxyUpstream.WithContext(ctx).Where(s.tx.ProxyUpstream.ID.Eq(ulid.ID(id))).Delete()
	if err != nil {
		return err
	}
	if matched.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// CountNamespaceReferences counts namespaces that reference the upstream.
func (s *proxyRepository) CountNamespaceReferences(ctx context.Context, upstreamID string) (int64, error) {
	return s.tx.NamespaceProxyUpstream.WithContext(ctx).
		Where(s.tx.NamespaceProxyUpstream.UpstreamID.Eq(ulid.ID(upstreamID))).
		Count()
}

// ListNamespaceUpstreams lists proxy routes of a namespace.
func (s *proxyRepository) ListNamespaceUpstreams(ctx context.Context, namespaceID string) ([]*models.NamespaceProxyUpstream, error) {
	return s.tx.NamespaceProxyUpstream.WithContext(ctx).
		Where(s.tx.NamespaceProxyUpstream.NamespaceID.Eq(ulid.ID(namespaceID))).
		Order(s.tx.NamespaceProxyUpstream.Prefix).
		Find()
}

// ListNamespaceUpstreamsByNamespaceIDs lists proxy routes grouped by namespace ID.
func (s *proxyRepository) ListNamespaceUpstreamsByNamespaceIDs(ctx context.Context, namespaceIDs []string) (map[string][]*models.NamespaceProxyUpstream, error) {
	result := make(map[string][]*models.NamespaceProxyUpstream, len(namespaceIDs))
	if len(namespaceIDs) == 0 {
		return result, nil
	}
	items, err := s.tx.NamespaceProxyUpstream.WithContext(ctx).
		Where(s.tx.NamespaceProxyUpstream.NamespaceID.In(ulid.Values(namespaceIDs)...)).
		Order(s.tx.NamespaceProxyUpstream.Prefix).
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

// DeleteNamespaceUpstreams removes all proxy routes of a namespace.
func (s *proxyRepository) DeleteNamespaceUpstreams(ctx context.Context, namespaceID string) error {
	_, err := s.tx.NamespaceProxyUpstream.WithContext(ctx).
		Where(s.tx.NamespaceProxyUpstream.NamespaceID.Eq(ulid.ID(namespaceID))).
		Delete()
	return err
}

// CreateNamespaceUpstreams creates proxy routes for a namespace.
func (s *proxyRepository) CreateNamespaceUpstreams(ctx context.Context, items []*models.NamespaceProxyUpstream) error {
	if len(items) == 0 {
		return nil
	}
	return s.tx.NamespaceProxyUpstream.WithContext(ctx).Create(items...)
}
