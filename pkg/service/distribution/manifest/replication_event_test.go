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

package manifest

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	workqmocks "github.com/go-sigma/sigma/pkg/infra/workq/mocks"
	"github.com/go-sigma/sigma/pkg/utils"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

func TestProduceReplicationEvent(t *testing.T) {
	ctrl := gomock.NewController(t)
	producer := workqmocks.NewMockProducer(ctrl)
	svc := &service{Producer: producer}
	repo := &models.Repository{ID: ulid.NewString()}
	ctx := utils.WithReplicationOrigin(t.Context(), "sigma.local")

	// Nil producer and empty inputs are no-ops.
	(&service{}).produceReplicationEvent(ctx, enums.ReplicationActionPush, repo, "latest", "sha256:a")
	svc.produceReplicationEvent(ctx, enums.ReplicationActionPush, nil, "latest", "sha256:a")
	svc.produceReplicationEvent(ctx, enums.ReplicationActionPush, repo, "", "sha256:a")

	payload := api.DaemonReplicationEventPayload{
		Action:       enums.ReplicationActionDelete,
		RepositoryID: string(repo.ID),
		Tag:          "latest",
		Digest:       "sha256:a",
		OriginHost:   "sigma.local",
	}
	producer.EXPECT().Produce(gomock.Any(), enums.DaemonReplicationEvent, payload).Return(nil)
	svc.produceReplicationEvent(ctx, enums.ReplicationActionDelete, repo, "latest", "sha256:a")

	producer.EXPECT().Produce(gomock.Any(), enums.DaemonReplicationEvent, gomock.Any()).Return(errors.New("queue down"))
	svc.produceReplicationEvent(ctx, enums.ReplicationActionPush, repo, "latest", "sha256:a")
}
