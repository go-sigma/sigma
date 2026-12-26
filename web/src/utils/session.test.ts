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

import { expect, mock, test } from "bun:test";

import {
  clearSession,
  notifySessionExpired,
  resetSessionExpired,
  sessionExpiredBurst,
} from "./session";

test("clearSession removes stored credentials", () => {
  localStorage.setItem("token", "a");
  localStorage.setItem("refresh_token", "b");
  localStorage.setItem("user", "c");
  localStorage.setItem("username", "d");
  localStorage.setItem("email", "e");
  clearSession();
  expect(localStorage.getItem("token")).toBeNull();
  expect(localStorage.getItem("refresh_token")).toBeNull();
  expect(localStorage.getItem("user")).toBeNull();
  expect(localStorage.getItem("username")).toBeNull();
  expect(localStorage.getItem("email")).toBeNull();
});

test("notifySessionExpired runs once per burst and resets", () => {
  resetSessionExpired();
  const onExpire = mock(() => {});
  localStorage.setItem("token", "a");
  notifySessionExpired(onExpire);
  notifySessionExpired(onExpire);
  expect(onExpire).toHaveBeenCalledTimes(1);
  expect(localStorage.getItem("token")).toBeNull();
  expect(sessionExpiredBurst()).toBe(true);

  resetSessionExpired();
  expect(sessionExpiredBurst()).toBe(false);
  notifySessionExpired(onExpire);
  expect(onExpire).toHaveBeenCalledTimes(2);
});
