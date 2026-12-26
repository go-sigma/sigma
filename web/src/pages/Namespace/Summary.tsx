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

import gfm from "@bytemd/plugin-gfm";
import { Editor, Viewer } from "@bytemd/react";
import axios from "axios";
import "bytemd/dist/index.css";
import { Activity, Boxes, HardDrive, SquarePen, Tags, type LucideIcon } from "lucide-react";
import { Fragment, useEffect, useMemo, useState } from "react";
import { Helmet, HelmetProvider } from "react-helmet-async";
import { useParams, useSearchParams } from "react-router-dom";

import "./index.css";
import Header from "@/components/Header";
import IMenu from "@/components/Menu";
import Notification from "@/components/Notification";
import RelativeTime from "@/components/RelativeTime";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { useTranslation } from "@/i18n/useTranslation";
import {
  IHTTPError,
  INamespaceHourlyMetric,
  INamespaceHourlyMetricList,
  INamespaceItem,
} from "@/interfaces";
import { browserTimezone, formatBytes } from "@/utils";

function SummaryCard({
  icon: Icon,
  label,
  value,
  footer,
}: {
  icon: LucideIcon;
  label: string;
  value: string;
  footer?: React.ReactNode;
}) {
  return (
    <Card size="sm" className="gap-2 py-4">
      <CardContent className="px-4">
        <div className="flex items-center gap-2 text-xs font-medium text-muted-foreground">
          <Icon className="size-4" aria-hidden="true" />
          <span>{label}</span>
        </div>
        <div className="mt-2 text-2xl font-semibold tracking-tight">{value}</div>
        {footer && <div className="mt-2 text-xs text-muted-foreground">{footer}</div>}
      </CardContent>
    </Card>
  );
}

export default function ({ localServer }: { localServer: string }) {
  const { namespace } = useParams<{ namespace: string }>();
  const [searchParams] = useSearchParams();
  const repositoryId = searchParams.get("repository_id") || "";
  const namespaceId = searchParams.get("namespace_id") || "";
  const { locale, t } = useTranslation();

  const [namespaceObj, setNamespaceObj] = useState<INamespaceItem>();
  const [activityItems, setActivityItems] = useState<INamespaceHourlyMetric[]>([]);

  const [overview, setOverview] = useState("");
  const [overviewValid, setOverviewValid] = useState(true);
  useEffect(() => {
    setOverviewValid(overview?.length < 100000);
  }, [overview]);

  useEffect(() => {
    axios
      .get(localServer + `/api/v1/namespaces/${namespaceId}`)
      .then((response) => {
        if (response.status === 200) {
          const r = response.data as INamespaceItem;
          setNamespaceObj(r);
          setOverview(r.overview ?? "");
        } else if (response.status !== 404) {
          const errorcode = response.data as IHTTPError;
          Notification({
            level: "warning",
            title: errorcode?.title,
            message: errorcode?.description,
          });
        }
      })
      .catch((error) => {
        // A missing namespace means there is no overview yet, so stay silent.
        if (error.response?.status === 404) {
          return;
        }
        const errorcode = error.response?.data as IHTTPError;
        Notification({
          level: "warning",
          title: errorcode?.title,
          message: errorcode?.description,
        });
      });
  }, [namespace, repositoryId, localServer, namespaceId]);

  useEffect(() => {
    if (namespaceId === "") {
      return;
    }
    const tz = encodeURIComponent(browserTimezone());
    axios
      .get(`${localServer}/api/v1/namespaces/${namespaceId}/activity/trends?days=30&tz=${tz}`)
      .then((response) => {
        if (response.status === 200) {
          setActivityItems((response.data as INamespaceHourlyMetricList).items ?? []);
        }
      })
      .catch(() => {
        // Activity stats are supplementary; keep the overview usable if unavailable.
      });
  }, [localServer, namespaceId]);

  const numberFormatter = useMemo(() => new Intl.NumberFormat(locale), [locale]);
  const activity = useMemo(
    () =>
      activityItems.reduce(
        (total, item) => ({
          push: total.push + item.push_count,
          pull: total.pull + item.pull_count,
        }),
        { push: 0, pull: 0 },
      ),
    [activityItems],
  );

  const formatCount = (value: number) => numberFormatter.format(value);
  const formatQuota = (current: number, limit: number) =>
    limit > 0 ? `${formatCount(current)} / ${formatCount(limit)}` : formatCount(current);

  const storageLimit = namespaceObj?.size_limit ?? 0;
  const storageSize = namespaceObj?.size ?? 0;
  const storagePercent =
    storageLimit > 0 ? Math.min((storageSize / storageLimit) * 100, 100) : undefined;
  const visibility =
    namespaceObj?.visibility === "public"
      ? t("namespace.summary.visibilityPublic")
      : t("namespace.summary.visibilityPrivate");

  const [editorState, setEditorState] = useState(false);

  const updateNamespace = () => {
    if (!overviewValid) {
      Notification({
        level: "warning",
        title: t("common.formValidateFailed"),
        message: t("common.checkForm"),
      });
      return;
    }
    axios
      .put(
        localServer + `/api/v1/namespaces/${namespaceId}`,
        { overview: overview } as INamespaceItem,
        {},
      )
      .then((response) => {
        if (response.status === 204) {
          Notification({
            level: "info",
            title: t("common.success"),
            message: t("namespace.summary.updateSuccess"),
          });
          setNamespaceObj((current) => (current ? { ...current, overview } : current));
          setEditorState(false);
        } else {
          const errorcode = response.data as IHTTPError;
          Notification({
            level: "warning",
            title: errorcode.title,
            message: errorcode.description,
          });
        }
      })
      .catch((error) => {
        const errorcode = error.response.data as IHTTPError;
        Notification({
          level: "warning",
          title: errorcode.title,
          message: errorcode.description,
        });
      });
  };

  return (
    <Fragment>
      <HelmetProvider>
        <Helmet>
          <title>sigma - Namespace Summary</title>
        </Helmet>
      </HelmetProvider>
      <div className="min-h-screen max-h-screen flex overflow-hidden bg-background">
        <IMenu
          localServer={localServer}
          item="repositories"
          namespace={namespace}
          namespace_id={namespaceId}
        />
        <div className="flex flex-col w-0 flex-1 overflow-hidden">
          <main className="relative z-0 focus:outline-none">
            <Header title={namespaceObj?.name || namespace || t("header.namespace")} />
          </main>
          <div className="flex flex-1 overflow-y-auto">
            <div className="mx-auto w-full max-w-360 space-y-4 p-4">
              <Card className="gap-0 py-4">
                <CardContent className="flex flex-col gap-4 px-4 sm:flex-row sm:items-center">
                  <Avatar className="size-12 rounded-lg after:rounded-lg">
                    {namespaceObj?.avatar && (
                      <AvatarImage
                        src={namespaceObj.avatar}
                        alt={namespaceObj.name}
                        className="rounded-lg"
                      />
                    )}
                    <AvatarFallback className="rounded-lg text-base">
                      {(namespaceObj?.name || namespace || "?").charAt(0).toUpperCase()}
                    </AvatarFallback>
                  </Avatar>
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <h2 className="truncate text-lg font-semibold">
                        {namespaceObj?.name || namespace}
                      </h2>
                      {namespaceObj && <Badge variant="outline">{visibility}</Badge>}
                      {namespaceObj?.proxy_enabled && (
                        <Badge variant="outline">{t("namespace.summary.proxyEnabled")}</Badge>
                      )}
                    </div>
                    <p className="mt-1 text-sm text-muted-foreground">
                      {namespaceObj?.description || "-"}
                    </p>
                    {namespaceObj && (
                      <div className="mt-1.5 flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
                        <span>
                          {t("namespace.summary.created")}{" "}
                          <RelativeTime time={namespaceObj.created_at} />
                        </span>
                        <span>
                          {t("namespace.summary.updated")}{" "}
                          <RelativeTime time={namespaceObj.updated_at} />
                        </span>
                      </div>
                    )}
                  </div>
                </CardContent>
              </Card>

              <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
                <SummaryCard
                  icon={Boxes}
                  label={t("namespace.summary.repositories")}
                  value={formatQuota(
                    namespaceObj?.repository_count ?? 0,
                    namespaceObj?.repository_limit ?? 0,
                  )}
                />
                <SummaryCard
                  icon={Tags}
                  label={t("namespace.summary.tags")}
                  value={formatQuota(namespaceObj?.tag_count ?? 0, namespaceObj?.tag_limit ?? 0)}
                />
                <SummaryCard
                  icon={HardDrive}
                  label={t("namespace.summary.storage")}
                  value={
                    storageLimit > 0
                      ? `${formatBytes(storageSize)} / ${formatBytes(storageLimit)}`
                      : formatBytes(storageSize)
                  }
                  footer={
                    storagePercent !== undefined ? (
                      <div className="space-y-1">
                        <div className="h-1.5 w-full overflow-hidden rounded-full bg-muted">
                          <div
                            className="h-full rounded-full bg-primary transition-all"
                            style={{ width: `${storagePercent}%` }}
                          />
                        </div>
                        <span>{storagePercent.toFixed(1)}%</span>
                      </div>
                    ) : (
                      t("namespace.summary.limitUnlimited")
                    )
                  }
                />
                <SummaryCard
                  icon={Activity}
                  label={t("namespace.summary.activity")}
                  value={`${formatCount(activity.push)} / ${formatCount(activity.pull)}`}
                  footer={
                    <div className="flex items-center justify-between">
                      <span>
                        {t("namespace.summary.pushes")}: {formatCount(activity.push)}
                      </span>
                      <span>
                        {t("namespace.summary.pulls")}: {formatCount(activity.pull)}
                      </span>
                    </div>
                  }
                />
              </div>

              <Card className="gap-0 py-4">
                <CardHeader className="flex flex-row items-center justify-between px-4">
                  <CardTitle>{t("namespace.summary.overview")}</CardTitle>
                  {!editorState && (
                    <Button variant="outline" size="sm" onClick={() => setEditorState(true)}>
                      <SquarePen />
                      {t("namespace.summary.edit")}
                    </Button>
                  )}
                </CardHeader>
                <CardContent className="px-4 pt-3">
                  {editorState ? (
                    <div className="editor min-h-64">
                      <Editor
                        placeholder={t("namespace.summary.placeholder")}
                        value={overview}
                        plugins={[gfm()]}
                        onChange={(e) => setOverview(e)}
                      />
                    </div>
                  ) : overview?.length === 0 ? (
                    <span className="text-sm text-muted-foreground">
                      {t("namespace.summary.noDescription")}
                    </span>
                  ) : (
                    <Viewer plugins={[gfm()]} value={overview} />
                  )}
                </CardContent>
                {editorState && (
                  <div className="mt-4 flex items-center justify-end gap-2 border-t border-border px-4 pt-3">
                    <Button variant="outline" onClick={() => setEditorState(false)}>
                      {t("common.cancel")}
                    </Button>
                    <Button onClick={updateNamespace}>{t("common.update")}</Button>
                  </div>
                )}
              </Card>
            </div>
          </div>
        </div>
      </div>
    </Fragment>
  );
}
