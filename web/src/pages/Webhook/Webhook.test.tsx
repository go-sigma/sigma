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

import Log from "./Log";
import List from "./List";

const namespaceItem = {
  id: "ns-1",
  name: "library",
  description: "",
  overview: "",
  size: 0,
  size_limit: 0,
  repository_count: 0,
  repository_limit: 0,
  tag_count: 0,
  tag_limit: 0,
  visibility: "public",
  role: "NamespaceAdmin",
  created_at: "",
  updated_at: "",
};

test("Webhook list renders webhooks", async () => {
  mockAxios((_method, url) => {
    if (url.endsWith("/api/v1/namespaces/ns-1")) return { data: namespaceItem };
    if (url.includes("/api/v1/webhooks/?limit=20&page=1&namespace_id=ns-1")) {
      return {
        data: {
          total: 1,
          items: [
            {
              id: 5,
              namespace_id: 1,
              url: "https://hooks.example.test/events",
              ssl_verify: true,
              retry_times: 2,
              retry_duration: 3,
              enable: true,
              event_namespace: true,
              event_repository: true,
              event_tag: true,
              event_artifact: true,
              event_member: true,
              created_at: "2026-01-01T00:00:00Z",
              updated_at: "2026-01-02T00:00:00Z",
            },
          ],
        },
      };
    }
  });
  renderWithProviders(<List localServer="http://localhost:3000" />, {
    route: "/namespaces/library/webhooks?namespace_id=ns-1",
    path: "/namespaces/:namespace/webhooks",
  });
  expect(screen.getByRole("heading", { name: "Webhook" })).toBeTruthy();
  await waitFor(() => expect(screen.getByText("https://hooks.example.test/events")).toBeTruthy());
});

test("Webhook logs render request results", async () => {
  mockAxios((_method, url) => {
    if (url.endsWith("/api/v1/namespaces/ns-1")) return { data: namespaceItem };
    if (url.includes("/api/v1/webhooks/5/logs/?limit=20&page=1")) {
      return {
        data: {
          total: 1,
          items: [
            {
              id: 11,
              resource_type: "repository",
              action: "create",
              status_code: 200,
              req_header: "{}",
              req_body: "{}",
              resp_header: "{}",
              resp_body: "{}",
              created_at: "2026-01-01T00:00:00Z",
              updated_at: "2026-01-01T00:00:00Z",
            },
          ],
        },
      };
    }
  });
  renderWithProviders(<Log localServer="http://localhost:3000" />, {
    route: "/namespaces/library/webhooks/5?namespace_id=ns-1",
    path: "/namespaces/:namespace/webhooks/:webhook_id",
  });
  expect(screen.getByRole("heading", { name: "Webhook" })).toBeTruthy();
  await waitFor(() => expect(screen.getByText("200")).toBeTruthy());
  expect(screen.getByText("repository")).toBeTruthy();
});
