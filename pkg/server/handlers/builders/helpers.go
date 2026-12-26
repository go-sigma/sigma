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

package builders

import (
	"github.com/go-sigma/sigma/pkg/dal/models"
)

// runnerStartedAt returns the run start time. Rows written before started_at became reliable can
// still show an elapsed time by falling back to their creation time once the run has ended.
func runnerStartedAt(runner *models.BuilderRunner) *int64 {
	if runner.StartedAt != nil || runner.EndedAt == nil {
		return runner.StartedAt
	}
	createdAt := runner.CreatedAt
	return &createdAt
}
