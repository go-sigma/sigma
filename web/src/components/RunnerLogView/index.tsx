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

const liveStatuses = new Set(["Building", "Stopping"]);
const terminalStatuses = new Set(["Success", "Failed", "Stopped"]);

// RunnerLogView renders the log of one builder runner in a terminal. A running runner streams the
// live container output, then reloads the persisted log once it stops so the final lines are
// always shown. The terminal stays alive across status changes to avoid an empty flash.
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
  const phaseRef = useRef<"idle" | "live" | "stored">("idle");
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
    phaseRef.current = "idle";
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
    const openLogSocket = () => {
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
      ws.binaryType = "arraybuffer";
      wsRef.current?.close();
      return ws;
    };
    if (liveStatuses.has(status)) {
      if (phaseRef.current !== "idle") {
        return;
      }
      phaseRef.current = "live";
      const ws = openLogSocket();
      wsRef.current = ws;
      term.loadAddon(new AttachAddon(ws));
      return;
    }
    if (!terminalStatuses.has(status)) {
      return;
    }
    if (phaseRef.current === "stored") {
      return;
    }
    const wasLive = phaseRef.current === "live";
    phaseRef.current = "stored";

    const ws = openLogSocket();
    wsRef.current = ws;
    if (!wasLive) {
      term.loadAddon(new AttachAddon(ws));
      return;
    }

    // Once the container stops, replace the terminal contents with the persisted log. The
    // stored log is complete and includes stderr output that the live stream may end before.
    const chunks: Uint8Array[] = [];
    ws.addEventListener("message", (event: MessageEvent) => {
      if (typeof event.data === "string") {
        chunks.push(new TextEncoder().encode(event.data));
      } else if (event.data instanceof ArrayBuffer) {
        chunks.push(new Uint8Array(event.data));
      }
    });
    ws.addEventListener("close", () => {
      if (wsRef.current === ws) {
        wsRef.current = null;
      }
      if (chunks.length === 0 || terminalRef.current !== term) {
        return;
      }
      const total = chunks.reduce((size, chunk) => size + chunk.length, 0);
      const merged = new Uint8Array(total);
      let offset = 0;
      for (const chunk of chunks) {
        merged.set(chunk, offset);
        offset += chunk.length;
      }
      const text = new TextDecoder().decode(merged);
      if (text === "") {
        return;
      }
      term.reset();
      term.write(text);
    });
  }, [localServer, namespaceId, repositoryId, builderId, runnerId, status]);

  return <div ref={containerRef} className={className} />;
}
