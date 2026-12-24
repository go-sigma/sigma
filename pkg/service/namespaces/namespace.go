// Copyright 2023 sigma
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

package namespaces

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"go.uber.org/dig"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	repoendpoint "github.com/go-sigma/sigma/pkg/dal/repository/endpoint"
	reponamespace "github.com/go-sigma/sigma/pkg/dal/repository/namespace"
	"github.com/go-sigma/sigma/pkg/infra/workq"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	svcendpoint "github.com/go-sigma/sigma/pkg/service/endpoint"
	"github.com/go-sigma/sigma/pkg/utils"
	"github.com/go-sigma/sigma/pkg/utils/ptr"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

//go:generate go tool mockgen -mock_names Service=MockNamespaceService -destination=mocks/namespace_mocks.go -package=mocks github.com/go-sigma/sigma/pkg/service/namespaces Service

// Service encapsulates namespace-related business logic.
type Service interface {
	// CreateNamespace creates a namespace (includes: create namespace + add admin member + produce webhook).
	CreateNamespace(ctx context.Context, userID string, req api.PostNamespaceRequest) (*models.Namespace, error)
	// ListNamespaces lists namespaces with auth filtering.
	ListNamespaces(ctx context.Context, userID string, name *string, pagination api.Pagination, sort api.Sortable) ([]*models.Namespace, int64, error)
	// GetNamespace gets a namespace by ID, also returns repository count and tag count.
	GetNamespace(ctx context.Context, id string) (*models.Namespace, int64, int64, error)
	// UpdateNamespace updates a namespace (includes: update + produce webhook).
	UpdateNamespace(ctx context.Context, userID string, id string, req api.UpdateNamespaceRequest) error
	// DeleteNamespace deletes a namespace (includes: delete + produce webhook).
	DeleteNamespace(ctx context.Context, userID string, id string) error
	// HotNamespaces returns hot namespaces for the user.
	HotNamespaces(ctx context.Context, userID string) ([]*models.Namespace, error)

	// --- Namespace Member ---

	// ListNamespaceMembers lists members of a namespace.
	ListNamespaceMembers(ctx context.Context, namespaceID string, name *string, pagination api.Pagination, sort api.Sortable) ([]*models.NamespaceMember, int64, error)
	// AddNamespaceMember adds a member to a namespace (includes: check existing role + check quota + add member + reload policy).
	AddNamespaceMember(ctx context.Context, userID string, namespaceID string, targetUserID string, role enums.NamespaceRole) (*models.NamespaceMember, error)
	// UpdateNamespaceMember updates a member's role (includes: check existing role + update + reload policy).
	UpdateNamespaceMember(ctx context.Context, userID string, namespaceID string, targetUserID string, role enums.NamespaceRole) error
	// DeleteNamespaceMember removes a member from a namespace (includes: delete + reload policy).
	DeleteNamespaceMember(ctx context.Context, userID string, namespaceID string, targetUserID string) error
	// GetNamespaceMember gets a single namespace member.
	GetNamespaceMember(ctx context.Context, namespaceID string, userID string) (*models.NamespaceMember, error)
}

type service struct {
	dig.In

	RepoNs       reponamespace.Namespace
	RepoNsMember reponamespace.NamespaceMember
	RepoEndpoint repoendpoint.Endpoint
	EndpointSvc  svcendpoint.Service

	Producer workq.Producer
}

func NewService(params service) Service {
	return &params
}

func (s *service) buildProxyRoutes(ctx context.Context, requests []api.NamespaceRegistryEndpoint) ([]*models.NamespaceRegistryEndpoint, error) {
	if len(requests) == 0 {
		return nil, errcode.HTTPErrCodeBadRequest.Detail("at least one registry endpoint is required when proxy is enabled")
	}
	if s.EndpointSvc == nil {
		return nil, errcode.HTTPErrCodeInternalError.Detail("proxy service is not available")
	}
	seen := make(map[string]struct{}, len(requests))
	routes := make([]*models.NamespaceRegistryEndpoint, 0, len(requests))
	for _, item := range requests {
		endpointID := strings.TrimSpace(item.EndpointID)
		if endpointID == "" {
			return nil, errcode.HTTPErrCodeBadRequest.Detail("registry endpoint_id is required")
		}
		prefix := strings.Trim(strings.TrimSpace(item.Prefix), "/")
		if len(prefix) > 256 || strings.Contains(prefix, "..") || strings.Contains(prefix, "//") {
			return nil, errcode.HTTPErrCodeBadRequest.Detail("invalid proxy route prefix")
		}
		if _, ok := seen[prefix]; ok {
			return nil, errcode.HTTPErrCodeConflict.Detail(fmt.Sprintf("duplicate proxy route prefix %q", prefix))
		}
		seen[prefix] = struct{}{}
		if err := s.EndpointSvc.ValidateEndpoint(ctx, endpointID); err != nil {
			return nil, err
		}
		routes = append(routes, &models.NamespaceRegistryEndpoint{
			ID:         ulid.NewString(),
			EndpointID: ulid.ID(endpointID),
			Prefix:     prefix,
		})
	}
	return routes, nil
}

func (s *service) attachNamespaceProxies(ctx context.Context, namespaces ...*models.Namespace) error {
	if s.RepoEndpoint == nil || len(namespaces) == 0 {
		return nil
	}
	ids := make([]string, 0, len(namespaces))
	for _, namespaceObj := range namespaces {
		if namespaceObj != nil {
			ids = append(ids, string(namespaceObj.ID))
		}
	}
	routes, err := s.RepoEndpoint.ListNamespaceEndpointsByNamespaceIDs(ctx, ids)
	if err != nil {
		return err
	}
	for _, namespaceObj := range namespaces {
		if namespaceObj != nil {
			namespaceObj.ProxyEndpoints = routes[string(namespaceObj.ID)]
		}
	}
	return nil
}

func (s *service) CreateNamespace(ctx context.Context, userID string, req api.PostNamespaceRequest) (*models.Namespace, error) {
	_, err := s.RepoNs.GetByName(ctx, req.Name)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		slog.Error("get namespace by name failed", "err", err)
		return nil, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get namespace by name failed: %v", err))
	}
	if err == nil {
		return nil, errcode.HTTPErrCodeConflict.Detail("Namespace already exists")
	}
	var avatar *string
	if req.Avatar != nil && *req.Avatar != "" {
		avatar = req.Avatar
	}
	namespaceObj := &models.Namespace{
		ID:          ulid.NewString(),
		Name:        req.Name,
		Description: req.Description,
		Avatar:      avatar,
	}
	if req.Visibility != nil {
		namespaceObj.Visibility = ptr.To(req.Visibility)
	}
	if ptr.To(req.SizeLimit) > 0 {
		namespaceObj.SizeLimit = ptr.To(req.SizeLimit)
	}
	if ptr.To(req.RepositoryLimit) > 0 {
		namespaceObj.RepositoryLimit = ptr.To(req.RepositoryLimit)
	}
	if ptr.To(req.TagLimit) > 0 {
		namespaceObj.TagLimit = ptr.To(req.TagLimit)
	}
	var proxyRoutes []*models.NamespaceRegistryEndpoint
	if ptr.To(req.ProxyEnabled) {
		proxyRoutes, err = s.buildProxyRoutes(ctx, req.RegistryEndpoints)
		if err != nil {
			return nil, err
		}
		namespaceObj.ProxyEnabled = true
		namespaceObj.ProxyEndpoints = proxyRoutes
	}
	err = query.Q.Transaction(func(tx *query.Query) error {
		nsRepo := reponamespace.NewNamespace(tx)
		err = nsRepo.Create(ctx, namespaceObj)
		if err != nil {
			slog.Error("create namespace failed", "err", err)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Create namespace failed: %v", err))
		}
		if len(proxyRoutes) > 0 {
			for _, route := range proxyRoutes {
				route.NamespaceID = namespaceObj.ID
			}
			if err = repoendpoint.NewEndpoint(tx).CreateNamespaceEndpoints(ctx, proxyRoutes); err != nil {
				slog.Error("create namespace proxy routes failed", "err", err)
				return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Create namespace proxy routes failed: %v", err))
			}
		}
		nmRepo := reponamespace.NewNamespaceMember(tx)
		_, err = nmRepo.AddNamespaceMember(ctx, userID, ptr.To(namespaceObj), enums.NamespaceRoleAdmin)
		if err != nil {
			slog.Error("add namespace member failed", "err", err)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Add namespace member failed: %v", err))
		}
		err = s.Producer.Produce(ctx, enums.DaemonWebhook, api.DaemonWebhookPayload{
			NamespaceID:  ulid.StringPtr(&namespaceObj.ID),
			Action:       enums.WebhookActionCreate,
			ResourceType: enums.WebhookResourceTypeNamespace,
			Payload:      utils.MustMarshal(namespaceObj),
		})
		if err != nil {
			slog.Error("webhook event produce failed", "err", err)
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Webhook event produce failed: %v", err))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.seedNamespaceCache(ctx, namespaceObj)
	return namespaceObj, nil
}

func (s *service) ListNamespaces(ctx context.Context, userID string, name *string, pagination api.Pagination, sort api.Sortable) ([]*models.Namespace, int64, error) {
	pagination = utils.NormalizePagination(pagination)
	namespaces, total, err := s.RepoNs.ListNamespaceWithAuth(ctx, userID, name, pagination, sort)
	if err != nil {
		return nil, 0, err
	}
	if err = s.attachNamespaceProxies(ctx, namespaces...); err != nil {
		return nil, 0, err
	}
	return namespaces, total, nil
}

func (s *service) GetNamespace(ctx context.Context, id string) (*models.Namespace, int64, int64, error) {
	namespaceObj, err := s.RepoNs.Get(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, 0, 0, errcode.HTTPErrCodeNotFound.Detail(err.Error())
		}
		return nil, 0, 0, errcode.HTTPErrCodeInternalError.Detail(err.Error())
	}

	if err = s.attachNamespaceProxies(ctx, namespaceObj); err != nil {
		return nil, 0, 0, err
	}
	return namespaceObj, namespaceObj.RepositoryCount, namespaceObj.TagCount, nil
}

func (s *service) UpdateNamespace(ctx context.Context, userID string, id string, req api.UpdateNamespaceRequest) error {
	namespaceObj, err := s.RepoNs.Get(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errcode.HTTPErrCodeNotFound.Detail(err.Error())
		}
		return errcode.HTTPErrCodeInternalError.Detail(err.Error())
	}

	if req.SizeLimit != nil && sizeLimitDecreased(namespaceObj.SizeLimit, ptr.To(req.SizeLimit)) {
		return errcode.HTTPErrCodeBadRequest.Detail("size_limit can only be increased; 0 means unlimited")
	}

	updates := make(map[string]any, 5)
	if req.SizeLimit != nil {
		updates[query.Namespace.SizeLimit.ColumnName().String()] = ptr.To(req.SizeLimit)
	}
	if req.RepositoryLimit != nil {
		updates[query.Namespace.RepositoryLimit.ColumnName().String()] = ptr.To(req.RepositoryLimit)
	}
	if req.TagLimit != nil {
		updates[query.Namespace.TagLimit.ColumnName().String()] = ptr.To(req.TagLimit)
	}
	if req.Description != nil {
		updates[query.Namespace.Description.ColumnName().String()] = ptr.To(req.Description)
	}
	if req.Avatar != nil {
		if *req.Avatar == "" {
			updates[query.Namespace.Avatar.ColumnName().String()] = nil
		} else {
			updates[query.Namespace.Avatar.ColumnName().String()] = *req.Avatar
		}
	}
	if req.Visibility != nil {
		updates[query.Namespace.Visibility.ColumnName().String()] = ptr.To(req.Visibility)
	}
	if req.Overview != nil {
		updates[query.Namespace.Overview.ColumnName().String()] = []byte(ptr.To(req.Overview))
	}
	var proxyRoutes []*models.NamespaceRegistryEndpoint
	proxyConfigChanged := false
	if req.ProxyEnabled != nil || req.RegistryEndpoints != nil {
		proxyConfigChanged = true
		enabled := namespaceObj.ProxyEnabled
		if req.ProxyEnabled != nil {
			enabled = *req.ProxyEnabled
		}
		if enabled {
			if req.RegistryEndpoints != nil {
				proxyRoutes, err = s.buildProxyRoutes(ctx, req.RegistryEndpoints)
				if err != nil {
					return err
				}
			} else {
				if s.RepoEndpoint == nil {
					return errcode.HTTPErrCodeBadRequest.Detail("at least one registry endpoint is required when proxy is enabled")
				}
				existing, listErr := s.RepoEndpoint.ListNamespaceEndpoints(ctx, string(namespaceObj.ID))
				if listErr != nil {
					return errcode.HTTPErrCodeInternalError.Detail(listErr.Error())
				}
				if len(existing) == 0 {
					return errcode.HTTPErrCodeBadRequest.Detail("at least one registry endpoint is required when proxy is enabled")
				}
				proxyRoutes = existing
			}
		}
		updates[query.Namespace.ProxyEnabled.ColumnName().String()] = enabled
	}

	if len(updates) == 0 {
		return nil
	}

	err = query.Q.Transaction(func(tx *query.Query) error {
		nsRepo := reponamespace.NewNamespace(tx)
		err = nsRepo.UpdateByID(ctx, string(namespaceObj.ID), updates)
		if err != nil {
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Update namespace failed: %v", err))
		}
		if proxyConfigChanged {
			proxyRepo := repoendpoint.NewEndpoint(tx)
			if err = proxyRepo.DeleteNamespaceEndpoints(ctx, string(namespaceObj.ID)); err != nil {
				return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Delete namespace proxy routes failed: %v", err))
			}
			for _, route := range proxyRoutes {
				route.NamespaceID = namespaceObj.ID
				route.ID = ulid.NewString()
			}
			if err = proxyRepo.CreateNamespaceEndpoints(ctx, proxyRoutes); err != nil {
				return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Create namespace proxy routes failed: %v", err))
			}
		}
		err = s.Producer.Produce(ctx, enums.DaemonWebhook, api.DaemonWebhookPayload{
			NamespaceID:  ulid.StringPtr(&namespaceObj.ID),
			Action:       enums.WebhookActionUpdate,
			ResourceType: enums.WebhookResourceTypeNamespace,
			Payload:      utils.MustMarshal(req),
		})
		if err != nil {
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Webhook event produce failed: %v", err))
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.invalidateNamespaceCache(ctx, namespaceObj)
	return nil
}

// sizeLimitDecreased reports whether changing the size limit from oldLimit to
// nextLimit reduces the allowed capacity. A zero limit means unlimited, so
// unlimited -> finite is a decrease and finite -> unlimited is an increase.
func sizeLimitDecreased(oldLimit, nextLimit int64) bool {
	if oldLimit == nextLimit {
		return false
	}
	if oldLimit == 0 {
		return nextLimit != 0
	}
	if nextLimit == 0 {
		return false
	}
	return nextLimit < oldLimit
}

func (s *service) DeleteNamespace(ctx context.Context, userID string, id string) error {
	namespaceObj, err := s.RepoNs.Get(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errcode.HTTPErrCodeNotFound.Detail(fmt.Sprintf("Namespace(%s) not found", id))
		}
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get namespace(%s) failed", id))
	}

	err = query.Q.Transaction(func(tx *query.Query) error {
		nsRepo := reponamespace.NewNamespace(tx)
		err = nsRepo.DeleteByID(ctx, id)
		if err != nil {
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Namespace(%s) delete failed: %v", id, err))
		}
		err = s.Producer.Produce(ctx, enums.DaemonWebhook, api.DaemonWebhookPayload{
			NamespaceID:  ulid.StringPtr(&namespaceObj.ID),
			Action:       enums.WebhookActionDelete,
			ResourceType: enums.WebhookResourceTypeNamespace,
			Payload:      utils.MustMarshal(namespaceObj),
		})
		if err != nil {
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Webhook event produce failed: %v", err))
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.invalidateNamespaceCache(ctx, namespaceObj)
	return nil
}

func (s *service) HotNamespaces(ctx context.Context, userID string) ([]*models.Namespace, error) {
	return []*models.Namespace{}, nil
}

func (s *service) ListNamespaceMembers(ctx context.Context, namespaceID string, name *string, pagination api.Pagination, sort api.Sortable) ([]*models.NamespaceMember, int64, error) {
	return s.RepoNsMember.ListNamespaceMembers(ctx, namespaceID, name, pagination, sort)
}

func (s *service) AddNamespaceMember(ctx context.Context, userID string, namespaceID string, targetUserID string, role enums.NamespaceRole) (*models.NamespaceMember, error) {
	namespaceObj, err := s.RepoNs.Get(ctx, namespaceID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.HTTPErrCodeNotFound.Detail(err.Error())
		}
		return nil, errcode.HTTPErrCodeInternalError.Detail(err.Error())
	}

	_, err = s.RepoNsMember.GetNamespaceMember(ctx, namespaceID, targetUserID)
	if err == nil {
		return nil, errcode.HTTPErrCodeConflict.Detail("User already have role in namespace")
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get namespace member failed: %v", err))
	}

	roleCount, err := s.RepoNsMember.CountNamespaceMember(ctx, targetUserID, namespaceID)
	if err != nil {
		return nil, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Count namespace role failed: %v", err))
	}
	if roleCount >= consts.MaxNamespaceMember {
		return nil, errcode.HTTPErrCodeBadRequest.Detail("Max namespace role quota exceeds")
	}

	var namespaceMemberObj *models.NamespaceMember
	err = query.Q.Transaction(func(tx *query.Query) error {
		nmRepo := reponamespace.NewNamespaceMember(tx)
		namespaceMemberObj, err = nmRepo.AddNamespaceMember(ctx, targetUserID, ptr.To(namespaceObj), role)
		if err != nil {
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Add namespace role for user failed: %v", err))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return namespaceMemberObj, nil
}

func (s *service) UpdateNamespaceMember(ctx context.Context, userID string, namespaceID string, targetUserID string, role enums.NamespaceRole) error {
	namespaceObj, err := s.RepoNs.Get(ctx, namespaceID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errcode.HTTPErrCodeNotFound.Detail(fmt.Sprintf("Namespace not found: %v", err))
		}
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Find namespace failed: %v", err))
	}

	existingMember, err := s.RepoNsMember.GetNamespaceMember(ctx, namespaceID, targetUserID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errcode.HTTPErrCodeNotFound.Detail("User not have role in namespace")
		}
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get namespace member failed: %v", err))
	}

	if role == existingMember.Role {
		return nil
	}

	err = query.Q.Transaction(func(tx *query.Query) error {
		nmRepo := reponamespace.NewNamespaceMember(tx)
		err = nmRepo.UpdateNamespaceMember(ctx, targetUserID, ptr.To(namespaceObj), role)
		if err != nil {
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Update namespace role for user failed: %v", err))
		}
		return nil
	})
	if err != nil {
		return err
	}
	return nil
}

func (s *service) DeleteNamespaceMember(ctx context.Context, userID string, namespaceID string, targetUserID string) error {
	namespaceObj, err := s.RepoNs.Get(ctx, namespaceID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errcode.HTTPErrCodeNotFound.Detail(fmt.Sprintf("Namespace not found: %v", err))
		}
		return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Find namespace failed: %v", err))
	}

	err = query.Q.Transaction(func(tx *query.Query) error {
		nmRepo := reponamespace.NewNamespaceMember(tx)
		err = nmRepo.DeleteNamespaceMember(ctx, targetUserID, ptr.To(namespaceObj))
		if err != nil {
			return errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Delete namespace role for user failed: %v", err))
		}
		return nil
	})
	if err != nil {
		return err
	}
	return nil
}

func (s *service) GetNamespaceMember(ctx context.Context, namespaceID string, userID string) (*models.NamespaceMember, error) {
	member, err := s.RepoNsMember.GetNamespaceMember(ctx, namespaceID, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.HTTPErrCodeNotFound.Detail(fmt.Sprintf("Get namespace role from db not found: %v", err))
		}
		return nil, errcode.HTTPErrCodeInternalError.Detail(fmt.Sprintf("Get namespace role from db failed: %v", err))
	}
	return member, nil
}

func (s *service) seedNamespaceCache(ctx context.Context, namespaceObj *models.Namespace) {
	seeder, ok := s.RepoNs.(reponamespace.NamespaceCacheSeeder)
	if !ok {
		return
	}
	if err := seeder.SeedNamespace(ctx, namespaceObj); err != nil {
		slog.Warn("seed namespace cache failed", "err", err, "namespace_id", namespaceObj.ID)
	}
}

func (s *service) invalidateNamespaceCache(ctx context.Context, namespaceObj *models.Namespace) {
	invalidator, ok := s.RepoNs.(reponamespace.NamespaceCacheInvalidator)
	if !ok {
		return
	}
	if err := invalidator.InvalidateNamespace(ctx, namespaceObj); err != nil {
		slog.Warn("invalidate namespace cache failed", "err", err, "namespace_id", namespaceObj.ID)
	}
}
