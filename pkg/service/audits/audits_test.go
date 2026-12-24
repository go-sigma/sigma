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
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/dal/models"
	repoauditmocks "github.com/go-sigma/sigma/pkg/dal/repository/audit/mocks"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestServiceDelegatesAuditQueries(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := repoauditmocks.NewMockAudit(ctrl)
	svc := NewService(service{RepoAudit: repo})
	obj := &models.Audit{ID: ulid.NewString()}
	ns := string(ulid.NewString())
	repo.EXPECT().List(gomock.Any(), api.AuditFilter{}, &ns, api.Pagination{}, api.Sortable{}).Return([]*models.Audit{obj}, int64(1), nil)
	repo.EXPECT().ListAll(gomock.Any(), api.AuditFilter{}, &ns).Return([]*models.Audit{obj}, nil)
	items, total, err := svc.List(t.Context(), api.AuditFilter{}, &ns, api.Pagination{}, api.Sortable{})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, items, 1)
	all, err := svc.ListAll(t.Context(), api.AuditFilter{}, &ns)
	require.NoError(t, err)
	require.Len(t, all, 1)
}
