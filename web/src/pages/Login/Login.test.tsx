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

import { mockAxios, renderWithProviders } from "@/test/helpers";

import Callback from "./Callback";
import Login from "./index";

test("Login submits credentials and stores the session", async () => {
  let loginBodyStatus = 200;
  mockAxios((method, url) => {
    if (url.endsWith("/api/v1/users/self")) {
      return { data: { id: 1, username: "sigma", email: "sigma@example.test", role: "Anonymous" } };
    }
    if (url.endsWith("/api/v1/systems/endpoint"))
      return { data: { endpoint: "https://registry.example.com" } };
    if (url.endsWith("/api/v1/systems/config")) {
      return {
        data: {
          daemon: { builder: true },
          anonymous: true,
          oauth2: { github: false, gitlab: false },
        },
      };
    }
    if (method === "post" && url.endsWith("/api/v1/users/login")) {
      if (loginBodyStatus === 401)
        return { status: 401, data: { title: "Unauthorized", description: "bad credentials" } };
      return {
        status: 200,
        data: {
          token: "access",
          refresh_token: "refresh",
          username: "sigma",
          email: "sigma@example.test",
          password_change_required: false,
        },
      };
    }
  });

  renderWithProviders(<Login localServer="http://localhost:3000" />, { route: "/login" });
  expect(screen.getByText("sigma")).toBeTruthy();
  fireEvent.change(screen.getByLabelText("Username"), { target: { value: "sigma" } });
  fireEvent.change(screen.getByLabelText("Password"), { target: { value: "secret" } });
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
  await waitFor(() => expect(localStorage.getItem("token")).toBe("access"));
  expect(localStorage.getItem("refresh_token")).toBe("refresh");
  expect(localStorage.getItem("username")).toBe("sigma");

  loginBodyStatus = 401;
  fireEvent.change(screen.getByLabelText("Password"), { target: { value: "wrong" } });
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
  await waitFor(() => expect(screen.getByText("Username or password is incorrect")).toBeTruthy());
});

test("Login shows OAuth buttons when configured", async () => {
  mockAxios((_method, url) => {
    if (url.endsWith("/api/v1/users/self")) {
      return { data: { id: 1, username: "sigma", email: "sigma@example.test", role: "Anonymous" } };
    }
    if (url.endsWith("/api/v1/systems/config")) {
      return {
        data: {
          daemon: { builder: true },
          anonymous: false,
          oauth2: { github: true, gitlab: true },
        },
      };
    }
    if (url.endsWith("/api/v1/oauth2/github/client_id"))
      return { data: { client_id: "github-id", state: "github-state" } };
    if (url.endsWith("/api/v1/oauth2/gitlab/client_id"))
      return { data: { client_id: "gitlab-id", state: "gitlab-state" } };
  });

  renderWithProviders(<Login localServer="http://localhost:3000" />, { route: "/login" });
  await waitFor(() => expect(screen.getByText("GitHub")).toBeTruthy());
  expect(screen.getByText("GitLab")).toBeTruthy();
});

test("Login Callback completes the OAuth exchange", async () => {
  const assign = spyOn(window.location, "assign").mockImplementation(() => {});
  mockAxios((_method, url) => {
    if (url.includes("/api/v1/oauth2/github/callback")) {
      return {
        data: {
          token: "oauth-token",
          refresh_token: "oauth-refresh",
          username: "sigma",
          email: "sigma@example.test",
        },
      };
    }
  });

  renderWithProviders(<Callback localServer="http://localhost:3000" />, {
    route: "/login/callback/github?code=abc",
    path: "/login/callback/:provider",
  });
  await waitFor(() => expect(localStorage.getItem("token")).toBe("oauth-token"));
  await waitFor(() => expect(assign).toHaveBeenCalledWith("/#/home"), { timeout: 1500 });
});
