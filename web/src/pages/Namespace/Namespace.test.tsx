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

import Member from "./Member";
import Summary from "./Summary";
import Namespace from "./index";

const namespaceItem = {
  id: "ns-1",
  name: "library",
  description: "Base images",
  overview: "# Library\n\nShared images.",
  size: 1024,
  size_limit: 0,
  repository_count: 1,
  repository_limit: 0,
  tag_count: 2,
  tag_limit: 0,
  visibility: "public",
  role: "NamespaceAdmin",
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-02T00:00:00Z",
};

test("Namespace list renders namespaces", async () => {
  mockAxios((_method, url) => {
    if (url.includes("/api/v1/namespaces/?limit=20&page=1")) {
      return { data: { total: 1, items: [namespaceItem] } };
    }
  });
  renderWithProviders(<Namespace localServer="http://localhost:3000" />, { route: "/namespaces" });
  expect(screen.getByRole("heading", { name: "Namespace" })).toBeTruthy();
  await waitFor(() => expect(screen.getByText("library")).toBeTruthy());
  expect(screen.getByText("Base images")).toBeTruthy();
  expect(screen.getByText("Showing 1 to 1 of 1 results")).toBeTruthy();
});

test("Namespace Member renders namespace members and roles", async () => {
  mockAxios((_method, url) => {
    if (url.endsWith("/api/v1/namespaces/ns-1")) return { data: namespaceItem };
    if (url.includes("/api/v1/namespaces/ns-1/members/?limit=5")) {
      return {
        data: {
          total: 1,
          items: [
            {
              id: 1,
              username: "alice",
              user_id: 2,
              role: "NamespaceManager",
              created_at: "2026-01-01T00:00:00Z",
              updated_at: "2026-01-01T00:00:00Z",
            },
          ],
        },
      };
    }
    if (url.includes("/api/v1/users/?limit=5")) {
      return { data: { items: [], total: 0 } };
    }
  });

  renderWithProviders(<Member localServer="http://localhost:3000" />, {
    route: "/namespaces/library/members?namespace_id=ns-1",
    path: "/namespaces/:namespace/members",
  });
  expect(screen.getByRole("heading", { name: "Namespace - Member" })).toBeTruthy();
  await waitFor(() => expect(screen.getByText("alice")).toBeTruthy());
  expect(screen.getByText("Manager")).toBeTruthy();
});

test("Namespace Summary renders overview stats and markdown", async () => {
  mockAxios((_method, url) => {
    if (url.endsWith("/api/v1/namespaces/ns-1")) return { data: namespaceItem };
    if (url.includes("/api/v1/namespaces/ns-1/activity/trends")) {
      return {
        data: {
          items: [
            {
              hour: "2026-01-01T00:00:00Z",
              push_count: 3,
              pull_count: 5,
              size_delta: 0,
              tag_delta: 0,
            },
          ],
        },
      };
    }
  });

  renderWithProviders(<Summary localServer="http://localhost:3000" />, {
    route: "/namespaces/library/namespace-summary?namespace_id=ns-1",
    path: "/namespaces/:namespace/namespace-summary",
  });
  await waitFor(() => expect(screen.getByText("Library")).toBeTruthy());
  expect(screen.getByText("Base images")).toBeTruthy();
  expect(screen.getByText("Repositories")).toBeTruthy();
  expect(screen.getByText("Storage")).toBeTruthy();
  expect(screen.getByText("Activity (30 days)")).toBeTruthy();
  expect(screen.getByText("Pushes: 3")).toBeTruthy();
  expect(screen.getByRole("button", { name: "Edit" })).toBeTruthy();
});
