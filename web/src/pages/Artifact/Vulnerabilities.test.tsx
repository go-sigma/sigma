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
import { render, screen } from "@testing-library/react";

import type { IArtifactVulnerabilities, IArtifactVulnerability } from "@/interfaces";

import Vulnerabilities, { sortVulnerabilities } from "./Vulnerabilities";

function makeVulnerability(
  overrides: Partial<IArtifactVulnerability> = {},
): IArtifactVulnerability {
  return {
    id: "CVE-2026-0001",
    severity: "High",
    package: "openssl",
    package_version: "3.0.1",
    package_type: "apk",
    package_language: "",
    purl: "pkg:apk/openssl@3.0.1",
    fix_state: "fixed",
    fix_versions: ["3.0.2"],
    fix_date: "2026-01-02",
    suggested_version: "",
    description: "A test vulnerability",
    data_source: "",
    namespace: "",
    urls: ["https://example.test/CVE-2026-0001"],
    cvss_version: "3.1",
    cvss_vector: "",
    cvss_score: 7.5,
    epss_score: 0.125,
    epss_percentile: 0,
    cwes: ["CWE-79"],
    known_exploited: "",
    layers: [],
    paths: [],
    ...overrides,
  };
}

function makeReport(overrides: Partial<IArtifactVulnerabilities> = {}): IArtifactVulnerabilities {
  return {
    status: "Success",
    scanned_at: "2026-01-03 10:00:00",
    db_built_at: "2026-01-02 00:00:00",
    total: 1,
    critical: 0,
    high: 1,
    medium: 0,
    low: 0,
    negligible: 0,
    unknown: 0,
    items: [],
    ...overrides,
  };
}

test("sortVulnerabilities orders by severity then newest fix date", () => {
  const items = [
    makeVulnerability({ id: "low", severity: "Low", fix_date: "2026-01-03" }),
    makeVulnerability({ id: "high-old", severity: "High", fix_date: "2026-01-01" }),
    makeVulnerability({ id: "critical", severity: "Critical", fix_date: "2025-12-01" }),
    makeVulnerability({ id: "high-new", severity: "High", fix_date: "2026-01-02" }),
    makeVulnerability({ id: "unknown", severity: "Unknown", fix_date: "" }),
  ];

  expect(sortVulnerabilities(items).map((item) => item.id)).toEqual([
    "critical",
    "high-new",
    "high-old",
    "low",
    "unknown",
  ]);
});

test("Vulnerabilities renders report counts and vulnerability details", () => {
  const layerIndex = new Map([["sha256:layer", 3]]);
  const vulnerability = makeVulnerability({
    id: "CVE-2026-0001",
    severity: "Critical",
    package: "openssl",
    package_version: "3.0.1",
    fix_versions: ["3.0.2"],
    description: "Remote code execution",
    cwes: ["CWE-79"],
    known_exploited: "yes",
    layers: ["sha256:layer"],
  });

  render(
    <Vulnerabilities
      report={makeReport({ critical: 1, high: 2, scanned_at: "2026-01-03 10:00:00" })}
      rows={[vulnerability]}
      layerIndex={layerIndex}
    />,
  );

  expect(screen.getByText("Scan status:")).toBeTruthy();
  expect(screen.getByText("Success")).toBeTruthy();
  expect(screen.getByText("Scanned at 2026-01-03 10:00:00")).toBeTruthy();
  expect(screen.getByText("1 C")).toBeTruthy();
  expect(screen.getByText("2 H")).toBeTruthy();
  expect(screen.getByRole("columnheader", { name: "Severity" })).toBeTruthy();
  expect(screen.getByRole("link", { name: "CVE-2026-0001" }).getAttribute("href")).toBe(
    "https://example.test/CVE-2026-0001",
  );
  expect(screen.getByText("openssl")).toBeTruthy();
  expect(screen.getByText("3.0.1")).toBeTruthy();
  expect(screen.getByText("Introduced in layer 3")).toBeTruthy();
  expect(screen.getByText("3.0.2")).toBeTruthy();
  expect(screen.getByText("Known exploited")).toBeTruthy();
  expect(screen.getByText("EPSS 12.5%")).toBeTruthy();
});

test("Vulnerabilities renders pending and clean states", () => {
  const pending = render(
    <Vulnerabilities
      report={makeReport({ status: "Pending", total: 0 })}
      rows={[]}
      layerIndex={new Map()}
    />,
  );
  expect(
    screen.getByText(
      "The vulnerability scan of this artifact has not finished yet, so there is nothing to show.",
    ),
  ).toBeTruthy();
  pending.unmount();

  render(
    <Vulnerabilities report={makeReport({ total: 0, high: 0 })} rows={[]} layerIndex={new Map()} />,
  );
  expect(screen.getByText("No known vulnerabilities were found in this artifact.")).toBeTruthy();
  expect(screen.queryByRole("table")).toBeNull();
});
