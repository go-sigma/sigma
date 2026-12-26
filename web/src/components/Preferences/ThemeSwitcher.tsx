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

import { Sun, Moon, Monitor } from "lucide-react";

import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { useTranslation } from "@/i18n/useTranslation";
import { useUiStore, ThemeMode } from "@/stores";

const themeModes: ThemeMode[] = ["light", "dark", "system"];

const themeIcons: Record<ThemeMode, typeof Sun> = {
  light: Sun,
  dark: Moon,
  system: Monitor,
};

const themeMessageKeys: Record<
  ThemeMode,
  "preferences.theme.light" | "preferences.theme.dark" | "preferences.theme.system"
> = {
  light: "preferences.theme.light",
  dark: "preferences.theme.dark",
  system: "preferences.theme.system",
};

export default function ThemeSwitcher() {
  const themeMode = useUiStore((state) => state.themeMode);
  const setThemeMode = useUiStore((state) => state.setThemeMode);
  const { t } = useTranslation();

  return (
    <div className="space-y-2">
      <div className="px-1 text-xs font-semibold uppercase tracking-wider text-muted-foreground">
        {t("preferences.theme")}
      </div>
      <ToggleGroup
        value={[themeMode]}
        onValueChange={(values) => {
          if (values.length > 0) setThemeMode(values[0] as ThemeMode);
        }}
        className="w-full"
      >
        {themeModes.map((mode) => {
          const Icon = themeIcons[mode];
          return (
            <ToggleGroupItem key={mode} value={mode} className="flex-1 gap-1.5" size="sm">
              <Icon className="size-3.5" />
              <span className="sr-only">{t(themeMessageKeys[mode])}</span>
            </ToggleGroupItem>
          );
        })}
      </ToggleGroup>
    </div>
  );
}
