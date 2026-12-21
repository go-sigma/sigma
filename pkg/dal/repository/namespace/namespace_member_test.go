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

package namespace_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	reponamespace "github.com/go-sigma/sigma/pkg/dal/repository/namespace"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestNamespaceMemberRepository(t *testing.T) {
	testkit.InitRepository(t)

	ctx := t.Context()
	repoNamespace := reponamespace.NewNamespace()
	repoMember := reponamespace.NewNamespaceMember()
	userObj := &models.User{ID: ulid.NewString(), Username: "member-user"}
	otherUserObj := &models.User{ID: ulid.NewString(), Username: "other-user"}
	namespaceObj := &models.Namespace{ID: ulid.NewString(), Name: "member-ns"}
	otherNamespaceObj := &models.Namespace{ID: ulid.NewString(), Name: "other-ns"}
	require.NoError(t, query.Q.User.WithContext(ctx).Create(userObj))
	require.NoError(t, query.Q.User.WithContext(ctx).Create(otherUserObj))
	require.NoError(t, repoNamespace.Create(ctx, namespaceObj))
	require.NoError(t, repoNamespace.Create(ctx, otherNamespaceObj))

	member, err := repoMember.AddNamespaceMember(ctx, string(userObj.ID), *namespaceObj, enums.NamespaceRoleReader)
	require.NoError(t, err)
	otherMember, err := repoMember.AddNamespaceMember(ctx, string(userObj.ID), *otherNamespaceObj, enums.NamespaceRoleReader)
	require.NoError(t, err)
	_, err = repoMember.AddNamespaceMember(ctx, string(otherUserObj.ID), *namespaceObj, enums.NamespaceRoleManager)
	require.NoError(t, err)

	got, err := repoMember.GetNamespaceMember(ctx, string(namespaceObj.ID), string(userObj.ID))
	require.NoError(t, err)
	require.Equal(t, member.ID, got.ID)
	require.Equal(t, enums.NamespaceRoleReader, got.Role)

	memberships, err := repoMember.GetNamespacesMember(ctx, []string{string(namespaceObj.ID), string(otherNamespaceObj.ID)}, string(userObj.ID))
	require.NoError(t, err)
	require.Len(t, memberships, 2)

	count, err := repoMember.CountNamespaceMember(ctx, string(userObj.ID), string(namespaceObj.ID))
	require.NoError(t, err)
	require.Equal(t, int64(1), count)

	nameFilter := "member"
	members, total, err := repoMember.ListNamespaceMembers(ctx, string(namespaceObj.ID), &nameFilter, testPagination(), testSort("created_at"))
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, members, 1)
	require.Equal(t, userObj.ID, members[0].UserID)
	require.Equal(t, userObj.Username, members[0].User.Username)

	require.NoError(t, repoMember.UpdateNamespaceMember(ctx, string(userObj.ID), *namespaceObj, enums.NamespaceRoleManager))
	got, err = repoMember.GetNamespaceMember(ctx, string(namespaceObj.ID), string(userObj.ID))
	require.NoError(t, err)
	require.Equal(t, enums.NamespaceRoleManager, got.Role)

	require.NoError(t, repoMember.DeleteNamespaceMember(ctx, string(userObj.ID), *namespaceObj))
	_, err = repoMember.GetNamespaceMember(ctx, string(namespaceObj.ID), string(userObj.ID))
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	got, err = repoMember.GetNamespaceMember(ctx, string(otherNamespaceObj.ID), string(userObj.ID))
	require.NoError(t, err)
	require.Equal(t, otherMember.ID, got.ID)
}
