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

package replication

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/dig"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/infra/workq"
	svcreplication "github.com/go-sigma/sigma/pkg/service/replication"
	replicationmocks "github.com/go-sigma/sigma/pkg/service/replication/mocks"
)

func TestInitializeRegistersConsumers(t *testing.T) {
	ctrl := gomock.NewController(t)
	svc := replicationmocks.NewMockReplicationService(ctrl)
	registry := workq.NewHandlerRegistry()
	digCon := dig.New()
	require.NoError(t, digCon.Provide(func() workq.HandlerRegistry { return registry }))
	require.NoError(t, digCon.Provide(func() svcreplication.Service { return svc }))
	require.NoError(t, factory{}.Initialize(digCon))

	handlers := registry.Handlers()
	require.Contains(t, handlers, enums.DaemonReplicationEvent)
	require.Contains(t, handlers, enums.DaemonReplicationTask)

	payload := api.DaemonReplicationEventPayload{Action: enums.ReplicationActionPush, RepositoryID: "repo", Tag: "latest", Digest: "sha256:a"}
	svc.EXPECT().HandleEvent(gomock.Any(), payload).Return(nil)
	require.NoError(t, handlers[enums.DaemonReplicationEvent].Handler(t.Context(), []byte(`{"action":"push","repository_id":"repo","tag":"latest","digest":"sha256:a"}`)))

	svc.EXPECT().ExecuteTask(gomock.Any(), "task-1").Return(nil)
	require.NoError(t, handlers[enums.DaemonReplicationTask].Handler(t.Context(), []byte(`{"task_id":"task-1"}`)))

	require.Error(t, handlers[enums.DaemonReplicationEvent].Handler(t.Context(), []byte(`{`)))
	require.Error(t, handlers[enums.DaemonReplicationTask].Handler(t.Context(), []byte(`{`)))
}
