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

import { ExclamationTriangleIcon } from "@heroicons/react/24/outline";
import axios from "axios";
import dayjs from "dayjs";
import { EllipsisVertical, SquarePen, Trash2 } from "lucide-react";
import { Fragment, useCallback, useEffect, useState } from "react";
import { Helmet, HelmetProvider } from "react-helmet-async";
import {
  useSearchParams,
  useLocation,
  useNavigate,
  useParams,
} from "react-router-dom";

import Header from "@/components/Header";
import IMenu from "@/components/Menu";
import Notification from "@/components/Notification";
import OrderHeader from "@/components/OrderHeader";
import Pagination from "@/components/Pagination";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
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
import { Switch } from "@/components/ui/switch";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { useTranslation } from "@/i18n/useTranslation";
import {
  IHTTPError,
  INamespaceItem,
  IOrder,
  IUserSelf,
  IWebhookItem,
  IWebhookList,
} from "@/interfaces";
import { NamespaceRole, UserRole } from "@/interfaces/enums";
import Settings from "@/Settings";
import { Tooltip } from "@/utils";

export default function ({ localServer }: { localServer: string }) {
  const { t } = useTranslation();
  const location = useLocation();
  const { namespace } = useParams<{ namespace: string }>();
  const [searchParams] = useSearchParams();
  const namespaceId = searchParams.get("namespace_id");
  const [namespaceObj, setNamespaceObj] = useState<INamespaceItem>(
    {} as INamespaceItem,
  );

  useEffect(() => {
    if (location.pathname.startsWith("/settings")) {
      return;
    }
    if (namespaceId == null || namespaceId == "") {
      return;
    }
    axios
      .get(`${localServer}/api/v1/namespaces/${namespaceId}`)
      .then((response) => {
        if (response.status == 200) {
          const namespaceData = response.data as INamespaceItem;
          setNamespaceObj(namespaceData);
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
        // A missing namespace means there are no webhooks, so stay silent.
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
  }, [localServer, location.pathname, namespaceId]);

  const [userObj, setUserObj] = useState<IUserSelf>({} as IUserSelf);

  useEffect(() => {
    axios
      .get(localServer + "/api/v1/users/self")
      .then((response) => {
        if (response.status === 200) {
          const user = response.data as IUserSelf;
          setUserObj(user);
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
  }, [localServer]);

  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);

  const [enable, setEnable] = useState(true);
  const [eventNamespace, setEventNamespace] = useState(true);
  const [eventRepository, setEventRepository] = useState(true);
  const [eventTag, setEventTag] = useState(true);
  const [eventMember, setEventMember] = useState(true);
  const [eventArtifact, setEventArtifact] = useState(true);
  const [eventTaskGc, setEventTaskGc] = useState(true);

  const [retryTimes, setRetryTimes] = useState<string | number>(1);
  const retryTimesValid =
    Number.isInteger(retryTimes) &&
    parseInt(retryTimes.toString()) >= 1 &&
    parseInt(retryTimes.toString()) <= 5;
  const [retryDuration, setRetryDuration] = useState<string | number>(3);
  const retryDurationValid =
    Number.isInteger(retryDuration) &&
    parseInt(retryDuration.toString()) >= 0 &&
    parseInt(retryDuration.toString()) <= 10;

  const [sslVerify, setSslVerify] = useState(true);
  const [secret, setSecret] = useState<string | undefined>();
  const secretValid = secret == undefined || secret.length <= 63;
  const [url, setUrl] = useState<string>("");
  const urlValid =
    url === "" ||
    ((url.startsWith("http://") || url.startsWith("https://")) &&
      /(https:\/\/www\.|http:\/\/www\.|https:\/\/|http:\/\/)?[a-zA-Z]{2,}(\.[a-zA-Z]{2,})(\.[a-zA-Z]{2,})?\/[a-zA-Z0-9]{2,}|((https:\/\/www\.|http:\/\/www\.|https:\/\/|http:\/\/)?[a-zA-Z]{2,}(\.[a-zA-Z]{2,})(\.[a-zA-Z]{2,})?)|(https:\/\/www\.|http:\/\/www\.|https:\/\/|http:\/\/)?[a-zA-Z0-9]{2,}\.[a-zA-Z0-9]{2,}\.[a-zA-Z0-9]{2,}(\.[a-zA-Z0-9]{2,})?/.test(
        url,
      ) &&
      url.length <= 128);

  const [createWebhookModal, setCreateWebhookModal] = useState(false);

  const showSslVerify = url.startsWith("https://");

  const [refresh, setRefresh] = useState({});
  const [createdAtOrder, setCreatedAtOrder] = useState(IOrder.None);
  const [updatedAtOrder, setUpdatedAtOrder] = useState(IOrder.None);
  const [sortOrder, setSortOrder] = useState(IOrder.None);
  const [sortName, setSortName] = useState("");
  const [webhookList, setWebhookList] = useState<IWebhookList>(
    {} as IWebhookList,
  );

  const resetOrder = () => {
    setCreatedAtOrder(IOrder.None);
    setUpdatedAtOrder(IOrder.None);
  };

  const fetchWebhook = useCallback(() => {
    let requestUrl =
      localServer + `/api/v1/webhooks/?limit=${Settings.PageSize}&page=${page}`;
    if (sortName !== "") {
      requestUrl += `&sort=${sortName}&method=${sortOrder.toString()}`;
    }
    if (namespaceId != null && namespaceId != "0") {
      requestUrl += `&namespace_id=${namespaceId}`;
    }
    axios
      .get(requestUrl)
      .then((response) => {
        if (response?.status === 200) {
          const webhookListData = response.data as IWebhookList;
          setWebhookList(webhookListData);
          setTotal(webhookListData.total);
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
        // An empty webhook list is not an error, so stay silent.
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
  }, [localServer, page, sortName, sortOrder, namespaceId]);

  useEffect(() => {
    fetchWebhook();
  }, [fetchWebhook, refresh]);

  const createWebhook = () => {
    if (url === "") {
      Notification({
        level: "warning",
        title: "Form validate failed",
        message: "Please check the field in the form.",
      });
      return;
    }
    if (!(retryTimesValid && retryDurationValid && secretValid && urlValid)) {
      Notification({
        level: "warning",
        title: "Form validate failed",
        message: "Please check the field in the form.",
      });
      return;
    }
    const data: { [key: string]: any } = {
      enable: enable,
      url: url,
      retry_times: retryTimes,
      retry_duration: retryDuration,
      event_repository: eventRepository,
      event_tag: eventTag,
      event_artifact: eventArtifact,
      event_member: eventMember,
      event_task_gc: eventTaskGc,
    };
    if (secret != undefined && secret.length != 0) {
      data["secret"] = secret;
    }
    if (showSslVerify) {
      data["ssl_verify"] = sslVerify;
    }

    if (location.pathname.startsWith("/settings")) {
      // A webhook created from the settings page is global: the API takes the
      // absence of namespace_id as "owned by the administrator".
      data["event_namespace"] = eventNamespace;
    }
    let u = `${localServer}/api/v1/webhooks/`;
    if (namespaceObj.id) {
      data["event_namespace"] = eventNamespace;
      u += `?namespace_id=${namespaceObj.id}`;
    }
    axios
      .post(u, data, {})
      .then((response) => {
        if (response.status === 201) {
          setRefresh({});
          setUrl("");
          setSecret("");
          setRetryTimes(1);
          setRetryDuration(5);
          setEnable(true);
          setEventNamespace(true);
          setEventRepository(true);
          setEventTag(true);
          setEventArtifact(false);
          setEventMember(true);
          setCreateWebhookModal(false);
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
          <title>sigma - {location.pathname.startsWith("/settings") ? "Settings Webhooks" : "Namespace Webhooks"}</title>
        </Helmet>
      </HelmetProvider>
      <div
        id="tooltip-webhook-retry-duration"
        role="tooltip"
        className="absolute z-50 invisible inline-block px-3 py-2 text-sm font-medium text-white transition-opacity duration-300 bg-gray-900 rounded-lg shadow-sm opacity-0 tooltip dark:bg-gray-700 w-55"
      >
        Less than 10, unit is second.
      </div>
      <div className="min-h-screen flex overflow-hidden bg-background">
        <IMenu
          localServer={localServer}
          item={
            location.pathname.startsWith("/settings")
              ? "webhooks"
              : "repositories"
          }
          namespace={namespace}
          namespace_id={namespaceId || ""}
        />
        <div className="flex flex-col flex-1 h-screen">
          <main className="relative z-0 focus:outline-none" tabIndex={0}>
            <Header title={t("header.webhook")} />
            <div className="py-4 flex justify-end items-center">
              <div className="px-4">
                <Button onClick={() => setCreateWebhookModal(true)}>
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
                    <TableHead>URL</TableHead>
                    <TableHead className="text-right">Enable</TableHead>
                    <TableHead className="text-right">SSL Verify</TableHead>
                    <TableHead className="text-right">
                      <OrderHeader
                        text={"Created at"}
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
                        text={"Updated at"}
                        orderStatus={updatedAtOrder}
                        setOrder={(e) => {
                          resetOrder();
                          setUpdatedAtOrder(e);
                          setSortOrder(e);
                          setSortName("updated_at");
                        }}
                      />
                    </TableHead>
                    <TableHead className="text-center">Action</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {webhookList.items?.map((webhook) => {
                    return (
                      <TableItem
                        key={webhook.id}
                        userObj={userObj}
                        namespaceObj={namespaceObj}
                        localServer={localServer}
                        webhookObj={webhook}
                        setRefresh={setRefresh}
                      />
                    );
                  })}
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
      <Dialog open={createWebhookModal} onOpenChange={setCreateWebhookModal}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>Create webhook</DialogTitle>
          </DialogHeader>
          <div className="grid gap-4 py-4">
            <div className="grid gap-2">
              <Label htmlFor="webhookUrl">
                <span className="text-destructive">*</span>URL
              </Label>
              <Input
                id="webhookUrl"
                placeholder="128 characters"
                value={url}
                onChange={(e) => setUrl(e.target.value)}
                aria-invalid={!urlValid || undefined}
                className="h-10"
              />
              {!urlValid && (
                <p className="text-xs text-destructive">
                  Not a valid URL, max 128 characters.
                </p>
              )}
            </div>
            <div className="grid gap-2">
              <Label htmlFor="webhookSecret">Secret</Label>
              <Input
                id="webhookSecret"
                placeholder="max 63 characters"
                value={secret ?? ""}
                onChange={(e) => setSecret(e.target.value)}
                aria-invalid={!secretValid || undefined}
                className="h-10"
              />
              {!secretValid && (
                <p className="text-xs text-destructive">
                  Not a valid secret, max 63 characters.
                </p>
              )}
            </div>
            {showSslVerify && (
              <div className="flex items-center justify-between">
                <Label htmlFor="webhookSslVerify">SSL Verify</Label>
                <Switch
                  id="webhookSslVerify"
                  checked={sslVerify}
                  onCheckedChange={setSslVerify}
                />
              </div>
            )}
            <div className="grid grid-cols-2 gap-4">
              <div className="grid gap-2">
                <Label htmlFor="webhookRetryTimes">Retry Times</Label>
                <Input
                  id="webhookRetryTimes"
                  placeholder="1 <= times <= 5"
                  value={retryTimes}
                  onChange={(e) =>
                    setRetryTimes(
                      Number.isNaN(parseInt(e.target.value))
                        ? ""
                        : parseInt(e.target.value),
                    )
                  }
                  aria-invalid={!retryTimesValid || undefined}
                  className="h-10"
                />
                {!retryTimesValid && (
                  <p className="text-xs text-destructive">
                    Retry times should be between 1 and 5.
                  </p>
                )}
              </div>
              <div className="grid gap-2">
                <Label htmlFor="webhookRetryDuration">Retry Duration</Label>
                <Input
                  id="webhookRetryDuration"
                  placeholder="less than 10"
                  value={retryDuration}
                  onChange={(e) =>
                    setRetryDuration(
                      Number.isNaN(parseInt(e.target.value))
                        ? ""
                        : parseInt(e.target.value),
                    )
                  }
                  aria-invalid={!retryDurationValid || undefined}
                  className="h-10"
                />
                {!retryDurationValid && (
                  <p className="text-xs text-destructive">
                    Retry duration should be between 0 and 10.
                  </p>
                )}
              </div>
            </div>
            <div className="grid gap-2">
              <Label>Events</Label>
              <div className="grid grid-cols-2 gap-x-4 gap-y-2">
                {[
                  ...(location.pathname.startsWith("/settings")
                    ? [
                      {
                        id: "event-namespace",
                        label: "Namespace Event",
                        checked: eventNamespace,
                        setChecked: setEventNamespace,
                      },
                    ]
                    : []),
                  {
                    id: "event-member",
                    label: "Member Event",
                    checked: eventMember,
                    setChecked: setEventMember,
                  },
                  {
                    id: "event-repository",
                    label: "Repository Event",
                    checked: eventRepository,
                    setChecked: setEventRepository,
                  },
                  {
                    id: "event-tag",
                    label: "Tag Event",
                    checked: eventTag,
                    setChecked: setEventTag,
                  },
                  {
                    id: "event-artifact",
                    label: "Artifact Event",
                    checked: eventArtifact,
                    setChecked: setEventArtifact,
                  },
                  {
                    id: "event-task-gc",
                    label: "GC Event",
                    checked: eventTaskGc,
                    setChecked: setEventTaskGc,
                  },
                ].map(({ id, label, checked, setChecked }) => (
                  <label
                    key={id}
                    htmlFor={id}
                    className="flex items-center gap-2 text-sm text-foreground"
                  >
                    <input
                      id={id}
                      type="checkbox"
                      checked={checked}
                      onChange={() => setChecked(!checked)}
                      className="size-4 rounded-sm border-input accent-primary"
                    />
                    {label}
                  </label>
                ))}
              </div>
            </div>
            <div className="flex items-center justify-between">
              <Label htmlFor="webhookEnable">Enable</Label>
              <Switch
                id="webhookEnable"
                checked={enable}
                onCheckedChange={setEnable}
              />
            </div>
          </div>
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => setCreateWebhookModal(false)}
            >
              Cancel
            </Button>
            <Button onClick={() => createWebhook()}>Create</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </Fragment>
  );
}

function TableItem({
  localServer,
  userObj,
  namespaceObj,
  webhookObj,
  setRefresh,
}: {
  localServer: string;
  userObj: IUserSelf;
  namespaceObj: INamespaceItem;
  webhookObj: IWebhookItem;
  setRefresh: (param: any) => void;
}) {
  const { t } = useTranslation();
  const canManageWebhook =
    userObj.role == UserRole.Admin ||
    userObj.role == UserRole.Root ||
    (namespaceObj.role != undefined &&
      (namespaceObj.role == NamespaceRole.Admin ||
        namespaceObj.role == NamespaceRole.Manager));
  const location = useLocation();
  const navigate = useNavigate();

  const [deleteWebhookModal, setDeleteWebhookModal] = useState(false);
  const [updateWebhookModal, setUpdateWebhookModal] = useState(false);

  const deleteWebhook = () => {
    axios
      .delete(`${localServer}/api/v1/webhooks/${webhookObj.id}`)
      .then((response) => {
        if (response.status === 204) {
          setRefresh({});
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

  const [enable, setEnable] = useState(webhookObj.enable);
  const [eventNamespace, setEventNamespace] = useState(
    webhookObj.event_namespace,
  );
  const [eventRepository, setEventRepository] = useState(
    webhookObj.event_repository,
  );
  const [eventTag, setEventTag] = useState(webhookObj.event_tag);
  const [eventMember, setEventMember] = useState(webhookObj.event_member);
  const [eventArtifact, setEventArtifact] = useState(webhookObj.event_artifact);

  const [retryTimes, setRetryTimes] = useState<string | number>(
    webhookObj.retry_times,
  );
  const retryTimesValid =
    Number.isInteger(retryTimes) &&
    parseInt(retryTimes.toString()) >= 1 &&
    parseInt(retryTimes.toString()) <= 5;
  const [retryDuration, setRetryDuration] = useState<string | number>(
    webhookObj.retry_duration,
  );
  const retryDurationValid =
    Number.isInteger(retryDuration) &&
    parseInt(retryDuration.toString()) >= 0 &&
    parseInt(retryDuration.toString()) <= 10;

  const [sslVerify, setSslVerify] = useState(true);
  const [secret, setSecret] = useState<string | undefined>(webhookObj.secret);
  const secretValid = secret == undefined || secret.length <= 63;
  const [url, setUrl] = useState<string>(webhookObj.url);
  const showSslVerify = url.startsWith("https://");
  const urlValid =
    url === "" ||
    ((url.startsWith("http://") || url.startsWith("https://")) &&
      /(https:\/\/www\.|http:\/\/www\.|https:\/\/|http:\/\/)?[a-zA-Z]{2,}(\.[a-zA-Z]{2,})(\.[a-zA-Z]{2,})?\/[a-zA-Z0-9]{2,}|((https:\/\/www\.|http:\/\/www\.|https:\/\/|http:\/\/)?[a-zA-Z]{2,}(\.[a-zA-Z]{2,})(\.[a-zA-Z]{2,})?)|(https:\/\/www\.|http:\/\/www\.|https:\/\/|http:\/\/)?[a-zA-Z0-9]{2,}\.[a-zA-Z0-9]{2,}\.[a-zA-Z0-9]{2,}(\.[a-zA-Z0-9]{2,})?/.test(
        url,
      ) &&
      url.length <= 128);
  const updateWebhook = () => {
    if (url === "") {
      Notification({
        level: "warning",
        title: "Form validate failed",
        message: "Please check the field in the form.",
      });
      return;
    }
    if (!(retryTimesValid && retryDurationValid && secretValid && urlValid)) {
      Notification({
        level: "warning",
        title: "Form validate failed",
        message: "Please check the field in the form.",
      });
      return;
    }
    const data: { [key: string]: any } = {
      enable: enable,
      url: url,
      retry_times: retryTimes,
      retry_duration: retryDuration,
      event_repository: eventRepository,
      event_tag: eventTag,
      event_artifact: eventArtifact,
      event_member: eventMember,
    };
    if (secret != undefined && secret.length != 0) {
      data["secret"] = secret;
    }
    if (showSslVerify) {
      data["ssl_verify"] = sslVerify;
    }

    if (namespaceObj.id) {
      data["event_namespace"] = eventNamespace;
    }
    axios
      .put(`${localServer}/api/v1/webhooks/${webhookObj.id}`, data)
      .then((response) => {
        if (response.status === 204) {
          setRefresh({});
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
    <TableRow>
      <TableCell
        className="cursor-pointer"
        onClick={() => {
          if (location.pathname.startsWith("/settings")) {
            navigate(`/settings/webhooks/${webhookObj.id}`);
          } else {
            navigate(
              `/namespaces/${namespaceObj.name}/webhooks/${webhookObj.id}?namespace_id=${namespaceObj.id}`,
            );
          }
        }}
      >
        <div className="truncate">
          <span>{webhookObj.url}</span>
        </div>
      </TableCell>
      <TableCell className="text-right text-muted-foreground">
        {webhookObj.enable ? "Active" : "Inactive"}
      </TableCell>
      <TableCell className="text-right text-muted-foreground">
        {webhookObj.ssl_verify ? "Enable" : "Disable"}
      </TableCell>
      <TableCell className="text-right text-muted-foreground">
        {dayjs
          .utc(webhookObj.created_at)
          .tz(dayjs.tz.guess())
          .format("YYYY-MM-DD HH:mm:ss")}
      </TableCell>
      <TableCell className="text-right text-muted-foreground">
        {dayjs
          .utc(webhookObj.updated_at)
          .tz(dayjs.tz.guess())
          .format("YYYY-MM-DD HH:mm:ss")}
      </TableCell>
      <TableCell
        className="text-center"
        onClick={(e) => {
          e.stopPropagation();
        }}
      >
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
              disabled={!canManageWebhook}
              onClick={() => setUpdateWebhookModal(true)}
            >
              <SquarePen />
              <span>{t("common.update")}</span>
            </DropdownMenuItem>
            <DropdownMenuItem
              variant="destructive"
              disabled={!canManageWebhook}
              onClick={() => setDeleteWebhookModal(true)}
            >
              <Trash2 />
              <span>{t("common.delete")}</span>
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </TableCell>
      <TableCell
        className="absolute hidden"
        onClick={(e) => {
          e.preventDefault();
        }}
      >
        <Dialog open={updateWebhookModal} onOpenChange={setUpdateWebhookModal}>
          <DialogContent className="sm:max-w-lg">
            <DialogTitle className="border-b pb-4">Update webhook</DialogTitle>
            <div className="flex flex-col gap-0 mt-4">
              <div className="grid grid-cols-12 gap-4">
                <div className="col-span-2 flex flex-row">
                  <label
                    htmlFor="usernameText"
                    className="block text-sm/6 font-medium text-gray-900 my-auto"
                  >
                    <div className="flex">
                      <span className="text-red-600">*</span>
                      <span className="leading-6">URL</span>
                      <span>:</span>
                    </div>
                  </label>
                </div>
                <div className="col-span-10">
                  <input
                    type="text"
                    name="description"
                    placeholder="128 characters"
                    className={
                      urlValid
                        ? "block w-full rounded-md border-0 py-1.5 text-gray-900 shadow-sm ring-1 ring-inset ring-gray-300 placeholder:text-gray-400 focus:ring-2 focus:ring-inset focus:ring-ring sm:text-sm/6"
                        : "block w-full rounded-md border-0 py-1.5 pr-10 text-red-900 ring-1 ring-inset ring-red-300 placeholder:text-red-300 focus:ring-2 focus:ring-inset focus:ring-red-500 sm:text-sm/6"
                    }
                    value={url}
                    onChange={(e) => setUrl(e.target.value)}
                  />
                </div>
              </div>
              <div className="grid grid-cols-12 gap-4 mt-4">
                <div className="col-span-2 flex flex-row">
                  <label
                    htmlFor="usernameText"
                    className="block text-sm/6 font-medium text-gray-900 my-auto"
                  >
                    <div className="flex">
                      <span className="leading-6">Secret</span>
                      <span>:</span>
                    </div>
                  </label>
                </div>
                <div className="col-span-10">
                  <input
                    type="text"
                    name="description"
                    placeholder="max 63 characters"
                    className={
                      secretValid
                        ? "block w-full rounded-md border-0 py-1.5 text-gray-900 shadow-sm ring-1 ring-inset ring-gray-300 placeholder:text-gray-400 focus:ring-2 focus:ring-inset focus:ring-ring sm:text-sm/6"
                        : "block w-full rounded-md border-0 py-1.5 pr-10 text-red-900 ring-1 ring-inset ring-red-300 placeholder:text-red-300 focus:ring-2 focus:ring-inset focus:ring-red-500 sm:text-sm/6"
                    }
                    value={secret}
                    onChange={(e) => setSecret(e.target.value)}
                  />
                </div>
              </div>
              {showSslVerify ? (
                <div className="grid grid-cols-12 gap-4 mt-4">
                  <div className="col-span-2 flex flex-row">
                    <label
                      htmlFor="usernameText"
                      className="block text-sm/6 font-medium text-gray-900 my-auto"
                    >
                      <div className="flex">
                        <span className="leading-6">SSL Verify</span>
                        <span>:</span>
                      </div>
                    </label>
                  </div>
                  <div className="col-span-10 flex flex-row">
                    <label className="inline-flex items-center cursor-pointer">
                      <input
                        type="checkbox"
                        checked={sslVerify}
                        onChange={() => setSslVerify(!sslVerify)}
                        className="sr-only peer"
                      />
                      <div className="relative w-11 h-6 bg-gray-200 peer-focus:outline-none peer-focus:ring-4 peer-focus:ring-ring rounded-full peer dark:bg-gray-700 peer-checked:after:translate-x-full rtl:peer-checked:after:-translate-x-full peer-checked:after:border-white after:content-[''] after:absolute after:top-0.5 after:inset-s-0.5 after:bg-white after:border-gray-300 after:border after:rounded-full after:size-5 after:transition-all dark:border-gray-600 peer-checked:bg-primary peer-checked:after:bg-primary-foreground"></div>
                    </label>
                  </div>
                </div>
              ) : null}
              <div className="grid grid-cols-12 gap-4 mt-4">
                <div className="col-span-2 flex flex-row">
                  <label
                    htmlFor="usernameText"
                    className="block text-sm/6 font-medium text-gray-900 my-auto"
                  >
                    <div className="flex">
                      <span className="leading-6">Retry Times</span>
                      <span>:</span>
                    </div>
                  </label>
                </div>
                <div className="col-span-4 flex flex-row">
                  <input
                    type="text"
                    name="description"
                    placeholder="1 <= times <= 5"
                    className={
                      retryTimesValid
                        ? "block w-full rounded-md border-0 py-1.5 text-gray-900 shadow-sm ring-1 ring-inset ring-gray-300 placeholder:text-gray-400 focus:ring-2 focus:ring-inset focus:ring-ring sm:text-sm/6"
                        : "block w-full rounded-md border-0 py-1.5 pr-10 text-red-900 ring-1 ring-inset ring-red-300 placeholder:text-red-300 focus:ring-2 focus:ring-inset focus:ring-red-500 sm:text-sm/6"
                    }
                    value={retryTimes}
                    onChange={(e) =>
                      setRetryTimes(
                        Number.isNaN(parseInt(e.target.value))
                          ? ""
                          : parseInt(e.target.value),
                      )
                    }
                  />
                </div>
                <div className="col-span-2 flex flex-row">
                  <label
                    htmlFor="usernameText"
                    className="block text-sm/6 font-medium text-gray-900 my-auto"
                  >
                    <div className="flex">
                      <span className="leading-6">Retry Duration</span>
                      <div
                        className="flex flex-row cursor-pointer"
                        id="gcRepositoryRetentionDaysHelp"
                        onClick={() => {
                          let tooltip = new Tooltip(
                            document.getElementById(
                              "tooltip-gc-repository-retention-days",
                            ),
                            document.getElementById(
                              "gcRepositoryRetentionDaysHelp",
                            ),
                            { triggerType: "click" },
                          );
                          tooltip.show();
                        }}
                      >
                        <svg
                          xmlns="http://www.w3.org/2000/svg"
                          fill="none"
                          viewBox="0 0 24 24"
                          strokeWidth={1.5}
                          stroke="currentColor"
                          className="size-4 block my-auto ml-0.5"
                        >
                          <path
                            strokeLinecap="round"
                            strokeLinejoin="round"
                            d="M9.879 7.519c1.171-1.025 3.071-1.025 4.242 0 1.172 1.025 1.172 2.687 0 3.712-.203.179-.43.326-.67.442-.745.361-1.45.999-1.45 1.827v.75M21 12a9 9 0 11-18 0 9 9 0 0118 0zm-9 5.25h.008v.008H12v-.008z"
                          />
                        </svg>
                      </div>
                      <span>:</span>
                    </div>
                  </label>
                </div>
                <div className="col-span-4 flex flex-row">
                  <input
                    type="text"
                    name="description"
                    placeholder="less than 10"
                    className={
                      retryDurationValid
                        ? "block w-full rounded-md border-0 py-1.5 text-gray-900 shadow-sm ring-1 ring-inset ring-gray-300 placeholder:text-gray-400 focus:ring-2 focus:ring-inset focus:ring-ring sm:text-sm/6"
                        : "block w-full rounded-md border-0 py-1.5 pr-10 text-red-900 ring-1 ring-inset ring-red-300 placeholder:text-red-300 focus:ring-2 focus:ring-inset focus:ring-red-500 sm:text-sm/6"
                    }
                    value={retryDuration}
                    onChange={(e) =>
                      setRetryDuration(
                        Number.isNaN(parseInt(e.target.value))
                          ? ""
                          : parseInt(e.target.value),
                      )
                    }
                  />
                </div>
              </div>
              <div className="grid grid-cols-12 gap-4 mt-4">
                <div className="col-span-2 flex flex-row">
                  <label
                    htmlFor="usernameText"
                    className="block text-sm/6 font-medium text-gray-900 my-auto"
                  >
                    <div className="flex">
                      <span className="leading-6">Enable</span>
                      <span>:</span>
                    </div>
                  </label>
                </div>
                <div className="col-span-10 flex flex-row">
                  <label className="inline-flex items-center cursor-pointer">
                    <input
                      type="checkbox"
                      checked={enable}
                      onChange={() => setEnable(!enable)}
                      className="sr-only peer"
                    />
                    <div className="relative w-11 h-6 bg-gray-200 peer-focus:outline-none peer-focus:ring-4 peer-focus:ring-ring rounded-full peer dark:bg-gray-700 peer-checked:after:translate-x-full rtl:peer-checked:after:-translate-x-full peer-checked:after:border-white after:content-[''] after:absolute after:top-0.5 after:inset-s-0.5 after:bg-white after:border-gray-300 after:border after:rounded-full after:size-5 after:transition-all dark:border-gray-600 peer-checked:bg-primary peer-checked:after:bg-primary-foreground"></div>
                  </label>
                </div>
              </div>
              <div className="mt-4 flex flex-row gap-4">
                <div className="flex items-center">
                  <input
                    id="event-namespace"
                    type="checkbox"
                    checked={eventNamespace}
                    onChange={() => setEventNamespace(!eventNamespace)}
                    className="size-4 accent-primary bg-gray-100 border-gray-300 rounded-sm focus:ring-ring dark:ring-offset-gray-800 focus:ring-2 dark:bg-gray-700 dark:border-gray-600"
                  />
                  <label
                    htmlFor="event-namespace"
                    className="ms-2 text-sm font-medium text-gray-900 dark:text-gray-300"
                  >
                    Namespace Event
                  </label>
                </div>
                <div className="flex items-center">
                  <input
                    id="event-repository"
                    type="checkbox"
                    checked={eventRepository}
                    onChange={() => setEventRepository(!eventRepository)}
                    className="size-4 accent-primary bg-gray-100 border-gray-300 rounded-sm focus:ring-ring dark:ring-offset-gray-800 focus:ring-2 dark:bg-gray-700 dark:border-gray-600"
                  />
                  <label
                    htmlFor="event-repository"
                    className="ms-2 text-sm font-medium text-gray-900 dark:text-gray-300"
                  >
                    Repository Event
                  </label>
                </div>
                <div className="flex items-center">
                  <input
                    id="event-tag"
                    type="checkbox"
                    checked={eventTag}
                    onChange={() => setEventTag(!eventTag)}
                    className="size-4 accent-primary bg-gray-100 border-gray-300 rounded-sm focus:ring-ring dark:ring-offset-gray-800 focus:ring-2 dark:bg-gray-700 dark:border-gray-600"
                  />
                  <label
                    htmlFor="event-tag"
                    className="ms-2 text-sm font-medium text-gray-900 dark:text-gray-300"
                  >
                    Tag Event
                  </label>
                </div>
                <div className="flex items-center">
                  <input
                    id="event-artifact"
                    type="checkbox"
                    checked={eventArtifact}
                    onChange={() => setEventArtifact(!eventArtifact)}
                    className="size-4 accent-primary bg-gray-100 border-gray-300 rounded-sm focus:ring-ring dark:ring-offset-gray-800 focus:ring-2 dark:bg-gray-700 dark:border-gray-600"
                  />
                  <label
                    htmlFor="event-artifact"
                    className="ms-2 text-sm font-medium text-gray-900 dark:text-gray-300"
                  >
                    Artifact Event
                  </label>
                </div>
                <div className="flex items-center">
                  <input
                    id="event-member"
                    checked={eventMember}
                    onChange={() => setEventMember(!eventMember)}
                    type="checkbox"
                    className="size-4 accent-primary bg-gray-100 border-gray-300 rounded-sm focus:ring-ring dark:ring-offset-gray-800 focus:ring-2 dark:bg-gray-700 dark:border-gray-600"
                  />
                  <label
                    htmlFor="event-member"
                    className="ms-2 text-sm font-medium text-gray-900 dark:text-gray-300"
                  >
                    Member Event
                  </label>
                </div>
              </div>
            </div>
            <DialogFooter>
              <Button
                variant="outline"
                onClick={() => setUpdateWebhookModal(false)}
              >
                Cancel
              </Button>
              <Button onClick={() => updateWebhook()}>Save</Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      </TableCell>
      <TableCell
        className="absolute hidden"
        onClick={(e) => {
          e.preventDefault();
        }}
      >
        <Dialog open={deleteWebhookModal} onOpenChange={setDeleteWebhookModal}>
          <DialogContent className="sm:max-w-lg">
            <div className="flex items-start gap-4">
              <div className="mx-auto flex size-10 shrink-0 items-center justify-center rounded-full bg-red-100 sm:mx-0">
                <ExclamationTriangleIcon
                  className="size-6 text-red-600"
                  aria-hidden="true"
                />
              </div>
              <div className="text-center sm:text-left">
                <DialogTitle>Delete webhook</DialogTitle>
                <DialogDescription className="mt-2">
                  Are you sure you want to delete the webhook{" "}
                  <span className="text-foreground font-medium">
                    {webhookObj.url}
                  </span>
                </DialogDescription>
              </div>
            </div>
            <DialogFooter>
              <Button
                variant="outline"
                onClick={() => setDeleteWebhookModal(false)}
              >
                Cancel
              </Button>
              <Button
                variant="destructive"
                onClick={() => {
                  setDeleteWebhookModal(false);
                  deleteWebhook();
                }}
              >
                Delete
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      </TableCell>
    </TableRow>
  );
}
