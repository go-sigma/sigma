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

import { expect, spyOn, test } from "bun:test";
import { screen, waitFor } from "@testing-library/react";

import { flushAsyncUpdates, mockAxios, renderWithProviders } from "@/test/helpers";

import RunnerList from "./RunnerList";
import Setup from "./Setup";
import BuilderPage from "./index";

class TestResizeObserver {
  private callback: ResizeObserverCallback;
  constructor(callback: ResizeObserverCallback) {
    this.callback = callback;
  }
  observe() {
    this.callback(
      [{ contentRect: { width: 600 } } as ResizeObserverEntry],
      this as unknown as ResizeObserver,
    );
  }
  unobserve() {}
  disconnect() {}
}

const builder = {
  id: "builder-1",
  repository_id: "repo-1",
  source: "Dockerfile",
  dockerfile: "FROM alpine",
  buildkit_platforms: ["linux/amd64"],
  buildkit_cache_enabled: false,
};

const repository = {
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
  builder,
};

test("Builder page shows the setup form when the repository has no builder", async () => {
  mockAxios((_method, url) => {
    if (url.endsWith("/api/v1/namespaces/ns-1/repositories/repo-1")) {
      return { data: { ...repository, builder: undefined } };
    }
    if (url.includes("/api/v1/namespaces/?limit=100")) return { data: { items: [], total: 0 } };
    if (url.endsWith("/api/v1/coderepos/providers")) return { data: { items: [] } };
  });
  renderWithProviders(<BuilderPage localServer="http://localhost:3000" />, {
    route:
      "/namespaces/library/repository/builder?namespace_id=ns-1&repository_id=repo-1&repository_name=alpine",
    path: "/namespaces/:namespace/repository/builder",
  });
  await waitFor(() => expect(screen.getByText("OCI Repository")).toBeTruthy());
  expect(screen.getByText("Code Repository")).toBeTruthy();
});

test("RunnerList renders builder runs and duration chart", async () => {
  spyOn(globalThis, "ResizeObserver").mockImplementation(TestResizeObserver as never);
  mockAxios((_method, url) => {
    if (url.endsWith("/api/v1/namespaces/ns-1/repositories/repo-1")) return { data: repository };
    if (url.includes("/api/v1/validators/tag")) return { status: 204, data: null };
    if (url.includes("/builders/builder-1/runners/?")) {
      return {
        data: {
          total: 1,
          items: [
            {
              id: "run-1",
              builder_id: "builder-1",
              status: "Success",
              tag: "v1",
              raw_tag: "v1",
              started_at: 100,
              ended_at: 2100,
              created_at: "2026-01-01T00:00:00Z",
              updated_at: "2026-01-01T00:00:02Z",
            },
          ],
        },
      };
    }
  });
  renderWithProviders(<RunnerList localServer="http://localhost:3000" />, {
    route:
      "/namespaces/library/repository/builder?namespace_id=ns-1&repository_id=repo-1&repository_name=alpine",
    path: "/namespaces/:namespace/repository/builder",
  });
  expect(screen.getByRole("heading", { name: "Builder runners" })).toBeTruthy();
  await waitFor(() => expect(screen.getByText("v1")).toBeTruthy());
  expect(screen.getByText("Success")).toBeTruthy();
  expect(screen.getByText("Build duration")).toBeTruthy();
});

test("Setup renders the builder configuration form", async () => {
  mockAxios((_method, url) => {
    if (url.includes("/api/v1/namespaces/?limit=100")) {
      return { data: { items: [], total: 0 } };
    }
    if (url.endsWith("/api/v1/coderepos/providers")) return { data: { items: [] } };
  });
  renderWithProviders(<Setup localServer="http://localhost:3000" />, {
    route: "/builders/setup",
    path: "/builders/setup",
  });
  await flushAsyncUpdates();
  expect(screen.getByRole("heading", { name: "Setup builder" })).toBeTruthy();
  expect(screen.getByText("OCI Repository")).toBeTruthy();
  expect(screen.getByText("Build Options")).toBeTruthy();
});
