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

import { clsx, type ClassValue } from "clsx"
import { twMerge } from "tailwind-merge"

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

// formatDuration renders a duration in milliseconds the way the build tables and charts show it.
export function formatDuration(ms: number) {
  if (ms <= 0) {
    return "0s";
  }
  if (ms < 1000) {
    return `${Math.round(ms)}ms`;
  }
  const seconds = ms / 1000;
  if (seconds < 60) {
    return `${seconds.toFixed(seconds < 10 ? 1 : 0)}s`;
  }
  const minutes = Math.floor(seconds / 60);
  return `${minutes}m ${Math.round(seconds % 60)}s`;
}

// runnerDurationMs returns the duration of a build run in milliseconds. The api does not store a
// duration, so it comes from the span between the start and the end of the run.
export function runnerDurationMs(runner: {
  started_at?: number;
  ended_at?: number;
}) {
  if (runner.started_at == null || runner.ended_at == null) {
    return undefined;
  }
  const elapsed = runner.ended_at - runner.started_at;
  return elapsed > 0 ? elapsed : undefined;
}
