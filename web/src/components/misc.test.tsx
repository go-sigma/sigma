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

import { expect, mock, test } from "bun:test";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";

import CardTitleWithHint from "@/pages/Home/CardTitleWithHint";
import { renderWithProviders } from "@/test/helpers";

import ShikiDockerfileEditor from "./CodeEditor/ShikiDockerfileEditor";
import TableItemDropdown from "./Menu/TableItemDropdown";
import DockerSvg from "./svg/docker";
import HelmSvg from "./svg/helm";
import SigmaSvg from "./svg/sigma";

test("CardTitleWithHint renders title and accessible hint", () => {
  renderWithProviders(<CardTitleWithHint title="Storage" hint="Used bytes" />);
  expect(screen.getByText("Storage")).toBeTruthy();
  expect(screen.getByText("Used bytes")).toBeTruthy();
});

test("ShikiDockerfileEditor emits changes and inserts spaces on Tab", async () => {
  const onChange = mock(() => {});
  const { container } = render(<ShikiDockerfileEditor value="FROM alpine" onChange={onChange} />);
  await waitFor(() => expect(container.querySelector("pre")).toBeTruthy());
  const editor = screen.getByLabelText("Dockerfile editor") as HTMLTextAreaElement;
  expect(editor.value).toBe("FROM alpine");

  fireEvent.change(editor, { target: { value: "FROM ubuntu" } });
  expect(onChange).toHaveBeenLastCalledWith("FROM ubuntu");

  editor.setSelectionRange(0, 0);
  fireEvent.keyDown(editor, { key: "Tab" });
  expect(onChange).toHaveBeenLastCalledWith("  FROM alpine");
});

test("TableItemDropdown opens and invokes item actions", async () => {
  const onClick = mock(() => {});
  renderWithProviders(
    <TableItemDropdown
      items={[
        { name: "Run", onClick },
        { name: "Disabled", onClick, disable: true },
      ]}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: "Open options" }));
  await waitFor(() => expect(screen.getByText("Run")).toBeTruthy());
  expect(screen.queryByText("Disabled")).toBeNull();
  fireEvent.click(screen.getByText("Run"));
  expect(onClick).toHaveBeenCalledTimes(1);
});

test("svg logo components render", () => {
  const { container } = render(
    <>
      <SigmaSvg />
      <DockerSvg />
      <HelmSvg />
    </>,
  );
  expect(container.querySelectorAll("svg").length).toBeGreaterThanOrEqual(3);
});
