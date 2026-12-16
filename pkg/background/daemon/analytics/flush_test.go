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

package analytics

import (
	"context"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	svcanalyticsmocks "github.com/go-sigma/sigma/pkg/service/analytics/mocks"
)

func TestFlushLoopRunsAndStops(t *testing.T) {
	ctrl := gomock.NewController(t)
	svc := svcanalyticsmocks.NewMockService(ctrl)
	flushed := make(chan struct{}, 1)
	svc.EXPECT().Flush(gomock.Any()).DoAndReturn(func(context.Context) error {
		select {
		case flushed <- struct{}{}:
		default:
		}
		return nil
	}).MinTimes(1)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		flushLoop(ctx, svc, 5*time.Millisecond)
	}()

	select {
	case <-flushed:
	case <-time.After(time.Second):
		t.Fatal("expected analytics flush loop to flush")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("expected analytics flush loop to stop after cancellation")
	}
}
