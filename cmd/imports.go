// Copyright 2025 sigma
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

package cmd

// nolint: gci
import (
	_ "github.com/go-sigma/sigma/pkg/server/handlers/distribution/base"
	_ "github.com/go-sigma/sigma/pkg/server/handlers/distribution/blob"
	_ "github.com/go-sigma/sigma/pkg/server/handlers/distribution/manifest"
	_ "github.com/go-sigma/sigma/pkg/server/handlers/distribution/upload"

	_ "github.com/go-sigma/sigma/pkg/background/build/logger/database"
	_ "github.com/go-sigma/sigma/pkg/background/build/logger/obs"
	_ "github.com/go-sigma/sigma/pkg/background/build/runtime/docker"
	_ "github.com/go-sigma/sigma/pkg/background/build/runtime/kubernetes"
	_ "github.com/go-sigma/sigma/pkg/background/build/runtime/podman"

	_ "github.com/go-sigma/sigma/pkg/background/cronjob/audit"
	_ "github.com/go-sigma/sigma/pkg/background/cronjob/builder"
	_ "github.com/go-sigma/sigma/pkg/background/cronjob/gcstorage"
	_ "github.com/go-sigma/sigma/pkg/background/cronjob/replication"

	_ "github.com/go-sigma/sigma/pkg/background/daemon/analytics"
	_ "github.com/go-sigma/sigma/pkg/background/daemon/builder"
	_ "github.com/go-sigma/sigma/pkg/background/daemon/coderepo"
	_ "github.com/go-sigma/sigma/pkg/background/daemon/gc"
	_ "github.com/go-sigma/sigma/pkg/background/daemon/pushed"
	_ "github.com/go-sigma/sigma/pkg/background/daemon/replication"
	_ "github.com/go-sigma/sigma/pkg/background/daemon/scan"
	_ "github.com/go-sigma/sigma/pkg/background/daemon/scan/vulngrype"
	_ "github.com/go-sigma/sigma/pkg/background/daemon/uploadcleanup"
	_ "github.com/go-sigma/sigma/pkg/background/daemon/webhook"

	_ "github.com/go-sigma/sigma/pkg/infra/counter/inmemory"
	_ "github.com/go-sigma/sigma/pkg/infra/counter/redis"

	_ "github.com/go-sigma/sigma/pkg/infra/lock/inmemory"
	_ "github.com/go-sigma/sigma/pkg/infra/lock/redis"

	_ "go.uber.org/mock/mockgen/model"

	_ "github.com/distribution/distribution/v3/manifest/manifestlist"
	_ "github.com/distribution/distribution/v3/manifest/ocischema"
	_ "github.com/distribution/distribution/v3/manifest/schema2"

	_ "github.com/go-sigma/sigma/pkg/distribution/signing/cosign"

	_ "github.com/go-sigma/sigma/pkg/storage/cos"
	_ "github.com/go-sigma/sigma/pkg/storage/filesystem"
	_ "github.com/go-sigma/sigma/pkg/storage/oss"
	_ "github.com/go-sigma/sigma/pkg/storage/s3"

	_ "github.com/go-sigma/sigma/pkg/infra/workq/inmemory"
	_ "github.com/go-sigma/sigma/pkg/infra/workq/redis"
)
