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
import {
  EllipsisVertical,
  History,
  Info,
  ListChecks,
  Plus,
  RotateCcw,
  SquarePen,
  Trash2,
  Zap,
} from "lucide-react";
import { Fragment, useCallback, useEffect, useMemo, useState } from "react";
import { Helmet, HelmetProvider } from "react-helmet-async";

import Header from "@/components/Header";
import Menu from "@/components/Menu";
import Notification from "@/components/Notification";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { useTranslation } from "@/i18n/useTranslation";
import type {
  IHTTPError,
  INamespaceList,
  IRegistryEndpointItem,
  IRegistryEndpointList,
  IReplicationRuleItem,
  IReplicationRuleList,
  IReplicationRunItem,
  IReplicationRunList,
  IReplicationTaskItem,
  IReplicationTaskList,
  ReplicationTriggerMode,
} from "@/interfaces";

type RuleForm = {
  id: string;
  name: string;
  namespaceId: string;
  sourceEndpointId: string;
  destEndpointId: string;
  triggerMode: ReplicationTriggerMode;
  cron: string;
  filterRepo: string;
  filterTag: string;
  filterLabels: string;
  override: boolean;
  prune: boolean;
  enabled: boolean;
};

const emptyForm: RuleForm = {
  id: "",
  name: "",
  namespaceId: "",
  sourceEndpointId: "local",
  destEndpointId: "",
  triggerMode: "manual",
  cron: "",
  filterRepo: "",
  filterTag: "",
  filterLabels: "",
  override: true,
  prune: false,
  enabled: true,
};

function showError(error: unknown) {
  const err = error as { response?: { data?: IHTTPError }; data?: IHTTPError };
  const errcode = err.response?.data ?? err.data;
  Notification({
    level: "warning",
    title: errcode?.title ?? "Request failed",
    message: errcode?.description ?? String(error),
  });
}

function statusVariant(status: string): "default" | "secondary" | "outline" | "destructive" {
  switch (status) {
    case "Success":
      return "default";
    case "Failed":
      return "destructive";
    case "PartialFailed":
    case "Doing":
      return "secondary";
    default:
      return "outline";
  }
}

function statusLabel(t: ReturnType<typeof useTranslation>["t"], status: string) {
  switch (status) {
    case "Pending":
      return t("replication.statusPending");
    case "Doing":
      return t("replication.statusDoing");
    case "Success":
      return t("replication.statusSuccess");
    case "PartialFailed":
      return t("replication.statusPartialFailed");
    case "Failed":
      return t("replication.statusFailed");
    default:
      return status;
  }
}

function actionLabel(t: ReturnType<typeof useTranslation>["t"], action: string) {
  switch (action) {
    case "push":
      return t("replication.actionPush");
    case "delete":
      return t("replication.actionDelete");
    default:
      return action;
  }
}

function FieldLabel({
  children,
  required = false,
  hint,
  htmlFor,
}: {
  children: string;
  required?: boolean;
  hint: string;
  htmlFor?: string;
}) {
  const { t } = useTranslation();
  return (
    <Label htmlFor={htmlFor} className="flex items-center gap-1">
      {required && <span className="text-destructive">*</span>}
      {children}
      <Tooltip>
        <TooltipTrigger className="inline-flex shrink-0 text-muted-foreground transition-colors hover:text-foreground focus-visible:text-foreground focus-visible:outline-none">
          <Info className="size-3.5" aria-hidden="true" />
          <span className="sr-only">{t("replication.info")}</span>
        </TooltipTrigger>
        <TooltipContent className="max-w-sm">{hint}</TooltipContent>
      </Tooltip>
    </Label>
  );
}

export default function ReplicationRules({ localServer }: { localServer: string }) {
  const { t } = useTranslation();
  const [rules, setRules] = useState<IReplicationRuleItem[]>([]);
  const [namespaces, setNamespaces] = useState<INamespaceList["items"]>([]);
  const [endpoints, setEndpoints] = useState<IRegistryEndpointItem[]>([]);
  const [modalOpen, setModalOpen] = useState(false);
  const [form, setForm] = useState<RuleForm>(emptyForm);
  const [runsOpen, setRunsOpen] = useState(false);
  const [runsRule, setRunsRule] = useState<IReplicationRuleItem | null>(null);
  const [runs, setRuns] = useState<IReplicationRunItem[]>([]);
  const [selectedRunId, setSelectedRunId] = useState("");
  const [tasks, setTasks] = useState<IReplicationTaskItem[]>([]);

  const namespaceNames = useMemo(() => {
    const map = new Map<string, string>();
    namespaces.forEach((item) => map.set(item.id, item.name));
    return map;
  }, [namespaces]);

  const endpointNames = useMemo(() => {
    const map = new Map<string, string>();
    endpoints.forEach((item) => map.set(item.id, item.name));
    return map;
  }, [endpoints]);

  const fetchRules = useCallback(() => {
    axios
      .get(`${localServer}/api/v1/replication/rules/?limit=100&page=1`)
      .then((response) => {
        if (response.status === 200) {
          setRules((response.data as IReplicationRuleList).items ?? []);
        } else {
          showError(response);
        }
      })
      .catch(showError);
  }, [localServer]);

  const fetchOptions = useCallback(() => {
    axios
      .get(`${localServer}/api/v1/namespaces/?limit=100&page=1`)
      .then((response) => {
        if (response.status === 200) {
          setNamespaces((response.data as INamespaceList).items ?? []);
        }
      })
      .catch(showError);
    axios
      .get(`${localServer}/api/v1/endpoints/?limit=100&page=1`)
      .then((response) => {
        if (response.status === 200) {
          setEndpoints((response.data as IRegistryEndpointList).items ?? []);
        }
      })
      .catch(showError);
  }, [localServer]);

  useEffect(() => {
    fetchRules();
    fetchOptions();
  }, [fetchRules, fetchOptions]);

  const openCreate = () => {
    setForm({
      ...emptyForm,
      namespaceId: namespaces[0]?.id ?? "",
      destEndpointId: endpoints[0]?.id ?? "",
    });
    setModalOpen(true);
  };

  const openEdit = (item: IReplicationRuleItem) => {
    setForm({
      id: item.id,
      name: item.name,
      namespaceId: item.namespace_id,
      sourceEndpointId: item.source_endpoint_id ?? "local",
      destEndpointId: item.dest_endpoint_id,
      triggerMode: item.trigger_mode,
      cron: item.cron ?? "",
      filterRepo: item.filter_repo ?? "",
      filterTag: item.filter_tag ?? "",
      filterLabels: item.filter_labels ?? "",
      override: item.override,
      prune: item.prune,
      enabled: item.enabled,
    });
    setModalOpen(true);
  };

  const save = () => {
    if (form.name.trim().length < 2 || form.namespaceId === "" || form.destEndpointId === "") {
      Notification({
        level: "warning",
        title: t("common.formValidateFailed"),
        message: t("common.checkForm"),
      });
      return;
    }
    if (form.triggerMode === "scheduled" && form.cron.trim() === "") {
      Notification({
        level: "warning",
        title: t("common.formValidateFailed"),
        message: t("replication.cronRequired"),
      });
      return;
    }
    if (form.sourceEndpointId !== "local" && form.triggerMode === "event") {
      Notification({
        level: "warning",
        title: t("common.formValidateFailed"),
        message: t("replication.eventLocalOnly"),
      });
      return;
    }
    const payload: Record<string, unknown> = {
      name: form.name.trim(),
      namespace_id: form.namespaceId,
      source_endpoint_id: form.sourceEndpointId === "local" ? "" : form.sourceEndpointId,
      dest_endpoint_id: form.destEndpointId,
      trigger_mode: form.triggerMode,
      cron: form.cron.trim(),
      filter_repo: form.filterRepo.trim(),
      filter_tag: form.filterTag.trim(),
      filter_labels: form.filterLabels.trim(),
      override: form.override,
      prune: form.prune,
      enabled: form.enabled,
    };
    const request =
      form.id === ""
        ? axios.post(`${localServer}/api/v1/replication/rules/`, payload)
        : axios.put(`${localServer}/api/v1/replication/rules/${form.id}`, payload);
    request
      .then((response) => {
        if (response.status === 201 || response.status === 204) {
          setModalOpen(false);
          fetchRules();
        } else {
          showError(response);
        }
      })
      .catch(showError);
  };

  const remove = (item: IReplicationRuleItem) => {
    axios
      .delete(`${localServer}/api/v1/replication/rules/${item.id}`)
      .then((response) => {
        if (response.status === 204) {
          fetchRules();
        } else {
          showError(response);
        }
      })
      .catch(showError);
  };

  const fetchTasks = useCallback(
    (runId: string) => {
      if (runId === "") {
        setTasks([]);
        return;
      }
      axios
        .get(`${localServer}/api/v1/replication/runs/${runId}/tasks/?limit=100&page=1`)
        .then((response) => {
          if (response.status === 200) {
            setTasks((response.data as IReplicationTaskList).items ?? []);
          } else {
            showError(response);
          }
        })
        .catch(showError);
    },
    [localServer],
  );

  const fetchRuns = useCallback(
    (ruleId: string) => {
      axios
        .get(`${localServer}/api/v1/replication/runs/?rule_id=${ruleId}&limit=50&page=1`)
        .then((response) => {
          if (response.status === 200) {
            const items = (response.data as IReplicationRunList).items ?? [];
            setRuns(items);
            if (items.length > 0) {
              setSelectedRunId(items[0].id);
              fetchTasks(items[0].id);
            } else {
              setSelectedRunId("");
              setTasks([]);
            }
          } else {
            showError(response);
          }
        })
        .catch(showError);
    },
    [localServer, fetchTasks],
  );

  const openRuns = (item: IReplicationRuleItem) => {
    setRunsRule(item);
    setRunsOpen(true);
    setRuns([]);
    setTasks([]);
    setSelectedRunId("");
    fetchRuns(item.id);
  };

  const trigger = (item: IReplicationRuleItem) => {
    axios
      .post(`${localServer}/api/v1/replication/rules/${item.id}/trigger`)
      .then((response) => {
        if (response.status === 201) {
          Notification({
            level: "success",
            title: t("common.success"),
            message: t("replication.triggered", { name: item.name }),
          });
          fetchRules();
          if (runsOpen && runsRule?.id === item.id) {
            fetchRuns(item.id);
          }
        } else {
          showError(response);
        }
      })
      .catch(showError);
  };

  const retryTask = (task: IReplicationTaskItem) => {
    axios
      .post(`${localServer}/api/v1/replication/tasks/${task.id}/retry`)
      .then((response) => {
        if (response.status === 204) {
          if (runsRule) {
            fetchRuns(runsRule.id);
          }
          fetchTasks(selectedRunId);
        } else {
          showError(response);
        }
      })
      .catch(showError);
  };

  return (
    <Fragment>
      <HelmetProvider>
        <Helmet>
          <title>{`sigma - ${t("replication.pageTitle")}`}</title>
        </Helmet>
      </HelmetProvider>
      <div className="min-h-screen flex overflow-hidden bg-background">
        <Menu localServer={localServer} item="replication" />
        <div className="flex flex-col w-0 flex-1 overflow-hidden h-screen">
          <main className="relative z-0 focus:outline-none">
            <Header title={t("header.settingReplication")} />
            <div className="p-4 flex justify-end">
              <Button onClick={openCreate}>
                <Plus />
                {t("replication.create")}
              </Button>
            </div>
          </main>
          <div className="flex min-h-0 flex-1 overflow-hidden **:data-[slot=table-container]:h-full **:data-[slot=table-container]:overflow-y-auto">
            <div className="w-full">
              <Table>
                <TableHeader className="[&_th]:font-normal">
                  <TableRow>
                    <TableHead>{t("replication.name")}</TableHead>
                    <TableHead>{t("replication.namespace")}</TableHead>
                    <TableHead>{t("replication.sourceEndpoint")}</TableHead>
                    <TableHead>{t("replication.destinationEndpoint")}</TableHead>
                    <TableHead>{t("replication.triggerCol")}</TableHead>
                    <TableHead>{t("replication.statusCol")}</TableHead>
                    <TableHead className="w-24 text-center">{t("common.action")}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {rules.map((item) => (
                    <TableRow key={item.id}>
                      <TableCell>{item.name}</TableCell>
                      <TableCell>
                        {namespaceNames.get(item.namespace_id) ?? item.namespace_id}
                      </TableCell>
                      <TableCell>
                        {item.source_endpoint_id
                          ? (endpointNames.get(item.source_endpoint_id) ?? item.source_endpoint_id)
                          : t("replication.local")}
                      </TableCell>
                      <TableCell>
                        {endpointNames.get(item.dest_endpoint_id) ?? item.dest_endpoint_id}
                      </TableCell>
                      <TableCell>
                        <Badge variant="outline">{t(`replication.${item.trigger_mode}`)}</Badge>
                        {item.trigger_mode === "scheduled" && item.cron && (
                          <span className="ml-2 text-xs text-muted-foreground">{item.cron}</span>
                        )}
                      </TableCell>
                      <TableCell>
                        <Badge variant={item.enabled ? "default" : "secondary"}>
                          {item.enabled ? t("replication.enabled") : t("replication.disabled")}
                        </Badge>
                      </TableCell>
                      <TableCell className="w-24 text-center">
                        <div className="flex items-center justify-center">
                          <DropdownMenu>
                            <DropdownMenuTrigger
                              render={
                                <Button
                                  variant="ghost"
                                  size="icon-sm"
                                  className="size-8 text-muted-foreground data-popup-open:bg-muted"
                                >
                                  <EllipsisVertical />
                                  <span className="sr-only">{t("common.openOptions")}</span>
                                </Button>
                              }
                            />
                            <DropdownMenuContent align="end" className="w-36">
                              {item.trigger_mode !== "event" && (
                                <DropdownMenuItem onClick={() => trigger(item)}>
                                  <Zap />
                                  <span>{t("replication.trigger")}</span>
                                </DropdownMenuItem>
                              )}
                              <DropdownMenuItem onClick={() => openRuns(item)}>
                                <History />
                                <span>{t("replication.runs")}</span>
                              </DropdownMenuItem>
                              <DropdownMenuItem onClick={() => openEdit(item)}>
                                <SquarePen />
                                <span>{t("common.update")}</span>
                              </DropdownMenuItem>
                              <DropdownMenuItem variant="destructive" onClick={() => remove(item)}>
                                <Trash2 />
                                <span>{t("common.delete")}</span>
                              </DropdownMenuItem>
                            </DropdownMenuContent>
                          </DropdownMenu>
                        </div>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          </div>
        </div>
      </div>

      <Dialog open={modalOpen} onOpenChange={setModalOpen}>
        <DialogContent className="sm:max-w-xl">
          <DialogHeader>
            <DialogTitle>
              {form.id === "" ? t("replication.createTitle") : t("replication.updateTitle")}
            </DialogTitle>
          </DialogHeader>
          <div className="grid gap-4 py-4">
            <div className="grid gap-2">
              <FieldLabel required hint={t("replication.hint.name")}>
                {t("replication.name")}
              </FieldLabel>
              <Input
                value={form.name}
                onChange={(e) => setForm({ ...form, name: e.target.value })}
                placeholder={t("replication.namePlaceholder")}
              />
            </div>
            <div className="grid grid-cols-2 gap-4">
              <div className="grid gap-2">
                <FieldLabel required hint={t("replication.hint.namespace")}>
                  {t("replication.namespace")}
                </FieldLabel>
                <Select
                  value={form.namespaceId}
                  items={Object.fromEntries(namespaces.map((item) => [item.id, item.name]))}
                  onValueChange={(v) => {
                    if (v) setForm({ ...form, namespaceId: v });
                  }}
                >
                  <SelectTrigger className="w-full">
                    <SelectValue placeholder={t("replication.selectNamespace")} />
                  </SelectTrigger>
                  <SelectContent className="min-w-0">
                    {namespaces.map((item) => (
                      <SelectItem key={item.id} value={item.id}>
                        {item.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <div className="grid gap-2">
                <FieldLabel hint={t("replication.hint.triggerMode")}>
                  {t("replication.triggerMode")}
                </FieldLabel>
                <Select
                  value={form.triggerMode}
                  items={{
                    manual: t("replication.manual"),
                    scheduled: t("replication.scheduled"),
                    event: t("replication.event"),
                  }}
                  onValueChange={(v) => {
                    if (v) setForm({ ...form, triggerMode: v as ReplicationTriggerMode });
                  }}
                >
                  <SelectTrigger className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent className="min-w-0">
                    <SelectItem value="manual">{t("replication.manual")}</SelectItem>
                    <SelectItem value="scheduled">{t("replication.scheduled")}</SelectItem>
                    <SelectItem value="event">{t("replication.event")}</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>
            <div className="grid grid-cols-2 gap-4">
              <div className="grid gap-2">
                <FieldLabel hint={t("replication.hint.sourceEndpoint")}>
                  {t("replication.sourceEndpoint")}
                </FieldLabel>
                <Select
                  value={form.sourceEndpointId}
                  items={{
                    local: t("replication.local"),
                    ...Object.fromEntries(endpoints.map((item) => [item.id, item.name])),
                  }}
                  onValueChange={(v) => {
                    if (v) setForm({ ...form, sourceEndpointId: v });
                  }}
                >
                  <SelectTrigger className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent className="min-w-0">
                    <SelectItem value="local">{t("replication.local")}</SelectItem>
                    {endpoints.map((item) => (
                      <SelectItem key={item.id} value={item.id}>
                        {item.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <div className="grid gap-2">
                <FieldLabel required hint={t("replication.hint.destinationEndpoint")}>
                  {t("replication.destinationEndpoint")}
                </FieldLabel>
                <Select
                  value={form.destEndpointId}
                  items={Object.fromEntries(endpoints.map((item) => [item.id, item.name]))}
                  onValueChange={(v) => {
                    if (v) setForm({ ...form, destEndpointId: v });
                  }}
                >
                  <SelectTrigger className="w-full">
                    <SelectValue placeholder={t("replication.selectDestination")} />
                  </SelectTrigger>
                  <SelectContent className="min-w-0">
                    {endpoints.map((item) => (
                      <SelectItem key={item.id} value={item.id}>
                        {item.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            </div>
            {form.triggerMode === "scheduled" && (
              <div className="grid gap-2">
                <FieldLabel required hint={t("replication.hint.cron")}>
                  {t("replication.cron")}
                </FieldLabel>
                <Input
                  value={form.cron}
                  onChange={(e) => setForm({ ...form, cron: e.target.value })}
                  placeholder={t("replication.cronPlaceholder")}
                />
              </div>
            )}
            <div className="grid grid-cols-3 gap-4">
              <div className="grid gap-2">
                <FieldLabel hint={t("replication.hint.repositoryFilter")}>
                  {t("replication.repositoryFilter")}
                </FieldLabel>
                <Input
                  value={form.filterRepo}
                  onChange={(e) => setForm({ ...form, filterRepo: e.target.value })}
                  placeholder={t("replication.repoFilterPlaceholder")}
                />
              </div>
              <div className="grid gap-2">
                <FieldLabel hint={t("replication.hint.tagFilter")}>
                  {t("replication.tagFilter")}
                </FieldLabel>
                <Input
                  value={form.filterTag}
                  onChange={(e) => setForm({ ...form, filterTag: e.target.value })}
                  placeholder={t("replication.tagFilterPlaceholder")}
                />
              </div>
              <div className="grid gap-2">
                <FieldLabel hint={t("replication.hint.labelFilter")}>
                  {t("replication.labelFilter")}
                </FieldLabel>
                <Input
                  value={form.filterLabels}
                  onChange={(e) => setForm({ ...form, filterLabels: e.target.value })}
                />
              </div>
            </div>
            <div className="grid gap-3">
              <div className="flex items-center justify-between">
                <FieldLabel htmlFor="replicationOverride" hint={t("replication.hint.override")}>
                  {t("replication.override")}
                </FieldLabel>
                <Switch
                  id="replicationOverride"
                  checked={form.override}
                  onCheckedChange={(v) => setForm({ ...form, override: v })}
                />
              </div>
              <div className="flex items-center justify-between">
                <FieldLabel htmlFor="replicationPrune" hint={t("replication.hint.prune")}>
                  {t("replication.prune")}
                </FieldLabel>
                <Switch
                  id="replicationPrune"
                  checked={form.prune}
                  onCheckedChange={(v) => setForm({ ...form, prune: v })}
                />
              </div>
              <div className="flex items-center justify-between">
                <FieldLabel htmlFor="replicationEnabled" hint={t("replication.hint.enabled")}>
                  {t("replication.enabled")}
                </FieldLabel>
                <Switch
                  id="replicationEnabled"
                  checked={form.enabled}
                  onCheckedChange={(v) => setForm({ ...form, enabled: v })}
                />
              </div>
            </div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setModalOpen(false)}>
              {t("common.cancel")}
            </Button>
            <Button onClick={save}>{t("common.save")}</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={runsOpen} onOpenChange={setRunsOpen}>
        <DialogContent className="sm:max-w-4xl">
          <DialogHeader>
            <DialogTitle>
              {t("replication.runsTitle")}
              {runsRule ? ` - ${runsRule.name}` : ""}
            </DialogTitle>
          </DialogHeader>
          <div className="grid gap-4 py-2">
            <div className="max-h-64 overflow-hidden **:data-[slot=table-container]:max-h-64 **:data-[slot=table-container]:overflow-y-auto">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t("replication.triggerCol")}</TableHead>
                    <TableHead>{t("replication.statusCol")}</TableHead>
                    <TableHead>{t("replication.successCol")}</TableHead>
                    <TableHead>{t("replication.failedCol")}</TableHead>
                    <TableHead>{t("replication.startedCol")}</TableHead>
                    <TableHead className="w-20 text-center">{t("replication.tasksCol")}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {runs.map((run) => (
                    <TableRow
                      key={run.id}
                      className={selectedRunId === run.id ? "bg-muted/50" : ""}
                    >
                      <TableCell>{t(`replication.${run.trigger}`)}</TableCell>
                      <TableCell>
                        <Badge variant={statusVariant(run.status)}>
                          {statusLabel(t, run.status)}
                        </Badge>
                      </TableCell>
                      <TableCell>{run.success_count}</TableCell>
                      <TableCell>{run.failed_count}</TableCell>
                      <TableCell>{run.created_at}</TableCell>
                      <TableCell className="text-center">
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          onClick={() => {
                            setSelectedRunId(run.id);
                            fetchTasks(run.id);
                          }}
                        >
                          <ListChecks />
                        </Button>
                      </TableCell>
                    </TableRow>
                  ))}
                  {runs.length === 0 && (
                    <TableRow>
                      <TableCell colSpan={6} className="text-center text-muted-foreground">
                        {t("replication.noRuns")}
                      </TableCell>
                    </TableRow>
                  )}
                </TableBody>
              </Table>
            </div>
            <div className="max-h-64 overflow-hidden **:data-[slot=table-container]:max-h-64 **:data-[slot=table-container]:overflow-y-auto">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t("replication.actionCol")}</TableHead>
                    <TableHead>{t("replication.repositoryCol")}</TableHead>
                    <TableHead>{t("replication.tagCol")}</TableHead>
                    <TableHead>{t("replication.statusCol")}</TableHead>
                    <TableHead>{t("replication.messageCol")}</TableHead>
                    <TableHead className="w-16 text-center">{t("replication.retryCol")}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {tasks.map((task) => (
                    <TableRow key={task.id}>
                      <TableCell>{actionLabel(t, task.action)}</TableCell>
                      <TableCell>{task.repository}</TableCell>
                      <TableCell>{task.tag}</TableCell>
                      <TableCell>
                        <Badge variant={statusVariant(task.status)}>
                          {statusLabel(t, task.status)}
                        </Badge>
                      </TableCell>
                      <TableCell
                        className="max-w-64 truncate text-muted-foreground"
                        title={task.message ?? ""}
                      >
                        {task.message ?? "-"}
                      </TableCell>
                      <TableCell className="text-center">
                        {task.status === "Failed" && (
                          <Button variant="ghost" size="icon-sm" onClick={() => retryTask(task)}>
                            <RotateCcw />
                          </Button>
                        )}
                      </TableCell>
                    </TableRow>
                  ))}
                  {tasks.length === 0 && (
                    <TableRow>
                      <TableCell colSpan={6} className="text-center text-muted-foreground">
                        {t("replication.selectRun")}
                      </TableCell>
                    </TableRow>
                  )}
                </TableBody>
              </Table>
            </div>
          </div>
        </DialogContent>
      </Dialog>
    </Fragment>
  );
}
