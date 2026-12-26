/**
 * Copyright 2026 sigma
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

import { expect, test } from "bun:test";
import { screen, waitFor } from "@testing-library/react";

import { mockAxios, renderWithProviders } from "@/test/helpers";

import RunnerLog from "./RunnerLog";

test("RunnerLog loads the runner and renders controls", async () => {
  mockAxios((_method, url) => {
    if (url.endsWith("/api/v1/namespaces/ns-1/repositories/repo-1")) {
      return {
        data: {
          id: "repo-1",
          namespace_id: "ns-1",
          name: "alpine",
          description: "",
          overview: "",
          tag_count: 0,
          tag_limit: 0,
          size_limit: 0,
          size: 0,
          created_at: "",
          updated_at: "",
          builder: {
            id: "builder-1",
            repository_id: "repo-1",
            source: "Dockerfile",
            buildkit_platforms: ["linux/amd64"],
            buildkit_cache_enabled: false,
          },
        },
      };
    }
    if (url.includes("/builders/builder-1/runners/run-1")) {
      return {
        data: {
          id: "run-1",
          builder_id: "builder-1",
          status: "Pending",
          raw_tag: "v1",
          started_at: Date.now() - 1000,
          created_at: "2026-01-01T00:00:00Z",
          updated_at: "2026-01-01T00:00:00Z",
        },
      };
    }
  });

  renderWithProviders(<RunnerLog localServer="http://localhost:3000" />, {
    route:
      "/namespaces/library/repository/runner-logs/run-1?namespace_id=ns-1&repository_id=repo-1",
    path: "/namespaces/:namespace/repository/runner-logs/:runner_id",
  });

  expect(screen.getByRole("heading", { name: "Repository" })).toBeTruthy();
  await waitFor(() => expect(screen.getByText(/Elapsed:/)).toBeTruthy());
  expect(screen.getByRole("button", { name: "Stop" })).toBeTruthy();
});
