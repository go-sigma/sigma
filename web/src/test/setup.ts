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

import { afterEach, mock } from "bun:test";
import { GlobalRegistrator } from "@happy-dom/global-registrator";

GlobalRegistrator.register();

const dayjs = (await import("dayjs")).default;
const utc = (await import("dayjs/plugin/utc")).default;
const timezone = (await import("dayjs/plugin/timezone")).default;
const relativeTime = (await import("dayjs/plugin/relativeTime")).default;
dayjs.extend(utc);
dayjs.extend(timezone);
dayjs.extend(relativeTime);

const { cleanup } = await import("@testing-library/react");
const { teardownAutoRefreshToken } = await import("@/utils/request");
const { resetSessionExpired } = await import("@/utils/session");
const { useUiStore } = await import("@/stores");

afterEach(() => {
  cleanup();
  mock.restore();
  localStorage.clear();
  sessionStorage.clear();
  teardownAutoRefreshToken();
  resetSessionExpired();
  useUiStore.setState({ locale: "en-US", themeMode: "system", resolvedTheme: "light" });
});
