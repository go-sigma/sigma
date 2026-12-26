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

import { useCallback } from "react";

import { messagesByLocale } from "./messages";
import { MessageKey, MessageParams } from "./types";
import { useUiStore } from "@/stores";

function interpolate(message: string, params?: MessageParams) {
  if (params === undefined) {
    return message;
  }

  return message.replace(/\{(\w+)}/g, (token, key) => {
    const value = params[key];
    return value === undefined ? token : String(value);
  });
}

export function useTranslation() {
  const locale = useUiStore((state) => state.locale);

  const t = useCallback(
    (key: MessageKey, params?: MessageParams) => {
      const messages = messagesByLocale[locale];
      const fallback = messagesByLocale["en-US"];
      const message = messages[key] ?? fallback[key];

      if (message === undefined) {
        if (import.meta.env.DEV) {
          console.warn(`missing i18n message: ${key}`);
        }
        return key;
      }

      return interpolate(message, params);
    },
    [locale],
  );

  return { locale, t };
}
