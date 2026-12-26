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

import { lazy, Suspense, useLayoutEffect, type ComponentProps } from "react";
import { Routes, Route, Outlet, useLocation, useNavigate } from "react-router-dom";

import { apiBaseURL } from "./app/config";
import Menu from "./components/Menu";
import { AppLayoutMenuContext } from "./components/Menu/context";
import { setupAxiosInterceptor } from "./utils/request";

const Artifact = lazy(() => import("./pages/Artifact"));
const AuditList = lazy(() => import("./pages/Audit/List"));
const RepositoryBuilder = lazy(() => import("./pages/Builder"));
const BuildersSetup = lazy(() => import("./pages/Builder/Setup"));
const BuilderRunnerLog = lazy(() => import("./pages/Builder/RunnerLog"));
const CodeRepositoryHome = lazy(() => import("./pages/CodeRepository"));
const CodeRepositoryList = lazy(() => import("./pages/CodeRepository/List"));
const TaskRecords = lazy(() => import("./pages/Task/Records"));
const TaskRunners = lazy(() => import("./pages/Task/Runners"));
const Tasks = lazy(() => import("./pages/Task/Tasks"));
const Home = lazy(() => import("./pages/Home"));
const Login = lazy(() => import("./pages/Login"));
const LoginCallback = lazy(() => import("./pages/Login/Callback"));
const Namespaces = lazy(() => import("./pages/Namespace"));
const NamespaceMember = lazy(() => import("./pages/Namespace/Member"));
const NamespaceSummary = lazy(() => import("./pages/Namespace/Summary"));
const Repositories = lazy(() => import("./pages/Repository"));
const Summary = lazy(() => import("./pages/Repository/Summary"));
const Setting = lazy(() => import("./pages/Setting"));
const SettingProxy = lazy(() => import("./pages/Setting/Proxy"));
const SettingReplication = lazy(() => import("./pages/Setting/Replication"));
const SettingUsers = lazy(() => import("./pages/Setting/Users"));
const Tag = lazy(() => import("./pages/Tag"));
const NamespaceWebhooks = lazy(() => import("./pages/Webhook/List"));
const NamespaceWebhookLogs = lazy(() => import("./pages/Webhook/Log"));

type AppMenuProps = ComponentProps<typeof Menu>;

function getAppMenuProps(
  pathname: string,
  search: string,
): Omit<AppMenuProps, "localServer" | "persistent"> {
  const params = new URLSearchParams(search);
  const segments = pathname
    .split("/")
    .filter(Boolean)
    .map((segment) => decodeURIComponent(segment));
  const [section, namespace, detail, resource] = segments;

  if (section === "home") {
    return { item: "home" };
  }

  if (section === "coderepos") {
    return { item: "coderepos" };
  }

  if (section === "builders") {
    const builderNamespace = params.get("namespace");
    if (builderNamespace) {
      return {
        item: "namespaces",
        namespace: builderNamespace,
        namespace_id: params.get("namespace_id") || "",
        section: "repositories",
      };
    }
    return { item: "coderepos" };
  }

  if (section === "settings") {
    if (namespace === "webhooks") {
      return { item: "webhooks" };
    }
    if (namespace === "audits") {
      return { item: "audits" };
    }
    if (namespace === "tasks") {
      return { item: "tasks" };
    }
    if (namespace === "users") {
      return { item: "users" };
    }
    if (namespace === "proxy") {
      return { item: "proxy" };
    }
    if (namespace === "replication") {
      return { item: "replication" };
    }
    return { item: "settings" };
  }

  if (section === "namespaces" && namespace) {
    const base = {
      item: "namespaces",
      namespace,
      namespace_id: params.get("namespace_id") || "",
    };

    if (detail === "repository" && resource) {
      // The repository sections are tabs on the repository pages, so the menu only needs the
      // namespace level: "Repository list" stays active while browsing into a repository.
      return { ...base, section: "repositories" };
    }

    if (detail === "namespace-summary") {
      return { ...base, section: "summary" };
    }
    if (detail === "members") {
      return { ...base, section: "members" };
    }
    if (detail === "tasks") {
      return { ...base, section: "tasks" };
    }
    if (detail === "webhooks") {
      return { ...base, section: "webhooks" };
    }
    if (detail === "audits") {
      return { ...base, section: "audits" };
    }

    return { ...base, section: "repositories" };
  }

  return { item: "namespaces" };
}

function AppLayout() {
  const location = useLocation();
  const menuProps = getAppMenuProps(location.pathname, location.search);

  // The app shell owns the scrolling: the sidebar is fixed and every page
  // scrolls inside its own container, so the document itself must never scroll.
  // Without this the wheel over a pagination bar sits on the window scroller and
  // drags the whole page (pagination included) up instead of scrolling the list.
  useLayoutEffect(() => {
    const html = document.documentElement;
    html.classList.add("overflow-hidden");
    return () => html.classList.remove("overflow-hidden");
  }, []);

  return (
    <AppLayoutMenuContext.Provider value={true}>
      <div className="min-h-screen flex overflow-hidden bg-background">
        <Menu localServer={apiBaseURL} persistent {...menuProps} />
        <div className="flex min-w-0 flex-1 overflow-x-auto *:w-full *:min-w-300">
          <Outlet />
        </div>
      </div>
    </AppLayoutMenuContext.Provider>
  );
}

export default function App() {
  const navigate = useNavigate();

  useLayoutEffect(() => {
    setupAxiosInterceptor(navigate);
  }, [navigate]);

  return (
    <>
      <Suspense fallback={null}>
        <Routes>
          <Route path="/login" element={<Login localServer={apiBaseURL} />} />
          <Route
            path="/login/callback/:provider"
            element={<LoginCallback localServer={apiBaseURL} />}
          />

          <Route element={<AppLayout />}>
            <Route path="/" element={<Namespaces localServer={apiBaseURL} />} />

            <Route path="/home" element={<Home localServer={apiBaseURL} />} />

            <Route path="/namespaces" element={<Namespaces localServer={apiBaseURL} />} />
            <Route
              path="/namespaces/:namespace/namespace-summary"
              element={<NamespaceSummary localServer={apiBaseURL} />}
            />
            <Route
              path="/namespaces/:namespace/members"
              element={<NamespaceMember localServer={apiBaseURL} />}
            />
            <Route
              path="/namespaces/:namespace/webhooks"
              element={<NamespaceWebhooks localServer={apiBaseURL} />}
            />
            <Route
              path="/namespaces/:namespace/webhooks/:webhook_id"
              element={<NamespaceWebhookLogs localServer={apiBaseURL} />}
            />
            <Route
              path="/namespaces/:namespace/audits"
              element={<AuditList localServer={apiBaseURL} />}
            />

            <Route
              path="/namespaces/:namespace/tasks"
              element={<Tasks localServer={apiBaseURL} />}
            />
            <Route
              path="/namespaces/:namespace/tasks/:resource"
              element={<TaskRunners localServer={apiBaseURL} />}
            />
            <Route
              path="/namespaces/:namespace/tasks/:resource/:runner_id/records"
              element={<TaskRecords localServer={apiBaseURL} />}
            />

            <Route
              path="/namespaces/:namespace/repositories"
              element={<Repositories localServer={apiBaseURL} />}
            />
            <Route
              path="/namespaces/:namespace/repository/summary"
              element={<Summary localServer={apiBaseURL} />}
            />
            <Route
              path="/namespaces/:namespace/repository/tags"
              element={<Tag localServer={apiBaseURL} />}
            />
            <Route
              path="/namespaces/:namespace/repository/artifact"
              element={<Artifact localServer={apiBaseURL} />}
            />
            <Route
              path="/namespaces/:namespace/repository/builder"
              element={<RepositoryBuilder localServer={apiBaseURL} />}
            />
            <Route
              path="/namespaces/:namespace/repository/runners"
              element={<RepositoryBuilder localServer={apiBaseURL} />}
            />
            <Route
              path="/namespaces/:namespace/repository/runner-logs/:runner_id"
              element={<BuilderRunnerLog localServer={apiBaseURL} />}
            />

            <Route path="/coderepos" element={<CodeRepositoryHome localServer={apiBaseURL} />} />
            <Route
              path="/coderepos/:provider"
              element={<CodeRepositoryList localServer={apiBaseURL} />}
            />

            <Route path="/builders/setup" element={<BuildersSetup localServer={apiBaseURL} />} />
            <Route
              path="/builders/setup/:id"
              element={<BuildersSetup localServer={apiBaseURL} />}
            />

            <Route path="/settings" element={<Setting localServer={apiBaseURL} />} />
            <Route path="/settings/users" element={<SettingUsers localServer={apiBaseURL} />} />
            <Route path="/settings/proxy" element={<SettingProxy localServer={apiBaseURL} />} />
            <Route
              path="/settings/replication"
              element={<SettingReplication localServer={apiBaseURL} />}
            />
            <Route
              path="/settings/webhooks"
              element={<NamespaceWebhooks localServer={apiBaseURL} />}
            />
            <Route
              path="/settings/webhooks/:webhook_id"
              element={<NamespaceWebhookLogs localServer={apiBaseURL} />}
            />
            <Route path="/settings/audits" element={<AuditList localServer={apiBaseURL} />} />
            <Route path="/settings/tasks" element={<Tasks localServer={apiBaseURL} />} />
            <Route
              path="/settings/tasks/:resource"
              element={<TaskRunners localServer={apiBaseURL} />}
            />
            <Route
              path="/settings/tasks/:resource/:runner_id/records"
              element={<TaskRecords localServer={apiBaseURL} />}
            />
          </Route>
        </Routes>
      </Suspense>
    </>
  );
}
