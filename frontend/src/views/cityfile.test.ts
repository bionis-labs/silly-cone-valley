import assert from "node:assert/strict";
import { test } from "node:test";

import type { Building } from "../citymodel.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { openCityFile } from "./cityfile.ts";

const page = installPage();

const building = (name: string, path = name): Building => ({ id: 0, root: "repo", path, name, folder: "", rect: { x: 0, y: 0, w: 1, d: 1 }, footprint: { x: 0, y: 0, w: 1, d: 1 }, size: 10, churn: 0, district: 0 });

const meta = (kind: string, name: string, extra: Record<string, unknown> = {}) => ({ name, kind, media: "x/y", size: 2048, table: false, url: `/city/file?project=p&root=repo&path=${name}`, ...extra });

async function opened(file: Building, answers: Record<string, () => { status: number; body: unknown }>) {
  page.reset({ "/api/v1/snapshot/city-file": () => ({ status: 200, body: answers.meta ? answers.meta().body : {} }), ...answers });
  const opener = new TestElement("canvas", page.fake);
  openCityFile("p", file, opener as unknown as HTMLElement);
  await page.settle();
  return page.body.querySelector("dialog")!;
}

test("asks the engine for the file by project, root and path and shows an image through the engine's address", async () => {
  const dialog = await opened(building("logo.png", "public/logo.png"), { meta: () => ({ status: 200, body: meta("image", "logo.png") }) });

  const call = page.calls.find((entry) => entry.path.startsWith("/api/v1/snapshot/city-file"))!;
  assert.match(call.path, /project=p&root=repo&path=public%2Flogo\.png/);
  assert.equal(dialog.find("img").some((node) => node.getAttribute("src") === "/city/file?project=p&root=repo&path=logo.png"), true);
});

test("shows code as text read from the engine and a pdf in a frame of its own", async () => {
  const text = await opened(building("main.go"), { meta: () => ({ status: 200, body: meta("text", "main.go") }), "/city/file": () => ({ status: 200, body: "package main\nfunc main() {}" }) });
  assert.match(text.textContent, /package main/);

  const pdf = await opened(building("cv.pdf"), { meta: () => ({ status: 200, body: meta("pdf", "cv.pdf") }) });
  const frame = pdf.find("iframe")[0];
  assert.equal(frame.getAttribute("src"), "/city/file?project=p&root=repo&path=cv.pdf");
  assert.equal(frame.getAttribute("sandbox"), null);
});

test("previews a web page in a sandboxed frame without same-origin rights", async () => {
  const dialog = await opened(building("index.html"), { meta: () => ({ status: 200, body: meta("html", "index.html") }) });

  const frame = dialog.find("iframe")[0];
  assert.match(frame.getAttribute("src") ?? "", /&frame=1$/);
  assert.doesNotMatch(frame.getAttribute("sandbox") ?? "", /allow-same-origin/);

  dialog.find("button").find((node) => node.getAttribute("aria-label") === "Open index.html full screen")!.fire("click");
  const full = page.body.find("dialog").find((node) => node.className === "lightbox")!;
  assert.match(full.find("iframe")[0].getAttribute("src") ?? "", /&frame=1$/);
  assert.match(full.find("a")[0].getAttribute("href") ?? "", /&download=1$/);
});

test("says plainly when the file cannot be opened", async () => {
  page.reset({ "/api/v1/snapshot/city-file": () => ({ status: 404, body: { error: { code: "not_found", message: "That file is gone." } } }) });
  openCityFile("p", building("gone.txt"), new TestElement("canvas", page.fake) as unknown as HTMLElement);
  await page.settle();

  assert.match(page.body.textContent, /could not be opened/);
});
