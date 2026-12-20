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
import { render, renderHook, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";

import { mockAxios } from "@/test/helpers";

import { useNamespaceId } from "./useNamespaceId";
import { useIsMobile } from "./use-mobile";

function NamespaceProbe({ fallback = "" }: { fallback?: string }) {
  const id = useNamespaceId("http://localhost:3000", fallback);
  return <span data-testid="namespace-id">{id}</span>;
}

test("useNamespaceId returns namespace_id from the query string", () => {
  mockAxios();
  render(
    <MemoryRouter initialEntries={["/namespaces/library/members?namespace_id=42"]}>
      <Routes>
        <Route path="/namespaces/:namespace/members" element={<NamespaceProbe />} />
      </Routes>
    </MemoryRouter>,
  );
  expect(screen.getByTestId("namespace-id").textContent).toBe("42");
});

test("useNamespaceId looks up a missing namespace_id by name", async () => {
  mockAxios((_method, url) => {
    if (url.includes("/api/v1/namespaces/?limit=100&name=library")) {
      return { data: { items: [{ id: "ns-7", name: "library" }], total: 1 } };
    }
  });

  render(
    <MemoryRouter initialEntries={["/namespaces/library/members"]}>
      <Routes>
        <Route path="/namespaces/:namespace/members" element={<NamespaceProbe />} />
      </Routes>
    </MemoryRouter>,
  );

  await waitFor(() => expect(screen.getByTestId("namespace-id").textContent).toBe("ns-7"));
});

test("useNamespaceId resolves fallbackNamespace when the route has no name", async () => {
  mockAxios((_method, url) => {
    if (url.includes("name=library")) {
      return { data: { items: [{ id: "ns-9", name: "library" }], total: 1 } };
    }
  });

  render(
    <MemoryRouter initialEntries={["/settings/webhooks"]}>
      <Routes>
        <Route path="/settings/webhooks" element={<NamespaceProbe fallback="library" />} />
      </Routes>
    </MemoryRouter>,
  );

  await waitFor(() => expect(screen.getByTestId("namespace-id").textContent).toBe("ns-9"));
});

test("useIsMobile reads the initial viewport width", () => {
  Object.defineProperty(window, "innerWidth", { value: 500, configurable: true });
  const media = {
    matches: true,
    addEventListener: () => {},
    removeEventListener: () => {},
  } as unknown as MediaQueryList;
  spyOn(window, "matchMedia").mockReturnValue(media);
  const { result } = renderHook(() => useIsMobile());
  expect(result.current).toBe(true);
});
