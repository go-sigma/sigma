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

import { useEffect, useRef } from "react";
import { Terminal } from "xterm";
import { AttachAddon } from "xterm-addon-attach";
import { FitAddon } from "xterm-addon-fit";
import "xterm/css/xterm.css";

const logStatuses = new Set(["Building", "Stopping", "Success", "Failed", "Stopped"]);

// RunnerLogView renders the log of one builder runner in a terminal. A finished runner reads the
// stored log, a running one streams the container output over the log websocket. The terminal is
// kept alive across status changes so the logs already shown do not disappear when a build ends.
export default function RunnerLogView({
  localServer,
  namespaceId,
  repositoryId,
  builderId,
  runnerId,
  status,
  className,
}: {
  localServer: string;
  namespaceId: string;
  repositoryId: string;
  builderId: string;
  runnerId: string;
  status: string;
  className?: string;
}) {
  const containerRef = useRef<HTMLDivElement>(null);
  const terminalRef = useRef<Terminal | null>(null);
  const wsRef = useRef<WebSocket | null>(null);
  const connectedRef = useRef(false);
  const pendingWrittenRef = useRef(false);

  useEffect(() => {
    const container = containerRef.current;
    if (container === null || builderId === "" || runnerId === "") {
      return;
    }

    const term = new Terminal({
      fontFamily: 'Menlo, Monaco, "Courier New", monospace',
      fontSize: 13,
      disableStdin: true,
      cursorInactiveStyle: "none",
      cursorStyle: "bar",
      convertEol: true,
    });
    const fitAddon = new FitAddon();
    term.loadAddon(fitAddon);
    term.open(container);

    // The dialog animates open, so the container has no size when the effect runs.
    const refit = () => {
      if (container.clientWidth === 0 || container.clientHeight === 0) {
        return;
      }
      fitAddon.fit();
    };
    refit();
    const observer = new ResizeObserver(refit);
    observer.observe(container);

    terminalRef.current = term;
    wsRef.current = null;
    connectedRef.current = false;
    pendingWrittenRef.current = false;

    return () => {
      observer.disconnect();
      wsRef.current?.close();
      wsRef.current = null;
      terminalRef.current = null;
      term.dispose();
    };
  }, [builderId, runnerId]);

  useEffect(() => {
    const term = terminalRef.current;
    if (term === null || builderId === "" || runnerId === "") {
      return;
    }
    if (status === "Pending") {
      if (!pendingWrittenRef.current) {
        term.writeln("Pending...");
        pendingWrittenRef.current = true;
      }
      return;
    }
    if (!logStatuses.has(status) || connectedRef.current) {
      return;
    }
    connectedRef.current = true;

    const base = localServer === "" ? window.location.origin : localServer;
    const url = new URL(
      `/api/v1/namespaces/${namespaceId}/repositories/${repositoryId}/builders/${builderId}/runners/${runnerId}/log`,
      base,
    );
    const token = localStorage.getItem("token");
    if (token !== null && token !== "") {
      url.searchParams.set("token", token);
    }
    const ws = new WebSocket(url.toString().replace(/^http/, "ws"));
    wsRef.current = ws;
    term.loadAddon(new AttachAddon(ws));
  }, [localServer, namespaceId, repositoryId, builderId, runnerId, status]);

  return <div ref={containerRef} className={className} />;
}
