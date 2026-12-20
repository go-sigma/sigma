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
import { render, screen } from "@testing-library/react";

import AppProviders from "./providers";

test("AppProviders renders children inside the provider stack", () => {
  const media = {
    matches: false,
    addEventListener: () => {},
    removeEventListener: () => {},
  } as unknown as MediaQueryList;
  spyOn(window, "matchMedia").mockReturnValue(media);

  render(
    <AppProviders>
      <span>app content</span>
    </AppProviders>,
  );
  expect(screen.getByText("app content")).toBeTruthy();
});
