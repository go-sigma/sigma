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

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	reporegistrymocks "github.com/go-sigma/sigma/pkg/dal/repository/registry/mocks"
	"github.com/go-sigma/sigma/pkg/testkit"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestDeleteTagsInRepositorySkipsStaleCandidate(t *testing.T) {
	tests := []struct {
		name      string
		ruleType  enums.RetentionRuleType
		amount    int64
		updatedAt int64
	}{
		{
			name:      "retained by age",
			ruleType:  enums.RetentionRuleTypeDay,
			amount:    1,
			updatedAt: time.Now().UnixMilli(),
		},
		{
			name:      "retained by quantity",
			ruleType:  enums.RetentionRuleTypeQuantity,
			amount:    1,
			updatedAt: time.Now().Add(-48 * time.Hour).UnixMilli(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testkit.InitRepository(t)
			ctx := t.Context()

			namespaceObj := &models.Namespace{ID: ulid.NewString(), Name: string("gc-tag-stale-" + ulid.NewString())}
			repositoryObj := &models.Repository{
				ID:          ulid.NewString(),
				NamespaceID: namespaceObj.ID,
				Name:        namespaceObj.Name + "/image",
			}
			artifactObj := &models.Artifact{
				ID:           ulid.NewString(),
				NamespaceID:  namespaceObj.ID,
				RepositoryID: repositoryObj.ID,
				Digest:       string("sha256:tag-stale-" + ulid.NewString()),
			}
			tagObj := &models.Tag{
				ID:           ulid.NewString(),
				RepositoryID: repositoryObj.ID,
				ArtifactID:   artifactObj.ID,
				Name:         "latest",
				UpdatedAt:    tt.updatedAt,
			}
			require.NoError(t, query.Q.Namespace.WithContext(ctx).Create(namespaceObj))
			require.NoError(t, query.Q.Repository.WithContext(ctx).Create(repositoryObj))
			require.NoError(t, query.Q.Artifact.WithContext(ctx).Create(artifactObj))
			require.NoError(t, query.Q.Tag.WithContext(ctx).Create(tagObj))

			repoTag := reporegistrymocks.NewMockTag(gomock.NewController(t))
			switch tt.ruleType {
			case enums.RetentionRuleTypeDay:
				repoTag.EXPECT().
					FindWithDayCursor(ctx, string(repositoryObj.ID), int(tt.amount), 100, "").
					Return([]*models.Tag{tagObj}, nil)
			case enums.RetentionRuleTypeQuantity:
				repoTag.EXPECT().
					FindWithQuantityCursor(ctx, string(repositoryObj.ID), int(tt.amount), 100, "").
					Return([]*models.Tag{tagObj}, nil)
			}

			gc := &gcTag{
				config: &config.Configuration{
					Daemon: config.ConfigurationDaemon{
						GC: config.ConfigurationDaemonGc{
							BatchSize:   100,
							WorkerCount: 1,
						},
					},
				},
				runnerObj: &models.DaemonGcTagRunner{
					ID: ulid.NewString(),
					Rule: models.DaemonGcTagRule{
						RetentionRuleType:   tt.ruleType,
						RetentionRuleAmount: tt.amount,
					},
				},
			}
			require.NoError(t, gc.deleteTagsInRepository(
				ctx,
				nil,
				repoTag,
				string(namespaceObj.ID),
				string(repositoryObj.ID),
				nil,
			))

			_, err := query.Q.Tag.WithContext(ctx).Where(query.Tag.ID.Eq(tagObj.ID)).First()
			require.NoError(t, err)
			require.Zero(t, gc.successCount)
			require.Zero(t, gc.failedCount)
		})
	}
}
