/**
 * Copyright 2023 sigma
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

import { z } from "zod";

import { ISizeWithUnit } from "@/interfaces";

/** Default OCI tag template used by builder setup and run dialogs. */
export const defaultTagTemplate = "nightly-{{ .ScmBranch }}-{{ now | unixEpoch }}";

/** Remove the http(s) scheme from an endpoint. */
export function trimHTTP(str: string) {
  if (str.startsWith("http://")) {
    return str.substring(7);
  } else if (str.startsWith("https://")) {
    return str.substring(8);
  }
  return str;
}

/** Convert a byte size into a human friendly value with its unit. */
export function calcUnit(size: number): ISizeWithUnit {
  let unit = "MiB";
  let result = 0;
  let m = size / 2 ** 20;
  if (m < 1024) {
    unit = "MiB";
    result = m;
  } else {
    m = size / 2 ** 30;
    if (m < 1024) {
      unit = "GiB";
      result = m;
    } else {
      m = size / 2 ** 40;
      unit = "TiB";
      result = m;
    }
  }
  return {
    unit: unit,
    size: result,
  };
}

const emailSchema = z.email();

/** Validate an email address (zod) — replaces the ported HTML5 pattern. */
export const isEmail = (value: string) => emailSchema.safeParse(value).success;

/** Shared validation patterns. */
export const Regex = {
  Username: /^[a-zA-Z0-9_\-@#$%]+$/,
  Password: /^(?=.*?[A-Z])(?=.*?[a-z])(?=.*?[0-9])(?=.*?[#?!@$ %^&*-]).{8,}$/,
};

/** Minimal DOM tooltip used by the legacy pages. */
export class Tooltip {
  private target: HTMLElement | null;
  private trigger: HTMLElement | null;
  private timer?: number;

  constructor(
    target: HTMLElement | null,
    trigger: HTMLElement | null,
    _options?: unknown,
  ) {
    this.target = target;
    this.trigger = trigger;
  }

  show() {
    if (this.target === null || this.trigger === null) {
      return;
    }

    const rect = this.trigger.getBoundingClientRect();
    this.target.style.position = "fixed";
    this.target.style.width = "max-content";
    this.target.style.maxWidth = "min(22rem, calc(100vw - 1rem))";
    this.target.style.top = `${rect.top - 8}px`;
    this.target.style.transform = "translate(-50%, -100%)";
    // Tooltips are rendered in the page tree, while dialogs are portaled to the body and use
    // z-50, so the tooltip needs a higher z-index to stay above the dialog it is opened from.
    this.target.style.zIndex = "60";

    // Keep the tooltip centered over the trigger, but clamp it inside the viewport so it never
    // overflows past the left or right edge.
    const viewportPadding = 8;
    const halfWidth = this.target.getBoundingClientRect().width / 2;
    const center = rect.left + rect.width / 2;
    const minLeft = viewportPadding + halfWidth;
    const maxLeft = window.innerWidth - viewportPadding - halfWidth;
    const left = Math.min(Math.max(center, minLeft), maxLeft);
    this.target.style.left = `${left}px`;
    this.target.classList.remove("invisible", "opacity-0");
    this.target.classList.add("visible", "opacity-100");

    window.clearTimeout(this.timer);
    this.timer = window.setTimeout(() => {
      this.hide();
    }, 1600);
  }

  hide() {
    if (this.target === null) {
      return;
    }
    this.target.classList.remove("visible", "opacity-100");
    this.target.classList.add("invisible", "opacity-0");
  }
}

// formatBytes renders a byte count with binary units, e.g. "5.1 GiB".
export function formatBytes(bytes: number) {
  const units = ["B", "KiB", "MiB", "GiB", "TiB", "PiB"];
  let value = bytes;
  let unit = 0;

  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }

  const digits = unit === 0 || value >= 100 ? 0 : 1;
  return `${value.toFixed(digits)} ${units[unit]}`;
}

// browserTimezone returns the browser IANA timezone name, falling back to UTC.
export function browserTimezone() {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
  } catch {
    return "UTC";
  }
}

// parseLocalDate parses a YYYY-MM-DD date string as a local date instead of UTC midnight.
export function parseLocalDate(date: string) {
  return new Date(`${date}T00:00:00`);
}
