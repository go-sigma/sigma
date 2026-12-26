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

import { afterEach, expect, spyOn, test } from "bun:test";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import axios from "axios";

import { TooltipProvider } from "@/components/ui/tooltip";

import QuickStart from "./QuickStart";

afterEach(() => {
  localStorage.clear();
});

test("QuickStart loads version and endpoint and renders push commands", async () => {
  const getSpy = spyOn(axios, "get");
  getSpy.mockImplementation((async (url: string) => {
    if (url.endsWith("/api/v1/systems/version")) {
      return { status: 200, data: { version: "v1.2.3", git_hash: "abc1234" } };
    }
    if (url.endsWith("/api/v1/systems/endpoint")) {
      return { status: 200, data: { endpoint: "https://registry.example.com/" } };
    }
    throw new Error(`unexpected url ${url}`);
  }) as never);

  try {
    render(
      <TooltipProvider>
        <QuickStart localServer="http://localhost:3000" />
      </TooltipProvider>,
    );

    expect(screen.getByText("Quick start")).toBeTruthy();
    await waitFor(() => {
      expect(screen.getByText("v1.2.3")).toBeTruthy();
      expect(screen.getByText("docker login registry.example.com")).toBeTruthy();
      expect(
        screen.getByText("docker tag myapp:latest registry.example.com/library/myapp:latest"),
      ).toBeTruthy();
      expect(
        screen.getByText("docker push registry.example.com/library/myapp:latest"),
      ).toBeTruthy();
    });
    expect(getSpy).toHaveBeenCalledTimes(2);
  } finally {
    getSpy.mockRestore();
  }
});

test("QuickStart copies a command and can be dismissed", async () => {
  const getSpy = spyOn(axios, "get");
  getSpy.mockImplementation((() => new Promise(() => {})) as never);
  const writeText = spyOn(navigator.clipboard, "writeText").mockResolvedValue();

  try {
    render(
      <TooltipProvider>
        <QuickStart localServer="http://localhost:3000" />
      </TooltipProvider>,
    );

    const copyButton = screen.getByRole("button", { name: "Copy command: Log in" });
    fireEvent.click(copyButton);
    await waitFor(() => {
      expect(writeText).toHaveBeenCalledWith("docker login localhost:3000");
    });

    fireEvent.click(screen.getByRole("button", { name: "Hide quick start" }));
    await waitFor(() => {
      expect(screen.queryByText("Quick start")).toBeNull();
    });
    expect(localStorage.getItem("home.quickstart.dismissed")).toBe("1");
  } finally {
    getSpy.mockRestore();
    writeText.mockRestore();
  }
});

test("QuickStart stays hidden when dismissed in localStorage", () => {
  localStorage.setItem("home.quickstart.dismissed", "1");

  const { container } = render(
    <TooltipProvider>
      <QuickStart localServer="http://localhost:3000" />
    </TooltipProvider>,
  );

  expect(container.innerHTML).toBe("");
});
