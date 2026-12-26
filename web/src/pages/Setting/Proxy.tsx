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
import { EllipsisVertical, Plus, SquarePen, Trash2, Zap } from "lucide-react";
import { Fragment, useCallback, useEffect, useState } from "react";
import { Helmet, HelmetProvider } from "react-helmet-async";

import Header from "@/components/Header";
import Menu from "@/components/Menu";
import Notification from "@/components/Notification";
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
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { useTranslation } from "@/i18n/useTranslation";
import { IHTTPError, IRegistryEndpointItem, IRegistryEndpointList } from "@/interfaces";

type UpstreamForm = {
  id: string;
  name: string;
  endpoint: string;
  authType: "basic" | "token";
  username: string;
  password: string;
  token: string;
  tlsVerify: boolean;
  retryCount: number;
  hasPassword: boolean;
  hasToken: boolean;
};

const emptyForm: UpstreamForm = {
  id: "",
  name: "",
  endpoint: "https://registry-1.docker.io",
  authType: "basic",
  username: "",
  password: "",
  token: "",
  tlsVerify: true,
  retryCount: 3,
  hasPassword: false,
  hasToken: false,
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

export default function RegistryEndpoints({ localServer }: { localServer: string }) {
  const { t } = useTranslation();
  const [items, setItems] = useState<IRegistryEndpointItem[]>([]);
  const [modalOpen, setModalOpen] = useState(false);
  const [form, setForm] = useState<UpstreamForm>(emptyForm);

  const fetchUpstreams = useCallback(() => {
    axios
      .get(`${localServer}/api/v1/endpoints/?limit=100&page=1`)
      .then((response) => {
        if (response.status === 200) {
          setItems((response.data as IRegistryEndpointList).items ?? []);
        } else {
          showError(response);
        }
      })
      .catch(showError);
  }, [localServer]);

  useEffect(() => {
    fetchUpstreams();
  }, [fetchUpstreams]);

  const openCreate = () => {
    setForm(emptyForm);
    setModalOpen(true);
  };

  const openEdit = (item: IRegistryEndpointItem) => {
    setForm({
      id: item.id,
      name: item.name,
      endpoint: item.endpoint,
      authType: item.has_token ? "token" : "basic",
      username: item.username ?? "",
      password: "",
      token: "",
      tlsVerify: item.tls_verify,
      retryCount: item.retry_count,
      hasPassword: item.has_password,
      hasToken: item.has_token,
    });
    setModalOpen(true);
  };

  const save = () => {
    if (form.name.trim().length < 2 || form.endpoint.trim() === "") {
      Notification({
        level: "warning",
        title: t("common.formValidateFailed"),
        message: t("common.checkForm"),
      });
      return;
    }
    const payload: Record<string, unknown> = {
      name: form.name.trim(),
      endpoint: form.endpoint.trim(),
      tls_verify: form.tlsVerify,
      retry_count: form.retryCount,
    };
    if (form.authType === "basic") {
      payload.username = form.username.trim();
      payload.token = "";
      if (form.password !== "") {
        payload.password = form.password;
      } else if (form.id === "" || !form.hasPassword) {
        payload.password = "";
      }
    } else {
      payload.username = "";
      payload.password = "";
      if (form.token !== "") {
        payload.token = form.token;
      } else if (form.id === "" || !form.hasToken) {
        payload.token = "";
      }
    }

    const request =
      form.id === ""
        ? axios.post(`${localServer}/api/v1/endpoints/`, payload)
        : axios.put(`${localServer}/api/v1/endpoints/${form.id}`, payload);

    request
      .then((response) => {
        if (response.status === 201 || response.status === 204) {
          setModalOpen(false);
          fetchUpstreams();
        } else {
          showError(response);
        }
      })
      .catch(showError);
  };

  const remove = (item: IRegistryEndpointItem) => {
    axios
      .delete(`${localServer}/api/v1/endpoints/${item.id}`)
      .then((response) => {
        if (response.status === 204) {
          fetchUpstreams();
        } else {
          showError(response);
        }
      })
      .catch(showError);
  };

  const test = (item: IRegistryEndpointItem) => {
    axios
      .post(`${localServer}/api/v1/endpoints/${item.id}/test`)
      .then((response) => {
        if (response.status === 204) {
          Notification({
            level: "success",
            title: t("common.success"),
            message: `Connected to ${item.endpoint}`,
          });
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
          <title>sigma - Settings Proxy Upstreams</title>
        </Helmet>
      </HelmetProvider>
      <div className="min-h-screen flex overflow-hidden bg-background">
        <Menu localServer={localServer} item="proxy" />
        <div className="flex flex-col w-0 flex-1 overflow-hidden h-screen">
          <main className="relative z-0 focus:outline-none">
            <Header title={t("header.settingProxy")} />
            <div className="p-4 flex justify-end">
              <Button onClick={openCreate}>
                <Plus />
                Create
              </Button>
            </div>
          </main>
          <div className="flex min-h-0 flex-1 overflow-hidden **:data-[slot=table-container]:h-full **:data-[slot=table-container]:overflow-y-auto">
            <div className="w-full">
              <Table>
                <TableHeader className="[&_th]:font-normal">
                  <TableRow>
                    <TableHead>Name</TableHead>
                    <TableHead>Endpoint</TableHead>
                    <TableHead className="w-24 text-center">{t("common.action")}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {items.map((item) => (
                    <TableRow key={item.id}>
                      <TableCell>{item.name}</TableCell>
                      <TableCell>{item.endpoint}</TableCell>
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
                              <DropdownMenuItem onClick={() => test(item)}>
                                <Zap />
                                <span>Test</span>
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
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>
              {form.id === "" ? "Create Proxy Upstream" : "Update Proxy Upstream"}
            </DialogTitle>
          </DialogHeader>
          <div className="grid gap-4 py-4">
            <div className="grid gap-2">
              <Label>
                <span className="text-destructive">*</span>Name
              </Label>
              <Input
                value={form.name}
                onChange={(e) => setForm({ ...form, name: e.target.value })}
                placeholder="dockerhub"
              />
            </div>
            <div className="grid gap-2">
              <Label>
                <span className="text-destructive">*</span>Endpoint
              </Label>
              <Input
                value={form.endpoint}
                onChange={(e) => setForm({ ...form, endpoint: e.target.value })}
                placeholder="https://registry-1.docker.io"
              />
            </div>
            <div className="grid gap-2">
              <Label>Authentication</Label>
              <Select
                value={form.authType}
                items={{ basic: "Username & password", token: "Token" }}
                onValueChange={(v) => {
                  if (v) setForm({ ...form, authType: v as "basic" | "token" });
                }}
              >
                <SelectTrigger className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent className="min-w-0">
                  <SelectItem value="basic">Username & password</SelectItem>
                  <SelectItem value="token">Token</SelectItem>
                </SelectContent>
              </Select>
            </div>
            {form.authType === "basic" ? (
              <div className="grid grid-cols-2 gap-4">
                <div className="grid gap-2">
                  <Label>Username</Label>
                  <Input
                    value={form.username}
                    onChange={(e) => setForm({ ...form, username: e.target.value })}
                  />
                </div>
                <div className="grid gap-2">
                  <Label>Password</Label>
                  <Input
                    type="password"
                    value={form.password}
                    onChange={(e) => setForm({ ...form, password: e.target.value })}
                    placeholder={form.hasPassword ? "Leave empty to keep current" : ""}
                  />
                </div>
              </div>
            ) : (
              <div className="grid gap-2">
                <Label>Token</Label>
                <Input
                  type="password"
                  value={form.token}
                  onChange={(e) => setForm({ ...form, token: e.target.value })}
                  placeholder={form.hasToken ? "Leave empty to keep current" : ""}
                />
              </div>
            )}
            <div className="grid grid-cols-2 gap-4">
              <div className="grid gap-2">
                <Label>TLS verify</Label>
                <Select
                  value={form.tlsVerify ? "true" : "false"}
                  items={{ true: "Enabled", false: "Disabled" }}
                  onValueChange={(v) => {
                    if (v) setForm({ ...form, tlsVerify: v === "true" });
                  }}
                >
                  <SelectTrigger className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent className="min-w-0">
                    <SelectItem value="true">Enabled</SelectItem>
                    <SelectItem value="false">Disabled</SelectItem>
                  </SelectContent>
                </Select>
              </div>
              <div className="grid gap-2">
                <Label>Retry count</Label>
                <Input
                  type="number"
                  value={form.retryCount}
                  onChange={(e) =>
                    setForm({
                      ...form,
                      retryCount: Math.max(0, Number.parseInt(e.target.value || "0", 10)),
                    })
                  }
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
    </Fragment>
  );
}
