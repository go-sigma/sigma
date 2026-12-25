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
import dayjs from "dayjs";
import { CornerDownLeft, EllipsisVertical, SquarePen, Trash2 } from "lucide-react";
import { Fragment, useCallback, useEffect, useState } from "react";
import { Helmet, HelmetProvider } from "react-helmet-async";
import { useNavigate, useParams } from "react-router-dom";
import { useDebounce } from "react-use";

import Header from "@/components/Header";
import { useNamespaceId } from "@/hooks/useNamespaceId";
import IMenu from "@/components/Menu";
import Notification from "@/components/Notification";
import OrderHeader from "@/components/OrderHeader";
import Pagination from "@/components/Pagination";
import Quota from "@/components/Quota";
import QuotaSimple from "@/components/QuotaSimple";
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
import {
  IHTTPError,
  INamespaceItem,
  IOrder,
  IRepositoryItem,
  IRepositoryList,
  IUserSelf,
} from "@/interfaces";
import { NamespaceRole, UserRole } from "@/interfaces/enums";
import Settings from "@/Settings";
import { calcUnit } from "@/utils";

export default function ({ localServer }: { localServer: string }) {
  const { t } = useTranslation();
  const [repositoryList, setRepositoryList] = useState<IRepositoryList>(
    {} as IRepositoryList,
  );
  const [refresh, setRefresh] = useState({});
  const [page, setPage] = useState(1);
  const [searchRepository, setSearchRepository] = useState("");
  const [total, setTotal] = useState(0);

  const { namespace } = useParams<{ namespace: string }>();
  // Resolved from ?namespace_id, or looked up from the namespace in the route: interpolating a
  // missing id produced requests such as "/namespaces/null/repositories".
  const namespaceId = useNamespaceId(localServer);
  const [namespaceObj, setNamespaceObj] = useState<INamespaceItem>(
    {} as INamespaceItem,
  );

  useEffect(() => {
    if (!namespaceId) return;
    axios
      .get(`${localServer}/api/v1/namespaces/${namespaceId}`)
      .then((response) => {
        if (response.status == 200)
          setNamespaceObj(response.data as INamespaceItem);
      })
      .catch(() => {});
  }, [localServer, namespaceId]);

  const [repositoryText, setRepositoryText] = useState("");
  const [repositoryTextValid, setRepositoryTextValid] = useState(true);
  useEffect(() => {
    if (repositoryText != "") {
      setRepositoryTextValid(/^[a-z][0-9a-z-]{0,20}$/.test(repositoryText));
    }
  }, [repositoryText]);
  const [descriptionText, setDescriptionText] = useState("");
  const descriptionTextValid =
    descriptionText === "" || /^.{0,30}$/.test(descriptionText);
  const [tagCountLimit, setTagCountLimit] = useState<string | number>(0);
  const [tagCountLimitValid, setTagCountLimitValid] = useState(true);
  useEffect(() => {
    setTagCountLimitValid(
      Number.isInteger(tagCountLimit) &&
        parseInt(tagCountLimit.toString()) >= 0,
    );
  }, [tagCountLimit]);
  const [realSizeLimit, setRealSizeLimit] = useState(0);
  const [sizeLimit, setSizeLimit] = useState<string | number>(0);
  const [sizeLimitValid, setSizeLimitValid] = useState(true);
  const [sizeLimitUnit, setSizeLimitUnit] = useState("MiB");
  useEffect(() => {
    setSizeLimitValid(
      Number.isInteger(sizeLimit) && parseInt(sizeLimit.toString()) >= 0,
    );
  }, [sizeLimit]);
  useEffect(() => {
    let sl = 0;
    if (Number.isInteger(sizeLimit)) sl = parseInt(sizeLimit.toString());
    switch (sizeLimitUnit) {
      case "MiB":
        setRealSizeLimit(sl * 2 ** 20);
        break;
      case "GiB":
        setRealSizeLimit(sl * 2 ** 30);
        break;
      case "TiB":
        setRealSizeLimit(sl * 2 ** 40);
        break;
    }
  }, [sizeLimit, sizeLimitUnit]);
  const [createRepositoryModal, setCreateRepositoryModal] = useState(false);

  const createRepository = () => {
    if (!(
      repositoryTextValid &&
      descriptionTextValid &&
      sizeLimitValid &&
      tagCountLimitValid
    )) {
      Notification({
        level: "warning",
        title: t("common.formValidateFailed"),
        message: t("common.checkForm"),
      });
      return;
    }
    setCreateRepositoryModal(false);
    axios
      .post(localServer + `/api/v1/namespaces/${namespaceId}/repositories/`, {
        name: namespace + "/" + repositoryText,
        description: descriptionText,
        size_limit: realSizeLimit,
        tag_limit: tagCountLimit,
      } as IRepositoryItem)
      .then((response) => {
        if (response.status === 201) {
          setRepositoryText("");
          setDescriptionText("");
          setTagCountLimit(0);
          setSizeLimit(0);
          setRefresh({});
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

  const validateRepository = () => {
    if (repositoryText === "") return;
    axios
      .get(
        localServer +
          `/api/v1/validators/reference?reference=${namespace}/${repositoryText}`,
      )
      .then((response) => {
        setRepositoryTextValid(response?.status === 204);
      })
      .catch(() => setRepositoryTextValid(false));
  };
  useDebounce(validateRepository, 300, [repositoryText]);

  const [sizeOrder, setSizeOrder] = useState(IOrder.None);
  const [tagCountOrder, setTagCountOrder] = useState(IOrder.None);
  const [createdAtOrder, setCreatedAtOrder] = useState(IOrder.None);
  const [updatedAtOrder, setUpdatedAtOrder] = useState(IOrder.None);
  const [sortOrder, setSortOrder] = useState(IOrder.None);
  const [sortName, setSortName] = useState("");

  const resetOrder = () => {
    setSizeOrder(IOrder.None);
    setTagCountOrder(IOrder.None);
    setCreatedAtOrder(IOrder.None);
    setUpdatedAtOrder(IOrder.None);
  };

  const fetchRepository = useCallback(() => {
    if (!namespaceId) {
      return;
    }
    let url =
      localServer +
      `/api/v1/namespaces/${namespaceId}/repositories/?limit=${Settings.PageSize}&page=${page}`;
    if (searchRepository !== "") url += `&name=${searchRepository}`;
    if (sortName !== "")
      url += `&sort=${sortName}&method=${sortOrder.toString()}`;
    axios
      .get(url)
      .then((response) => {
        if (response?.status === 200) {
          setRepositoryList(response.data as IRepositoryList);
          setTotal((response.data as IRepositoryList).total);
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
  }, [localServer, namespaceId, page, searchRepository, sortName, sortOrder]);

  useEffect(fetchRepository, [fetchRepository, refresh]);

  const [userObj, setUserObj] = useState<IUserSelf>({} as IUserSelf);

  useEffect(() => {
    axios
      .get(localServer + "/api/v1/users/self")
      .then((response) => {
        if (response.status === 200) setUserObj(response.data as IUserSelf);
      })
      .catch(() => {});
  }, [localServer]);

  const canManage =
    userObj.role == UserRole.Admin ||
    userObj.role == UserRole.Root ||
    (namespaceObj.role != undefined &&
      (namespaceObj.role == NamespaceRole.Admin ||
        namespaceObj.role == NamespaceRole.Manager));

  return (
    <Fragment>
      <HelmetProvider>
        <Helmet>
          <title>sigma - Namespace Repositories</title>
        </Helmet>
      </HelmetProvider>
      <div className="min-h-screen flex overflow-hidden bg-background">
        <IMenu
          localServer={localServer}
          item="repositories"
          namespace={namespace}
          namespace_id={namespaceId || ""}
        />
        <div className="flex flex-col w-0 flex-1 overflow-hidden h-screen">
          <main className="relative z-0 focus:outline-none">
            <Header title={t("header.repository")} />
            <div className="py-4 flex justify-between items-center">
              <div className="px-4">
                <div className="relative flex items-center">
                  <Label
                    htmlFor="repositorySearch"
                    className="floating-label absolute -top-2 left-2 inline-block px-1 text-xs font-medium text-foreground z-10"
                  >
                    {t("common.repository")}
                  </Label>
                  <Input
                    id="repositorySearch"
                    placeholder={t("repository.searchPlaceholder")}
                    value={searchRepository}
                    onChange={(e) => setSearchRepository(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key == "Enter") fetchRepository();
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
                <Button
                  onClick={() => canManage && setCreateRepositoryModal(true)}
                  disabled={!canManage}
                >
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
                    <TableHead>{t("repository.table.name")}</TableHead>
                    <TableHead className="text-right">
                      <OrderHeader
                        text={t("repository.table.size")}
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
                        text={t("repository.table.tagCount")}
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
                      <OrderHeader
                        text={t("repository.table.createdAt")}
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
                        text={t("repository.table.updatedAt")}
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
                  {repositoryList.items?.map((repo) => (
                    <TableItem
                      key={repo.id}
                      localServer={localServer}
                      user={userObj}
                      namespace={namespaceObj}
                      repository={repo}
                      setRefresh={setRefresh}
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

      {/* Create Repository Modal */}
      <Dialog
        open={createRepositoryModal}
        onOpenChange={setCreateRepositoryModal}
      >
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>{t("common.create")} Repository</DialogTitle>
          </DialogHeader>
          <div className="grid gap-4 py-4">
            <div className="grid gap-2">
              <Label>
                <span className="text-destructive">*</span>Name
              </Label>
              <div className="flex">
                <span className="inline-flex items-center rounded-l-md border border-r-0 border-border bg-muted px-3 text-sm text-muted-foreground">
                  {namespace}/
                </span>
                <Input
                  placeholder="2-20 lowercase characters"
                  value={repositoryText}
                  onChange={(e) => setRepositoryText(e.target.value)}
                  className="rounded-l-none"
                  data-invalid={!repositoryTextValid ? true : undefined}
                />
              </div>
              {!repositoryTextValid && (
                <p className="text-xs text-destructive">
                  Not a valid repository name.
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
                  Not a valid description.
                </p>
              )}
            </div>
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
                  <SelectContent>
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
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => setCreateRepositoryModal(false)}
            >
              Cancel
            </Button>
            <Button onClick={createRepository}>Create</Button>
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
  repository,
  setRefresh,
}: {
  localServer: string;
  user: IUserSelf;
  namespace: INamespaceItem;
  repository: IRepositoryItem;
  setRefresh: (param: any) => void;
}) {
  const { t } = useTranslation();
  const navigate = useNavigate();

  const [deleteRepositoryModal, setDeleteRepositoryModal] = useState(false);
  const [descriptionText, setDescriptionText] = useState(
    repository.description,
  );
  const descriptionTextValid =
    descriptionText === "" || /^.{0,30}$/.test(descriptionText);
  useEffect(() => {
    if (descriptionText != "") {
    }
  }, [descriptionText]);
  const [tagCountLimit, setTagCountLimit] = useState<string | number>(
    repository.tag_limit,
  );
  const tagCountLimitValid =
    Number.isInteger(tagCountLimit) && parseInt(tagCountLimit.toString()) >= 0;
  let calcUnitObj = calcUnit(repository.size_limit);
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
  const [updateRepositoryModal, setUpdateRepositoryModal] = useState(false);

  const canManage =
    user.role == UserRole.Admin ||
    user.role == UserRole.Root ||
    (ns.role != undefined &&
      (ns.role == NamespaceRole.Admin || ns.role == NamespaceRole.Manager));

  const updateRepository = () => {
    if (!(descriptionTextValid && sizeLimitValid && tagCountLimitValid)) {
      Notification({
        level: "warning",
        title: "Form validate failed",
        message: "Please check the field in the form.",
      });
      return;
    }
    setUpdateRepositoryModal(false);
    axios
      .put(
        localServer +
          `/api/v1/namespaces/${ns.id}/repositories/${repository.id}`,
        {
          description: descriptionText,
          size_limit: realSizeLimit,
          tag_limit: tagCountLimit,
        } as IRepositoryItem,
      )
      .then((response) => {
        if (response.status === 204) setRefresh({});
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

  const deleteRepository = () => {
    axios
      .delete(
        localServer +
          `/api/v1/namespaces/${ns.id}/repositories/${repository.id}`,
      )
      .then((response) => {
        if (response.status === 204) setRefresh({});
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
      <TableRow>
        <TableCell
          className="cursor-pointer"
          onClick={() =>
            navigate(
              `/namespaces/${ns.name}/repository/tags?namespace_id=${repository.namespace_id}&repository_name=${repository.name}&repository_id=${repository.id}`,
            )
          }
        >
          <div className="truncate">
            <span>{repository.name}</span>
            <span className="text-muted-foreground font-normal ml-4">
              {repository.description}
            </span>
          </div>
        </TableCell>
        <TableCell className="text-right">
          <Quota current={repository.size} limit={repository.size_limit} />
        </TableCell>
        <TableCell className="text-right">
          <QuotaSimple
            current={repository.tag_count}
            limit={repository.tag_limit}
          />
        </TableCell>
        <TableCell className="text-right text-muted-foreground">
          {dayjs
            .utc(repository.created_at)
            .tz(dayjs.tz.guess())
            .format("YYYY-MM-DD HH:mm:ss")}
        </TableCell>
        <TableCell className="text-right text-muted-foreground">
          {dayjs
            .utc(repository.updated_at)
            .tz(dayjs.tz.guess())
            .format("YYYY-MM-DD HH:mm:ss")}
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
                  onClick={() => setUpdateRepositoryModal(true)}
                >
                  <SquarePen />
                  <span>{t("common.update")}</span>
                </DropdownMenuItem>
                <DropdownMenuItem
                  variant="destructive"
                  onClick={() => setDeleteRepositoryModal(true)}
                >
                  <Trash2 />
                  <span>{t("common.delete")}</span>
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          )}
        </TableCell>
      </TableRow>

      {/* Update Repository Modal */}
      <Dialog
        open={updateRepositoryModal}
        onOpenChange={setUpdateRepositoryModal}
      >
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>Update Repository</DialogTitle>
          </DialogHeader>
          <div className="grid gap-4 py-4">
            <div className="grid gap-2">
              <Label>Name</Label>
              <Input value={repository.name} disabled />
            </div>
            <div className="grid gap-2">
              <Label>Description</Label>
              <Input
                placeholder="30 characters"
                value={descriptionText}
                onChange={(e) => setDescriptionText(e.target.value)}
                data-invalid={!descriptionTextValid ? true : undefined}
              />
            </div>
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
                  <SelectContent>
                    <SelectItem value="MiB">MiB</SelectItem>
                    <SelectItem value="GiB">GiB</SelectItem>
                    <SelectItem value="TiB">TiB</SelectItem>
                  </SelectContent>
                </Select>
              </div>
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
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => setUpdateRepositoryModal(false)}
            >
              Cancel
            </Button>
            <Button onClick={updateRepository}>Update</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Delete Repository Dialog */}
      <AlertDialog
        open={deleteRepositoryModal}
        onOpenChange={setDeleteRepositoryModal}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Delete repository</AlertDialogTitle>
            <AlertDialogDescription>
              Are you sure you want to delete the repository{" "}
              <strong>{repository.name}</strong>?
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={deleteRepository}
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
