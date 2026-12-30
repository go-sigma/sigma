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
import { useEffect, useState } from "react";
import { Helmet, HelmetProvider } from "react-helmet-async";
import { useParams, useSearchParams } from "react-router-dom";
import { useNavigate } from "react-router-dom";

import Header from "@/components/Header";
import Menu from "@/components/Menu";
import Toast from "@/components/Notification";
import RepositoryTabs from "@/components/RepositoryTabs";
import RunnerLogView from "@/components/RunnerLogView";
import { Button } from "@/components/ui/button";
import {
  IBuilderItem,
  IBuilderRunnerItem,
  IHTTPError,
  IRepositoryItem,
  IRunOrRerunRunnerResponse,
} from "@/interfaces";

// runnerElapsedSeconds returns the elapsed time of a run in seconds: a run that is still in flight
// counts up to now, a finished one uses the span the api recorded.
function runnerElapsedSeconds(runner?: IBuilderRunnerItem) {
  const startedAt = runner?.started_at;
  if (startedAt == null) {
    return 0;
  }
  const endedAt = runner?.ended_at ?? Date.now();
  return Math.max(0, Math.floor((endedAt - startedAt) / 1000));
}

export default function ({ localServer }: { localServer: string }) {
  const navigate = useNavigate();

  const { namespace, runner_id } = useParams<{ namespace: string; runner_id: string }>();
  const [runnerId, setRunnerId] = useState("");
  const [searchParams] = useSearchParams();
  const repository_id = searchParams.get("repository_id") || "";
  const namespaceId = searchParams.get("namespace_id") || "";
  const [repositoryObj, setRepositoryObj] = useState<IRepositoryItem>();
  const [builderObj, setBuilderObj] = useState<IBuilderItem>();
  const [runnerObj, setRunnerObj] = useState<IBuilderRunnerItem>();
  const [runnerStatus, setRunnerStatus] = useState("");

  useEffect(() => {
    if (runner_id === undefined) {
      return;
    }
    setRunnerId(runner_id);
  }, [runner_id]);

  useEffect(() => {
    axios
      .get(localServer + `/api/v1/namespaces/${namespaceId}/repositories/${repository_id}`)
      .then((response) => {
        if (response?.status === 200) {
          const r = response.data as IRepositoryItem;
          setRepositoryObj(r);
          if (r.builder !== undefined && r.builder !== null) {
            setBuilderObj(r.builder);
          }
        } else {
          const errorcode = response.data as IHTTPError;
          Toast({ level: "warning", title: errorcode.title, message: errorcode.description });
        }
      })
      .catch((error) => {
        const errorcode = error.response.data as IHTTPError;
        Toast({ level: "warning", title: errorcode.title, message: errorcode.description });
      });
  }, [namespace, repository_id, localServer, namespaceId]);

  const [refreshState, setRefreshState] = useState({});

  useEffect(() => {
    const timer = setInterval(() => {
      if (runnerObj === undefined) {
        return;
      }
      if (!(runnerObj?.status === "Success" || runnerObj?.status === "Failed")) {
        setRefreshState({});
      }
    }, 5000);
    return () => {
      clearInterval(timer);
    };
  }, [runnerObj]);

  useEffect(() => {
    if (builderObj === undefined || repositoryObj === undefined) {
      return;
    }
    axios
      .get(
        localServer +
          `/api/v1/namespaces/${repositoryObj?.namespace_id}/repositories/${repository_id}/builders/${builderObj?.id}/runners/${runnerId}`,
      )
      .then((response) => {
        if (response?.status === 200) {
          let data = response.data as IBuilderRunnerItem;
          setRunnerObj(data);
          setRunnerStatus(data.status);
        } else {
          const errorcode = response.data as IHTTPError;
          Toast({ level: "warning", title: errorcode.title, message: errorcode.description });
        }
      })
      .catch((error) => {
        const errorcode = error.response.data as IHTTPError;
        Toast({ level: "warning", title: errorcode.title, message: errorcode.description });
      });
  }, [refreshState, builderObj, repositoryObj, localServer, repository_id, runnerId]);

  let rerunAction = () => {
    axios
      .post(
        localServer +
          `/api/v1/namespaces/${repositoryObj?.namespace_id}/repositories/${repository_id}/builders/${builderObj?.id}/runners/${runnerId}/rerun`,
      )
      .then((response) => {
        if (response?.status === 200) {
          let data = response.data as IRunOrRerunRunnerResponse;
          navigate(
            `/namespaces/${namespace}/repository/runner-logs/${data.runner_id}?repository_id=${repository_id}&namespace_id=${repositoryObj?.namespace_id}`,
            { replace: true },
          );
          window.location.reload();
        } else {
          const errorcode = response.data as IHTTPError;
          Toast({ level: "warning", title: errorcode.title, message: errorcode.description });
        }
      })
      .catch((error) => {
        const errorcode = error.response.data as IHTTPError;
        Toast({ level: "warning", title: errorcode.title, message: errorcode.description });
      });
  };

  let stopAction = () => {
    axios
      .post(
        localServer +
          `/api/v1/namespaces/${repositoryObj?.namespace_id}/repositories/${repository_id}/builders/${builderObj?.id}/runners/${runnerId}/stop`,
      )
      .then((response) => {
        if (response?.status === 204) {
        } else {
          const errorcode = response.data as IHTTPError;
          Toast({ level: "warning", title: errorcode.title, message: errorcode.description });
        }
      })
      .catch((error) => {
        const errorcode = error.response.data as IHTTPError;
        Toast({ level: "warning", title: errorcode.title, message: errorcode.description });
      });
  };

  return (
    <>
      <HelmetProvider>
        <Helmet>
          <title>sigma - Builder Runner Log</title>
        </Helmet>
      </HelmetProvider>
      <div className="min-h-screen max-h-screen flex overflow-hidden bg-background">
        <Menu
          localServer={localServer}
          item="repositories"
          namespace={namespace}
          repository={repositoryObj?.name}
          selfClick={true}
        />
        <div className="flex flex-col w-0 flex-1 overflow-hidden">
          <main className="relative z-0 focus:outline-none">
            <Header
              title="Repository"
              props={
                <RepositoryTabs
                  namespace={namespace || ""}
                  namespaceId={namespaceId}
                  repository={repositoryObj?.name || ""}
                  repositoryId={repository_id}
                  active="builder"
                />
              }
            />
            <div className="flex flex-row-reverse justify-between py-4">
              <div className="flex items-center gap-2 px-4">
                {runnerObj?.status === "Success" ||
                runnerObj?.status === "Failed" ||
                runnerObj?.status === "Stopped" ? (
                  <Button
                    onClick={() => {
                      rerunAction();
                    }}
                  >
                    Rerun
                  </Button>
                ) : (
                  <Button
                    onClick={() => {
                      stopAction();
                    }}
                  >
                    Stop
                  </Button>
                )}
              </div>
              <div className="px-4 flex gap-1">
                <div className="p-2 h-10 text-muted-foreground">
                  Elapsed: {runnerElapsedSeconds(runnerObj)}s
                </div>
              </div>
            </div>
          </main>
          <div className="flex flex-1 overflow-y-auto">
            <div className="size-full pt-2 pl-3 bg-black">
              <RunnerLogView
                localServer={localServer}
                namespaceId={repositoryObj?.namespace_id || namespaceId}
                repositoryId={repository_id}
                builderId={builderObj?.id || ""}
                runnerId={runnerId}
                status={runnerStatus}
                className="size-full"
              />
            </div>
          </div>
        </div>
      </div>
    </>
  );
}
