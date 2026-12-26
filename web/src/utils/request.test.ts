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
import axios from "axios";

import { refreshToken, setupAutoRefreshToken, teardownAutoRefreshToken } from "./request";

test("refreshToken skips work without a refresh token", () => {
  const post = spyOn(axios, "post");
  const onFailed = mock(() => {});
  refreshToken("http://localhost:3000", onFailed);
  expect(post).not.toHaveBeenCalled();
  expect(onFailed).not.toHaveBeenCalled();
});

test("refreshToken stores the refreshed session", async () => {
  localStorage.setItem("refresh_token", "refresh");
  spyOn(axios, "post").mockResolvedValue({
    status: 200,
    data: {
      token: "new-token",
      refresh_token: "new-refresh",
      username: "sigma",
      email: "sigma@example.test",
    },
  } as never);
  const onFailed = mock(() => {});
  refreshToken("http://localhost:3000", onFailed);
  await Promise.resolve();
  await Promise.resolve();
  expect(localStorage.getItem("token")).toBe("new-token");
  expect(localStorage.getItem("refresh_token")).toBe("new-refresh");
  expect(localStorage.getItem("username")).toBe("sigma");
  expect(onFailed).not.toHaveBeenCalled();
});

test("refreshToken reports failure on non-200 and rejected requests", async () => {
  localStorage.setItem("refresh_token", "refresh");
  const post = spyOn(axios, "post");
  const onFailed = mock(() => {});
  post.mockResolvedValueOnce({ status: 401 } as never);
  refreshToken("http://localhost:3000", onFailed);
  await Promise.resolve();
  await Promise.resolve();
  expect(onFailed).toHaveBeenCalledTimes(1);

  post.mockRejectedValueOnce(new Error("network"));
  refreshToken("http://localhost:3000", onFailed);
  await Promise.resolve();
  await Promise.resolve();
  expect(onFailed).toHaveBeenCalledTimes(2);
});

test("setupAutoRefreshToken installs one interval and teardown clears it", () => {
  teardownAutoRefreshToken();
  const intervalId = 123 as unknown as ReturnType<typeof setInterval>;
  const setIntervalSpy = spyOn(globalThis, "setInterval").mockReturnValue(intervalId);
  const clearIntervalSpy = spyOn(globalThis, "clearInterval").mockImplementation(() => {});
  setupAutoRefreshToken("http://localhost:3000", () => {});
  setupAutoRefreshToken("http://localhost:3000", () => {});
  expect(setIntervalSpy).toHaveBeenCalledTimes(1);
  teardownAutoRefreshToken();
  expect(clearIntervalSpy).toHaveBeenCalledWith(intervalId);
});
