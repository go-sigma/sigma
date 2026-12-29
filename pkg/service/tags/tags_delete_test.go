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

package tags

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	reponamespace "github.com/go-sigma/sigma/pkg/dal/repository/namespace"
	reporegistry "github.com/go-sigma/sigma/pkg/dal/repository/registry"
	workqmocks "github.com/go-sigma/sigma/pkg/infra/workq/mocks"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	"github.com/go-sigma/sigma/pkg/storage/mocks"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestDeleteTagPublishesReplicationEvent(t *testing.T) {
	testkit.InitRepository(t)
	ctx := t.Context()
	ctrl := gomock.NewController(t)
	producer := workqmocks.NewMockProducer(ctrl)
	svc := &service{
		RepoNs:       reponamespace.NewNamespace(),
		RepoRegistry: reporegistry.NewRepository(),
		RepoTag:      reporegistry.NewTag(),
		Storage:      mocks.NewMockStorageDriver(ctrl),
		Producer:     producer,
	}
	ns := &models.Namespace{ID: ulid.NewString(), Name: "mirror", Visibility: enums.VisibilityPrivate}
	require.NoError(t, svc.RepoNs.Create(ctx, ns))
	repo := &models.Repository{ID: ulid.NewString(), NamespaceID: ns.ID, Name: "mirror/app"}
	require.NoError(t, svc.RepoRegistry.Create(ctx, repo))
	artifact := &models.Artifact{ID: ulid.NewString(), NamespaceID: ns.ID, RepositoryID: repo.ID, Digest: "sha256:a", ContentType: "application/vnd.oci.image.manifest.v1+json"}
	require.NoError(t, reporegistry.NewArtifact().Create(ctx, artifact))
	tag := &models.Tag{ID: ulid.NewString(), RepositoryID: repo.ID, ArtifactID: artifact.ID, Name: "latest"}
	require.NoError(t, svc.RepoTag.Create(ctx, tag))

	eventCtx := utils.WithReplicationOrigin(ctx, "sigma.local")
	producer.EXPECT().Produce(gomock.Any(), enums.DaemonReplicationEvent, api.DaemonReplicationEventPayload{
		Action:       enums.ReplicationActionDelete,
		RepositoryID: string(repo.ID),
		Tag:          "latest",
		Digest:       artifact.Digest,
		OriginHost:   "sigma.local",
	}).Return(nil)
	require.NoError(t, svc.DeleteTag(eventCtx, string(ns.ID), string(repo.ID), string(tag.ID)))
	_, err := svc.RepoTag.GetByID(ctx, string(tag.ID))
	require.Error(t, err)

	require.Error(t, svc.DeleteTag(ctx, string(ulid.NewString()), string(repo.ID), string(tag.ID)))
	require.Error(t, svc.DeleteTag(ctx, string(ns.ID), string(ulid.NewString()), string(tag.ID)))
	require.Error(t, svc.DeleteTag(ctx, string(ns.ID), string(repo.ID), string(ulid.NewString())))
}

func TestDeleteTagRejectsTagFromAnotherRepository(t *testing.T) {
	require.NotNil(t, testkit.InitRepository(t))
	ctx := t.Context()
	svc := &service{
		RepoNs:       reponamespace.NewNamespace(),
		RepoRegistry: reporegistry.NewRepository(),
		RepoTag:      reporegistry.NewTag(),
	}
	ns := &models.Namespace{ID: ulid.NewString(), Name: "mirror", Visibility: enums.VisibilityPrivate}
	require.NoError(t, svc.RepoNs.Create(ctx, ns))
	ownRepo := &models.Repository{ID: ulid.NewString(), NamespaceID: ns.ID, Name: "mirror/own"}
	require.NoError(t, svc.RepoRegistry.Create(ctx, ownRepo))
	victimRepo := &models.Repository{ID: ulid.NewString(), NamespaceID: ns.ID, Name: "mirror/victim"}
	require.NoError(t, svc.RepoRegistry.Create(ctx, victimRepo))
	victimTag := &models.Tag{ID: ulid.NewString(), RepositoryID: victimRepo.ID, Name: "latest"}
	require.NoError(t, svc.RepoTag.Create(ctx, victimTag))

	err := svc.DeleteTag(ctx, string(ns.ID), string(ownRepo.ID), string(victimTag.ID))
	require.Error(t, err)
	code, ok := errcode.AsType[errcode.ErrCode](err)
	require.True(t, ok)
	require.Equal(t, errcode.HTTPErrCodeNotFound.Code, code.Code)

	_, err = svc.RepoTag.GetByID(ctx, string(victimTag.ID))
	require.NoError(t, err)
}
