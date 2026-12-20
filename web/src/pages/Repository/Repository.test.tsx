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

import Summary from "./Summary";
import Repository from "./index";

const repositoryItem = {
  id: "repo-1",
  namespace_id: "ns-1",
  name: "alpine",
  description: "Alpine images",
  overview: "# Alpine\n\nBase image.",
  tag_count: 2,
  tag_limit: 0,
  size_limit: 0,
  size: 1024,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-02T00:00:00Z",
};

test("Repository list renders repositories for the current namespace", async () => {
  mockAxios((_method, url) => {
    if (url.endsWith("/api/v1/namespaces/ns-1")) {
      return {
        data: {
          id: "ns-1",
          name: "library",
          role: "NamespaceAdmin",
          description: "",
          overview: "",
          size: 0,
          size_limit: 0,
          repository_count: 1,
          repository_limit: 0,
          tag_count: 0,
          tag_limit: 0,
          visibility: "public",
          created_at: "",
          updated_at: "",
        },
      };
    }
    if (url.includes("/api/v1/namespaces/ns-1/repositories/?limit=20&page=1")) {
      return { data: { total: 1, items: [repositoryItem] } };
    }
  });

  renderWithProviders(<Repository localServer="http://localhost:3000" />, {
    route: "/namespaces/library/repositories?namespace_id=ns-1",
    path: "/namespaces/:namespace/repositories",
  });
  expect(screen.getByRole("heading", { name: "Repository" })).toBeTruthy();
  await waitFor(() => expect(screen.getByText("alpine")).toBeTruthy());
  expect(screen.getByText("Alpine images")).toBeTruthy();
});

test("Repository Summary renders markdown and enters edit mode", async () => {
  mockAxios((_method, url) => {
    if (url.endsWith("/api/v1/namespaces/ns-1/repositories/repo-1")) {
      return { data: repositoryItem };
    }
    if (url.endsWith("/api/v1/systems/config")) {
      return { data: { daemon: { builder: true } } };
    }
  });

  renderWithProviders(<Summary localServer="http://localhost:3000" />, {
    route: "/namespaces/library/repository/summary?namespace_id=ns-1&repository_id=repo-1",
    path: "/namespaces/:namespace/repository/summary",
  });
  await waitFor(() => expect(screen.getByText("Alpine")).toBeTruthy());
  expect(screen.getByRole("link", { name: "Summary" }).getAttribute("aria-current")).toBe("page");
  expect(screen.getByRole("button", { name: "Edit" })).toBeTruthy();
});
