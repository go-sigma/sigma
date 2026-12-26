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
import { act, renderHook } from "@testing-library/react";

import { useUiStore } from "@/stores";

import { formatDateTime, formatRelativeTime } from "./format";
import { useTranslation } from "./useTranslation";

test("date formatting helpers use dayjs formats", () => {
  const value = new Date("2026-01-02T03:04:05");
  expect(formatDateTime(value, "en-US")).toBe("2026-01-02 03:04:05");
  expect(typeof formatRelativeTime(value, "en-US")).toBe("string");
});

test("useTranslation interpolates parameters and switches locale", () => {
  const { result } = renderHook(() => useTranslation());
  expect(result.current.t("pagination.summary", { start: 1, end: 10, total: 25 })).toBe(
    "Showing 1 to 10 of 25 results",
  );

  act(() => {
    useUiStore.setState({ locale: "zh-CN" });
  });
  expect(result.current.locale).toBe("zh-CN");
  expect(result.current.t("pagination.summary", { start: 1, end: 10, total: 25 })).toBe(
    "显示第 1 到 10 条，共 25 条结果",
  );
});
