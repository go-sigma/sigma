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

import AuditList from "./List";

const auditItem = {
  id: "audit-1",
  user_id: "user-1",
  username: "alice",
  user_role: "Admin",
  namespace_id: "ns-1",
  method: "POST",
  path: "/api/v1/namespaces",
  route: "/api/v1/namespaces/",
  query: "",
  status_code: 201,
  client_ip: "127.0.0.1",
  user_agent: "test-agent",
  latency_ms: 12,
  created_at: "2026-01-01 00:00:00",
};

test("Global audit page lists records", async () => {
  let requestedURL = "";
  mockAxios((_method, url) => {
    if (url.includes("/api/v1/audits/")) {
      requestedURL = url;
      return { data: { total: 1, items: [auditItem] } };
    }
    if (url.includes("/api/v1/namespaces/?limit=100&page=1")) {
      return { data: { total: 1, items: [{ id: "ns-1", name: "library" }] } };
    }
  });
  renderWithProviders(<AuditList localServer="http://localhost:3000" />, {
    route: "/settings/audits",
    path: "/settings/audits",
  });
  expect(screen.getByRole("heading", { name: "Setting - Audit Logs" })).toBeTruthy();
  await waitFor(() => expect(screen.getByText("alice")).toBeTruthy());
  expect(screen.getByText("/api/v1/namespaces")).toBeTruthy();
  expect(screen.getByText("library")).toBeTruthy();
  expect(requestedURL).toContain("/api/v1/audits/");
});

test("Namespace audit page requests scoped records", async () => {
  let requestedURL = "";
  mockAxios((_method, url) => {
    if (url.includes("/api/v1/namespaces/ns-1/audits/")) {
      requestedURL = url;
      return { data: { total: 1, items: [{ ...auditItem, namespace_id: "ns-1" }] } };
    }
  });
  renderWithProviders(<AuditList localServer="http://localhost:3000" />, {
    route: "/namespaces/library/audits?namespace_id=ns-1",
    path: "/namespaces/:namespace/audits",
  });
  expect(screen.getByRole("heading", { name: "Namespace - Audit Logs" })).toBeTruthy();
  await waitFor(() => expect(screen.getByText("alice")).toBeTruthy());
  expect(requestedURL).toContain("/api/v1/namespaces/ns-1/audits/");
});
