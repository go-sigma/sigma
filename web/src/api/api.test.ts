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
import { AxiosError, type AxiosAdapter } from "axios";

import { apiClient, cleanParams, requestData } from "./client";
import { ApiError, toApiError } from "./errors";
import { queryKeys } from "./queryKeys";

test("toApiError preserves ApiError instances", () => {
  const original = new ApiError({ status: 400, code: 1, title: "Bad", description: "bad request" });
  expect(toApiError(original)).toBe(original);
});

test("toApiError maps AxiosError and generic errors", () => {
  const axiosError = new AxiosError("request failed", "ERR_BAD_REQUEST", undefined, undefined, {
    status: 403,
    statusText: "Forbidden",
    headers: {},
    config: {} as never,
    data: { code: 42, title: "Forbidden", description: "denied" },
  });
  const mapped = toApiError(axiosError);
  expect(mapped.status).toBe(403);
  expect(mapped.code).toBe(42);
  expect(mapped.title).toBe("Forbidden");
  expect(mapped.description).toBe("denied");

  const fallback = toApiError(axiosError);
  expect(fallback.status).toBe(403);

  const plain = toApiError(new Error("boom"));
  expect(plain.title).toBe("Request failed");
  expect(plain.description).toBe("boom");
  expect(toApiError("nope")).toEqual(
    new ApiError({ title: "Request failed", description: "unknown request error" }),
  );
});

test("cleanParams removes empty values and keeps falsy ones", () => {
  expect(cleanParams({ a: "x", b: "", c: undefined, d: null, e: 0, f: false })).toEqual({
    a: "x",
    e: 0,
    f: false,
  });
});

test("queryKeys builds stable parameterized keys", () => {
  expect(queryKeys.users.self).toEqual(["users", "self"]);
  expect(queryKeys.namespaces.detail(7)).toEqual(["namespaces", "detail", 7]);
  expect(queryKeys.repositories.list("ns", { page: 2 })).toEqual([
    "repositories",
    "list",
    "ns",
    { page: 2 },
  ]);
  expect(queryKeys.builders.runners("ns", "repo", "builder", { page: 1 })).toEqual([
    "builders",
    "runners",
    "ns",
    "repo",
    "builder",
    { page: 1 },
  ]);
});

test("requestData attaches the stored bearer token", async () => {
  localStorage.setItem("token", "secret-token");
  const previousAdapter = apiClient.defaults.adapter;
  let authorization: string | undefined;
  const adapter: AxiosAdapter = async (config) => {
    authorization = config.headers.get("Authorization")?.toString();
    return { data: { ok: true }, status: 200, statusText: "OK", headers: {}, config };
  };
  apiClient.defaults.adapter = adapter;
  try {
    const result = await requestData<{ ok: boolean }>({ url: "/api/v1/test" });
    expect(result).toEqual({ ok: true });
    expect(authorization).toBe("Bearer secret-token");
  } finally {
    apiClient.defaults.adapter = previousAdapter;
  }
});
