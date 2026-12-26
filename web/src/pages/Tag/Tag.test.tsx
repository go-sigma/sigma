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

import Tag from "./index";

const artifact = {
  id: 1,
  digest: "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
  media_type: "application/vnd.oci.image.manifest.v1+json",
  raw: JSON.stringify({ mediaType: "application/vnd.oci.image.manifest.v1+json" }),
  config_media_type: "application/vnd.oci.image.config.v1+json",
  config_raw: JSON.stringify({ os: "linux", architecture: "amd64" }),
  type: "image",
  size: 1024,
  blob_size: 512,
  last_pull: "2026-01-01T00:00:00Z",
  pushed_at: "2026-01-01T00:00:00Z",
  pull_times: 1,
  vulnerability: JSON.stringify({ critical: "1", high: "2", medium: "0", low: "0" }),
  sbom: JSON.stringify({
    distro: { name: "alpine", version: "3.20" },
    os: "linux",
    architecture: "amd64",
  }),
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

test("Tag page renders tags and artifact details", async () => {
  mockAxios((_method, url) => {
    if (url.endsWith("/api/v1/systems/endpoint"))
      return { data: { endpoint: "https://registry.example.com" } };
    if (url.endsWith("/api/v1/systems/config")) return { data: { daemon: { builder: true } } };
    if (url.includes("/tags/?repository=alpine")) {
      return {
        data: {
          total: 1,
          items: [
            {
              id: 7,
              name: "latest",
              artifact,
              artifacts: [],
              pull_times: 1,
              pushed_at: "2026-01-01T00:00:00Z",
              created_at: "2026-01-01T00:00:00Z",
              updated_at: "2026-01-01T00:00:00Z",
            },
          ],
        },
      };
    }
  });

  renderWithProviders(<Tag localServer="http://localhost:3000" />, {
    route:
      "/namespaces/library/repository/tags?namespace_id=ns-1&repository_id=repo-1&repository_name=alpine",
    path: "/namespaces/:namespace/repository/tags",
  });
  expect(screen.getByRole("heading", { name: "Tags" })).toBeTruthy();
  await waitFor(() => expect(screen.getByText("latest")).toBeTruthy());
  expect(screen.getByText("registry.example.com/alpine:latest")).toBeTruthy();
  expect(screen.getByText("0123456789ab")).toBeTruthy();
  expect(screen.getByText("Alpine 3.20")).toBeTruthy();
  expect(screen.getByText("linux/amd64")).toBeTruthy();
  fireEvent.click(screen.getByText("latest"));
  await waitFor(() => expect(screen.getByText("Copied")).toBeTruthy());
});
