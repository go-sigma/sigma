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
import { render } from "@testing-library/react";
import { spyOn } from "bun:test";

import { useUiStore } from "@/stores";

import { applyTheme, getSystemPrefersDark, readStoredThemeMode, resolveTheme } from "./theme";
import useThemeEffect from "./useThemeEffect";

test("resolveTheme handles explicit and system modes", () => {
  expect(resolveTheme("light", true)).toBe("light");
  expect(resolveTheme("dark", false)).toBe("dark");
  expect(resolveTheme("system", true)).toBe("dark");
  expect(resolveTheme("system", false)).toBe("light");
});

test("applyTheme updates the document class and color scheme", () => {
  applyTheme("dark");
  expect(document.documentElement.classList.contains("dark")).toBe(true);
  expect(document.documentElement.style.colorScheme).toBe("dark");
  applyTheme("light");
  expect(document.documentElement.classList.contains("dark")).toBe(false);
  expect(document.documentElement.style.colorScheme).toBe("light");
});

test("readStoredThemeMode reads valid values and falls back on invalid data", () => {
  expect(readStoredThemeMode()).toBe("system");
  localStorage.setItem("sigma-ui-preferences", JSON.stringify({ state: { themeMode: "dark" } }));
  expect(readStoredThemeMode()).toBe("dark");
  localStorage.setItem("sigma-ui-preferences", "{bad json");
  expect(readStoredThemeMode()).toBe("system");
  localStorage.setItem("sigma-ui-preferences", JSON.stringify({ state: { themeMode: "blue" } }));
  expect(readStoredThemeMode()).toBe("system");
});

test("getSystemPrefersDark reads the media query", () => {
  spyOn(window, "matchMedia").mockReturnValue({ matches: true } as MediaQueryList);
  expect(getSystemPrefersDark()).toBe(true);
});

function ThemeEffectProbe() {
  useThemeEffect();
  return null;
}

test("useThemeEffect applies the resolved theme and reacts to media changes", () => {
  let listener: (() => void) | undefined;
  const media = {
    matches: false,
    addEventListener: (_event: string, cb: () => void) => {
      listener = cb;
    },
    removeEventListener: () => {},
  };
  spyOn(window, "matchMedia").mockReturnValue(media as unknown as MediaQueryList);
  useUiStore.setState({ themeMode: "system", resolvedTheme: "light" });

  const { rerender } = render(<ThemeEffectProbe />);
  expect(document.documentElement.classList.contains("dark")).toBe(false);

  media.matches = true;
  listener?.();
  rerender(<ThemeEffectProbe />);
  expect(useUiStore.getState().resolvedTheme).toBe("dark");
  expect(document.documentElement.classList.contains("dark")).toBe(true);
});
