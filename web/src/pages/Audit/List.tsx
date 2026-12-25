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

import { CalendarDate } from "@internationalized/date";
import axios from "axios";
import { Calendar as CalendarIcon, Clock2Icon, Download, RotateCcw, Search } from "lucide-react";
import { Fragment, useCallback, useEffect, useMemo, useState } from "react";
import { I18nProvider, type DateRange } from "react-aria-components";
import { Helmet, HelmetProvider } from "react-helmet-async";
import { useLocation, useParams } from "react-router-dom";

import Header from "@/components/Header";
import Menu from "@/components/Menu";
import Notification from "@/components/Notification";
import Pagination from "@/components/Pagination";
import RelativeTime from "@/components/RelativeTime";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardFooter } from "@/components/ui/card";
import { RangeCalendar } from "@/components/ui/calendar";
import {
  Field,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from "@/components/ui/input-group";
import { Label } from "@/components/ui/label";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { useNamespaceId } from "@/hooks/useNamespaceId";
import { useTranslation } from "@/i18n/useTranslation";
import { IAuditItem, IAuditList, IHTTPError, INamespaceList } from "@/interfaces";

type AppliedFilters = {
  username: string;
  namespaceId: string;
  method: string;
  statusCode: string;
  startAt: string;
  endAt: string;
};

const emptyFilters: AppliedFilters = {
  username: "",
  namespaceId: "all",
  method: "all",
  statusCode: "",
  startAt: "",
  endAt: "",
};

const methods = ["GET", "POST", "PUT", "DELETE", "PATCH", "HEAD"];

function statusVariant(statusCode: number): "default" | "secondary" | "outline" | "destructive" {
  if (statusCode >= 500) return "destructive";
  if (statusCode >= 400) return "secondary";
  if (statusCode >= 300) return "outline";
  return "default";
}

function toMillis(value: string): string {
  if (value === "") return "";
  const time = new Date(value).getTime();
  return Number.isNaN(time) ? "" : String(time);
}

function toCalendarDate(value: string): CalendarDate | undefined {
  const match = /^(\d{4})-(\d{2})-(\d{2})/.exec(value);
  if (!match) return undefined;
  const [, year, month, day] = match;
  return new CalendarDate(Number(year), Number(month), Number(day));
}

function formatDateTime(value: string): string {
  return value.slice(0, 16).replace("T", " ");
}

function DateTimeRangeField({
  id,
  label,
  start,
  end,
  placeholder,
  onChange,
}: {
  id: string;
  label: string;
  start: string;
  end: string;
  placeholder: string;
  onChange: (start: string, end: string) => void;
}) {
  const { locale, t } = useTranslation();
  const [open, setOpen] = useState(false);
  const startDate = toCalendarDate(start);
  const endDate = toCalendarDate(end);
  const startTime = start.length >= 16 ? start.slice(11, 16) : "00:00";
  const endTime = end.length >= 16 ? end.slice(11, 16) : "23:59";
  const rangeValue = startDate
    ? { start: startDate, end: endDate ?? startDate }
    : endDate
      ? { start: endDate, end: endDate }
      : undefined;
  const display = start === "" && end === ""
    ? placeholder
    : `${start === "" ? "..." : formatDateTime(start)} - ${end === "" ? "..." : formatDateTime(end)}`;

  const applyRange = (next: DateRange | null) => {
    if (next === null) {
      onChange("", "");
      return;
    }
    const nextStart = next.start.toString();
    const nextEnd = next.end ? next.end.toString() : nextStart;
    onChange(`${nextStart}T${startTime}`, `${nextEnd}T${endTime}`);
  };

  const applyStartTime = (next: string) => {
    if (!startDate) return;
    onChange(`${startDate.toString()}T${next}`, end);
  };

  const applyEndTime = (next: string) => {
    if (!endDate) return;
    onChange(start, `${endDate.toString()}T${next}`);
  };

  const hasRange = startDate !== undefined || endDate !== undefined;

  return (
    <div className="relative flex items-center sm:col-span-2 xl:col-span-2">
      <Label
        htmlFor={id}
        className="floating-label absolute -top-2 left-2 inline-block px-1 text-xs font-medium text-foreground z-10"
      >
        {label}
      </Label>
      <Popover open={open} onOpenChange={setOpen}>
        <PopoverTrigger
          render={
            <button
              id={id}
              type="button"
              className="flex h-10 w-full items-center rounded-lg border border-input bg-transparent px-3 pr-10 text-left text-base transition-colors outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 md:text-sm dark:bg-input/30"
            >
              <span className={start === "" && end === "" ? "truncate text-muted-foreground" : "truncate"}>
                {display}
              </span>
            </button>
          }
        />
        <CalendarIcon className="pointer-events-none absolute right-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
        <PopoverContent align="start" className="w-auto max-w-[calc(100vw-2rem)] bg-transparent p-0 shadow-none ring-0">
          <Card size="sm" className="mx-auto w-fit max-w-full">
            <CardContent className="px-0">
              <I18nProvider locale={locale}>
                <RangeCalendar
                  aria-label={label}
                  numberOfMonths={2}
                  value={rangeValue}
                  onChange={applyRange}
                  className="p-0"
                />
              </I18nProvider>
            </CardContent>
            <CardFooter className="border-t bg-card p-3">
              <FieldGroup className="grid grid-cols-2 gap-3">
                <Field className="gap-1">
                  <FieldLabel htmlFor={`${id}-start`} className="text-xs text-muted-foreground">
                    {t("audit.startTime")}
                  </FieldLabel>
                  <InputGroup>
                    <InputGroupInput
                      id={`${id}-start`}
                      type="time"
                      step={60}
                      value={startTime}
                      disabled={!hasRange}
                      onChange={(e) => applyStartTime(e.target.value)}
                      className="appearance-none [&::-webkit-calendar-picker-indicator]:hidden [&::-webkit-calendar-picker-indicator]:appearance-none"
                    />
                    <InputGroupAddon>
                      <Clock2Icon className="text-muted-foreground" />
                    </InputGroupAddon>
                  </InputGroup>
                </Field>
                <Field className="gap-1">
                  <FieldLabel htmlFor={`${id}-end`} className="text-xs text-muted-foreground">
                    {t("audit.endTime")}
                  </FieldLabel>
                  <InputGroup>
                    <InputGroupInput
                      id={`${id}-end`}
                      type="time"
                      step={60}
                      value={endTime}
                      disabled={!hasRange}
                      onChange={(e) => applyEndTime(e.target.value)}
                      className="appearance-none [&::-webkit-calendar-picker-indicator]:hidden [&::-webkit-calendar-picker-indicator]:appearance-none"
                    />
                    <InputGroupAddon>
                      <Clock2Icon className="text-muted-foreground" />
                    </InputGroupAddon>
                  </InputGroup>
                </Field>
              </FieldGroup>
            </CardFooter>
          </Card>
        </PopoverContent>
      </Popover>
    </div>
  );
}

export default function AuditList({ localServer }: { localServer: string }) {
  const { t } = useTranslation();
  const location = useLocation();
  const { namespace } = useParams<{ namespace: string }>();
  const isSettings = location.pathname.startsWith("/settings");
  const namespaceId = useNamespaceId(localServer);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [items, setItems] = useState<IAuditItem[]>([]);
  const [namespaces, setNamespaces] = useState<INamespaceList["items"]>([]);
  const [draftFilters, setDraftFilters] = useState<AppliedFilters>(emptyFilters);
  const [filters, setFilters] = useState<AppliedFilters>(emptyFilters);
  const limit = 20;

  useEffect(() => {
    if (isSettings) {
      axios.get(`${localServer}/api/v1/namespaces/?limit=100&page=1`)
        .then((response) => {
          if (response.status === 200) {
            setNamespaces((response.data as INamespaceList).items ?? []);
          }
        })
        .catch(() => {});
    }
  }, [isSettings, localServer]);

  const namespaceNames = useMemo(() => {
    const map = new Map<string, string>();
    namespaces.forEach((item) => map.set(item.id, item.name));
    return map;
  }, [namespaces]);

  const fetchAudit = useCallback(() => {
    if (!isSettings && namespaceId === "") {
      return;
    }
    const params: Record<string, string | number> = { page, limit };
    if (filters.username.trim() !== "") params.username = filters.username.trim();
    if (filters.method !== "all") params.http_method = filters.method;
    if (filters.statusCode.trim() !== "") params.status_code = filters.statusCode.trim();
    const startAt = toMillis(filters.startAt);
    const endAt = toMillis(filters.endAt);
    if (startAt !== "") params.start_at = startAt;
    if (endAt !== "") params.end_at = endAt;
    if (isSettings) {
      if (filters.namespaceId !== "all") params.namespace_id = filters.namespaceId;
    } else {
      params.namespace_id = namespaceId;
    }
    const url = isSettings
      ? `${localServer}/api/v1/audits/`
      : `${localServer}/api/v1/namespaces/${namespaceId}/audits/`;
    axios.get(url, { params })
      .then((response) => {
        if (response.status === 200) {
          const data = response.data as IAuditList;
          setItems(data.items ?? []);
          setTotal(data.total ?? 0);
        } else {
          const error = response.data as IHTTPError;
          Notification({ level: "warning", title: error?.title, message: error?.description });
        }
      })
      .catch((error) => {
        const errorcode = error.response?.data as IHTTPError;
        Notification({
          level: "warning",
          title: errorcode?.title ?? t("common.failed"),
          message: errorcode?.description ?? String(error),
        });
      });
  }, [filters, isSettings, limit, localServer, namespaceId, page, t]);

  useEffect(() => {
    fetchAudit();
  }, [fetchAudit]);

  const applyFilters = () => {
    setPage(1);
    setFilters({ ...draftFilters });
  };

  const resetFilters = () => {
    setPage(1);
    setDraftFilters({ ...emptyFilters });
    setFilters({ ...emptyFilters });
  };

  const exportCSV = () => {
    if (!isSettings && namespaceId === "") {
      return;
    }
    const params: Record<string, string | number> = {};
    if (filters.username.trim() !== "") params.username = filters.username.trim();
    if (filters.method !== "all") params.http_method = filters.method;
    if (filters.statusCode.trim() !== "") params.status_code = filters.statusCode.trim();
    const startAt = toMillis(filters.startAt);
    const endAt = toMillis(filters.endAt);
    if (startAt !== "") params.start_at = startAt;
    if (endAt !== "") params.end_at = endAt;
    if (isSettings) {
      if (filters.namespaceId !== "all") params.namespace_id = filters.namespaceId;
    } else {
      params.namespace_id = namespaceId;
    }
    const url = isSettings
      ? `${localServer}/api/v1/audits/export`
      : `${localServer}/api/v1/namespaces/${namespaceId}/audits/export`;
    axios.get(url, { params, responseType: "blob" })
      .then((response) => {
        if (response.status !== 200) {
          Notification({ level: "warning", title: t("audit.exportFailed"), message: String(response.status) });
          return;
        }
        const blob = new Blob([response.data], { type: "text/csv;charset=utf-8" });
        const objectURL = URL.createObjectURL(blob);
        const link = document.createElement("a");
        link.href = objectURL;
        link.download = isSettings ? "audits.csv" : "namespace-audits.csv";
        document.body.appendChild(link);
        link.click();
        document.body.removeChild(link);
        URL.revokeObjectURL(objectURL);
      })
      .catch((error) => {
        const errorcode = error.response?.data as IHTTPError;
        Notification({
          level: "warning",
          title: errorcode?.title ?? t("audit.exportFailed"),
          message: errorcode?.description ?? String(error),
        });
      });
  };

  const namespaceItems = useMemo(() => {
    const result: Record<string, string> = { all: t("audit.allNamespaces") };
    namespaces.forEach((item) => { result[item.id] = item.name; });
    return result;
  }, [namespaces, t]);

  return (
    <Fragment>
      <HelmetProvider>
        <Helmet>
          <title>{`sigma - ${t("menu.audit")}`}</title>
        </Helmet>
      </HelmetProvider>
      <div className="min-h-screen flex overflow-hidden bg-background">
        <Menu
          localServer={localServer}
          item={isSettings ? "audits" : "repositories"}
          namespace={namespace}
          namespace_id={namespaceId}
        />
        <div className="flex flex-col w-0 flex-1 overflow-hidden h-screen">
          <main className="relative z-0 focus:outline-none">
            <Header title={isSettings ? t("header.settingAudit") : t("header.namespaceAudit")} />
          </main>
          <div className="flex flex-1 flex-col overflow-hidden">
            <div className="p-4">
              <div className={`grid gap-3 sm:grid-cols-2 ${isSettings ? "xl:grid-cols-6" : "xl:grid-cols-5"}`}>
                {isSettings && (
                  <div className="relative flex items-center">
                    <Label
                      htmlFor="auditNamespace"
                      className="floating-label absolute -top-2 left-2 inline-block px-1 text-xs font-medium text-foreground z-10"
                    >
                      {t("audit.namespace")}
                    </Label>
                    <Select
                      value={draftFilters.namespaceId}
                      items={namespaceItems}
                      onValueChange={(value) => {
                        if (value) setDraftFilters({ ...draftFilters, namespaceId: value });
                      }}
                    >
                      <SelectTrigger id="auditNamespace" className="h-10! w-full pl-3"><SelectValue /></SelectTrigger>
                      <SelectContent className="min-w-0">
                        <SelectItem value="all">{t("audit.allNamespaces")}</SelectItem>
                        {namespaces.map((item) => (
                          <SelectItem key={item.id} value={item.id}>{item.name}</SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  </div>
                )}
                <div className="relative flex items-center">
                  <Label
                    htmlFor="auditUsername"
                    className="floating-label absolute -top-2 left-2 inline-block px-1 text-xs font-medium text-foreground z-10"
                  >
                    {t("audit.username")}
                  </Label>
                  <Input
                    id="auditUsername"
                    className="h-10"
                    value={draftFilters.username}
                    onChange={(e) => setDraftFilters({ ...draftFilters, username: e.target.value })}
                    placeholder={t("audit.usernamePlaceholder")}
                    onKeyDown={(e) => { if (e.key === "Enter") applyFilters(); }}
                  />
                </div>
                <div className="relative flex items-center">
                  <Label
                    htmlFor="auditMethod"
                    className="floating-label absolute -top-2 left-2 inline-block px-1 text-xs font-medium text-foreground z-10"
                  >
                    {t("audit.method")}
                  </Label>
                  <Select
                    value={draftFilters.method}
                    items={{ all: t("audit.allMethods"), ...Object.fromEntries(methods.map((m) => [m, m])) }}
                    onValueChange={(value) => {
                      if (value) setDraftFilters({ ...draftFilters, method: value });
                    }}
                  >
                    <SelectTrigger id="auditMethod" className="h-10! w-full pl-3"><SelectValue /></SelectTrigger>
                    <SelectContent className="min-w-0">
                      <SelectItem value="all">{t("audit.allMethods")}</SelectItem>
                      {methods.map((method) => (
                        <SelectItem key={method} value={method}>{method}</SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>
                <div className="relative flex items-center">
                  <Label
                    htmlFor="auditStatusCode"
                    className="floating-label absolute -top-2 left-2 inline-block px-1 text-xs font-medium text-foreground z-10"
                  >
                    {t("audit.statusCode")}
                  </Label>
                  <Input
                    id="auditStatusCode"
                    type="number"
                    className="h-10"
                    value={draftFilters.statusCode}
                    onChange={(e) => setDraftFilters({ ...draftFilters, statusCode: e.target.value })}
                    placeholder={t("audit.statusCodePlaceholder")}
                    onKeyDown={(e) => { if (e.key === "Enter") applyFilters(); }}
                  />
                </div>
                <DateTimeRangeField
                  id="auditTimeRange"
                  label={t("audit.timeRange")}
                  placeholder={t("audit.timeRangePlaceholder")}
                  start={draftFilters.startAt}
                  end={draftFilters.endAt}
                  onChange={(start, end) => setDraftFilters({ ...draftFilters, startAt: start, endAt: end })}
                />
              </div>
              <div className="mt-3 flex flex-wrap items-center justify-end gap-2">
                <Button variant="outline" onClick={resetFilters}>
                  <RotateCcw />
                  {t("audit.reset")}
                </Button>
                <Button onClick={applyFilters}>
                  <Search />
                  {t("audit.search")}
                </Button>
                <Button variant="outline" onClick={exportCSV}>
                  <Download />
                  {t("audit.export")}
                </Button>
              </div>
            </div>
            <div className="min-h-0 flex-1 overflow-hidden **:data-[slot=table-container]:h-full **:data-[slot=table-container]:overflow-y-auto">
              <Table>
                <TableHeader className="[&_th]:font-normal">
                  <TableRow>
                    <TableHead>{t("audit.time")}</TableHead>
                    <TableHead>{t("audit.user")}</TableHead>
                    {isSettings && <TableHead>{t("audit.namespace")}</TableHead>}
                    <TableHead>{t("audit.method")}</TableHead>
                    <TableHead>{t("audit.path")}</TableHead>
                    <TableHead>{t("audit.status")}</TableHead>
                    <TableHead>{t("audit.clientIp")}</TableHead>
                    <TableHead>{t("audit.latency")}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {items.map((item) => (
                    <TableRow key={item.id}>
                      <TableCell className="whitespace-nowrap">
                        <RelativeTime time={item.created_at} fallback={item.created_at} />
                      </TableCell>
                      <TableCell>
                        <div className="flex flex-col">
                          <span>{item.username || "-"}</span>
                          {item.user_role && <span className="text-xs text-muted-foreground">{item.user_role}</span>}
                        </div>
                      </TableCell>
                      {isSettings && (
                        <TableCell>
                          {item.namespace_id ? namespaceNames.get(item.namespace_id) ?? item.namespace_id : "-"}
                        </TableCell>
                      )}
                      <TableCell>
                        <Badge variant="outline">{item.method}</Badge>
                      </TableCell>
                      <TableCell className="max-w-80 truncate" title={`${item.path}${item.query ? `?${item.query}` : ""}`}>
                        <span className="font-mono text-xs">{item.path}</span>
                      </TableCell>
                      <TableCell>
                        <Badge variant={statusVariant(item.status_code)}>{item.status_code}</Badge>
                      </TableCell>
                      <TableCell className="whitespace-nowrap">{item.client_ip || "-"}</TableCell>
                      <TableCell className="whitespace-nowrap tabular-nums">{item.latency_ms} ms</TableCell>
                    </TableRow>
                  ))}
                  {items.length === 0 && (
                    <TableRow>
                      <TableCell colSpan={isSettings ? 8 : 7} className="py-8 text-center text-muted-foreground">
                        {t("audit.noRecords")}
                      </TableCell>
                    </TableRow>
                  )}
                </TableBody>
              </Table>
            </div>
            <Pagination limit={limit} page={page} total={total} setPage={setPage} />
          </div>
        </div>
      </div>
    </Fragment>
  );
}
