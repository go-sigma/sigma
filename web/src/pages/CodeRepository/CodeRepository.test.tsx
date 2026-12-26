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

import List from "./List";
import CodeRepositoryHome from "./index";

const providers = [
  {
    provider: "github",
    display_name: "GitHub",
    base_url: "https://github.com",
    oauth_enabled: false,
    linked: true,
    account_id: "octocat",
    credential_type: "token",
    has_credential: false,
    cr_last_update_status: "Failed",
    cr_last_update_message: "rate limit",
  },
  {
    provider: "gitlab",
    display_name: "GitLab",
    base_url: "https://gitlab.com",
    oauth_enabled: false,
    linked: false,
    credential_type: "token",
    has_credential: true,
    cr_last_update_status: "",
  },
];

test("CodeRepository home renders configured providers", async () => {
  mockAxios((_method, url) => {
    if (url.endsWith("/api/v1/coderepos/providers")) {
      return { data: { items: providers } };
    }
  });
  renderWithProviders(<CodeRepositoryHome localServer="http://localhost:3000" />, {
    route: "/coderepos",
  });
  expect(screen.getByRole("heading", { name: /Code Repository/ })).toBeTruthy();
  await waitFor(() => expect(screen.getByText("GitHub")).toBeTruthy());
  expect(screen.getByText("GitLab")).toBeTruthy();
  expect(screen.getByText("No credential")).toBeTruthy();
  expect(screen.getByText("Credential configured")).toBeTruthy();
  expect(screen.getByText(/Linked account: octocat/)).toBeTruthy();
  expect(screen.getByText(/rate limit/)).toBeTruthy();
});

test("CodeRepository list renders repositories for the linked owner", async () => {
  mockAxios((_method, url) => {
    if (url.endsWith("/api/v1/coderepos/providers")) {
      return { data: { items: providers } };
    }
    if (url.endsWith("/api/v1/coderepos/github/owners")) {
      return {
        data: {
          total: 1,
          items: [
            {
              id: "owner-1",
              owner_id: "1",
              owner: "octocat",
              is_org: false,
              created_at: "2026-01-01T00:00:00Z",
              updated_at: "2026-01-01T00:00:00Z",
            },
          ],
        },
      };
    }
    if (url.includes("/api/v1/coderepos/github?")) {
      return {
        data: {
          total: 1,
          items: [
            {
              id: "repo-1",
              repository_id: "1",
              name: "hello-world",
              owner_id: "1",
              owner: "octocat",
              is_org: false,
              clone_url: "https://github.com/octocat/hello-world.git",
              ssh_url: "git@github.com:octocat/hello-world.git",
              oci_repo_count: 0,
              pushed_at: "2026-01-02T00:00:00Z",
              created_at: "2026-01-01T00:00:00Z",
              updated_at: "2026-01-02T00:00:00Z",
            },
          ],
        },
      };
    }
  });

  renderWithProviders(<List localServer="http://localhost:3000" />, {
    route: "/coderepos/github",
    path: "/coderepos/:provider",
  });
  await waitFor(() => expect(screen.getByText("hello-world")).toBeTruthy());
  expect(screen.getByText("https://github.com/octocat/hello-world.git")).toBeTruthy();
});
