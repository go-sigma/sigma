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

import { expect, mock, spyOn, test } from "bun:test";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";

import { mockAxios, renderWithProviders } from "@/test/helpers";
import { IOrder } from "@/interfaces";
import { useUiStore } from "@/stores";

import BuildDurationChart from "./BuildDurationChart";
import CredentialDialog from "./CredentialDialog";
import Footer from "./Footer";
import Header from "./Header";
import OrderHeader from "./OrderHeader";
import Pagination from "./Pagination";
import PasswordInput from "./PasswordInput";
import { LocaleSwitcher, ThemeSwitcher } from "./Preferences";
import Quota from "./Quota";
import QuotaSimple from "./QuotaSimple";
import RelativeTime from "./RelativeTime";
import RepositoryTabs from "./RepositoryTabs";

test("Footer, Header, and PasswordInput render and toggle password visibility", () => {
  const { rerender } = render(
    <MemoryRouter>
      <Footer />
      <Header title="Dashboard" breadcrumb={<span>Breadcrumb</span>} props={<span>Actions</span>} />
    </MemoryRouter>,
  );
  expect(screen.getByText("About")).toBeTruthy();
  expect(screen.getByRole("heading", { name: "Dashboard" })).toBeTruthy();
  expect(screen.getByText("Breadcrumb")).toBeTruthy();
  expect(screen.getByText("Actions")).toBeTruthy();

  rerender(<PasswordInput placeholder="Password" />);
  const input = screen.getByPlaceholderText("Password") as HTMLInputElement;
  expect(input.type).toBe("password");
  fireEvent.click(screen.getByRole("button", { name: "Show password" }));
  expect(input.type).toBe("text");
  expect(screen.getByRole("button", { name: "Hide password" })).toBeTruthy();
});

test("OrderHeader cycles sort order", () => {
  const setOrder = mock(() => {});
  const { rerender } = render(
    <OrderHeader text="Name" orderStatus={IOrder.None} setOrder={setOrder} />,
  );
  fireEvent.click(screen.getByText("Name"));
  expect(setOrder).toHaveBeenLastCalledWith(IOrder.Asc);

  rerender(<OrderHeader text="Name" orderStatus={IOrder.Asc} setOrder={setOrder} />);
  fireEvent.click(screen.getByText("Name"));
  expect(setOrder).toHaveBeenLastCalledWith(IOrder.Desc);

  rerender(<OrderHeader text="Name" orderStatus={IOrder.Desc} setOrder={setOrder} />);
  fireEvent.click(screen.getByText("Name"));
  expect(setOrder).toHaveBeenLastCalledWith(IOrder.None);
});

test("Pagination renders summary and calls setPage within bounds", () => {
  const setPage = mock(() => {});
  const { rerender } = render(<Pagination limit={10} page={1} total={25} setPage={setPage} />);
  expect(screen.getByText("Showing 1 to 10 of 25 results")).toBeTruthy();
  expect(screen.getByText("1 / 3")).toBeTruthy();

  fireEvent.click(screen.getByLabelText("Go to previous page"));
  expect(setPage).not.toHaveBeenCalled();
  fireEvent.click(screen.getByLabelText("Go to next page"));
  expect(setPage).toHaveBeenCalledWith(2);

  rerender(<Pagination limit={10} page={3} total={25} setPage={setPage} />);
  expect(screen.getByText("Showing 21 to 25 of 25 results")).toBeTruthy();
  fireEvent.click(screen.getByLabelText("Go to previous page"));
  expect(setPage).toHaveBeenLastCalledWith(2);
  setPage.mockClear();
  fireEvent.click(screen.getByLabelText("Go to next page"));
  expect(setPage).not.toHaveBeenCalled();
});

test("Quota components render unlimited and percentage states", () => {
  const { rerender } = render(<Quota current={512} limit={0} />);
  expect(screen.getByText("512 B")).toBeTruthy();
  rerender(<Quota current={50} limit={100} />);
  expect(screen.getByText(/\(50\.0%\)/)).toBeTruthy();
  rerender(<QuotaSimple current={50} limit={100} />);
  expect(screen.getByText("50.0%")).toBeTruthy();
  rerender(<QuotaSimple current={90} limit={100} />);
  expect(screen.getByText("90.0%")).toBeTruthy();
});

test("RepositoryTabs highlights the active tab and hides builder for anonymous users", () => {
  const props = {
    namespace: "library",
    namespaceId: "ns-1",
    repository: "alpine",
    repositoryId: "repo-1",
    active: "tags" as const,
  };
  const first = renderWithProviders(<RepositoryTabs {...props} />, { route: "/" });
  expect(screen.getByRole("link", { name: "Tag list" }).getAttribute("aria-current")).toBe("page");
  expect(screen.getByRole("link", { name: "Builder" })).toBeTruthy();
  first.unmount();

  localStorage.setItem("username", "sigma-anonymous");
  renderWithProviders(<RepositoryTabs {...props} showBuilder />, { route: "/" });
  expect(screen.queryByRole("link", { name: "Builder" })).toBeNull();
});

test("RelativeTime renders fallback and relative time", () => {
  const { rerender } = renderWithProviders(<RelativeTime time={null} fallback="never" />);
  expect(screen.getByText("never")).toBeTruthy();
  rerender(<RelativeTime time={new Date(Date.now() - 60_000).toISOString()} />);
  expect(screen.getByText(/ago/)).toBeTruthy();
});

test("preference switchers update the UI store", () => {
  useUiStore.setState({ locale: "en-US", themeMode: "light" });
  const localeView = render(<LocaleSwitcher />);
  fireEvent.click(screen.getByRole("button", { name: "Chinese" }));
  expect(useUiStore.getState().locale).toBe("zh-CN");
  localeView.unmount();

  useUiStore.setState({ locale: "en-US", themeMode: "light" });
  render(<ThemeSwitcher />);
  fireEvent.click(screen.getByRole("button", { name: "Dark" }));
  expect(useUiStore.getState().themeMode).toBe("dark");
});

test("CredentialDialog submits a token credential", async () => {
  let capturedMethod = "";
  let capturedUrl = "";
  let capturedBody: unknown;
  mockAxios((method, url, body) => {
    capturedMethod = method;
    capturedUrl = url;
    capturedBody = body;
    return { status: 200, data: {} };
  });
  const onClose = mock(() => {});
  const onSaved = mock(() => {});

  renderWithProviders(
    <CredentialDialog
      localServer="http://localhost:3000"
      provider={{
        provider: "github",
        display_name: "GitHub",
        base_url: "https://github.com",
        oauth_enabled: false,
        linked: true,
        account_id: "1",
        credential_type: "token",
        has_credential: false,
        cr_last_update_timestamp: "",
        cr_last_update_status: "",
      }}
      onClose={onClose}
      onSaved={onSaved}
    />,
  );

  fireEvent.change(screen.getByPlaceholderText(/personal access token/i), {
    target: { value: "ghp_secret" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(onSaved).toHaveBeenCalled());
  expect(capturedMethod).toBe("put");
  expect(capturedUrl).toBe("http://localhost:3000/api/v1/coderepos/github/credential");
  expect(capturedBody).toEqual({ type: "token", token: "ghp_secret" });
});

test("BuildDurationChart renders latest duration and empty state", async () => {
  class TestResizeObserver {
    private callback: ResizeObserverCallback;
    constructor(callback: ResizeObserverCallback) {
      this.callback = callback;
    }
    observe() {
      this.callback(
        [{ contentRect: { width: 600 } } as ResizeObserverEntry],
        this as unknown as ResizeObserver,
      );
    }
    unobserve() {}
    disconnect() {}
  }
  spyOn(globalThis, "ResizeObserver").mockImplementation(TestResizeObserver as never);

  mockAxios((_method, url) => {
    if (url.includes("/runners/?limit=100")) {
      if (url.includes("/builders/empty/")) {
        return { data: { items: [], total: 0 } };
      }
      return {
        data: {
          items: [
            {
              id: "old",
              tag: "v1",
              raw_tag: "v1",
              started_at: 100,
              ended_at: 5100,
              created_at: "2026-01-01T00:00:00Z",
            },
            {
              id: "new",
              tag: "v2",
              raw_tag: "v2",
              started_at: 100,
              ended_at: 2100,
              created_at: "2026-01-02T00:00:00Z",
            },
          ],
          total: 2,
        },
      };
    }
  });

  const first = renderWithProviders(
    <BuildDurationChart
      localServer="http://localhost:3000"
      namespaceId="ns"
      repositoryId="repo"
      builderId="builder"
    />,
  );
  await waitFor(() => expect(screen.getByText(/Latest/)).toBeTruthy());
  expect(screen.getByRole("img", { name: "Build duration" })).toBeTruthy();
  first.unmount();

  renderWithProviders(
    <BuildDurationChart
      localServer="http://localhost:3000"
      namespaceId="ns"
      repositoryId="repo"
      builderId="empty"
    />,
  );
  await waitFor(() => expect(screen.getByText("No build has finished yet")).toBeTruthy());
});
