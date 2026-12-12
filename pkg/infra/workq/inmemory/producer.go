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

package inmemory

import (
	"context"
	"fmt"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/infra/workq"
	"github.com/go-sigma/sigma/pkg/utils"
)

func init() {
	utils.PanicIf(workq.RegisterProducer(enums.WorkQueueTypeInmemory, &producerFactory{}))
}

type producer struct{}

type producerFactory struct{}

var _ workq.ProducerFactory = producerFactory{}

// New returns the stateless in-memory Producer; Params is ignored and the call
// never fails.
func (producerFactory) New(_ workq.ProducerParams) (workq.Producer, error) {
	p := &producer{}
	workq.SetBacklogProvider(enums.WorkQueueTypeInmemory.String(), backlog)
	return p, nil
}

// Produce marshals payload and performs a non-blocking send on the topic's
// channel, erroring when the topic was never initialized or the backlog is full.
func (p *producer) Produce(ctx context.Context, topic enums.Daemon, payload any) error {
	data, err := workq.MarshalPayload(ctx, payload)
	if err != nil {
		return fmt.Errorf("marshal work queue payload: %w", err)
	}

	wq := &models.WorkQueue{
		Topic:   topic,
		Payload: data,
	}
	queue, ok := packs[topic]
	if !ok {
		return fmt.Errorf("work queue topic %q is not initialized", topic.String())
	}
	select {
	case queue <- wq:
		return nil
	default:
		return fmt.Errorf("work queue backlog limit reached: topic=%s backlog=%d maxBacklog=%d", topic.String(), len(queue), cap(queue))
	}
}

func backlog(context.Context) ([]workq.Backlog, error) {
	backlogs := make([]workq.Backlog, 0, len(packs))
	for topic, queue := range packs {
		backlogs = append(backlogs, workq.Backlog{
			Queue: topic.String(),
			State: "pending",
			Count: len(queue),
		})
	}
	return backlogs, nil
}
