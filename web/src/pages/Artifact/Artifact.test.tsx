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

import { expect, test } from "bun:test";
import { fireEvent, screen, waitFor } from "@testing-library/react";

import { mockAxios, renderWithProviders } from "@/test/helpers";

import Artifact from "./index";

const layers = {
  id: "art-1",
  digest: "sha256:abc",
  media_type: "application/vnd.oci.image.manifest.v1+json",
  repository: "alpine",
  size: 1024,
  blob_size: 2048,
  os: "linux",
  architecture: "amd64",
  distro: "alpine 3.20",
  pushed_at: "2026-01-01T00:00:00Z",
  pull_times: 1,
  annotations: { "org.opencontainers.image.source": "https://example.com/sigma" },
  config_labels: { "org.opencontainers.image.title": "alpine" },
  layers: [
    {
      index: 1,
      digest: "sha256:layer1",
      diff_id: "sha256:diff1",
      media_type: "application/vnd.oci.image.layer.v1.tar+gzip",
      size: 1024,
      command: "RUN apk add curl",
      created_at: "2026-01-01T00:00:00Z",
    },
  ],
};

const vulnerabilityReport = {
  status: "Success",
  scanned_at: "2026-01-02 00:00:00",
  db_built_at: "2026-01-01 00:00:00",
  total: 1,
  critical: 0,
  high: 1,
  medium: 0,
  low: 0,
  negligible: 0,
  unknown: 0,
  items: [
    {
      id: "CVE-2026-1111",
      severity: "High",
      package: "curl",
      package_version: "8.0.0",
      package_type: "apk",
      package_language: "",
      purl: "",
      fix_state: "fixed",
      fix_versions: ["8.1.0"],
      fix_date: "2026-01-03",
      suggested_version: "",
      description: "curl issue",
      data_source: "",
      namespace: "",
      urls: [],
      cvss_version: "3.1",
      cvss_vector: "",
      cvss_score: 7.5,
      epss_score: 0,
      epss_percentile: 0,
      cwes: [],
      known_exploited: "",
      layers: ["sha256:layer1"],
      paths: [],
    },
  ],
};

test("Artifact renders pull reference, layer table, and vulnerability tab", async () => {
  mockAxios((_method, url) => {
    if (url.endsWith("/systems/endpoint"))
      return { data: { endpoint: "https://registry.example.com" } };
    if (url.endsWith("/systems/config")) return { data: { daemon: { builder: true } } };
    if (url.endsWith("/layers")) return { data: layers };
    if (url.endsWith("/vulnerabilities")) return { data: vulnerabilityReport };
  });

  renderWithProviders(<Artifact localServer="http://localhost:3000" />, {
    route:
      "/namespaces/library/repository/artifact?namespace_id=ns-1&repository_id=repo-1&repository_name=alpine&digest=sha256%3Aabc",
    path: "/namespaces/:namespace/repository/artifact",
  });

  expect(screen.getByRole("heading", { name: "Artifact" })).toBeTruthy();
  await waitFor(() =>
    expect(screen.getByText("registry.example.com/alpine@sha256:abc")).toBeTruthy(),
  );
  expect(screen.getByText("linux/amd64")).toBeTruthy();
  expect(screen.getByText("Alpine 3.20")).toBeTruthy();
  expect(screen.getByText("RUN apk add curl")).toBeTruthy();

  fireEvent.click(screen.getByText("registry.example.com/alpine@sha256:abc"));
  await waitFor(() => expect(screen.getByText("Copied")).toBeTruthy());

  fireEvent.click(screen.getByRole("tab", { name: /Metadata/ }));
  await waitFor(() => expect(screen.getByText("org.opencontainers.image.source")).toBeTruthy());
  expect(screen.getByText("https://example.com/sigma")).toBeTruthy();
  expect(screen.getByText("org.opencontainers.image.title")).toBeTruthy();
  expect(screen.getByText("alpine")).toBeTruthy();

  fireEvent.click(screen.getByRole("tab", { name: /Vulnerabilities/ }));
  await waitFor(() => expect(screen.getByText("CVE-2026-1111")).toBeTruthy());
  expect(screen.getByText("curl")).toBeTruthy();
});
