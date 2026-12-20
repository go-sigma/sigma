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

import { formatDuration, runnerDurationMs } from "./duration";
import { cn } from "./utils";

test("formatDuration formats milliseconds, seconds, and minutes", () => {
  expect(formatDuration(-1)).toBe("0s");
  expect(formatDuration(0)).toBe("0s");
  expect(formatDuration(500)).toBe("500ms");
  expect(formatDuration(1500)).toBe("1.5s");
  expect(formatDuration(12000)).toBe("12s");
  expect(formatDuration(65000)).toBe("1m 5s");
});

test("runnerDurationMs derives elapsed time from start and end timestamps", () => {
  expect(runnerDurationMs({})).toBeUndefined();
  expect(runnerDurationMs({ started_at: 100 })).toBeUndefined();
  expect(runnerDurationMs({ started_at: 100, ended_at: 100 })).toBeUndefined();
  expect(runnerDurationMs({ started_at: 100, ended_at: 50 })).toBeUndefined();
  expect(runnerDurationMs({ started_at: 100, ended_at: 350 })).toBe(250);
});

test("cn merges tailwind classes", () => {
  const hidden = false;
  expect(cn("px-2", hidden && "hidden", "px-4")).toBe("px-4");
});
