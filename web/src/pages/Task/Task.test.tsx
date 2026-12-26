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

import Records from "./Records";
import Runners from "./Runners";
import Tasks from "./Tasks";

const rule = (type: string) => ({
  type,
  is_running: false,
  retention_day: 7,
  cron_enabled: true,
  cron_rule: "0 0 * * *",
  cron_next_trigger: "2026-01-03 00:00:00",
  latest_runner: { started_at: "2026-01-01 00:00:00" },
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
});

test("Task page lists GC rules", async () => {
  mockAxios((_method, url) => {
    if (url.endsWith("/api/v1/daemons/?namespace_id=ns-1")) {
      return {
        data: {
          items: [
            rule("GcRepository"),
            { ...rule("GcTag"), retention_rule_type: "Day", retention_rule_amount: 3 },
            rule("GcArtifact"),
            rule("GcBlob"),
          ],
        },
      };
    }
  });
  renderWithProviders(<Tasks localServer="http://localhost:3000" />, {
    route: "/namespaces/library/tasks?namespace_id=ns-1",
    path: "/namespaces/:namespace/tasks",
  });
  expect(screen.getByRole("heading", { name: "Task" })).toBeTruthy();
  await waitFor(() =>
    expect(screen.getByText("Garbage collect the empty repositories")).toBeTruthy(),
  );
  expect(screen.getByText("Garbage collect the tags")).toBeTruthy();
  expect(screen.getByText("Garbage collect the artifacts")).toBeTruthy();
});

test("Task runners list renders runner results", async () => {
  mockAxios((_method, url) => {
    if (url.includes("/api/v1/daemons/gc-repository/ns-1/runners/?limit=20&page=1")) {
      return {
        data: {
          total: 1,
          items: [
            {
              id: 9,
              status: "Success",
              message: "",
              success_count: 3,
              failed_count: 1,
              duration: "12s",
              started_at: "2026-01-01 00:00:00",
              ended_at: "2026-01-01 00:00:12",
              created_at: "2026-01-01T00:00:00Z",
              updated_at: "2026-01-01T00:00:12Z",
            },
          ],
        },
      };
    }
  });
  renderWithProviders(<Runners localServer="http://localhost:3000" />, {
    route: "/namespaces/library/tasks/gc-repository?namespace_id=ns-1",
    path: "/namespaces/:namespace/tasks/:resource",
  });
  expect(screen.getByRole("heading", { name: "Namespace - Task" })).toBeTruthy();
  await waitFor(() => expect(screen.getByText("Success")).toBeTruthy());
  expect(screen.getByText("3")).toBeTruthy();
  expect(screen.getByText("1")).toBeTruthy();
});

test("Task records list renders record digests", async () => {
  mockAxios((_method, url) => {
    if (url.includes("/api/v1/daemons/gc-repository/ns-1/runners/9/records/?limit=20&page=1")) {
      return {
        data: {
          total: 1,
          items: [
            {
              id: 1,
              repository: "library/alpine",
              digest: "sha256:record",
              status: "Success",
              message: "",
              created_at: "2026-01-01 00:00:00",
              updated_at: "2026-01-01 00:00:00",
            },
          ],
        },
      };
    }
  });
  renderWithProviders(<Records localServer="http://localhost:3000" />, {
    route: "/namespaces/library/tasks/gc-repository/9/records?namespace_id=ns-1",
    path: "/namespaces/:namespace/tasks/:resource/:runner_id/records",
  });
  expect(screen.getByRole("heading", { name: "Namespace - Task" })).toBeTruthy();
  await waitFor(() => expect(screen.getByText("sha256:record")).toBeTruthy());
  expect(screen.getByText("Success")).toBeTruthy();
});
