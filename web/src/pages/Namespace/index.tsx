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

import axios from "axios";
import {
  CornerDownLeft,
  EllipsisVertical,
  Info,
  SquarePen,
  Trash2,
} from "lucide-react";
import { Fragment, useCallback, useEffect, useState } from "react";
import { Helmet, HelmetProvider } from "react-helmet-async";
import { useNavigate } from "react-router-dom";

import AvatarUpload from "@/components/AvatarUpload";
import Header from "@/components/Header";
import IMenu from "@/components/Menu";
import Notification from "@/components/Notification";
import OrderHeader from "@/components/OrderHeader";
import Pagination from "@/components/Pagination";
import Quota from "@/components/Quota";
import QuotaSimple from "@/components/QuotaSimple";
import RelativeTime from "@/components/RelativeTime";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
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
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { useTranslation } from "@/i18n/useTranslation";
import {
  IHTTPError,
  INamespaceItem,
  INamespaceList,
  IOrder,
  IRegistryEndpointAvailable,
  IUserSelf,
} from "@/interfaces";
import { NamespaceRole, UserRole } from "@/interfaces/enums";
import Settings from "@/Settings";
import { calcUnit } from "@/utils";


type ProxyRoute = { key: string; endpoint_id: string; prefix: string };

let proxyRouteKeyCounter = 0;

function newProxyRoute(endpoint_id = "", prefix = ""): ProxyRoute {
  proxyRouteKeyCounter += 1;
  return { key: `proxy-route-${proxyRouteKeyCounter}`, endpoint_id, prefix };
}

function toRegistryEndpoints(routes: ProxyRoute[]) {
  return routes.map(({ endpoint_id, prefix }) => ({ endpoint_id, prefix }));
}

function ProxyRouteEditor({
  routes,
  setRoutes,
  upstreams,
}: {
  routes: ProxyRoute[];
  setRoutes: (routes: ProxyRoute[]) => void;
  upstreams: IRegistryEndpointAvailable[];
}) {
  return (
    <div className="grid gap-2">
      <Label>Proxy Upstreams</Label>
      {routes.map((route, index) => (
        <div key={route.key} className="grid gap-2 rounded-md border p-2">
          <div className="flex gap-2">
            <Select
              value={route.endpoint_id}
              onValueChange={(v) => {
                if (v) setRoutes(routes.map((item, i) => (i === index ? { ...item, endpoint_id: v } : item)));
              }}
            >
              <SelectTrigger className="flex-1">
                <SelectValue placeholder="Select an upstream" />
              </SelectTrigger>
              <SelectContent className="min-w-0">
                {upstreams.map((upstream) => (
                  <SelectItem key={upstream.id} value={upstream.id}>
                    {upstream.name} ({upstream.endpoint})
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <Button
              type="button"
              variant="outline"
              size="icon-sm"
              onClick={() => setRoutes(routes.filter((_, i) => i !== index))}
            >
              <Trash2 />
            </Button>
          </div>
          <Input
            placeholder="Route prefix, e.g. dockerhub (leave empty to match all)"
            value={route.prefix}
            onChange={(e) => setRoutes(routes.map((item, i) => (i === index ? { ...item, prefix: e.target.value } : item)))}
          />
        </div>
      ))}
      <Button type="button" variant="outline" onClick={() => setRoutes([...routes, newProxyRoute()])}>
        Add upstream route
      </Button>
    </div>
  );
}

export default function Namespace({ localServer }: { localServer: string }) {
  const { t } = useTranslation();
  const [namespaceList, setNamespaceList] = useState<INamespaceList>(
    {} as INamespaceList,
  );

  const [namespaceText, setNamespaceText] = useState("");
  const namespaceTextValid =
    namespaceText === "" || /^[a-z][0-9a-z-]{0,20}$/.test(namespaceText);
  const [namespaceAvatar, setNamespaceAvatar] = useState("");
  const [descriptionText, setDescriptionText] = useState("");
  const descriptionTextValid =
    descriptionText === "" || /^.{0,30}$/.test(descriptionText);
  const [repositoryCountLimit, setRepositoryCountLimit] = useState<
    string | number
  >(0);
  const repositoryCountLimitValid =
    Number.isInteger(repositoryCountLimit) &&
    parseInt(repositoryCountLimit.toString()) >= 0;
  const [tagCountLimit, setTagCountLimit] = useState<string | number>(0);
  const tagCountLimitValid =
    Number.isInteger(tagCountLimit) && parseInt(tagCountLimit.toString()) >= 0;
  const [sizeLimit, setSizeLimit] = useState<string | number>(0);
  const sizeLimitValid =
    Number.isInteger(sizeLimit) && parseInt(sizeLimit.toString()) >= 0;
  const [sizeLimitUnit, setSizeLimitUnit] = useState("MiB");
  const realSizeLimit =
    (Number.isInteger(sizeLimit) ? parseInt(sizeLimit.toString()) : 0) *
    (sizeLimitUnit === "TiB"
      ? 2 ** 40
      : sizeLimitUnit === "GiB"
        ? 2 ** 30
        : 2 ** 20);
  const [namespaceVisibility, setNamespaceVisibility] = useState("private");
  const [proxyEnabled, setProxyEnabled] = useState(false);
  const [proxyRoutes, setProxyRoutes] = useState<ProxyRoute[]>([]);
  const [registryEndpoints, setRegistryEndpoints] = useState<IRegistryEndpointAvailable[]>([]);

  useEffect(() => {
    axios
      .get(localServer + "/api/v1/endpoints/available")
      .then((response) => {
        if (response.status === 200 && Array.isArray(response.data)) {
          setRegistryEndpoints(response.data as IRegistryEndpointAvailable[]);
        }
      })
      .catch(() => { });
  }, [localServer]);

  const [page, setPage] = useState(1);
  const [searchNamespace, setSearchNamespace] = useState("");
  const [total, setTotal] = useState(0);

  const [sizeOrder, setSizeOrder] = useState(IOrder.None);
  const [repositoryCountOrder, setRepositoryOrder] = useState(IOrder.None);
  const [tagCountOrder, setTagCountOrder] = useState(IOrder.None);
  const [createdAtOrder, setCreatedAtOrder] = useState(IOrder.None);
  const [updatedAtOrder, setUpdatedAtOrder] = useState(IOrder.None);
  const [sortOrder, setSortOrder] = useState(IOrder.None);
  const [sortName, setSortName] = useState("");

  const resetOrder = () => {
    setSizeOrder(IOrder.None);
    setRepositoryOrder(IOrder.None);
    setTagCountOrder(IOrder.None);
    setCreatedAtOrder(IOrder.None);
    setUpdatedAtOrder(IOrder.None);
  };

  const [createNamespaceModal, setCreateNamespaceModal] = useState(false);

  const fetchNamespace = useCallback(() => {
    let url =
      localServer +
      `/api/v1/namespaces/?limit=${Settings.PageSize}&page=${page}`;
    if (searchNamespace !== "") url += `&name=${searchNamespace}`;
    if (sortName !== "")
      url += `&sort=${sortName}&method=${sortOrder.toString()}`;
    axios
      .get(url)
      .then((response) => {
        if (response?.status === 200) {
          setNamespaceList(response.data as INamespaceList);
          setTotal((response.data as INamespaceList).total);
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
        const errorcode = error.response?.data as IHTTPError;
        Notification({
          level: "warning",
          title: errorcode?.title,
          message: errorcode?.description,
        });
      });
  }, [localServer, page, searchNamespace, sortName, sortOrder]);

  useEffect(() => {
    fetchNamespace();
  }, [fetchNamespace]);

  const [userObj, setUserObj] = useState<IUserSelf>({} as IUserSelf);

  useEffect(() => {
    axios
      .get(localServer + "/api/v1/users/self")
      .then((response) => {
        if (response.status === 200) {
          setUserObj(response.data as IUserSelf);
        }
      })
      .catch(() => { });
  }, [localServer]);

  const createNamespace = () => {
    if (!(
      namespaceTextValid &&
      descriptionTextValid &&
      sizeLimitValid &&
      repositoryCountLimitValid &&
      tagCountLimitValid &&
      (!proxyEnabled || (proxyRoutes.length > 0 && proxyRoutes.every((route) => route.endpoint_id !== "")))
    )) {
      Notification({
        level: "warning",
        title: t("common.formValidateFailed"),
        message: t("common.checkForm"),
      });
      return;
    }
    setCreateNamespaceModal(false);
    axios
      .post(localServer + "/api/v1/namespaces/", {
        name: namespaceText,
        description: descriptionText,
        avatar: namespaceAvatar,
        size_limit: realSizeLimit,
        repository_limit: repositoryCountLimit,
        tag_limit: tagCountLimit,
        visibility: namespaceVisibility,
        proxy_enabled: proxyEnabled,
        registry_endpoints: proxyEnabled ? toRegistryEndpoints(proxyRoutes) : [],
      } as INamespaceItem)
      .then((response) => {
        if (response.status === 201) {
          setNamespaceText("");
          setNamespaceAvatar("");
          setDescriptionText("");
          setNamespaceVisibility("private");
          setRepositoryCountLimit(0);
          setTagCountLimit(0);
          setSizeLimit(0);
          setProxyEnabled(false);
          setProxyRoutes([]);
          fetchNamespace();
        }
      })
      .catch((error) => {
        const errorcode = error.response?.data as IHTTPError;
        Notification({
          level: "warning",
          title: errorcode?.title,
          message: errorcode?.description,
        });
      });
  };

  return (
    <Fragment>
      <HelmetProvider>
        <Helmet>
          <title>sigma - Namespaces</title>
        </Helmet>
      </HelmetProvider>
      <div className="min-h-screen flex overflow-hidden bg-background">
        <IMenu localServer={localServer} item="namespaces" />
        <div className="flex flex-col flex-1 h-screen">
          <main className="relative z-0 focus:outline-none">
            <Header title={t("header.namespace")} />
            <div className="py-4 flex justify-between items-center">
              <div className="px-4">
                <div className="relative flex items-center">
                  <Label
                    htmlFor="namespaceSearch"
                    className="floating-label absolute -top-2 left-2 inline-block px-1 text-xs font-medium text-foreground z-10"
                  >
                    {t("common.namespace")}
                  </Label>
                  <Input
                    id="namespaceSearch"
                    placeholder={t("namespace.searchPlaceholder")}
                    value={searchNamespace}
                    onChange={(e) => setSearchNamespace(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key == "Enter") fetchNamespace();
                    }}
                    className="h-10 pr-14"
                  />
                  <kbd
                    className="absolute inset-y-0 right-0 flex items-center pr-3 text-muted-foreground"
                    aria-hidden="true"
                  >
                    <CornerDownLeft className="size-3.5" />
                  </kbd>
                </div>
              </div>
              <div className="px-4">
                <Button onClick={() => setCreateNamespaceModal(true)}>
                  {t("common.create")}
                </Button>
              </div>
            </div>
          </main>
          <div className="flex min-h-0 flex-1 overflow-hidden **:data-[slot=table-container]:h-full **:data-[slot=table-container]:overflow-y-auto">
            <div className="w-full">
              <Table>
                <TableHeader className="[&_th]:font-normal">
                  <TableRow>
                    <TableHead>{t("namespace.table.name")}</TableHead>
                    <TableHead className="text-right">
                      <OrderHeader
                        text={t("namespace.table.size")}
                        orderStatus={sizeOrder}
                        setOrder={(e) => {
                          resetOrder();
                          setSizeOrder(e);
                          setSortOrder(e);
                          setSortName("size");
                        }}
                      />
                    </TableHead>
                    <TableHead className="text-right">
                      <OrderHeader
                        text={t("namespace.table.repositoryCount")}
                        orderStatus={repositoryCountOrder}
                        setOrder={(e) => {
                          resetOrder();
                          setRepositoryOrder(e);
                          setSortOrder(e);
                          setSortName("repository_count");
                        }}
                      />
                    </TableHead>
                    <TableHead className="text-right">
                      <OrderHeader
                        text={t("namespace.table.tagCount")}
                        orderStatus={tagCountOrder}
                        setOrder={(e) => {
                          resetOrder();
                          setTagCountOrder(e);
                          setSortOrder(e);
                          setSortName("tag_count");
                        }}
                      />
                    </TableHead>
                    <TableHead className="text-right">
                      {t("namespace.table.visibility")}
                    </TableHead>
                    <TableHead className="text-right">
                      <OrderHeader
                        text={t("namespace.table.createdAt")}
                        orderStatus={createdAtOrder}
                        setOrder={(e) => {
                          resetOrder();
                          setCreatedAtOrder(e);
                          setSortOrder(e);
                          setSortName("created_at");
                        }}
                      />
                    </TableHead>
                    <TableHead className="text-right">
                      <OrderHeader
                        text={t("namespace.table.updatedAt")}
                        orderStatus={updatedAtOrder}
                        setOrder={(e) => {
                          resetOrder();
                          setUpdatedAtOrder(e);
                          setSortOrder(e);
                          setSortName("updated_at");
                        }}
                      />
                    </TableHead>
                    <TableHead className="text-center">
                      {t("common.action")}
                    </TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {namespaceList.items?.map((ns) => (
                    <TableItem
                      key={ns.id}
                      user={userObj}
                      namespace={ns}
                      localServer={localServer}
                      registryEndpoints={registryEndpoints}
                      onChanged={fetchNamespace}
                    />
                  ))}
                </TableBody>
              </Table>
            </div>
          </div>
          <Pagination
            limit={Settings.PageSize}
            page={page}
            setPage={setPage}
            total={total}
          />
        </div>
      </div>

      {/* Create Namespace Modal */}
      <Dialog
        open={createNamespaceModal}
        onOpenChange={setCreateNamespaceModal}
      >
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>
              {t("common.create")} {t("common.namespace")}
            </DialogTitle>
          </DialogHeader>
          <div className="grid gap-4 py-4">
            <div className="grid gap-2">
              <Label className="flex items-center gap-1">
                Avatar
                <Tooltip>
                  <TooltipTrigger><Info className="size-3.5 text-muted-foreground" /></TooltipTrigger>
                  <TooltipContent>{t("avatar.hint")}</TooltipContent>
                </Tooltip>
              </Label>
              <AvatarUpload value={namespaceAvatar} fallback={namespaceText} onChange={setNamespaceAvatar} />
            </div>
            <div className="grid gap-2">
              <Label>
                <span className="text-destructive">*</span>Name
              </Label>
              <Input
                placeholder="2-20 lowercase characters"
                value={namespaceText}
                onChange={(e) => setNamespaceText(e.target.value)}
                data-invalid={!namespaceTextValid ? true : undefined}
              />
              {!namespaceTextValid && (
                <p className="text-xs text-destructive">
                  Not a valid namespace name, 2-20 lowercase characters.
                </p>
              )}
            </div>
            <div className="grid gap-2">
              <Label>Description</Label>
              <Input
                placeholder="30 characters"
                value={descriptionText}
                onChange={(e) => setDescriptionText(e.target.value)}
                data-invalid={!descriptionTextValid ? true : undefined}
              />
              {!descriptionTextValid && (
                <p className="text-xs text-destructive">
                  Not a valid description, max 30 characters.
                </p>
              )}
            </div>
            <div className="grid gap-2">
              <Label>Visibility</Label>
              <Select
                value={namespaceVisibility}
                onValueChange={(v) => {
                  if (v) setNamespaceVisibility(v);
                }}
              >
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent className="min-w-0">
                  <SelectItem value="private">Private</SelectItem>
                  <SelectItem value="public">Public</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div className="grid gap-2">
              <Label>Proxy Cache</Label>
              <Select
                value={proxyEnabled ? "true" : "false"}
                onValueChange={(v) => {
                  if (v) {
                    const enabled = v === "true";
                    setProxyEnabled(enabled);
                    if (!enabled) {
                      setProxyRoutes([]);
                    } else if (proxyRoutes.length === 0) {
                      setProxyRoutes([newProxyRoute()]);
                    }
                  }
                }}
              >
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent className="min-w-0">
                  <SelectItem value="false">Disabled</SelectItem>
                  <SelectItem value="true">Enabled</SelectItem>
                </SelectContent>
              </Select>
            </div>
            {proxyEnabled && (
              <ProxyRouteEditor
                routes={proxyRoutes}
                setRoutes={setProxyRoutes}
                upstreams={registryEndpoints}
              />
            )}
            <div className="grid gap-2">
              <Label>Size limit</Label>
              <div className="flex gap-2">
                <Input
                  type="number"
                  placeholder="0 means no limit"
                  value={sizeLimit}
                  onChange={(e) =>
                    setSizeLimit(
                      Number.isNaN(parseInt(e.target.value))
                        ? ""
                        : parseInt(e.target.value),
                    )
                  }
                  data-invalid={!sizeLimitValid ? true : undefined}
                  className="flex-1"
                />
                <Select
                  value={sizeLimitUnit}
                  onValueChange={(v) => {
                    if (v) setSizeLimitUnit(v);
                  }}
                >
                  <SelectTrigger className="w-20">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent className="min-w-0">
                    <SelectItem value="MiB">MiB</SelectItem>
                    <SelectItem value="GiB">GiB</SelectItem>
                    <SelectItem value="TiB">TiB</SelectItem>
                  </SelectContent>
                </Select>
              </div>
              {!sizeLimitValid && (
                <p className="text-xs text-destructive">
                  Not a valid size limit, should be non-negative integer.
                </p>
              )}
            </div>
            <div className="grid grid-cols-2 gap-4">
              <div className="grid gap-2">
                <Label>Repository count limit</Label>
                <Input
                  type="number"
                  placeholder="0 means no limit"
                  value={repositoryCountLimit}
                  onChange={(e) =>
                    setRepositoryCountLimit(
                      Number.isNaN(parseInt(e.target.value))
                        ? ""
                        : parseInt(e.target.value),
                    )
                  }
                  data-invalid={!repositoryCountLimitValid ? true : undefined}
                />
                {!repositoryCountLimitValid && (
                  <p className="text-xs text-destructive">
                    Not a valid repository count limit.
                  </p>
                )}
              </div>
              <div className="grid gap-2">
                <Label>Tag count limit</Label>
                <Input
                  type="number"
                  placeholder="0 means no limit"
                  value={tagCountLimit}
                  onChange={(e) =>
                    setTagCountLimit(
                      Number.isNaN(parseInt(e.target.value))
                        ? ""
                        : parseInt(e.target.value),
                    )
                  }
                  data-invalid={!tagCountLimitValid ? true : undefined}
                />
                {!tagCountLimitValid && (
                  <p className="text-xs text-destructive">
                    Not a valid tag count limit.
                  </p>
                )}
              </div>
            </div>
          </div>
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => setCreateNamespaceModal(false)}
            >
              Cancel
            </Button>
            <Button onClick={createNamespace}>Create</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </Fragment>
  );
}

function TableItem({
  localServer,
  user,
  namespace: ns,
  registryEndpoints,
  onChanged,
}: {
  localServer: string;
  user: IUserSelf;
  namespace: INamespaceItem;
  registryEndpoints: IRegistryEndpointAvailable[];
  onChanged: () => void;
}) {
  const { t } = useTranslation();
  const navigate = useNavigate();

  const [updateNamespaceModal, setUpdateNamespaceModal] = useState(false);
  const [deleteNamespaceModal, setDeleteNamespaceModal] = useState(false);

  const [descriptionText, setDescriptionText] = useState(ns.description);
  const [avatarText, setAvatarText] = useState(ns.avatar ?? "");
  const descriptionTextValid =
    descriptionText === "" || /^.{0,30}$/.test(descriptionText);
  useEffect(() => {
    if (descriptionText != "") {
    }
  }, [descriptionText]);
  const [repositoryCountLimit, setRepositoryCountLimit] = useState<
    string | number
  >(ns.repository_limit);
  const repositoryCountLimitValid =
    Number.isInteger(repositoryCountLimit) &&
    parseInt(repositoryCountLimit.toString()) >= 0;
  const [tagCountLimit, setTagCountLimit] = useState<string | number>(
    ns.tag_limit,
  );
  const tagCountLimitValid =
    Number.isInteger(tagCountLimit) && parseInt(tagCountLimit.toString()) >= 0;
  let calcUnitObj = calcUnit(ns.size_limit);
  const [sizeLimit, setSizeLimit] = useState<string | number>(calcUnitObj.size);
  const sizeLimitValid =
    Number.isInteger(sizeLimit) && parseInt(sizeLimit.toString()) >= 0;
  const [sizeLimitUnit, setSizeLimitUnit] = useState(calcUnitObj.unit);
  const realSizeLimit =
    (Number.isInteger(sizeLimit) ? parseInt(sizeLimit.toString()) : 0) *
    (sizeLimitUnit === "TiB"
      ? 2 ** 40
      : sizeLimitUnit === "GiB"
        ? 2 ** 30
        : 2 ** 20);
  const [namespaceVisibility, setNamespaceVisibility] = useState("private");
  const [proxyEnabled, setProxyEnabled] = useState(ns.proxy_enabled ?? false);
  const [proxyRoutes, setProxyRoutes] = useState<ProxyRoute[]>(
    (ns.registry_endpoints ?? []).map((item) => newProxyRoute(item.endpoint_id, item.prefix ?? "")),
  );

  const canManage =
    user.role == UserRole.Admin ||
    user.role == UserRole.Root ||
    (ns.role != undefined &&
      (ns.role == NamespaceRole.Admin || ns.role == NamespaceRole.Manager));

  const updateNamespace = () => {
    if (proxyEnabled && (proxyRoutes.length === 0 || proxyRoutes.some((route) => route.endpoint_id === ""))) {
      Notification({
        level: "warning",
        title: t("common.formValidateFailed"),
        message: t("common.checkForm"),
      });
      return;
    }
    setUpdateNamespaceModal(false);
    axios
      .put(localServer + `/api/v1/namespaces/${ns.id}`, {
        description: descriptionText,
        avatar: avatarText,
        size_limit: realSizeLimit,
        repository_limit: repositoryCountLimit,
        tag_limit: tagCountLimit,
        visibility: namespaceVisibility,
        proxy_enabled: proxyEnabled,
        registry_endpoints: proxyEnabled ? toRegistryEndpoints(proxyRoutes) : [],
      } as INamespaceItem)
      .then((response) => {
        if (response.status === 204) {
          onChanged();
        }
      })
      .catch((error) => {
        const errorcode = error.response?.data as IHTTPError;
        Notification({
          level: "warning",
          title: errorcode?.title,
          message: errorcode?.description,
        });
      });
  };

  const deleteNamespace = () => {
    axios
      .delete(localServer + `/api/v1/namespaces/${ns.id}`)
      .then((response) => {
        if (response.status === 204) {
          onChanged();
        }
      })
      .catch((error) => {
        const errorcode = error.response?.data as IHTTPError;
        Notification({
          level: "warning",
          title: errorcode?.title,
          message: errorcode?.description,
        });
      });
  };

  return (
    <>
      <TableRow className="align-middle">
        <TableCell
          className="cursor-pointer"
          onClick={() =>
            navigate(
              `/namespaces/${ns.name}/repositories?namespace_id=${ns.id}`,
            )
          }
        >
          <div className="flex min-w-0 items-center gap-3">
            <Avatar className="size-8 rounded-lg after:rounded-lg">
              {ns.avatar && <AvatarImage src={ns.avatar} alt={ns.name} className="rounded-lg" />}
              <AvatarFallback className="rounded-lg text-xs">{ns.name.charAt(0).toUpperCase()}</AvatarFallback>
            </Avatar>
            <div className="truncate">
              <span>{ns.name}</span>
              <span className="text-muted-foreground font-normal ml-4">
                {ns.description}
              </span>
              {ns.proxy_enabled && (
                <Badge variant="outline" className="ml-2">Proxy</Badge>
              )}
            </div>
          </div>
        </TableCell>
        <TableCell className="text-right">
          <Quota current={ns.size} limit={ns.size_limit} />
        </TableCell>
        <TableCell className="text-right">
          <QuotaSimple
            current={ns.repository_count}
            limit={ns.repository_limit}
          />
        </TableCell>
        <TableCell className="text-right">
          <QuotaSimple current={ns.tag_count} limit={ns.tag_limit} />
        </TableCell>
        <TableCell className="text-right">
          <Badge variant="outline" className="capitalize">
            {ns.visibility}
          </Badge>
        </TableCell>
        <TableCell className="text-right text-muted-foreground">
          <RelativeTime time={ns.created_at} />
        </TableCell>
        <TableCell className="text-right text-muted-foreground">
          <RelativeTime time={ns.updated_at} />
        </TableCell>
        <TableCell className="text-center">
          {canManage && (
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
              <DropdownMenuContent align="end" className="w-32">
                <DropdownMenuItem
                  onClick={() => {
                    setUpdateNamespaceModal(true);
                    setNamespaceVisibility(ns.visibility);
                    setProxyEnabled(ns.proxy_enabled ?? false);
                    setProxyRoutes((ns.registry_endpoints ?? []).map((item) => newProxyRoute(item.endpoint_id, item.prefix ?? "")));
                  }}
                >
                  <SquarePen />
                  <span>{t("common.update")}</span>
                </DropdownMenuItem>
                <DropdownMenuItem
                  variant="destructive"
                  onClick={() => setDeleteNamespaceModal(true)}
                >
                  <Trash2 />
                  <span>{t("common.delete")}</span>
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          )}
        </TableCell>
      </TableRow>

      {/* Update Namespace Modal */}
      <Dialog
        open={updateNamespaceModal}
        onOpenChange={setUpdateNamespaceModal}
      >
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>Update Namespace</DialogTitle>
          </DialogHeader>
          <div className="grid gap-4 py-4">
            <div className="grid gap-2">
              <Label>Name</Label>
              <Input value={ns.name} disabled />
            </div>
            <div className="grid gap-2">
              <Label className="flex items-center gap-1">
                Avatar
                <Tooltip>
                  <TooltipTrigger><Info className="size-3.5 text-muted-foreground" /></TooltipTrigger>
                  <TooltipContent>{t("avatar.hint")}</TooltipContent>
                </Tooltip>
              </Label>
              <AvatarUpload value={avatarText} fallback={ns.name} onChange={setAvatarText} />
            </div>
            <div className="grid gap-2">
              <Label>Description</Label>
              <Input
                placeholder="30 characters"
                value={descriptionText}
                onChange={(e) => setDescriptionText(e.target.value)}
                data-invalid={!descriptionTextValid ? true : undefined}
              />
              {!descriptionTextValid && (
                <p className="text-xs text-destructive">
                  Not a valid description, max 30 characters.
                </p>
              )}
            </div>
            <div className="grid gap-2">
              <Label>Visibility</Label>
              <Select
                value={namespaceVisibility}
                onValueChange={(v) => {
                  if (v) setNamespaceVisibility(v);
                }}
              >
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent className="min-w-0">
                  <SelectItem value="private">Private</SelectItem>
                  <SelectItem value="public">Public</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div className="grid gap-2">
              <Label>Proxy Cache</Label>
              <Select
                value={proxyEnabled ? "true" : "false"}
                onValueChange={(v) => {
                  if (v) {
                    const enabled = v === "true";
                    setProxyEnabled(enabled);
                    if (!enabled) {
                      setProxyRoutes([]);
                    } else if (proxyRoutes.length === 0) {
                      setProxyRoutes([newProxyRoute()]);
                    }
                  }
                }}
              >
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent className="min-w-0">
                  <SelectItem value="false">Disabled</SelectItem>
                  <SelectItem value="true">Enabled</SelectItem>
                </SelectContent>
              </Select>
            </div>
            {proxyEnabled && (
              <ProxyRouteEditor
                routes={proxyRoutes}
                setRoutes={setProxyRoutes}
                upstreams={registryEndpoints}
              />
            )}
            <div className="grid gap-2">
              <Label>Size limit</Label>
              <div className="flex gap-2">
                <Input
                  type="number"
                  placeholder="0 means no limit"
                  value={sizeLimit}
                  onChange={(e) =>
                    setSizeLimit(
                      Number.isNaN(parseInt(e.target.value))
                        ? ""
                        : parseInt(e.target.value),
                    )
                  }
                  data-invalid={!sizeLimitValid ? true : undefined}
                  className="flex-1"
                />
                <Select
                  value={sizeLimitUnit}
                  onValueChange={(v) => {
                    if (v) setSizeLimitUnit(v);
                  }}
                >
                  <SelectTrigger className="w-20">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent className="min-w-0">
                    <SelectItem value="MiB">MiB</SelectItem>
                    <SelectItem value="GiB">GiB</SelectItem>
                    <SelectItem value="TiB">TiB</SelectItem>
                  </SelectContent>
                </Select>
              </div>
              {!sizeLimitValid && (
                <p className="text-xs text-destructive">
                  Not a valid size limit.
                </p>
              )}
            </div>
            <div className="grid grid-cols-2 gap-4">
              <div className="grid gap-2">
                <Label>Repository count limit</Label>
                <Input
                  type="number"
                  placeholder="0 means no limit"
                  value={repositoryCountLimit}
                  onChange={(e) =>
                    setRepositoryCountLimit(
                      Number.isNaN(parseInt(e.target.value))
                        ? ""
                        : parseInt(e.target.value),
                    )
                  }
                  data-invalid={!repositoryCountLimitValid ? true : undefined}
                />
              </div>
              <div className="grid gap-2">
                <Label>Tag count limit</Label>
                <Input
                  type="number"
                  placeholder="0 means no limit"
                  value={tagCountLimit}
                  onChange={(e) =>
                    setTagCountLimit(
                      Number.isNaN(parseInt(e.target.value))
                        ? ""
                        : parseInt(e.target.value),
                    )
                  }
                  data-invalid={!tagCountLimitValid ? true : undefined}
                />
              </div>
            </div>
          </div>
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => setUpdateNamespaceModal(false)}
            >
              Cancel
            </Button>
            <Button onClick={updateNamespace}>Update</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Delete Namespace Dialog */}
      <AlertDialog
        open={deleteNamespaceModal}
        onOpenChange={setDeleteNamespaceModal}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Delete namespace</AlertDialogTitle>
            <AlertDialogDescription>
              Are you sure you want to delete the namespace{" "}
              <strong>{ns.name}</strong>?
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={deleteNamespace}
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
            >
              Delete
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
}
