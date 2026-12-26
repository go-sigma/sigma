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

import { flushAsyncUpdates, mockAxios, renderWithProviders } from "@/test/helpers";

import Setting from "./index";
import Users from "./Users";

test("Setting renders the settings landing card", async () => {
  mockAxios();
  renderWithProviders(<Setting localServer="http://localhost:3000" />, { route: "/settings" });
  await flushAsyncUpdates();
  expect(screen.getAllByText("Setting").length).toBeGreaterThan(0);
  expect(screen.getByText("Select a setting from the sidebar.")).toBeTruthy();
});

test("Setting Users renders the fetched user list", async () => {
  mockAxios((_method, url) => {
    if (url.includes("/api/v1/users/?page=1")) {
      return {
        data: {
          total: 1,
          items: [
            {
              id: 10,
              username: "alice",
              email: "alice@example.test",
              status: "Active",
              last_login: "2026-01-02T03:04:05Z",
              namespace_count: 2,
              namespace_limit: 5,
              created_at: "2026-01-01T00:00:00Z",
            },
          ],
        },
      };
    }
  });
  renderWithProviders(<Users localServer="http://localhost:3000" />, { route: "/settings/users" });
  await waitFor(() => expect(screen.getByText("alice")).toBeTruthy());
  expect(screen.getByText("alice@example.test")).toBeTruthy();
  expect(screen.getByText(/Showing 1 to 1 of 1 result/)).toBeTruthy();
  await flushAsyncUpdates();
});
