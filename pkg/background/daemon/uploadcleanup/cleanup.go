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

package uploadcleanup

import (
	"context"
	"log/slog"
	"path"
	"reflect"
	"time"

	"go.uber.org/dig"

	"github.com/go-sigma/sigma/pkg/background/daemon"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/graceful"
	svcupload "github.com/go-sigma/sigma/pkg/service/distribution/upload"
	"github.com/go-sigma/sigma/pkg/utils"
)

const cleanupBatchSize = 100

func init() {
	utils.PanicIf(daemon.Daemons.Register(path.Base(reflect.TypeFor[factory]().PkgPath()), &factory{}))
}

type factory struct{}

type params struct {
	dig.In

	Config    *config.Configuration
	UploadSvc svcupload.Service
}

func (f factory) Initialize(digCon *dig.Container) error {
	var p params
	if err := digCon.Invoke(func(i params) { p = i }); err != nil {
		return err
	}
	if p.Config == nil || p.Config.Upload.SessionTTL <= 0 {
		return nil
	}

	interval := time.Hour
	if ttl := p.Config.Upload.SessionTTL; ttl/4 < interval {
		interval = ttl / 4
	}
	if interval < time.Minute {
		interval = time.Minute
	}

	ctx, cancel := context.WithCancel(context.Background())
	go cleanupLoop(ctx, p.UploadSvc, interval)
	graceful.RunAtShutdown("upload-cleanup", 45, cancel)
	return nil
}

func cleanupLoop(ctx context.Context, svc svcupload.Service, interval time.Duration) {
	runCleanup(ctx, svc)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			runCleanup(ctx, svc)
		}
	}
}

func runCleanup(ctx context.Context, svc svcupload.Service) {
	for {
		cleaned, err := svc.CleanupExpiredUploads(ctx, cleanupBatchSize)
		if err != nil {
			slog.Error("cleanup expired uploads failed", "err", err)
			return
		}
		if cleaned < cleanupBatchSize {
			return
		}
	}
}
