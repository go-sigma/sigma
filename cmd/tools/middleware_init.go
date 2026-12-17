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

package tools

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/spf13/cobra"

	"github.com/go-sigma/sigma/pkg/app/bootstrap"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/dal"
)

func toolsMiddlewareInitCmd() *cobra.Command {
	var waitTimeout time.Duration
	cmd := &cobra.Command{
		Use:   "middleware-init",
		Short: "Wait for middlewares and initialize the database schema and bootstrap data",
		RunE: func(_ *cobra.Command, _ []string) error {
			if waitTimeout == 0 {
				waitTimeout = time.Second * 120
			}

			if err := waitForMiddlewares(waitTimeout); err != nil {
				return err
			}
			return initDatabase()
		},
	}

	cmd.PersistentFlags().DurationVar(&waitTimeout, "wait-timeout", time.Second*120, "wait middleware timeout")

	return cmd
}

func waitForMiddlewares(waitTimeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()

	for {
		err := config.CheckMiddleware()
		if err == nil {
			return nil
		}
		slog.Error("check middleware failed", "err", err)

		select {
		case <-ctx.Done():
			return fmt.Errorf("middleware init timeout, not all of middleware ready")
		case <-time.After(time.Second * 3):
		}
	}
}

func initDatabase() error {
	digCon, err := bootstrap.NewDigContainer()
	if err != nil {
		return fmt.Errorf("new dig container failed: %w", err)
	}

	if err := dal.Initialize(digCon); err != nil {
		return fmt.Errorf("initialize database failed: %w", err)
	}
	defer func() {
		if e := dal.DeInitialize(digCon); e != nil {
			slog.Error("close database failed", "err", e)
		}
	}()

	if err := bootstrap.Initialize(digCon); err != nil {
		return fmt.Errorf("initialize bootstrap failed: %w", err)
	}
	return nil
}
