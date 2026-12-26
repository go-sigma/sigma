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
import { Link, useLocation, useParams, useSearchParams } from "react-router-dom";

import Header from "@/components/Header";
import IMenu from "@/components/Menu";
import Notification from "@/components/Notification";
import Pagination from "@/components/Pagination";
import { IGcArtifactRecordList, IHTTPError, IOrder } from "@/interfaces";
import Settings from "@/Settings";
import { Tooltip } from "@/utils";

export default function ({ localServer }: { localServer: string }) {
  const location = useLocation();

  const { namespace, resource, runner_id } = useParams<{
    namespace: string;
    resource: string;
    runner_id: string;
  }>();
  const [searchParams] = useSearchParams();
  const namespaceId = searchParams.get("namespace_id") || "";

  const [sortOrder] = useState(IOrder.None);
  const [sortName] = useState("");
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);

  const [refreshState, setRefreshState] = useState({});

  useEffect(() => {
    const timer = setInterval(() => {
      setRefreshState({});
    }, 5000);
    return () => {
      clearInterval(timer);
    };
  }, []);

  const [recordList, setRunnerList] = useState<IGcArtifactRecordList>({} as IGcArtifactRecordList);

  const fetchNamespace = useCallback(() => {
    let url =
      localServer +
      `/api/v1/daemons/${resource}/${namespaceId}/runners/${runner_id}/records/?limit=${Settings.PageSize}&page=${page}`;
    if (sortName !== "") {
      url += `&sort=${sortName}&method=${sortOrder.toString()}`;
    }
    axios
      .get(url)
      .then((response) => {
        if (response?.status === 200) {
          const recordListData = response.data as IGcArtifactRecordList;
          setRunnerList(recordListData);
          setTotal(recordListData.total);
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
  }, [localServer, resource, namespaceId, runner_id, page, sortName, sortOrder]);

  useEffect(() => {
    fetchNamespace();
  }, [fetchNamespace, refreshState]);

  return (
    <Fragment>
      <HelmetProvider>
        <Helmet>
          <title>
            sigma -{" "}
            {location.pathname.startsWith("/settings")
              ? "Settings Task Records"
              : "Namespace Task Records"}
          </title>
        </Helmet>
      </HelmetProvider>
      <div className="min-h-screen flex overflow-hidden bg-background">
        <IMenu
          localServer={localServer}
          item={location.pathname == "/settings/tasks" ? "tasks" : "repositories"}
          namespace={namespace}
        />
        <div className="flex flex-col w-0 flex-1 overflow-hidden h-screen">
          <main className="relative z-0 focus:outline-none" tabIndex={0}>
            <Header
              title={location.pathname == "/settings/tasks" ? "Setting - Task" : "Namespace - Task"}
              props={
                location.pathname == "/settings/tasks" ? null : (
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
          </main>
          <div className="flex min-h-0 flex-1 overflow-auto">
            <div className="align-middle inline-block min-w-full border-border">
              <table className="min-w-full flex-1 overflow-visible">
                <thead>
                  <tr className="border-border">
                    <th className="sticky top-0 z-10 px-6 py-3 border-border bg-muted text-left text-xs font-medium text-muted-foreground tracking-wider whitespace-nowrap">
                      <span className="lg:pl-2">Digest</span>
                    </th>
                    <th className="sticky top-0 z-10 px-6 py-3 border-border bg-muted text-right text-xs font-medium text-muted-foreground tracking-wider whitespace-nowrap">
                      <span className="lg:pl-2">Status</span>
                    </th>
                    <th className="sticky top-0 z-10 px-6 py-3 border-border bg-muted text-right text-xs font-medium text-muted-foreground tracking-wider whitespace-nowrap">
                      <span className="lg:pl-2">Created At</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {recordList.items?.map((record) => {
                    return (
                      <tr className="border-b" key={record.id}>
                        <td className="px-6 py-4 max-w-0 w-full whitespace-nowrap text-sm font-normal text-foreground cursor-pointer">
                          {record.digest}
                        </td>
                        <td className="hidden md:table-cell px-6 py-4 whitespace-nowrap text-sm text-muted-foreground">
                          <div className="flex items-center space-x-3 lg:pl-2">
                            <div className="flex">
                              <div>{record.status}</div>
                              {record.status == "Failed" ? (
                                <>
                                  <div
                                    id={`tooltip-message-${record.id}`}
                                    role="tooltip"
                                    className="absolute z-10 invisible inline-block px-3 py-2 text-sm font-medium text-white bg-gray-900 rounded-lg shadow-sm opacity-0 tooltip dark:bg-gray-700"
                                  >
                                    {record.message}
                                  </div>
                                  <svg
                                    xmlns="http://www.w3.org/2000/svg"
                                    fill="none"
                                    viewBox="0 0 24 24"
                                    strokeWidth={1.5}
                                    stroke="currentColor"
                                    className="size-4 block m-auto ml-0.5 text-red-600"
                                    id={`target-tooltip-${record.id}`}
                                    onClick={(e) => {
                                      let tooltip = new Tooltip(
                                        document.getElementById(`tooltip-message-${record.id}`),
                                        document.getElementById(`target-tooltip-${record.id}`),
                                        { triggerType: "click" },
                                      );
                                      tooltip.show();
                                      e.preventDefault();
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
                          {record.created_at || "-"}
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
