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

import { spyOn } from "bun:test";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import axios from "axios";
import { type ReactNode } from "react";
import { act, render } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";

import { TooltipProvider } from "@/components/ui/tooltip";

export type MockResponse = {
  status?: number;
  data?: unknown;
};

export type MockHandler = (method: string, url: string, body?: unknown) => MockResponse | undefined;

const defaultResponses: Array<[RegExp, MockResponse]> = [
  [
    /\/api\/v1\/users\/self$/,
    { data: { id: 1, username: "sigma", email: "sigma@example.test", role: "Admin" } },
  ],
  [/\/api\/v1\/systems\/config$/, { data: { daemon: { builder: true } } }],
  [/\/api\/v1\/systems\/version$/, { data: { version: "v1.0.0", git_hash: "abc1234" } }],
  [/\/api\/v1\/systems\/endpoint$/, { data: { endpoint: "http://registry.example.com" } }],
  [/\/api\/v1\/namespaces\/hot$/, { data: { items: [], total: 0 } }],
];

export function mockAxios(handler?: MockHandler) {
  for (const method of ["get", "post", "put", "delete", "patch"] as const) {
    spyOn(axios, method).mockImplementation((async (
      urlOrConfig: unknown,
      dataOrConfig?: unknown,
    ) => {
      const url =
        typeof urlOrConfig === "string"
          ? urlOrConfig
          : String((urlOrConfig as { url?: string } | undefined)?.url ?? "");
      const body = method === "get" || method === "delete" ? undefined : dataOrConfig;
      const response = handler?.(method, url, body) ??
        defaultResponses.find(([pattern]) => pattern.test(url))?.[1] ?? {
          data: { items: [], total: 0 },
        };
      return {
        status: response.status ?? 200,
        statusText: "OK",
        data: response.data,
        headers: {},
        config: {},
      };
    }) as never);
  }
}

export function renderWithProviders(
  ui: ReactNode,
  { route = "/", path }: { route?: string; path?: string } = {},
) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const content = path ? (
    <Routes>
      <Route path={path} element={ui} />
    </Routes>
  ) : (
    ui
  );
  return render(
    <QueryClientProvider client={queryClient}>
      <TooltipProvider>
        <MemoryRouter initialEntries={[route]}>{content}</MemoryRouter>
      </TooltipProvider>
    </QueryClientProvider>,
  );
}

// flushAsyncUpdates waits for promise-driven effects (data fetches, async setup)
// to finish inside act so they do not leak into the next test.
export async function flushAsyncUpdates() {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0));
  });
}
