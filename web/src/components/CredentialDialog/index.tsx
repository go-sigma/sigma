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

import axios from "axios";
import { Info } from "lucide-react";
import { useState } from "react";

import Notification from "@/components/Notification";
import { Button } from "@/components/ui/button";
import {
  Dialog as ShadDialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { useTranslation } from "@/i18n/useTranslation";
import {
  ICodeRepositoryProviderItem,
  IHTTPError,
} from "@/interfaces";

function notifyError(error: any) {
  const errorcode = error?.response?.data as IHTTPError;
  Notification({
    level: "warning",
    title: errorcode?.title || "Request failed",
    message: errorcode?.description || "",
  });
}

export default function ({
  localServer,
  provider,
  onClose,
  onSaved,
}: {
  localServer: string;
  provider: ICodeRepositoryProviderItem;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { t } = useTranslation();

  const [token, setToken] = useState("");
  const [saving, setSaving] = useState(false);
  const tokenHintKey =
    provider.provider === "github"
      ? "codeRepository.tokenHintGithub"
      : provider.provider === "gitlab"
        ? "codeRepository.tokenHintGitlab"
        : provider.provider === "gitea"
          ? "codeRepository.tokenHintGitea"
          : "codeRepository.tokenHint";

  const submit = () => {
    setSaving(true);
    axios
      .put(
        `${localServer}/api/v1/coderepos/${provider.provider}/credential`,
        // Listing repositories goes through the provider API, and only a token credential
        // can authenticate those calls, so this dialog only stores tokens.
        { type: "token", token },
      )
      .then((response) => {
        if (response.status === 200) {
          Notification({
            level: "success",
            title: t("codeRepository.credentialSaved"),
            message: "",
          });
          onSaved();
        }
      })
      .catch(notifyError)
      .finally(() => setSaving(false));
  };

  return (
    <ShadDialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>
            {t("codeRepository.credentialTitle")} · {provider.display_name}
          </DialogTitle>
        </DialogHeader>
        <div className="grid gap-4 py-4">
          <div className="grid gap-2">
            <Label className="flex items-center gap-1">
              <span className="text-destructive">*</span>
              {t("codeRepository.credentialToken")}
              <Tooltip>
                <TooltipTrigger className="inline-flex shrink-0 text-muted-foreground transition-colors hover:text-foreground focus-visible:text-foreground focus-visible:outline-none">
                  <Info className="size-3.5" aria-hidden="true" />
                  <span className="sr-only">{t(tokenHintKey)}</span>
                </TooltipTrigger>
                <TooltipContent className="max-w-sm">{t(tokenHintKey)}</TooltipContent>
              </Tooltip>
            </Label>
            <Input
              type="password"
              placeholder={t("codeRepository.tokenPlaceholder")}
              value={token}
              onChange={(e) => setToken(e.target.value)}
            />
          </div>

        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t("common.cancel")}
          </Button>
          <Button disabled={saving} onClick={submit}>
            {t("common.save")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </ShadDialog>
  );
}
