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
import { GitBranch, Info, KeyRound, RefreshCw, Trash2 } from "lucide-react";
import { Fragment, useEffect, useState } from "react";
import { Helmet, HelmetProvider } from "react-helmet-async";
import { useNavigate } from "react-router-dom";

import CredentialDialog from "@/components/CredentialDialog";
import Header from "@/components/Header";
import Menu from "@/components/Menu";
import Notification from "@/components/Notification";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { useTranslation } from "@/i18n/useTranslation";
import {
  ICodeRepositoryProviderItem,
  ICodeRepositoryProviderList,
  IEndpoint,
  IHTTPError,
} from "@/interfaces";
import { cn } from "@/lib/utils";

const providerIconPaths: Record<string, string> = {
  github:
    "M12 .297c-6.63 0-12 5.373-12 12 0 5.303 3.438 9.8 8.205 11.385.6.113.82-.258.82-.577 0-.285-.01-1.04-.015-2.04-3.338.724-4.042-1.61-4.042-1.61C4.422 18.07 3.633 17.7 3.633 17.7c-1.087-.744.084-.729.084-.729 1.205.084 1.838 1.236 1.838 1.236 1.07 1.835 2.809 1.305 3.495.998.108-.776.417-1.305.76-1.605-2.665-.3-5.466-1.332-5.466-5.93 0-1.31.465-2.38 1.235-3.22-.135-.303-.54-1.523.105-3.176 0 0 1.005-.322 3.3 1.23.96-.267 1.98-.399 3-.405 1.02.006 2.04.138 3 .405 2.28-1.552 3.285-1.23 3.285-1.23.645 1.653.24 2.873.12 3.176.765.84 1.23 1.91 1.23 3.22 0 4.61-2.805 5.625-5.475 5.92.42.36.81 1.096.81 2.22 0 1.606-.015 2.896-.015 3.286 0 .315.21.69.825.57C20.565 22.092 24 17.592 24 12.297c0-6.627-5.373-12-12-12",
  gitlab:
    "m23.6004 9.5927-.0337-.0862L20.3.9814a.851.851 0 0 0-.3362-.405.8748.8748 0 0 0-.9997.0539.8748.8748 0 0 0-.29.4399l-2.2055 6.748H7.5375l-2.2057-6.748a.8573.8573 0 0 0-.29-.4412.8748.8748 0 0 0-.9997-.0537.8585.8585 0 0 0-.3362.4049L.4332 9.5015l-.0325.0862a6.0657 6.0657 0 0 0 2.0119 7.0105l.0113.0087.03.0213 4.976 3.7264 2.462 1.8633 1.4995 1.1321a1.0085 1.0085 0 0 0 1.2197 0l1.4995-1.1321 2.4619-1.8633 5.006-3.7489.0125-.01a6.0682 6.0682 0 0 0 2.0094-7.003z",
  gitea:
    "M4.209 4.603c-.247 0-.525.02-.84.088-.333.07-1.28.283-2.054 1.027C-.403 7.25.035 9.685.089 10.052c.065.446.263 1.687 1.21 2.768 1.749 2.141 5.513 2.092 5.513 2.092s.462 1.103 1.168 2.119c.955 1.263 1.936 2.248 2.89 2.367 2.406 0 7.212-.004 7.212-.004s.458.004 1.08-.394c.535-.324 1.013-.893 1.013-.893s.492-.527 1.18-1.73c.21-.37.385-.729.538-1.068 0 0 2.107-4.471 2.107-8.823-.042-1.318-.367-1.55-.443-1.627-.156-.156-.366-.153-.366-.153s-4.475.252-6.792.306c-.508.011-1.012.023-1.512.027v4.474l-.634-.301c0-1.39-.004-4.17-.004-4.17-1.107.016-3.405-.084-3.405-.084s-5.399-.27-5.987-.324c-.187-.011-.401-.032-.648-.032zm.354 1.832h.111s.271 2.269.6 3.597C5.549 11.147 6.22 13 6.22 13s-.996-.119-1.641-.348c-.99-.324-1.409-.714-1.409-.714s-.73-.511-1.096-1.52C1.444 8.73 2.021 7.7 2.021 7.7s.32-.859 1.47-1.145c.395-.106.863-.12 1.072-.12zm8.33 2.554c.26.003.509.127.509.127l.868.422-.529 1.075a.686.686 0 0 0-.614.359.685.685 0 0 0 .072.756l-.939 1.924a.69.69 0 0 0-.66.527.687.687 0 0 0 .347.763.686.686 0 0 0 .867-.206.688.688 0 0 0-.069-.882l.916-1.874a.667.667 0 0 0 .237-.02.657.657 0 0 0 .271-.137 8.826 8.826 0 0 1 1.016.512.761.761 0 0 1 .286.282c.073.21-.073.569-.073.569-.087.29-.702 1.55-.702 1.55a.692.692 0 0 0-.676.477.681.681 0 1 0 1.157-.252c.073-.141.141-.282.214-.431.19-.397.515-1.16.515-1.16.035-.066.218-.394.103-.814-.095-.435-.48-.638-.48-.638-.467-.301-1.116-.58-1.116-.58s0-.156-.042-.27a.688.688 0 0 0-.148-.241l.516-1.062 2.89 1.401s.48.218.583.619c.073.282-.019.534-.069.657-.24.587-2.1 4.317-2.1 4.317s-.232.554-.748.588a1.065 1.065 0 0 1-.393-.045l-.202-.08-4.31-2.1s-.417-.218-.49-.596c-.083-.31.104-.691.104-.691l2.073-4.272s.183-.37.466-.497a.855.855 0 0 1 .35-.077z",
};

function ProviderIcon({ provider, className }: { provider: string; className?: string }) {
  const path = providerIconPaths[provider];
  if (!path) {
    return <GitBranch className={cn("shrink-0", className)} aria-hidden="true" />;
  }
  const isGitea = provider === "gitea";
  return (
    <svg
      viewBox={isGitea ? "0 4.6 24 14.8" : "0 0 24 24"}
      className={cn("shrink-0", className)}
      fill="currentColor"
      aria-hidden="true"
    >
      <path d={path} />
    </svg>
  );
}

function notifyError(error: any) {
  const errorcode = error?.response?.data as IHTTPError;
  Notification({
    level: "warning",
    title: errorcode?.title || "Request failed",
    message: errorcode?.description || "",
  });
}

export default function ({ localServer }: { localServer: string }) {
  const { t } = useTranslation();
  const navigate = useNavigate();

  const [endpoint, setEndpoint] = useState("");
  const [providers, setProviders] = useState<ICodeRepositoryProviderItem[]>();
  const [refresh, setRefresh] = useState({});
  const [credentialProvider, setCredentialProvider] =
    useState<ICodeRepositoryProviderItem>();

  useEffect(() => {
    axios
      .get(`${localServer}/api/v1/systems/endpoint`)
      .then((response) => {
        if (response.status === 200) setEndpoint((response.data as IEndpoint).endpoint);
      })
      .catch(() => {});
  }, [localServer]);

  useEffect(() => {
    axios
      .get(`${localServer}/api/v1/coderepos/providers`)
      .then((response) => {
        if (response.status === 200)
          setProviders((response.data as ICodeRepositoryProviderList).items);
      })
      .catch(notifyError);
  }, [localServer, refresh]);

  const resync = (provider: string) => {
    axios
      .get(`${localServer}/api/v1/coderepos/${provider}/resync`)
      .then((response) => {
        if (response.status === 202) {
          Notification({
            level: "success",
            title: t("codeRepository.syncing"),
            message: "",
          });
          setTimeout(() => setRefresh({}), 300);
        }
      })
      .catch(notifyError);
  };

  const deleteCredential = (provider: string) => {
    axios
      .delete(`${localServer}/api/v1/coderepos/${provider}/credential`)
      .then((response) => {
        if (response.status === 204) {
          Notification({
            level: "success",
            title: t("codeRepository.credentialDeleted"),
            message: "",
          });
          setRefresh({});
        }
      })
      .catch(notifyError);
  };

  return (
    <Fragment>
      <HelmetProvider>
        <Helmet>
          <title>sigma - Code Repositories</title>
        </Helmet>
      </HelmetProvider>
      <div className="min-h-screen flex overflow-hidden bg-background">
        <Menu localServer={localServer} item="coderepos" />
        <div className="flex flex-col flex-1 max-h-screen">
          <main className="relative z-0 focus:outline-none" tabIndex={0}>
            <Header
              title={
                <span className="inline-flex items-center gap-1.5">
                  {t("header.codeRepository")}
                  <Tooltip>
                    <TooltipTrigger className="inline-flex shrink-0 text-muted-foreground transition-colors hover:text-foreground focus-visible:text-foreground focus-visible:outline-none">
                      <Info className="size-3.5" aria-hidden="true" />
                      <span className="sr-only">{t("codeRepository.description")}</span>
                    </TooltipTrigger>
                    <TooltipContent className="max-w-sm">
                      {t("codeRepository.description")}
                    </TooltipContent>
                  </Tooltip>
                </span>
              }
            />
          </main>
          {providers?.length === 0 && (
            <div className="px-4 py-8 text-sm text-muted-foreground">
              {t("codeRepository.emptyProviders")}
            </div>
          )}
          <div className="p-4 grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
            {providers?.map((provider) => (
              <div
                key={provider.provider}
                className="relative isolate overflow-hidden rounded-lg border bg-card p-4 flex flex-col gap-3"
              >
                <div
                  aria-hidden="true"
                  className="pointer-events-none absolute -left-3 -top-3 z-0 text-muted-foreground opacity-10"
                >
                  <ProviderIcon
                    provider={provider.provider}
                    className={provider.provider === "gitea" ? "h-20 w-auto" : "size-24"}
                  />
                </div>
                <div className="relative z-10 flex items-center justify-between">
                  <div className="text-lg font-medium leading-none">
                    {provider.display_name}
                  </div>
                  <div className="flex items-center gap-2">
                    {provider.has_credential ? (
                      <Badge>{t("codeRepository.credentialConfigured")}</Badge>
                    ) : (
                      <Badge variant="secondary">
                        {t("codeRepository.credentialMissing")}
                      </Badge>
                    )}
                  </div>
                </div>
                <div className="relative z-10 text-xs text-muted-foreground break-all">
                  {provider.base_url}
                </div>
                <div className="relative z-10 text-xs flex flex-col gap-1">
                  <span>
                    {provider.linked
                      ? `${t("codeRepository.linkedAccount")}: ${provider.account_id || "-"}`
                      : t("codeRepository.notLinked")}
                  </span>
                  <span>
                    {t("codeRepository.lastSync")}:{" "}
                    {provider.cr_last_update_status || "-"}
                    {provider.cr_last_update_status === "Failed" &&
                    provider.cr_last_update_message
                      ? ` (${provider.cr_last_update_message})`
                      : ""}
                  </span>
                </div>
                <div className="relative z-10 flex flex-wrap items-center gap-2">
                  <Button
                    size="sm"
                    variant={provider.has_credential ? "outline" : "default"}
                    onClick={() => setCredentialProvider(provider)}
                  >
                    <KeyRound data-icon="inline-start" />
                    {provider.has_credential
                      ? t("codeRepository.updateCredential")
                      : t("codeRepository.addCredential")}
                  </Button>
                  {provider.credential_type === "token" && (
                    <Tooltip>
                      <TooltipTrigger
                        render={
                          <Button size="sm" variant="outline" onClick={() => resync(provider.provider)} />
                        }
                      >
                        <RefreshCw data-icon="inline-start" />
                        {t("codeRepository.resync")}
                      </TooltipTrigger>
                      <TooltipContent>{t("codeRepository.resyncHint")}</TooltipContent>
                    </Tooltip>
                  )}
                  {provider.has_credential && (
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={() => deleteCredential(provider.provider)}
                    >
                      <Trash2 data-icon="inline-start" />
                      {t("codeRepository.deleteCredential")}
                    </Button>
                  )}
                  {provider.linked && (
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={() => navigate(`/coderepos/${provider.provider}`)}
                    >
                      {t("codeRepository.viewRepositories")}
                    </Button>
                  )}
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>
      {credentialProvider && (
        <CredentialDialog
          localServer={localServer}
          provider={credentialProvider}
          endpoint={endpoint}
          onClose={() => setCredentialProvider(undefined)}
          onSaved={() => {
            setCredentialProvider(undefined);
            setRefresh({});
          }}
        />
      )}
    </Fragment>
  );
}
