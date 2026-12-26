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
import { Fragment, useCallback, useEffect, useState } from "react";
import { Helmet, HelmetProvider } from "react-helmet-async";
import Toast from "react-hot-toast";
import { Link, useLocation, useNavigate, useParams, useSearchParams } from "react-router-dom";

import Header from "@/components/Header";
import IMenu from "@/components/Menu";
import Notification from "@/components/Notification";
import Pagination from "@/components/Pagination";
import {
  IGcArtifactRunnerList,
  IGcBlobRunnerList,
  IGcRepositoryRunnerList,
  IGcTagRunnerList,
  IHTTPError,
  IOrder,
} from "@/interfaces";
import Settings from "@/Settings";
import { Tooltip } from "@/utils";

export default function ({ localServer }: { localServer: string }) {
  const location = useLocation();
  const navigate = useNavigate();

  const { namespace, resource } = useParams<{ namespace: string; resource: string }>();
  const [searchParams] = useSearchParams();
  const namespaceId = searchParams.get("namespace_id") || "";

  const [sortOrder] = useState(IOrder.None);
  const [sortName] = useState("");
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);

  const [repositoryRunnerList, setRepositoryRunnerList] = useState<IGcRepositoryRunnerList>(
    {} as IGcRepositoryRunnerList,
  );
  const [tagRunnerList, setTagRunnerList] = useState<IGcTagRunnerList>({} as IGcTagRunnerList);
  const [artifactRunnerList, setArtifactRunnerList] = useState<IGcArtifactRunnerList>(
    {} as IGcArtifactRunnerList,
  );
  const [blobRunnerList, setBlobRunnerList] = useState<IGcBlobRunnerList>({} as IGcBlobRunnerList);

  const [refreshState, setRefreshState] = useState({});

  useEffect(() => {
    const timer = setInterval(() => {
      setRefreshState({});
    }, 5000);
    return () => {
      clearInterval(timer);
    };
  }, []);

  const fetchNamespace = useCallback(() => {
    let url =
      localServer +
      `/api/v1/daemons/${resource}/${namespaceId}/runners/?limit=${Settings.PageSize}&page=${page}`;
    if (sortName !== "") {
      url += `&sort=${sortName}&method=${sortOrder.toString()}`;
    }
    axios
      .get(url)
      .then((response) => {
        if (response?.status === 200) {
          if (resource === "gc-repository") {
            const repositoryRunnerListData = response.data as IGcRepositoryRunnerList;
            setRepositoryRunnerList(repositoryRunnerListData);
            setTotal(repositoryRunnerListData.total);
          } else if (resource === "gc-tag") {
            const tagRunnerListData = response.data as IGcTagRunnerList;
            setTagRunnerList(tagRunnerListData);
            setTotal(tagRunnerListData.total);
          } else if (resource === "gc-artifact") {
            const artifactRunnerListData = response.data as IGcArtifactRunnerList;
            setArtifactRunnerList(artifactRunnerListData);
            setTotal(artifactRunnerListData.total);
          } else if (resource === "gc-blob") {
            const blobRunnerListData = response.data as IGcBlobRunnerList;
            setBlobRunnerList(blobRunnerListData);
            setTotal(blobRunnerListData.total);
          }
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
        Notification({ level: "warning", title: errorcode.title, message: errorcode.description });
      });
  }, [localServer, resource, namespaceId, page, sortName, sortOrder]);

  useEffect(() => {
    fetchNamespace();
  }, [fetchNamespace, refreshState]);

  const createGcRunner = () => {
    axios
      .post(localServer + `/api/v1/daemons/${resource}/${namespaceId}/runners/`, {})
      .then((response) => {
        if (response?.status === 201) {
          let msg = "";
          if (resource === "gc-repository") {
            msg = "Garbage collect empty repository task will run in seconds";
          } else if (resource === "gc-tag") {
            msg = "Garbage collect tag task will run in seconds";
          } else if (resource === "gc-artifact") {
            msg = "Garbage collect artifact task will run in seconds";
          } else if (resource === "gc-blob") {
            msg = "Garbage collect blob task will run in seconds";
          }
          Toast.success(msg);
          setRefreshState({});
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
        Notification({ level: "warning", title: errorcode.title, message: errorcode.description });
      });
  };

  return (
    <Fragment>
      <HelmetProvider>
        <Helmet>
          <title>
            sigma -{" "}
            {location.pathname.startsWith("/settings")
              ? "Settings Task Runners"
              : "Namespace Task Runners"}
          </title>
        </Helmet>
      </HelmetProvider>
      <div className="min-h-screen flex overflow-hidden bg-background">
        <IMenu
          localServer={localServer}
          item={location.pathname.startsWith("/settings") ? "tasks" : "repositories"}
          namespace={namespace}
        />
        <div className="flex flex-col w-0 flex-1 overflow-hidden h-screen">
          <main className="relative z-0 focus:outline-none" tabIndex={0}>
            <Header
              title={
                location.pathname.startsWith("/settings") ? "Setting - Task" : "Namespace - Task"
              }
              props={
                location.pathname.startsWith("/settings") ? null : (
                  <div className="flex space-x-8">
                    <Link
                      to={`/namespaces/${namespace}/repositories`}
                      className="inline-flex items-center border-b border-transparent px-1 pt-1 text-sm font-medium text-muted-foreground hover:border-border hover:text-foreground capitalize"
                    >
                      Repository list
                    </Link>
                    <Link
                      to={`/namespaces/${namespace}/namespace-users`}
                      className="inline-flex items-center border-b border-transparent px-1 pt-1 text-sm font-medium text-muted-foreground hover:border-border hover:text-foreground capitalize"
                    >
                      Users
                    </Link>
                    <Link
                      to={`/namespaces/${namespace}/webhooks`}
                      className="inline-flex items-center border-b border-transparent px-1 pt-1 text-sm font-medium text-muted-foreground hover:border-border hover:text-foreground capitalize"
                    >
                      Webhook
                    </Link>
                    <Link
                      to={`/namespaces/${namespace}/tasks?namespace_id=${namespaceId}`}
                      className="inline-flex items-center border-b border-primary px-1 pt-1 text-sm font-medium text-foreground capitalize"
                    >
                      Task
                    </Link>
                  </div>
                )
              }
            />
            <div className="py-2 flex justify-between">
              <div className="px-4"></div>
              <div className="px-4 flex flex-col">
                <button
                  className="my-auto block px-4 py-2 h-10 border border-transparent shadow-sm text-sm font-medium rounded-md bg-primary text-primary-foreground hover:bg-primary/80 focus:outline-none focus:ring-2 focus:ring-offset-2 focus:ring-ring sm:order-1 sm:ml-3"
                  onClick={() => createGcRunner()}
                >
                  Run
                </button>
              </div>
            </div>
          </main>
          <div className="flex flex-1 overflow-y-auto">
            <div className="align-middle inline-block min-w-full border-border">
              <table className="min-w-full flex-1">
                <thead>
                  <tr className="border-border">
                    <th className="sticky top-0 z-10 px-6 py-3 border-border bg-muted text-left text-xs font-medium text-muted-foreground tracking-wider whitespace-nowrap">
                      <span className="lg:pl-2">Status</span>
                    </th>
                    <th className="sticky top-0 z-10 px-6 py-3 border-border bg-muted text-right text-xs font-medium text-muted-foreground tracking-wider whitespace-nowrap">
                      <span className="lg:pl-2">Success</span>
                    </th>
                    <th className="sticky top-0 z-10 px-6 py-3 border-border bg-muted text-right text-xs font-medium text-muted-foreground tracking-wider whitespace-nowrap">
                      <span className="lg:pl-2">Failed</span>
                    </th>
                    <th className="sticky top-0 z-10 pr-6 py-3 border-border bg-muted text-right text-xs font-medium text-muted-foreground tracking-wider whitespace-nowrap">
                      <span className="lg:pl-2">Elapsed</span>
                    </th>
                    <th className="sticky top-0 z-10 px-6 py-3 border-border bg-muted text-right text-xs font-medium text-muted-foreground tracking-wider whitespace-nowrap">
                      <span className="lg:pl-2">Started At</span>
                    </th>
                    <th className="sticky top-0 z-10 px-6 py-3 border-border bg-muted text-right text-xs font-medium text-muted-foreground tracking-wider whitespace-nowrap">
                      <span className="lg:pl-2">Ended At</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {resource === "gc-repository" &&
                    repositoryRunnerList.items?.map((runner) => {
                      return (
                        <tr className="border-b" key={runner.id}>
                          <td
                            className="px-6 py-4 max-w-0 w-full whitespace-nowrap text-sm font-normal text-foreground cursor-pointer"
                            onClick={() => {
                              if (location.pathname.startsWith("/settings")) {
                                navigate(
                                  `/settings/tasks/${resource}/${runner.id}/records?namespace_id=${namespaceId}`,
                                );
                              } else {
                                navigate(
                                  `/namespaces/${namespace}/tasks/${resource}/${runner.id}/records?namespace_id=${namespaceId}`,
                                );
                              }
                            }}
                          >
                            <div className="flex items-center space-x-3 lg:pl-2">
                              <div className="flex">
                                <div>{runner.status}</div>
                                {runner.status == "Failed" ? (
                                  <>
                                    <div
                                      id={`tooltip-message-${runner.id}`}
                                      role="tooltip"
                                      className="absolute z-10 invisible inline-block px-3 py-2 text-sm font-medium text-white bg-gray-900 rounded-lg shadow-sm opacity-0 tooltip dark:bg-gray-700"
                                    >
                                      {runner.message}
                                    </div>
                                    <svg
                                      xmlns="http://www.w3.org/2000/svg"
                                      fill="none"
                                      viewBox="0 0 24 24"
                                      strokeWidth={1.5}
                                      stroke="currentColor"
                                      className="size-4 block m-auto ml-0.5 text-red-600"
                                      id={`target-tooltip-${runner.id}`}
                                      onClick={(e) => {
                                        let tooltip = new Tooltip(
                                          document.getElementById(`tooltip-message-${runner.id}`),
                                          document.getElementById(`target-tooltip-${runner.id}`),
                                          { triggerType: "click" },
                                        );
                                        tooltip.show();
                                        e.stopPropagation();
                                      }}
                                    >
                                      <path
                                        strokeLinecap="round"
                                        strokeLinejoin="round"
                                        d="M9.75 9.75l4.5 4.5m0-4.5l-4.5 4.5M21 12a9 9 0 11-18 0 9 9 0 0118 0z"
                                      />
                                    </svg>
                                  </>
                                ) : null}
                              </div>
                            </div>
                          </td>
                          <td className="hidden md:table-cell px-6 py-4 whitespace-nowrap text-sm text-muted-foreground text-right">
                            {runner.success_count || 0}
                          </td>
                          <td className="hidden md:table-cell px-6 py-4 whitespace-nowrap text-sm text-muted-foreground text-right">
                            {runner.failed_count || 0}
                          </td>
                          <td className="hidden md:table-cell px-6 py-4 whitespace-nowrap text-sm text-muted-foreground text-right">
                            {runner.duration || "-"}
                          </td>
                          <td className="hidden md:table-cell px-6 py-4 whitespace-nowrap text-sm text-muted-foreground text-right">
                            {runner.started_at || "-"}
                          </td>
                          <td className="hidden md:table-cell px-6 py-4 whitespace-nowrap text-sm text-muted-foreground text-right">
                            {runner.ended_at || "-"}
                          </td>
                        </tr>
                      );
                    })}
                  {resource === "gc-tag" &&
                    tagRunnerList.items?.map((runner) => {
                      return (
                        <tr className="border-b" key={runner.id}>
                          <td
                            className="px-6 py-4 max-w-0 w-full whitespace-nowrap text-sm font-normal text-foreground cursor-pointer"
                            onClick={() => {
                              if (location.pathname.startsWith("/settings")) {
                                navigate(
                                  `/settings/tasks/${resource}/${runner.id}/records?namespace_id=${namespaceId}`,
                                );
                              } else {
                                navigate(
                                  `/namespaces/${namespace}/tasks/${resource}/${runner.id}/records?namespace_id=${namespaceId}`,
                                );
                              }
                            }}
                          >
                            <div className="flex items-center space-x-3 lg:pl-2">
                              <div className="flex">
                                <div>{runner.status}</div>
                                {runner.status == "Failed" ? (
                                  <>
                                    <div
                                      id={`tooltip-message-${runner.id}`}
                                      role="tooltip"
                                      className="absolute z-10 invisible inline-block px-3 py-2 text-sm font-medium text-white bg-gray-900 rounded-lg shadow-sm opacity-0 tooltip dark:bg-gray-700"
                                    >
                                      {runner.message}
                                    </div>
                                    <svg
                                      xmlns="http://www.w3.org/2000/svg"
                                      fill="none"
                                      viewBox="0 0 24 24"
                                      strokeWidth={1.5}
                                      stroke="currentColor"
                                      className="size-4 block m-auto ml-0.5 text-red-600"
                                      id={`target-tooltip-${runner.id}`}
                                      onClick={(e) => {
                                        let tooltip = new Tooltip(
                                          document.getElementById(`tooltip-message-${runner.id}`),
                                          document.getElementById(`target-tooltip-${runner.id}`),
                                          { triggerType: "click" },
                                        );
                                        tooltip.show();
                                        e.stopPropagation();
                                      }}
                                    >
                                      <path
                                        strokeLinecap="round"
                                        strokeLinejoin="round"
                                        d="M9.75 9.75l4.5 4.5m0-4.5l-4.5 4.5M21 12a9 9 0 11-18 0 9 9 0 0118 0z"
                                      />
                                    </svg>
                                  </>
                                ) : null}
                              </div>
                            </div>
                          </td>
                          <td className="hidden md:table-cell px-6 py-4 whitespace-nowrap text-sm text-muted-foreground text-right">
                            {runner.success_count || 0}
                          </td>
                          <td className="hidden md:table-cell px-6 py-4 whitespace-nowrap text-sm text-muted-foreground text-right">
                            {runner.failed_count || 0}
                          </td>
                          <td className="hidden md:table-cell px-6 py-4 whitespace-nowrap text-sm text-muted-foreground text-right">
                            {runner.duration || "-"}
                          </td>
                          <td className="hidden md:table-cell px-6 py-4 whitespace-nowrap text-sm text-muted-foreground text-right">
                            {runner.started_at || "-"}
                          </td>
                          <td className="hidden md:table-cell px-6 py-4 whitespace-nowrap text-sm text-muted-foreground text-right">
                            {runner.ended_at || "-"}
                          </td>
                        </tr>
                      );
                    })}
                  {resource === "gc-artifact" &&
                    artifactRunnerList.items?.map((runner) => {
                      return (
                        <tr className="border-b" key={runner.id}>
                          <td
                            className="px-6 py-4 max-w-0 w-full whitespace-nowrap text-sm font-normal text-foreground cursor-pointer"
                            onClick={() => {
                              if (location.pathname.startsWith("/settings")) {
                                navigate(
                                  `/settings/tasks/${resource}/${runner.id}/records?namespace_id=${namespaceId}`,
                                );
                              } else {
                                navigate(
                                  `/namespaces/${namespace}/tasks/${resource}/${runner.id}/records?namespace_id=${namespaceId}`,
                                );
                              }
                            }}
                          >
                            <div className="flex items-center space-x-3 lg:pl-2">
                              <div className="flex">
                                <div>{runner.status}</div>
                                {runner.status == "Failed" ? (
                                  <>
                                    <div
                                      id={`tooltip-message-${runner.id}`}
                                      role="tooltip"
                                      className="absolute z-10 invisible inline-block px-3 py-2 text-sm font-medium text-white bg-gray-900 rounded-lg shadow-sm opacity-0 tooltip dark:bg-gray-700"
                                    >
                                      {runner.message}
                                    </div>
                                    <svg
                                      xmlns="http://www.w3.org/2000/svg"
                                      fill="none"
                                      viewBox="0 0 24 24"
                                      strokeWidth={1.5}
                                      stroke="currentColor"
                                      className="size-4 block m-auto ml-0.5 text-red-600"
                                      id={`target-tooltip-${runner.id}`}
                                      onClick={(e) => {
                                        let tooltip = new Tooltip(
                                          document.getElementById(`tooltip-message-${runner.id}`),
                                          document.getElementById(`target-tooltip-${runner.id}`),
                                          { triggerType: "click" },
                                        );
                                        tooltip.show();
                                        e.stopPropagation();
                                      }}
                                    >
                                      <path
                                        strokeLinecap="round"
                                        strokeLinejoin="round"
                                        d="M9.75 9.75l4.5 4.5m0-4.5l-4.5 4.5M21 12a9 9 0 11-18 0 9 9 0 0118 0z"
                                      />
                                    </svg>
                                  </>
                                ) : null}
                              </div>
                            </div>
                          </td>
                          <td className="hidden md:table-cell px-6 py-4 whitespace-nowrap text-sm text-muted-foreground text-right">
                            {runner.success_count || 0}
                          </td>
                          <td className="hidden md:table-cell px-6 py-4 whitespace-nowrap text-sm text-muted-foreground text-right">
                            {runner.failed_count || 0}
                          </td>
                          <td className="hidden md:table-cell px-6 py-4 whitespace-nowrap text-sm text-muted-foreground text-right">
                            {runner.duration || "-"}
                          </td>
                          <td className="hidden md:table-cell px-6 py-4 whitespace-nowrap text-sm text-muted-foreground text-right">
                            {runner.started_at || "-"}
                          </td>
                          <td className="hidden md:table-cell px-6 py-4 whitespace-nowrap text-sm text-muted-foreground text-right">
                            {runner.ended_at || "-"}
                          </td>
                        </tr>
                      );
                    })}
                  {resource === "gc-blob" &&
                    blobRunnerList.items?.map((runner) => {
                      return (
                        <tr className="border-b" key={runner.id}>
                          <td
                            className="px-6 py-4 max-w-0 w-full whitespace-nowrap text-sm font-normal text-foreground cursor-pointer"
                            onClick={() => {
                              if (location.pathname.startsWith("/settings")) {
                                navigate(
                                  `/settings/tasks/${resource}/${runner.id}/records?namespace_id=${namespaceId}`,
                                );
                              } else {
                                navigate(
                                  `/namespaces/${namespace}/tasks/${resource}/${runner.id}/records?namespace_id=${namespaceId}`,
                                );
                              }
                            }}
                          >
                            <div className="flex items-center space-x-3 lg:pl-2">
                              <div className="flex">
                                <div>{runner.status}</div>
                                {runner.status == "Failed" ? (
                                  <>
                                    <div
                                      id={`tooltip-message-${runner.id}`}
                                      role="tooltip"
                                      className="absolute z-10 invisible inline-block px-3 py-2 text-sm font-medium text-white bg-gray-900 rounded-lg shadow-sm opacity-0 tooltip dark:bg-gray-700"
                                    >
                                      {runner.message}
                                    </div>
                                    <svg
                                      xmlns="http://www.w3.org/2000/svg"
                                      fill="none"
                                      viewBox="0 0 24 24"
                                      strokeWidth={1.5}
                                      stroke="currentColor"
                                      className="size-4 block m-auto ml-0.5 text-red-600"
                                      id={`target-tooltip-${runner.id}`}
                                      onClick={(e) => {
                                        let tooltip = new Tooltip(
                                          document.getElementById(`tooltip-message-${runner.id}`),
                                          document.getElementById(`target-tooltip-${runner.id}`),
                                          { triggerType: "click" },
                                        );
                                        tooltip.show();
                                        e.stopPropagation();
                                      }}
                                    >
                                      <path
                                        strokeLinecap="round"
                                        strokeLinejoin="round"
                                        d="M9.75 9.75l4.5 4.5m0-4.5l-4.5 4.5M21 12a9 9 0 11-18 0 9 9 0 0118 0z"
                                      />
                                    </svg>
                                  </>
                                ) : null}
                              </div>
                            </div>
                          </td>
                          <td className="hidden md:table-cell px-6 py-4 whitespace-nowrap text-sm text-muted-foreground text-right">
                            {runner.success_count || 0}
                          </td>
                          <td className="hidden md:table-cell px-6 py-4 whitespace-nowrap text-sm text-muted-foreground text-right">
                            {runner.failed_count || 0}
                          </td>
                          <td className="hidden md:table-cell px-6 py-4 whitespace-nowrap text-sm text-muted-foreground text-right">
                            {runner.duration || "-"}
                          </td>
                          <td className="hidden md:table-cell px-6 py-4 whitespace-nowrap text-sm text-muted-foreground text-right">
                            {runner.started_at || "-"}
                          </td>
                          <td className="hidden md:table-cell px-6 py-4 whitespace-nowrap text-sm text-muted-foreground text-right">
                            {runner.ended_at || "-"}
                          </td>
                        </tr>
                      );
                    })}
                </tbody>
              </table>
            </div>
          </div>
          <div style={{ marginTop: "auto" }}>
            <Pagination limit={Settings.PageSize} page={page} setPage={setPage} total={total} />
          </div>
        </div>
      </div>
    </Fragment>
  );
}
