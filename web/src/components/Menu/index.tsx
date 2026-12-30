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
  ArrowRightLeft,
  Boxes,
  ChevronRight,
  ChevronsUpDown,
  ChevronUp,
  List,
  House,
  LayoutGrid,
  Search,
  Server,
  Network,
  ScrollText,
  Settings,
  Users,
  FileText,
  Webhook,
  ExternalLink,
  User,
  Lock,
  Info,
  LogIn,
  LogOut,
  Languages,
  Monitor,
  Moon,
  Sun,
} from "lucide-react";
import { type ReactNode, useCallback, useContext, useEffect, useMemo, useState } from "react";
import { Link, useLocation, useNavigate } from "react-router-dom";

import AvatarUpload from "@/components/AvatarUpload";
import Toast from "@/components/Notification";
import PasswordInput from "@/components/PasswordInput";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from "@/components/ui/collapsible";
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
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarMenuSubButton,
  SidebarMenuSubItem,
  SidebarProvider,
} from "@/components/ui/sidebar";
import type { MessageKey } from "@/i18n/types";
import { useTranslation } from "@/i18n/useTranslation";
import {
  IEndpoint,
  IHTTPError,
  INamespaceItem,
  INamespaceList,
  ISystemConfig,
  IUserSelf,
  IVersion,
} from "@/interfaces";
import { Locale, ThemeMode, useUiStore } from "@/stores";
import { formatBytes, isEmail, Regex } from "@/utils";
import { setupAutoRefreshToken, teardownAutoRefreshToken } from "@/utils/request";
import { clearSession } from "@/utils/session";

import { AppLayoutMenuContext } from "./context";

type MenuSection = "summary" | "repositories" | "members" | "tasks" | "webhooks" | "audits";

type MenuProps = {
  localServer: string;
  item: string;
  namespace?: string;
  namespace_id?: string;
  repository?: string;
  repository_id?: string;
  section?: MenuSection;
  tag?: string;
  selfClick?: boolean;
  persistent?: boolean;
};

const namespaceSections: { key: MenuSection; path: string; labelKey: MessageKey }[] = [
  { key: "summary", path: "namespace-summary", labelKey: "common.summary" },
  { key: "repositories", path: "repositories", labelKey: "common.repositoryList" },
  { key: "members", path: "members", labelKey: "common.members" },
  { key: "tasks", path: "tasks", labelKey: "common.task" },
  { key: "webhooks", path: "webhooks", labelKey: "common.webhook" },
  { key: "audits", path: "audits", labelKey: "menu.audit" },
];

const namespaceSectionIcons: Record<MenuSection, typeof House> = {
  summary: LayoutGrid,
  repositories: Boxes,
  members: Users,
  tasks: FileText,
  webhooks: Webhook,
  audits: ScrollText,
};

function switcherNamespaceMeta(
  ns: { repositoryCount?: number; size?: number },
  t: (key: MessageKey) => string,
) {
  const parts: string[] = [];
  if (ns.repositoryCount != null) {
    parts.push(
      `${ns.repositoryCount} ${ns.repositoryCount === 1 ? t("menu.repository") : t("menu.repositories")}`,
    );
  }
  if (ns.size != null) {
    parts.push(formatBytes(ns.size));
  }
  return parts.join(" · ");
}

function SidebarSubLink({
  to,
  active,
  children,
}: {
  to: string;
  active?: boolean;
  children: ReactNode;
}) {
  const location = useLocation();
  // Only the entry of the page that is already open skips the navigation. A repository sub-page
  // highlights "Repository list" without being that page, so the pathname decides whether a click
  // would navigate instead of relying on the active flag.
  const isCurrentPage = location.pathname === to.split("?")[0];

  return (
    <SidebarMenuSubItem>
      <SidebarMenuSubButton
        render={
          <Link
            to={to}
            onClick={
              isCurrentPage
                ? (event) => {
                    if (!event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey)
                      event.preventDefault();
                  }
                : undefined
            }
          />
        }
        isActive={active}
      >
        {children}
      </SidebarMenuSubButton>
    </SidebarMenuSubItem>
  );
}

export default function Menu(props: MenuProps) {
  const hasAppLayoutMenu = useContext(AppLayoutMenuContext);
  if (hasAppLayoutMenu && !props.persistent) {
    return null;
  }

  return (
    // The sidebar is rendered as a sibling of the page content, so the
    // SidebarProvider wrapper must size itself to the sidebar width instead of
    // taking the full width (its default `w-full` would squeeze the content).
    <SidebarProvider defaultOpen className="w-auto shrink-0">
      <MenuContent {...props} />
    </SidebarProvider>
  );
}

function MenuContent({ localServer, item, namespace, namespace_id, section }: MenuProps) {
  const { t } = useTranslation();
  const themeMode = useUiStore((state) => state.themeMode);
  const setThemeMode = useUiStore((state) => state.setThemeMode);
  const locale = useUiStore((state) => state.locale);
  const setLocale = useUiStore((state) => state.setLocale);
  const namespacesActive = item === "namespaces";
  const settingsGroupActive =
    item === "settings" ||
    item === "users" ||
    item === "proxy" ||
    item === "replication" ||
    item === "tasks" ||
    item === "webhooks" ||
    item === "coderepos" ||
    item === "audits";
  const [settingsOverride, setSettingsOverride] = useState<{ scope: string; open: boolean } | null>(
    null,
  );
  const settingsScope = settingsGroupActive
    ? "settings"
    : namespace
      ? `namespace:${namespace}`
      : "other";
  const settingsOpen =
    settingsOverride?.scope === settingsScope ? settingsOverride.open : settingsGroupActive;
  const codeRepositoryActive = item === "coderepos";
  const homeActive = item === "home";
  const navigate = useNavigate();

  const [isAnonymous, setIsAnonymous] = useState(
    () => localStorage.getItem("username") === "sigma-anonymous",
  );
  const [userResolved, setUserResolved] = useState(false);
  const [loggedIn, setLoggedIn] = useState(() => !!localStorage.getItem("username"));
  const [, setUserID] = useState(0);
  const [username, setUsername] = useState(() => localStorage.getItem("username") || "");
  const [email, setEmail] = useState(() => localStorage.getItem("email") || "");
  const [avatar, setAvatar] = useState(() => localStorage.getItem("avatar") || "");

  const logout = useCallback(() => {
    let tokens: string[] = [
      localStorage.getItem("token") || "",
      localStorage.getItem("refresh_token") || "",
    ];
    axios
      .post(localServer + "/api/v1/users/logout", { tokens })
      .then(() => {
        localStorage.removeItem("token");
        localStorage.removeItem("refresh_token");
        localStorage.removeItem("username");
        localStorage.removeItem("email");
        localStorage.removeItem("avatar");
        setLoggedIn(false);
        navigate("/login");
      })
      .catch((error) => {
        const errorcode = error.response?.data as IHTTPError;
        Toast({ level: "warning", title: errorcode?.title, message: errorcode?.description });
      });
  }, [localServer, navigate]);

  useEffect(() => {
    axios
      .get(localServer + "/api/v1/users/self")
      .then((response) => {
        if (response.status === 200) {
          const user = response.data as IUserSelf;
          const avatarUrl = user.avatar || "";
          setUsername(user.username);
          setEmail(user.email);
          setAvatar(avatarUrl);
          setUserID(user.id);
          localStorage.setItem("username", user.username);
          localStorage.setItem("email", user.email);
          if (avatarUrl) {
            localStorage.setItem("avatar", avatarUrl);
          } else {
            localStorage.removeItem("avatar");
          }
          if (user.role === "Anonymous") {
            setIsAnonymous(true);
          }
          setLoggedIn(user.role !== "Anonymous");
        } else {
          const errorcode = response.data as IHTTPError;
          Toast({ level: "warning", title: errorcode.title, message: errorcode.description });
        }
      })
      .catch((error) => {
        const errorcode = error.response?.data as IHTTPError;
        Toast({ level: "warning", title: errorcode?.title, message: errorcode?.description });
      })
      .finally(() => {
        setUserResolved(true);
      });
    setupAutoRefreshToken(localServer, logout);
    const visibilitychangeHandler = () => {
      if (document.hidden) {
        teardownAutoRefreshToken();
      } else {
        setupAutoRefreshToken(localServer, logout);
      }
    };
    document.addEventListener("visibilitychange", visibilitychangeHandler);
    return () => {
      document.removeEventListener("visibilitychange", visibilitychangeHandler);
    };
  }, [localServer, logout]);

  const [config, setConfig] = useState<ISystemConfig>({
    daemon: { builder: true },
  } as ISystemConfig);

  useEffect(() => {
    axios
      .get(localServer + "/api/v1/systems/config")
      .then((response) => {
        if (response.status === 200) {
          setConfig(response.data as ISystemConfig);
        } else {
          const errorcode = response.data as IHTTPError;
          Toast({ level: "warning", title: errorcode.title, message: errorcode.description });
        }
      })
      .catch((error) => {
        const errorcode = error.response?.data as IHTTPError;
        Toast({ level: "warning", title: errorcode?.title, message: errorcode?.description });
      });
  }, [localServer]);

  const [sidebarNamespaceList, setSidebarNamespaceList] = useState<INamespaceItem[]>([]);

  useEffect(() => {
    if (!userResolved || isAnonymous) {
      return;
    }
    let cancelled = false;
    axios
      .get(`${localServer}/api/v1/namespaces/?limit=100&page=1`)
      .then((response) => {
        if (cancelled) {
          return;
        }
        if (response.status !== 200) {
          const errorcode = response.data as IHTTPError;
          Toast({ level: "warning", title: errorcode.title, message: errorcode.description });
          return;
        }
        const items = (response.data as INamespaceList).items ?? [];
        setSidebarNamespaceList(items);
        if (namespace && !items.some((ns) => ns.name === namespace)) {
          axios
            .get(
              `${localServer}/api/v1/namespaces/?limit=100&name=${encodeURIComponent(namespace)}`,
            )
            .then((detailResponse) => {
              if (cancelled || detailResponse.status !== 200) {
                return;
              }
              const match = (detailResponse.data as INamespaceList).items?.find(
                (ns) => ns.name === namespace,
              );
              if (match) {
                setSidebarNamespaceList((previous) =>
                  previous.some((ns) => ns.name === match.name) ? previous : [...previous, match],
                );
              }
            })
            .catch(() => {});
        }
      })
      .catch((error) => {
        if (cancelled) {
          return;
        }
        const errorcode = error.response?.data as IHTTPError;
        Toast({ level: "warning", title: errorcode?.title, message: errorcode?.description });
      });
    return () => {
      cancelled = true;
    };
  }, [isAnonymous, userResolved, localServer, namespace]);

  const [endpoint, setEndpoint] = useState("");

  useEffect(() => {
    axios
      .get(localServer + `/api/v1/systems/endpoint`)
      .then((response) => {
        if (response.status === 200) {
          setEndpoint((response.data as IEndpoint).endpoint);
        }
      })
      .catch(() => {});
  }, [localServer]);

  // The switcher lists the namespaces returned by the namespace list endpoint;
  // the namespace currently in the route is always included so the active one
  // is never hidden.
  const [namespaceSearch, setNamespaceSearch] = useState("");

  const switcherNamespaces = useMemo(() => {
    const items: {
      id: string;
      name: string;
      avatar?: string;
      repositoryCount?: number;
      size?: number;
    }[] = sidebarNamespaceList.map((ns) => ({
      id: ns.id,
      name: ns.name,
      avatar: ns.avatar,
      repositoryCount: ns.repository_count,
      size: ns.size,
    }));
    if (namespace && !items.some((ns) => ns.name === namespace)) {
      items.unshift({ id: namespace_id || "", name: namespace });
    }
    return items;
  }, [sidebarNamespaceList, namespace, namespace_id]);

  const currentSwitcherNamespace = switcherNamespaces.find((ns) => ns.name === namespace);
  const currentNamespaceMeta = currentSwitcherNamespace
    ? switcherNamespaceMeta(currentSwitcherNamespace, t)
    : "";

  const filteredSwitcherNamespaces = useMemo(() => {
    const query = namespaceSearch.trim().toLowerCase();
    if (query === "") {
      return switcherNamespaces;
    }
    return switcherNamespaces.filter((ns) => ns.name.toLowerCase().includes(query));
  }, [switcherNamespaces, namespaceSearch]);

  const [updateProfileModal, setUpdateProfileModal] = useState(false);
  const [updatePasswordModal, setUpdatePasswordModal] = useState(false);
  const [aboutModal, setAboutModal] = useState(false);
  const [version, setVersion] = useState<IVersion>();

  useEffect(() => {
    axios
      .get(`${localServer}/api/v1/systems/version`)
      .then((response) => {
        if (response?.status === 200) {
          setVersion(response.data as IVersion);
        }
      })
      .catch(() => {});
  }, [localServer]);

  if (isAnonymous) {
    return null;
  }

  return (
    <>
      <Sidebar collapsible="icon">
        <SidebarHeader>
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton
                size="lg"
                render={<Link to={isAnonymous ? "/namespaces" : "/home"} />}
              >
                <img className="size-8" src="/sigma.svg" alt="sigma" />
                <span className="text-lg font-semibold">sigma</span>
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarHeader>

        <SidebarContent>
          <SidebarGroup>
            <SidebarMenu>
              {!isAnonymous && (
                <SidebarMenuItem className="my-0.5">
                  <SidebarMenuButton render={<Link to="/home" />} isActive={homeActive}>
                    <House />
                    <span>{t("header.home")}</span>
                  </SidebarMenuButton>
                </SidebarMenuItem>
              )}

              <SidebarMenuItem className="my-0.5">
                <SidebarMenuButton render={<Link to="/namespaces" />} isActive={namespacesActive}>
                  <List />
                  <span>{t("menu.namespaces")}</span>
                </SidebarMenuButton>
              </SidebarMenuItem>

              {namespace && (
                <>
                  <SidebarMenuItem
                    aria-hidden="true"
                    className="pointer-events-none my-2 h-px w-auto bg-sidebar-border"
                  />
                  <SidebarMenuItem className="pointer-events-none px-2 pb-1">
                    <span className="text-[10px] font-semibold tracking-wider text-muted-foreground uppercase">
                      {t("menu.currentNamespace")}
                    </span>
                  </SidebarMenuItem>
                  <SidebarMenuItem>
                    <DropdownMenu>
                      <DropdownMenuTrigger
                        render={
                          <SidebarMenuButton className="h-auto border border-transparent data-[state=open]:border-sidebar-border data-[state=open]:bg-background data-[state=open]:text-sidebar-accent-foreground">
                            <Avatar className="size-6 rounded-md after:rounded-md">
                              {currentSwitcherNamespace?.avatar && (
                                <AvatarImage
                                  src={currentSwitcherNamespace.avatar}
                                  alt={namespace}
                                  className="rounded-md"
                                />
                              )}
                              <AvatarFallback className="rounded-md text-xs">
                                {namespace.charAt(0).toUpperCase()}
                              </AvatarFallback>
                            </Avatar>
                            <span className="flex min-w-0 flex-1 flex-col text-left">
                              <span className="truncate text-sm/tight">{namespace}</span>
                              <span className="mt-0.5 truncate text-[11px]/tight text-muted-foreground">
                                {currentNamespaceMeta}
                              </span>
                            </span>
                            <ChevronsUpDown className="size-3.5 shrink-0 text-muted-foreground" />
                          </SidebarMenuButton>
                        }
                      />
                      <DropdownMenuContent
                        align="start"
                        side="bottom"
                        sideOffset={4}
                        className="min-w-60"
                      >
                        <div className="p-1.5 pb-1">
                          <div className="relative">
                            <Search className="pointer-events-none absolute top-1/2 left-2 size-4 -translate-y-1/2 text-muted-foreground" />
                            <Input
                              value={namespaceSearch}
                              onChange={(e) => setNamespaceSearch(e.target.value)}
                              placeholder={t("menu.searchNamespaces")}
                              className="h-8 pl-8"
                            />
                          </div>
                        </div>
                        <div className="max-h-64 overflow-y-auto p-1">
                          {filteredSwitcherNamespaces.length === 0 ? (
                            <div className="px-2 py-6 text-center text-xs text-muted-foreground">
                              {t("menu.noNamespaces")}
                            </div>
                          ) : (
                            filteredSwitcherNamespaces.map((ns) => (
                              <DropdownMenuItem
                                key={ns.id || ns.name}
                                onClick={() =>
                                  navigate(
                                    `/namespaces/${ns.name}/repositories${ns.id ? `?namespace_id=${ns.id}` : ""}`,
                                  )
                                }
                                className={
                                  ns.name === namespace
                                    ? "bg-selected text-selected-foreground"
                                    : ""
                                }
                              >
                                <Avatar className="size-5 rounded-md after:rounded-md">
                                  {ns.avatar && (
                                    <AvatarImage
                                      src={ns.avatar}
                                      alt={ns.name}
                                      className="rounded-md"
                                    />
                                  )}
                                  <AvatarFallback className="rounded-md text-[10px]">
                                    {ns.name.charAt(0).toUpperCase()}
                                  </AvatarFallback>
                                </Avatar>
                                <span className="truncate">{ns.name}</span>
                              </DropdownMenuItem>
                            ))
                          )}
                        </div>
                        <DropdownMenuSeparator />
                        <DropdownMenuItem onClick={() => navigate("/namespaces")}>
                          <List />
                          <span>{t("menu.viewAllNamespaces")}</span>
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>

                    <SidebarMenuSub>
                      {namespaceSections.map((sectionItem) => {
                        const SectionIcon = namespaceSectionIcons[sectionItem.key];
                        return (
                          <SidebarSubLink
                            key={sectionItem.key}
                            to={`/namespaces/${namespace}/${sectionItem.path}${namespace_id ? `?namespace_id=${namespace_id}` : ""}`}
                            active={section === sectionItem.key}
                          >
                            <SectionIcon />
                            <span>{t(sectionItem.labelKey)}</span>
                          </SidebarSubLink>
                        );
                      })}
                    </SidebarMenuSub>
                  </SidebarMenuItem>
                </>
              )}
            </SidebarMenu>
          </SidebarGroup>
        </SidebarContent>

        <SidebarFooter>
          <SidebarMenu>
            {!isAnonymous && (
              <Collapsible
                open={settingsOpen}
                onOpenChange={(open) => setSettingsOverride({ scope: settingsScope, open })}
                render={<SidebarMenuItem />}
                className="group/collapsible"
              >
                <CollapsibleTrigger
                  nativeButton={false}
                  render={
                    <SidebarMenuButton
                      render={
                        <Link
                          to="/settings/users"
                          onClick={(event) => {
                            if (namespace) {
                              event.preventDefault();
                            }
                          }}
                        />
                      }
                      isActive={item === "settings"}
                    />
                  }
                >
                  <Settings />
                  <span>{t("menu.setting")}</span>
                  <ChevronRight
                    className={`ml-auto transition-transform duration-200 ${settingsOpen ? "rotate-90" : ""}`}
                  />
                </CollapsibleTrigger>
                <CollapsiblePanel>
                  <SidebarMenuSub>
                    <SidebarSubLink to="/settings/users" active={item === "users"}>
                      <Users />
                      <span>{t("common.users")}</span>
                    </SidebarSubLink>
                    <SidebarSubLink to="/settings/proxy" active={item === "proxy"}>
                      <Network />
                      <span>{t("menu.proxy")}</span>
                    </SidebarSubLink>
                    <SidebarSubLink to="/settings/replication" active={item === "replication"}>
                      <ArrowRightLeft />
                      <span>{t("menu.replication")}</span>
                    </SidebarSubLink>
                    <SidebarSubLink to="/settings/tasks?namespace_id=0" active={item === "tasks"}>
                      <FileText />
                      <span>{t("menu.task")}</span>
                    </SidebarSubLink>
                    <SidebarSubLink
                      to="/settings/webhooks?namespace_id=0"
                      active={item === "webhooks"}
                    >
                      <Webhook />
                      <span>{t("menu.webhook")}</span>
                    </SidebarSubLink>
                    <SidebarSubLink to="/settings/audits" active={item === "audits"}>
                      <ScrollText />
                      <span>{t("menu.audit")}</span>
                    </SidebarSubLink>
                    {config.daemon?.builder && (
                      <SidebarSubLink to="/coderepos" active={codeRepositoryActive}>
                        <Server />
                        <span>{t("menu.codeRepository")}</span>
                      </SidebarSubLink>
                    )}
                  </SidebarMenuSub>
                </CollapsiblePanel>
              </Collapsible>
            )}
            <SidebarMenuItem>
              <DropdownMenu>
                <DropdownMenuTrigger
                  render={
                    <SidebarMenuButton
                      size="lg"
                      className="h-auto p-1.5 data-popup-open:bg-sidebar-active data-popup-open:text-sidebar-active-foreground"
                    />
                  }
                >
                  <Avatar className="size-9">
                    {avatar && <AvatarImage src={avatar} alt={username || "sigma"} />}
                    <AvatarFallback className="text-sm">
                      {(username || "sigma").charAt(0).toUpperCase()}
                    </AvatarFallback>
                  </Avatar>
                  <span className="truncate text-base font-normal">{username || "sigma"}</span>
                  <ChevronUp className="ml-auto transition-transform duration-200 group-data-popup-open/menu-button:rotate-180" />
                </DropdownMenuTrigger>
                <DropdownMenuContent side="top" className="min-w-56">
                  {loggedIn ? (
                    <>
                      <DropdownMenuGroup>
                        <DropdownMenuLabel>{username || "sigma"}</DropdownMenuLabel>
                        <DropdownMenuItem onClick={() => setUpdateProfileModal(true)}>
                          <User />
                          <span>{t("menu.updateProfile")}</span>
                        </DropdownMenuItem>
                        <DropdownMenuItem onClick={() => setUpdatePasswordModal(true)}>
                          <Lock />
                          <span>{t("menu.resetPassword")}</span>
                        </DropdownMenuItem>
                      </DropdownMenuGroup>
                      <DropdownMenuSeparator />
                    </>
                  ) : (
                    <>
                      <DropdownMenuItem onClick={() => navigate("/login")}>
                        <LogIn />
                        <span>{t("common.login")}</span>
                      </DropdownMenuItem>
                      <DropdownMenuSeparator />
                    </>
                  )}
                  <DropdownMenuItem
                    render={
                      <a href={`${endpoint}/swagger/index.html`} target="_blank" rel="noreferrer" />
                    }
                  >
                    <ExternalLink />
                    <span>{t("menu.apiDocs")}</span>
                  </DropdownMenuItem>
                  <DropdownMenuSub>
                    <DropdownMenuSubTrigger>
                      <Sun />
                      <span>{t("preferences.theme")}</span>
                    </DropdownMenuSubTrigger>
                    <DropdownMenuSubContent sideOffset={6} className="w-40">
                      <DropdownMenuRadioGroup
                        value={themeMode}
                        onValueChange={(value) => setThemeMode(value as ThemeMode)}
                      >
                        <DropdownMenuRadioItem value="light">
                          <Sun />
                          <span>{t("preferences.theme.light")}</span>
                        </DropdownMenuRadioItem>
                        <DropdownMenuRadioItem value="dark">
                          <Moon />
                          <span>{t("preferences.theme.dark")}</span>
                        </DropdownMenuRadioItem>
                        <DropdownMenuRadioItem value="system">
                          <Monitor />
                          <span>{t("preferences.theme.system")}</span>
                        </DropdownMenuRadioItem>
                      </DropdownMenuRadioGroup>
                    </DropdownMenuSubContent>
                  </DropdownMenuSub>
                  <DropdownMenuSub>
                    <DropdownMenuSubTrigger>
                      <Languages />
                      <span>{t("preferences.language")}</span>
                    </DropdownMenuSubTrigger>
                    <DropdownMenuSubContent sideOffset={6} className="w-40">
                      <DropdownMenuRadioGroup
                        value={locale}
                        onValueChange={(value) => setLocale(value as Locale)}
                      >
                        <DropdownMenuRadioItem value="en-US">
                          <span>{t("preferences.locale.english")}</span>
                        </DropdownMenuRadioItem>
                        <DropdownMenuRadioItem value="zh-CN">
                          <span>{t("preferences.locale.chinese")}</span>
                        </DropdownMenuRadioItem>
                      </DropdownMenuRadioGroup>
                    </DropdownMenuSubContent>
                  </DropdownMenuSub>
                  <DropdownMenuSeparator />
                  {loggedIn && (
                    <DropdownMenuItem onClick={logout}>
                      <LogOut />
                      <span>{t("menu.logout")}</span>
                    </DropdownMenuItem>
                  )}
                  <DropdownMenuItem onClick={() => setAboutModal(true)}>
                    <Info />
                    <span>{t("common.about")}</span>
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarFooter>
      </Sidebar>

      {/* Update Profile Modal */}
      <UpdateProfileModal
        open={updateProfileModal}
        onOpenChange={setUpdateProfileModal}
        localServer={localServer}
        username={username}
        email={email}
        avatar={avatar}
        onUpdated={(profile) => {
          setUsername(profile.username);
          setEmail(profile.email);
          setAvatar(profile.avatar);
          localStorage.setItem("username", profile.username);
          localStorage.setItem("email", profile.email);
          if (profile.avatar) {
            localStorage.setItem("avatar", profile.avatar);
          } else {
            localStorage.removeItem("avatar");
          }
          setupAutoRefreshToken(localServer, logout);
        }}
      />

      {/* Update Password Modal */}
      <UpdatePasswordModal
        open={updatePasswordModal}
        onOpenChange={setUpdatePasswordModal}
        localServer={localServer}
      />

      {/* About Modal */}
      <Dialog open={aboutModal} onOpenChange={setAboutModal}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>{t("common.about")}</DialogTitle>
            <DialogDescription className="leading-relaxed">
              {t("menu.aboutDescription", {
                version: version?.version || t("common.notAvailable"),
              })}
            </DialogDescription>
          </DialogHeader>
        </DialogContent>
      </Dialog>
    </>
  );
}

function UpdateProfileModal({
  open,
  onOpenChange,
  localServer,
  username: initialUsername,
  email: initialEmail,
  avatar: initialAvatar,
  onUpdated,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  localServer: string;
  username: string;
  email: string;
  avatar: string;
  onUpdated: (profile: { username: string; email: string; avatar: string }) => void;
}) {
  const { t } = useTranslation();
  // The profile arrives asynchronously: keep local edits in an override state
  // and fall back to the loaded profile values instead of syncing with an effect.
  const [usernameOverride, setUsernameInput] = useState<string | null>(null);
  const usernameInput = usernameOverride ?? initialUsername;
  const usernameInputValid = usernameInput.length === 0 || Regex.Username.test(usernameInput);
  const [emailOverride, setEmailInput] = useState<string | null>(null);
  const emailInput = emailOverride ?? initialEmail;
  const emailInputValid = emailInput.length === 0 || isEmail(emailInput);
  const [avatarOverride, setAvatarInput] = useState<string | null>(null);
  const avatarInput = avatarOverride ?? initialAvatar;

  const updateUser = () => {
    if (!(usernameInputValid && emailInputValid)) {
      Toast({
        level: "warning",
        title: t("common.formValidateFailed"),
        message: t("common.checkForm"),
      });
      return;
    }
    const data: { [key: string]: any } = {};
    if (usernameInput.length > 0) data.username = usernameInput;
    if (emailInput.length > 0) data.email = emailInput;
    if (avatarInput !== initialAvatar) data.avatar = avatarInput;
    if (Object.keys(data).length > 0) {
      axios
        .put(`${localServer}/api/v1/users/self`, data)
        .then((response) => {
          if (response?.status === 204) {
            Toast({
              level: "success",
              title: t("common.success"),
              message: t("menu.profileUpdated"),
            });
            onOpenChange(false);
            onUpdated({
              username: usernameInput || initialUsername,
              email: emailInput || initialEmail,
              avatar: avatarInput,
            });
          } else {
            const errorcode = response.data as IHTTPError;
            Toast({ level: "warning", title: errorcode?.title, message: errorcode?.description });
          }
        })
        .catch((error) => {
          const errorcode = error.response?.data as IHTTPError;
          Toast({ level: "warning", title: errorcode?.title, message: errorcode?.description });
        });
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("menu.updateProfile")}</DialogTitle>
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
            <AvatarUpload
              value={avatarInput}
              fallback={usernameInput || initialUsername}
              onChange={setAvatarInput}
            />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="usernameInput">{t("common.username")}</Label>
            <Input
              id="usernameInput"
              value={usernameInput}
              onChange={(e) => setUsernameInput(e.target.value)}
              data-invalid={!usernameInputValid ? true : undefined}
            />
            {!usernameInputValid && (
              <p className="text-xs text-destructive">{t("menu.invalidUsername")}</p>
            )}
          </div>
          <div className="grid gap-2">
            <Label htmlFor="emailInput">{t("common.email")}</Label>
            <Input
              id="emailInput"
              value={emailInput}
              onChange={(e) => setEmailInput(e.target.value)}
              data-invalid={!emailInputValid ? true : undefined}
            />
            {!emailInputValid && (
              <p className="text-xs text-destructive">{t("menu.invalidEmail")}</p>
            )}
          </div>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            {t("common.cancel")}
          </Button>
          <Button onClick={updateUser}>{t("common.update")}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function UpdatePasswordModal({
  open,
  onOpenChange,
  localServer,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  localServer: string;
}) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [currentPasswordInput, setCurrentPasswordInput] = useState("");
  const [passwordInput, setPasswordInput] = useState("");
  const [passwordInputValid, setPasswordInputValid] = useState(true);
  const [repeatPasswordInput, setRepeatPasswordInput] = useState("");
  const repeatPasswordInputValid = passwordInput === repeatPasswordInput;

  useEffect(() => {
    if (passwordInput.length > 0) {
      axios
        .post(`${localServer}/api/v1/validators/password`, { password: passwordInput })
        .then((response) => {
          setPasswordInputValid(response?.status === 204);
        })
        .catch(() => setPasswordInputValid(false));
    }
  }, [passwordInput, localServer]);

  const updatePassword = () => {
    if (!(passwordInputValid && repeatPasswordInputValid)) {
      Toast({
        level: "warning",
        title: t("common.formValidateFailed"),
        message: t("common.checkForm"),
      });
      return;
    }
    axios
      .put(`${localServer}/api/v1/users/self/reset-password`, {
        current_password: currentPasswordInput,
        password: passwordInput,
      })
      .then((response) => {
        if (response?.status === 204) {
          clearSession();
          Toast({
            level: "success",
            title: t("common.success"),
            message: t("menu.passwordUpdated"),
          });
          onOpenChange(false);
          navigate("/login");
        }
      })
      .catch((error) => {
        const errorcode = error.response?.data as IHTTPError;
        Toast({ level: "warning", title: errorcode?.title, message: errorcode?.description });
      });
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("menu.resetPassword")}</DialogTitle>
        </DialogHeader>
        <div className="grid gap-4 py-4">
          <div className="grid gap-2">
            <Label htmlFor="currentPasswordInput">{t("common.currentPassword")}</Label>
            <PasswordInput
              id="currentPasswordInput"
              autoComplete="current-password"
              value={currentPasswordInput}
              onChange={(e) => setCurrentPasswordInput(e.target.value)}
            />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="passwordInput">{t("common.password")}</Label>
            <PasswordInput
              id="passwordInput"
              autoComplete="new-password"
              value={passwordInput}
              onChange={(e) => setPasswordInput(e.target.value)}
              data-invalid={!passwordInputValid ? true : undefined}
            />
            {!passwordInputValid && (
              <p className="text-xs text-destructive">{t("menu.invalidPassword")}</p>
            )}
          </div>
          <div className="grid gap-2">
            <Label htmlFor="repeatPasswordInput">{t("menu.repeatPassword")}</Label>
            <PasswordInput
              id="repeatPasswordInput"
              autoComplete="new-password"
              value={repeatPasswordInput}
              onChange={(e) => setRepeatPasswordInput(e.target.value)}
              data-invalid={!repeatPasswordInputValid ? true : undefined}
            />
            {!repeatPasswordInputValid && (
              <p className="text-xs text-destructive">{t("menu.invalidRepeatPassword")}</p>
            )}
          </div>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            {t("common.cancel")}
          </Button>
          <Button onClick={updatePassword}>{t("common.update")}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
