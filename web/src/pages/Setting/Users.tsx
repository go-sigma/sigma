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
import { Ban, CornerDownLeft, EllipsisVertical, Info, SquarePen } from "lucide-react";
import { Fragment, useEffect, useState } from "react";
import { Helmet, HelmetProvider } from "react-helmet-async";

import AvatarUpload from "@/components/AvatarUpload";
import Header from "@/components/Header";
import Menu from "@/components/Menu";
import Toast from "@/components/Notification";
import OrderHeader from "@/components/OrderHeader";
import Pagination from "@/components/Pagination";
import PasswordInput from "@/components/PasswordInput";
import QuotaSimple from "@/components/QuotaSimple";
import RelativeTime from "@/components/RelativeTime";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog as ShadDialog,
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
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { useTranslation } from "@/i18n/useTranslation";
import { IHTTPError, IOrder, IUserItem, IUserList, IUserSelf } from "@/interfaces";
import Settings from "@/Settings";
import { isEmail, Regex } from "@/utils";

const supportRoles = [
  { id: 1, name: "Admin" },
  { id: 2, name: "User" },
];

export default function ({ localServer }: { localServer: string }) {
  const { t } = useTranslation();
  const [searchUsername, setSearchUsername] = useState("");
  const [createUserModal, setCreateUserModal] = useState(false);

  const [usernameText, setUsernameText] = useState("");
  const usernameTextValid = usernameText.length === 0 || Regex.Username.test(usernameText);
  const [avatar, setAvatar] = useState("");
  const [passwordText, setPasswordText] = useState("");
  const [passwordTextValid, setPasswordTextValid] = useState(true);
  useEffect(() => {
    if (passwordText.length > 0) {
      axios
        .post(localServer + `/api/v1/validators/password`, { password: passwordText })
        .then((response) => {
          setPasswordTextValid(response?.status === 204);
        })
        .catch(() => setPasswordTextValid(false));
    }
  }, [passwordText, localServer]);

  const [createdAtOrder, setCreatedAtOrder] = useState(IOrder.None);
  const [lastLoginOrder, setLastLoginOrder] = useState(IOrder.None);
  const [sortOrder, setSortOrder] = useState(IOrder.None);
  const [sortName, setSortName] = useState("");

  const resetOrder = () => {
    setLastLoginOrder(IOrder.None);
    setCreatedAtOrder(IOrder.None);
  };

  const [userList, setUserList] = useState<IUserList>({} as IUserList);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [refresh, setRefresh] = useState({});

  const [namespaceCountLimit, setNamespaceCountLimit] = useState<string | number>(0);
  const namespaceCountLimitValid =
    Number.isInteger(namespaceCountLimit) && parseInt(namespaceCountLimit.toString()) >= 0;
  const [emailInput, setEmailInput] = useState("");
  const emailInputValid = emailInput.length === 0 || isEmail(emailInput);

  useEffect(() => {
    let url = `${localServer}/api/v1/users/?page=${page}`;
    if (searchUsername !== "") url += `&name=${searchUsername}`;
    if (sortName !== "") url += `&sort=${sortName}&method=${sortOrder.toString()}`;
    axios
      .get(url)
      .then((response) => {
        if (response?.status === 200) {
          setUserList(response.data as IUserList);
          setTotal((response.data as IUserList).total);
        }
      })
      .catch((error) => {
        const errorcode = error.response?.data as IHTTPError;
        Toast({ level: "warning", title: errorcode?.title, message: errorcode?.description });
      });
  }, [refresh, localServer, page, searchUsername, sortName, sortOrder]);

  // The signed in user cannot change their own status or role, so the page
  // needs to know who is currently logged in to disable those controls.
  const [selfUsername, setSelfUsername] = useState("");
  useEffect(() => {
    axios
      .get(localServer + "/api/v1/users/self")
      .then((response) => {
        if (response?.status === 200) {
          setSelfUsername((response.data as IUserSelf).username);
        }
      })
      .catch(() => {});
  }, [localServer]);

  const [role, setRole] = useState("User");

  const createUser = () => {
    if (!(usernameTextValid && passwordTextValid)) {
      Toast({
        level: "warning",
        title: t("common.formValidateFailed"),
        message: t("common.checkForm"),
      });
      return;
    }
    axios
      .post(localServer + `/api/v1/users/`, {
        username: usernameText,
        password: passwordText,
        email: emailInput,
        avatar: avatar,
        namespace_limit: namespaceCountLimit,
        role: role,
      })
      .then((response) => {
        if (response?.status === 201) {
          Toast({
            level: "success",
            title: t("common.success"),
            message: t("setting.createUserSuccess"),
          });
          setCreateUserModal(false);
          setRefresh({});
          setUsernameText("");
          setPasswordText("");
          setEmailInput("");
          setAvatar("");
          setNamespaceCountLimit(0);
          setRole("User");
        }
      })
      .catch((error) => {
        const errorcode = error.response?.data as IHTTPError;
        Toast({ level: "warning", title: errorcode?.title, message: errorcode?.description });
      });
  };

  return (
    <Fragment>
      <HelmetProvider>
        <Helmet>
          <title>sigma - Settings Users</title>
        </Helmet>
      </HelmetProvider>
      <div className="min-h-screen flex overflow-hidden bg-background">
        <Menu localServer={localServer} item="users" />
        <div className="flex flex-col w-0 flex-1 overflow-hidden h-screen">
          <main className="relative z-0 focus:outline-none">
            <Header title={t("header.settingUsers")} />
            <div className="py-4 flex justify-between">
              <div className="px-4 flex gap-2">
                <div className="relative flex items-center">
                  <Label
                    htmlFor="usernameSearch"
                    className="floating-label absolute -top-2 left-2 inline-block px-1 text-xs font-medium text-foreground z-10"
                  >
                    Username
                  </Label>
                  <Input
                    id="usernameSearch"
                    placeholder="search username"
                    value={searchUsername}
                    onChange={(e) => setSearchUsername(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key == "Enter") setRefresh({});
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
                <Button onClick={() => setCreateUserModal(true)}>Create</Button>
              </div>
            </div>
          </main>
          <div className="flex min-h-0 flex-1 overflow-hidden **:data-[slot=table-container]:h-full **:data-[slot=table-container]:overflow-y-auto">
            <div className="w-full">
              <Table>
                <TableHeader className="[&_th]:font-normal">
                  <TableRow>
                    <TableHead>Username</TableHead>
                    <TableHead className="text-right">Namespace count</TableHead>
                    <TableHead className="text-right">Status</TableHead>
                    <TableHead className="text-right">
                      <OrderHeader
                        text="Last Login"
                        orderStatus={lastLoginOrder}
                        setOrder={(e) => {
                          resetOrder();
                          setLastLoginOrder(e);
                          setSortOrder(e);
                          setSortName("last_login");
                          setRefresh({});
                        }}
                      />
                    </TableHead>
                    <TableHead className="text-right">
                      <OrderHeader
                        text="Created at"
                        orderStatus={createdAtOrder}
                        setOrder={(e) => {
                          resetOrder();
                          setCreatedAtOrder(e);
                          setSortOrder(e);
                          setSortName("created_at");
                          setRefresh({});
                        }}
                      />
                    </TableHead>
                    <TableHead className="text-center">Action</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {userList.items?.map((userObj) => (
                    <TableItemRow
                      key={userObj.id}
                      localServer={localServer}
                      user={userObj}
                      setRefresh={setRefresh}
                      selfUsername={selfUsername}
                    />
                  ))}
                </TableBody>
              </Table>
            </div>
          </div>
          <Pagination limit={Settings.PageSize} page={page} setPage={setPage} total={total} />
        </div>
      </div>

      {/* Create User Modal */}
      <ShadDialog open={createUserModal} onOpenChange={setCreateUserModal}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>Create User</DialogTitle>
          </DialogHeader>
          <div className="grid gap-4 py-4">
            <div className="grid gap-2">
              <Label className="flex items-center gap-1">
                Avatar
                <Tooltip>
                  <TooltipTrigger>
                    <Info className="size-3.5 text-muted-foreground" />
                  </TooltipTrigger>
                  <TooltipContent>{t("avatar.hint")}</TooltipContent>
                </Tooltip>
              </Label>
              <AvatarUpload value={avatar} fallback={usernameText} onChange={setAvatar} />
            </div>
            <div className="grid gap-2">
              <Label>
                <span className="text-destructive">*</span>Username
              </Label>
              <Input
                placeholder="username"
                value={usernameText}
                onChange={(e) => setUsernameText(e.target.value)}
                data-invalid={!usernameTextValid ? true : undefined}
              />
              {!usernameTextValid && (
                <p className="text-xs text-destructive">Not a valid username.</p>
              )}
            </div>
            <div className="grid gap-2">
              <Label>
                <span className="text-destructive">*</span>Password
              </Label>
              <Input
                type="password"
                placeholder="password"
                value={passwordText}
                onChange={(e) => setPasswordText(e.target.value)}
                data-invalid={!passwordTextValid ? true : undefined}
              />
              {!passwordTextValid && (
                <p className="text-xs text-destructive">Password is invalid.</p>
              )}
            </div>
            <div className="grid gap-2">
              <Label>
                <span className="text-destructive">*</span>Email
              </Label>
              <Input
                placeholder="email"
                value={emailInput}
                onChange={(e) => setEmailInput(e.target.value)}
                data-invalid={!emailInputValid ? true : undefined}
              />
              {!emailInputValid && <p className="text-xs text-destructive">Email is invalid.</p>}
            </div>
            {role === "User" && (
              <div className="grid gap-2">
                <Label className="flex items-center gap-1">
                  Namespace count limit
                  <Tooltip>
                    <TooltipTrigger>
                      <Info className="size-3.5 text-muted-foreground" />
                    </TooltipTrigger>
                    <TooltipContent>0 means no limit</TooltipContent>
                  </Tooltip>
                </Label>
                <Input
                  type="number"
                  placeholder="0 means no limit"
                  value={namespaceCountLimit}
                  onChange={(e) =>
                    setNamespaceCountLimit(
                      Number.isNaN(parseInt(e.target.value)) ? "" : parseInt(e.target.value),
                    )
                  }
                  data-invalid={!namespaceCountLimitValid ? true : undefined}
                />
                {!namespaceCountLimitValid && (
                  <p className="text-xs text-destructive">Not a valid namespace count limit.</p>
                )}
              </div>
            )}
            <div className="grid gap-2">
              <Label>Role</Label>
              <Select
                value={role}
                onValueChange={(v) => {
                  if (v) setRole(v);
                }}
              >
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent className="min-w-0">
                  {supportRoles.map((r) => (
                    <SelectItem key={r.name} value={r.name}>
                      {r.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setCreateUserModal(false)}>
              Cancel
            </Button>
            <Button onClick={createUser}>Create</Button>
          </DialogFooter>
        </DialogContent>
      </ShadDialog>
    </Fragment>
  );
}

function TableItemRow({
  localServer,
  user,
  setRefresh,
  selfUsername,
}: {
  localServer: string;
  user: IUserItem;
  setRefresh: (param: any) => void;
  selfUsername: string;
}) {
  const { t } = useTranslation();
  const isSelf = user.username === selfUsername;
  // Root is the bootstrap superuser; expose it as Admin in the role selector
  // because Root cannot be assigned to other users.
  const [role, setRole] = useState(
    user.role === "Root" ? "Admin" : user.role === "" ? "User" : user.role,
  );
  const [usernameText, setUsernameText] = useState(user.username);
  const usernameTextValid = usernameText.length === 0 || Regex.Username.test(usernameText);
  const [passwordText, setPasswordText] = useState("");
  const [passwordTextValid, setPasswordTextValid] = useState(true);
  useEffect(() => {
    if (passwordText.length > 0) {
      axios
        .post(localServer + `/api/v1/validators/password`, { password: passwordText })
        .then((response) => {
          setPasswordTextValid(response?.status === 204);
        })
        .catch(() => setPasswordTextValid(false));
    }
  }, [passwordText, localServer]);

  const [namespaceCountLimit, setNamespaceCountLimit] = useState<string | number>(
    user.namespace_limit,
  );
  const [emailInput, setEmailInput] = useState(user.email);
  const emailInputValid = emailInput.length === 0 || isEmail(emailInput);
  const [avatarText, setAvatarText] = useState(user.avatar ?? "");

  const [updateUserModal, setUpdateUserModal] = useState(false);

  const updateUser = () => {
    const data: { [key: string]: any } = {
      email: emailInput,
      username: usernameText,
      namespace_limit: namespaceCountLimit,
      avatar: avatarText,
    };
    // A user is not allowed to update their own role.
    if (!isSelf) data["role"] = role;
    if (passwordText.length != 0) data["password"] = passwordText;
    axios
      .put(localServer + `/api/v1/users/${user.id}`, data)
      .then((response) => {
        if (response?.status === 204) {
          Toast({ level: "success", title: "Success", message: "Update user info success" });
          setUpdateUserModal(false);
          setRefresh({});
          setPasswordText("");
        }
      })
      .catch((error) => {
        const errorcode = error.response?.data as IHTTPError;
        Toast({ level: "warning", title: errorcode?.title, message: errorcode?.description });
      });
  };

  return (
    <>
      <TableRow className="align-middle">
        <TableCell>
          <div className="flex min-w-0 items-center gap-3">
            <Avatar className="size-8 rounded-lg after:rounded-lg">
              {user.avatar && (
                <AvatarImage src={user.avatar} alt={user.username} className="rounded-lg" />
              )}
              <AvatarFallback className="rounded-lg text-xs">
                {user.username.charAt(0).toUpperCase()}
              </AvatarFallback>
            </Avatar>
            <div className="truncate">
              <span>{user.username}</span>
              <span className="text-muted-foreground font-normal ml-4">{user.email}</span>
            </div>
          </div>
        </TableCell>
        <TableCell className="text-right">
          <QuotaSimple current={user.namespace_count} limit={user.namespace_limit} />
        </TableCell>
        <TableCell className="text-right">
          <Badge variant="outline">{user.status}</Badge>
        </TableCell>
        <TableCell className="text-right text-muted-foreground">
          <RelativeTime time={user.last_login} />
        </TableCell>
        <TableCell className="text-right text-muted-foreground">
          <RelativeTime time={user.created_at} />
        </TableCell>
        <TableCell className="text-center">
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
              <DropdownMenuItem onClick={() => setUpdateUserModal(true)}>
                <SquarePen />
                <span>{t("common.update")}</span>
              </DropdownMenuItem>
              <DropdownMenuItem
                disabled={isSelf}
                onClick={() => {
                  axios
                    .put(localServer + `/api/v1/users/${user.id}`, { status: "Inactive" })
                    .then((response) => {
                      if (response?.status === 204) {
                        Toast({
                          level: "success",
                          title: "Success",
                          message: "Deactivate user success",
                        });
                        setRefresh({});
                      }
                    })
                    .catch((error) => {
                      const errorcode = error.response?.data as IHTTPError;
                      Toast({
                        level: "warning",
                        title: errorcode?.title,
                        message: errorcode?.description,
                      });
                    });
                }}
              >
                <Ban />
                <span>Inactive</span>
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </TableCell>
      </TableRow>

      <ShadDialog open={updateUserModal} onOpenChange={setUpdateUserModal}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>Update User</DialogTitle>
          </DialogHeader>
          <div className="grid gap-4 py-4">
            <div className="grid gap-2">
              <Label className="flex items-center gap-1">
                Avatar
                <Tooltip>
                  <TooltipTrigger>
                    <Info className="size-3.5 text-muted-foreground" />
                  </TooltipTrigger>
                  <TooltipContent>{t("avatar.hint")}</TooltipContent>
                </Tooltip>
              </Label>
              <AvatarUpload value={avatarText} fallback={usernameText} onChange={setAvatarText} />
            </div>
            <div className="grid gap-2">
              <Label>
                <span className="text-destructive">*</span>Username
              </Label>
              <Input
                value={usernameText}
                onChange={(e) => setUsernameText(e.target.value)}
                data-invalid={!usernameTextValid ? true : undefined}
              />
            </div>
            <div className="grid gap-2">
              <Label>Password</Label>
              <PasswordInput
                placeholder="Leave empty to keep current"
                value={passwordText}
                onChange={(e) => setPasswordText(e.target.value)}
                data-invalid={passwordText.length > 0 && !passwordTextValid ? true : undefined}
              />
            </div>
            <div className="grid gap-2">
              <Label>
                <span className="text-destructive">*</span>Email
              </Label>
              <Input
                value={emailInput}
                onChange={(e) => setEmailInput(e.target.value)}
                data-invalid={!emailInputValid ? true : undefined}
              />
            </div>
            <div className="grid gap-2">
              <Label>Namespace count limit</Label>
              <Input
                type="number"
                placeholder="0 means no limit"
                value={namespaceCountLimit}
                onChange={(e) =>
                  setNamespaceCountLimit(
                    Number.isNaN(parseInt(e.target.value)) ? "" : parseInt(e.target.value),
                  )
                }
              />
            </div>
            <div className="grid gap-2">
              <Label>Role</Label>
              <Select
                value={role}
                onValueChange={(v) => {
                  if (v) setRole(v);
                }}
                disabled={isSelf}
              >
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent className="min-w-0">
                  {supportRoles.map((r) => (
                    <SelectItem key={r.name} value={r.name}>
                      {r.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setUpdateUserModal(false)}>
              Cancel
            </Button>
            <Button onClick={updateUser}>Update</Button>
          </DialogFooter>
        </DialogContent>
      </ShadDialog>
    </>
  );
}
