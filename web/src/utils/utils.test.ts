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

import { calcUnit, formatBytes, isEmail, parseLocalDate, Regex, Tooltip, trimHTTP } from "./index";
import distroIcon, { distroName } from "./distros";

test("trimHTTP strips only the http and https schemes", () => {
  expect(trimHTTP("http://registry.example.com")).toBe("registry.example.com");
  expect(trimHTTP("https://registry.example.com/path")).toBe("registry.example.com/path");
  expect(trimHTTP("registry.example.com")).toBe("registry.example.com");
});

test("calcUnit converts bytes to the expected binary unit", () => {
  expect(calcUnit(0)).toEqual({ unit: "MiB", size: 0 });
  expect(calcUnit(5 * 2 ** 20)).toEqual({ unit: "MiB", size: 5 });
  expect(calcUnit(3 * 2 ** 30)).toEqual({ unit: "GiB", size: 3 });
  expect(calcUnit(2 * 2 ** 40)).toEqual({ unit: "TiB", size: 2 });
});

test("formatBytes renders human readable sizes", () => {
  expect(formatBytes(0)).toBe("0 B");
  expect(formatBytes(512)).toBe("512 B");
  expect(formatBytes(1024)).toBe("1.0 KiB");
  expect(formatBytes(5.5 * 1024 ** 3)).toBe("5.5 GiB");
});

test("validation helpers accept valid values and reject invalid ones", () => {
  expect(isEmail("sigma@example.test")).toBe(true);
  expect(isEmail("not-an-email")).toBe(false);
  expect(Regex.Username.test("sigma_01-a")).toBe(true);
  expect(Regex.Username.test("bad name")).toBe(false);
  expect(Regex.Password.test("Password1!")).toBe(true);
  expect(Regex.Password.test("weak")).toBe(false);
});

test("parseLocalDate parses a date as local midnight", () => {
  const date = parseLocalDate("2026-01-02");
  expect(date.getFullYear()).toBe(2026);
  expect(date.getMonth()).toBe(0);
  expect(date.getDate()).toBe(2);
  expect(date.getHours()).toBe(0);
});

test("Tooltip toggles visibility classes and ignores missing elements", () => {
  const target = document.createElement("div");
  const trigger = document.createElement("span");
  document.body.append(target, trigger);
  const tooltip = new Tooltip(target, trigger);
  tooltip.show();
  expect(target.classList.contains("visible")).toBe(true);
  tooltip.hide();
  expect(target.classList.contains("invisible")).toBe(true);
  expect(() => new Tooltip(null, null).show()).not.toThrow();
});

test("distro helpers normalize aliases and resolve icons and display names", () => {
  expect(distroIcon("Red_Hat")).toBe("redhat.svg");
  expect(distroIcon("pop!_os")).toBe("pop.svg");
  expect(distroIcon("unknown-distro")).toBe("");
  expect(distroName("alpine linux")).toBe("Alpine");
  expect(distroName("ubuntu")).toBe("Ubuntu");
  expect(distroName("unknown-distro")).toBe("");
});
