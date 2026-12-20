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

import { niceCeil } from "./chart";

test("niceCeil rounds values up to a readable grid maximum", () => {
  expect(niceCeil(-1)).toBe(1);
  expect(niceCeil(0)).toBe(1);
  expect(niceCeil(1)).toBe(1);
  expect(niceCeil(1.2)).toBe(2);
  expect(niceCeil(4)).toBe(5);
  expect(niceCeil(7)).toBe(10);
  expect(niceCeil(12)).toBe(20);
  expect(niceCeil(1200)).toBe(2000);
});
