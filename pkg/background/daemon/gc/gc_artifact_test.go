// Copyright 2024 sigma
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

package gc

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	reporegistrymocks "github.com/go-sigma/sigma/pkg/dal/repository/registry/mocks"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/uuid"
)

func TestDeleteArtifactsInRepositorySkipsRecentlyPulledCandidate(t *testing.T) {
	testkit.InitRepository(t)
	ctx := t.Context()
	before := time.Now().UnixMilli()

	namespaceObj := &models.Namespace{ID: uuid.NewV7String(), Name: "gc-artifact-stale"}
	repositoryObj := &models.Repository{
		ID:          uuid.NewV7String(),
		NamespaceID: namespaceObj.ID,
		Name:        "gc-artifact-stale/image",
	}
	artifactObj := &models.Artifact{
		ID:           uuid.NewV7String(),
		NamespaceID:  namespaceObj.ID,
		RepositoryID: repositoryObj.ID,
		Digest:       "sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd",
		UpdatedAt:    before - 1,
		LastPull:     before + 1,
	}
	require.NoError(t, query.Q.Namespace.WithContext(ctx).Create(namespaceObj))
	require.NoError(t, query.Q.Repository.WithContext(ctx).Create(repositoryObj))
	require.NoError(t, query.Q.Artifact.WithContext(ctx).Create(artifactObj))

	repoArtifact := reporegistrymocks.NewMockArtifact(gomock.NewController(t))
	repoArtifact.EXPECT().
		FindDeletableWithCursor(ctx, repositoryObj.ID, before, "", int64(100)).
		Return([]*models.Artifact{artifactObj}, nil)

	gc := &gcArtifact{
		config: &config.Configuration{
			Daemon: config.ConfigurationDaemon{
				GC: config.ConfigurationDaemonGc{
					BatchSize: 100,
				},
			},
		},
		runnerObj: &models.DaemonGcArtifactRunner{ID: uuid.NewV7String()},
	}
	require.NoError(t, gc.deleteArtifactsInRepository(ctx, nil, repoArtifact, repositoryObj, before))

	_, err := query.Q.Artifact.WithContext(ctx).Where(query.Artifact.ID.Eq(artifactObj.ID)).First()
	require.NoError(t, err)
	require.Zero(t, gc.successCount)
	require.Zero(t, gc.failedCount)
}

func TestDeleteArtifactsInRepositorySkipsNewlyTaggedCandidate(t *testing.T) {
	testkit.InitRepository(t)
	ctx := t.Context()
	before := time.Now().UnixMilli()

	namespaceObj := &models.Namespace{ID: uuid.NewV7String(), Name: "gc-artifact-tagged"}
	repositoryObj := &models.Repository{
		ID:          uuid.NewV7String(),
		NamespaceID: namespaceObj.ID,
		Name:        "gc-artifact-tagged/image",
	}
	artifactObj := &models.Artifact{
		ID:           uuid.NewV7String(),
		NamespaceID:  namespaceObj.ID,
		RepositoryID: repositoryObj.ID,
		Digest:       "sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee",
		UpdatedAt:    before - 1,
	}
	require.NoError(t, query.Q.Namespace.WithContext(ctx).Create(namespaceObj))
	require.NoError(t, query.Q.Repository.WithContext(ctx).Create(repositoryObj))
	require.NoError(t, query.Q.Artifact.WithContext(ctx).Create(artifactObj))
	require.NoError(t, query.Q.Tag.WithContext(ctx).Create(&models.Tag{
		ID:           uuid.NewV7String(),
		RepositoryID: repositoryObj.ID,
		ArtifactID:   artifactObj.ID,
		Name:         "newly-pushed",
	}))

	repoArtifact := reporegistrymocks.NewMockArtifact(gomock.NewController(t))
	repoArtifact.EXPECT().
		FindDeletableWithCursor(ctx, repositoryObj.ID, before, "", int64(100)).
		Return([]*models.Artifact{artifactObj}, nil)

	gc := &gcArtifact{
		config: &config.Configuration{
			Daemon: config.ConfigurationDaemon{
				GC: config.ConfigurationDaemonGc{
					BatchSize: 100,
				},
			},
		},
		runnerObj: &models.DaemonGcArtifactRunner{ID: uuid.NewV7String()},
	}
	require.NoError(t, gc.deleteArtifactsInRepository(ctx, nil, repoArtifact, repositoryObj, before))

	_, err := query.Q.Artifact.WithContext(ctx).Where(query.Artifact.ID.Eq(artifactObj.ID)).First()
	require.NoError(t, err)
	require.Zero(t, gc.successCount)
	require.Zero(t, gc.failedCount)
}
