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
	"context"
	"encoding/json/v2"
	"fmt"
	"path"
	"reflect"
	"time"

	"go.uber.org/dig"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/background/daemon"
	"github.com/go-sigma/sigma/pkg/infra/workq"
	svcreplication "github.com/go-sigma/sigma/pkg/service/replication"
	"github.com/go-sigma/sigma/pkg/utils"
)

func init() {
	utils.PanicIf(daemon.Daemons.Register(path.Base(reflect.TypeFor[factory]().PkgPath()), &factory{}))
}

type factory struct{}

type params struct {
	dig.In

	HandlerRegistry    workq.HandlerRegistry
	ReplicationService svcreplication.Service
}

// Initialize registers replication event and task consumers.
func (f factory) Initialize(digCon *dig.Container) error {
	var p params
	if err := digCon.Invoke(func(deps params) { p = deps }); err != nil {
		return err
	}
	if err := p.HandlerRegistry.Register(enums.DaemonReplicationEvent, workq.Consumer{
		Handler: func(ctx context.Context, data []byte) error {
			var payload api.DaemonReplicationEventPayload
			if err := json.Unmarshal(data, &payload); err != nil {
				return fmt.Errorf("unmarshal replication event failed: %w", err)
			}
			return p.ReplicationService.HandleEvent(ctx, payload)
		},
		Concurrency: 10,
		Timeout:     time.Minute * 10,
	}); err != nil {
		return err
	}
	return p.HandlerRegistry.Register(enums.DaemonReplicationTask, workq.Consumer{
		Handler: func(ctx context.Context, data []byte) error {
			var payload api.DaemonReplicationTaskPayload
			if err := json.Unmarshal(data, &payload); err != nil {
				return fmt.Errorf("unmarshal replication task failed: %w", err)
			}
			return p.ReplicationService.ExecuteTask(ctx, payload.TaskID)
		},
		Concurrency: 5,
		Timeout:     time.Minute * 30,
	})
}
