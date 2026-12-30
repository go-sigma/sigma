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

package app

import (
	"fmt"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/config"
)

// ValidateSharedTokenRevocationCache ensures token revocations use a shared cache
// when the server and distribution services run in separate processes. The
// in-memory cache is process-local, so a logout handled by the server process
// would not be visible to a separate distribution process validating /v2/ tokens.
func ValidateSharedTokenRevocationCache(cfg *config.Configuration) error {
	if cfg == nil {
		return fmt.Errorf("config is required")
	}
	if cfg.Cache.Type != enums.CacherTypeRedis {
		return fmt.Errorf("cache.type must be redis when server and distribution run as separate processes so token revocations are shared")
	}
	return nil
}
