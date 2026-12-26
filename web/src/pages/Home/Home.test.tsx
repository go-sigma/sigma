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
import { fireEvent, screen, waitFor } from "@testing-library/react";
import dayjs from "dayjs";

import { mockAxios, renderWithProviders } from "@/test/helpers";

import ActivityHeatmap from "./ActivityHeatmap";
import ActivityTrend from "./ActivityTrend";
import BuildTrend from "./BuildTrend";
import Home from "./index";

class TestResizeObserver {
  private callback: ResizeObserverCallback;
  constructor(callback: ResizeObserverCallback) {
    this.callback = callback;
  }
  observe() {
    this.callback(
      [{ contentRect: { width: 800 } } as ResizeObserverEntry],
      this as unknown as ResizeObserver,
    );
  }
  unobserve() {}
  disconnect() {}
}

function mockResizeObserver() {
  spyOn(globalThis, "ResizeObserver").mockImplementation(TestResizeObserver as never);
}

test("ActivityHeatmap renders totals, week stats, and empty state", () => {
  const today = dayjs();
  const items = [
    { date: today.subtract(1, "day").format("YYYY-MM-DD"), push_count: 2, pull_count: 1 },
    { date: today.format("YYYY-MM-DD"), push_count: 3, pull_count: 4 },
  ];
  const view = renderWithProviders(<ActivityHeatmap items={items} days={7} />);
  expect(screen.getByText("Push activity")).toBeTruthy();
  expect(screen.getByText("5 pushes in total")).toBeTruthy();
  expect(screen.getByLabelText("Push activity")).toBeTruthy();
  view.unmount();

  renderWithProviders(<ActivityHeatmap items={[]} days={7} />);
  expect(screen.getByText("No push or pull recorded yet.")).toBeTruthy();
});

test("ActivityTrend renders chart with resized width and switches range", () => {
  mockResizeObserver();
  const today = dayjs();
  const items = [
    { date: today.subtract(1, "day").format("YYYY-MM-DD"), push_count: 1, pull_count: 6 },
    { date: today.format("YYYY-MM-DD"), push_count: 2, pull_count: 4 },
  ];
  renderWithProviders(<ActivityTrend items={items} />);
  expect(screen.getByText("Pulls and pushes")).toBeTruthy();
  expect(screen.getByRole("img", { name: "Pulls and pushes" })).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "7 days" }));
  expect(screen.getByRole("button", { name: "7 days" })).toBeTruthy();
});

test("BuildTrend loads daily data and exposes summary", async () => {
  mockResizeObserver();
  mockAxios((_method, url) => {
    if (url.includes("/api/v1/builds/daily")) {
      return {
        data: {
          items: [{ date: dayjs().format("YYYY-MM-DD"), success: 3, failed: 1 }],
          summary: { success: 3, failed: 1, success_rate: 75, fastest: 12, slowest: 240 },
        },
      };
    }
  });
  renderWithProviders(<BuildTrend localServer="http://localhost:3000" />);
  await waitFor(() => expect(screen.getByRole("img", { name: "Builds" })).toBeTruthy());
  expect(screen.getByText("Success rate")).toBeTruthy();
  expect(screen.getByText("75.0%")).toBeTruthy();
});

test("Home loads the dashboard and renders metrics and cards", async () => {
  mockResizeObserver();
  mockAxios((_method, url) => {
    if (url.includes("/api/v1/overview")) {
      return {
        data: {
          scope: "global",
          storage: { used: 1024, capacity: 4096 },
          counts: { namespaces: 2, repositories: 3, tags: 4 },
          activity: { push: 5, pull: 10, push_delta: 20, pull_delta: 0 },
          namespaces: [
            {
              id: "ns-1",
              name: "library",
              visibility: "public",
              repositories: 1,
              tags: 2,
              size: 1024,
              size_limit: 0,
            },
          ],
        },
      };
    }
    if (url.includes("/api/v1/activity/daily")) {
      return {
        data: { items: [{ date: dayjs().format("YYYY-MM-DD"), push_count: 2, pull_count: 3 }] },
      };
    }
    if (url.includes("/api/v1/builds/daily")) {
      return {
        data: {
          items: [],
          summary: { success: 0, failed: 0, success_rate: 0, fastest: 0, slowest: 0 },
        },
      };
    }
  });

  renderWithProviders(<Home localServer="http://localhost:3000" />, {
    route: "/home",
    path: "/home",
  });
  expect(screen.getByRole("heading", { name: "Home" })).toBeTruthy();
  await waitFor(() => expect(screen.getByText("Physical storage used")).toBeTruthy());
  expect(screen.getByText("25.0% of 4.0 KiB used")).toBeTruthy();
  expect(screen.getByText("Namespace usage")).toBeTruthy();
  expect(screen.getByText("library")).toBeTruthy();
});
