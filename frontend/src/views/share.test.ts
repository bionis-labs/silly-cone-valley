import assert from "node:assert/strict";
import { test } from "node:test";

import type { Thread } from "../api.ts";
import { parseShare } from "../sharemodel.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { cutsOf, drag, loadPictures, only, pairFiles, rangesIn } from "../testing/pairs.ts";
import { mountPersona } from "./persona.ts";
import { createTaskShares } from "./taskshares.ts";

const page = installPage();

class QuietEventSource {
  static readonly CLOSED = 2;
  readyState = 1;
  addEventListener() {}
  close() {
    this.readyState = QuietEventSource.CLOSED;
  }
}
(globalThis as unknown as { EventSource: typeof QuietEventSource }).EventSource = QuietEventSource;

const file = (n: number, name: string, kind: string, extra: Record<string, unknown> = {}) => ({ n, name, kind, media: "x/y", size: 2048, hash: "h", table: false, url: `/shared/s1/${n}/${name}`, ...extra });
const shareWire = (extra: Record<string, unknown> = {}) => ({
  id: "s1", persona_id: "dinesh", run_id: "run-7", task_id: "", title: "Benchmark results", note: "Run on the fast machine.", created_at: "2026-12-10T10:00:00Z", removed_at: null,
  files: [file(1, "chart.png", "image"), file(2, "numbers.csv", "text", { table: true }), file(3, "report.html", "html"), file(4, "dump.bin", "file")], ...extra,
});

const thread = (share: unknown): Thread => ({
  persona_id: "dinesh", role: "builder", conversation: "c1", live: false, live_run_id: "", chat: false, turn_running: false, background: [], takes_messages: true,
  context_tokens: 0, context_window: 0, suggestions: [],
  items: [
    { seq: 3, at: "2026-12-10T10:00:00Z", run_id: "run-7", message_id: "m1", text: "Here you go ![chart](out/chart.png) and ![web](https://x.example/a.png)", kind: "persona", goal: null, task: null },
    { seq: 4, at: "2026-12-10T10:00:01Z", run_id: "run-7", message_id: "", text: "", kind: "share", goal: null, task: null, share },
  ],
});

function storeWith() {
  const store = new Store();
  store.setPersonas([{ id: "dinesh", name: "Dinesh", role: "builder" }]);
  store.setCapabilities(["share.remove"]);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  return store;
}

function reset(share: unknown = shareWire(), extra: Record<string, () => { status: number; body: unknown }> = {}) {
  page.reset({
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { ...shareWire(), removed_at: "2026-12-10T12:00:00Z" } } }),
    "/api/v1/snapshot/thread/": () => ({ status: 200, body: thread(share) }),
    "/api/v1/snapshot/memory/": () => ({ status: 200, body: { persona_id: "dinesh", notes: [], log: [] } }),
    "/shared/s1/2/numbers.csv": () => ({ status: 200, body: Array.from({ length: 60 }, (_, at) => (at === 0 ? "name,score" : `row ${at},${at}`)).join("\n") }),
    "/shared/s1/3/report.html": () => ({ status: 200, body: "<h1>source</h1>" }),
    ...extra,
  });
}

const buttons = (root: TestElement) => root.find("button");
const named = (root: TestElement, text: string) => buttons(root).find((node) => node.textContent === text)!;
const pillOf = (root: TestElement) => buttons(root).find((node) => node.className === "share-pill")!;
const pane = (root: TestElement) => root.find("aside").find((node) => node.className === "share-pane")!;

async function mounted(share: unknown = shareWire()) {
  reset(share);
  const store = storeWith();
  const root = new TestElement("section", page.fake);
  const stop = mountPersona(root as unknown as HTMLElement, store, "dinesh");
  await page.settle();
  return { store, root, stop };
}

test("a share in the thread is one pill with its title, kind and size, and the viewer stays closed", async () => {
  const { root, stop } = await mounted();
  const pill = pillOf(root);
  assert.equal(pill.getAttribute("aria-label"), "Dinesh shared Benchmark results. 4 files, 8.2 KB. Open");
  assert.equal(pane(root).hidden, true);
  assert.equal(root.find("img").find((node) => node.className === "share-thumb")!.getAttribute("src"), "/shared/s1/1/chart.png");
  stop();
});

test("opening the pill shows a tab per file in the order shared, then Escape closes it and returns focus to the pill", async () => {
  const { root, stop } = await mounted();
  pillOf(root).fire("click");
  await page.settle();
  const viewer = pane(root);
  assert.equal(viewer.hidden, false);
  assert.equal(viewer.find("h2")[0].textContent, "Benchmark results");
  assert.ok(viewer.textContent.includes("Run on the fast machine."));
  const tabs = viewer.find("button").filter((node) => node.getAttribute("role") === "tab");
  assert.deepEqual(tabs.map((tab) => tab.textContent), ["chart.png", "numbers.csv", "report.html", "dump.bin"]);
  assert.deepEqual(tabs.map((tab) => tab.getAttribute("aria-selected")), ["true", "false", "false", "false"]);
  assert.deepEqual(tabs.map((tab) => tab.getAttribute("title")), ["chart.png", "numbers.csv", "report.html", "dump.bin"]);
  const foot = viewer.find("div").find((node) => node.className === "actions share-foot")!;
  assert.deepEqual(foot.find("button").map((button) => button.textContent), ["Remove"]);
  assert.equal(viewer.find("div").find((node) => node.className === "ask-panel-head")!.find("button").some((button) => button.textContent === "Remove"), false, "Remove is not beside Close");
  assert.equal(page.fake.activeElement, viewer.find("h2")[0]);
  const escape = viewer.fire("keydown", { key: "Escape", isComposing: false });
  assert.equal(escape.defaultPrevented, true);
  assert.equal(viewer.hidden, true);
  assert.equal(page.fake.activeElement, pillOf(root));
  stop();
});

test("arrow keys move between tabs, a csv is a table with its first 40 lines and Show all, and html is a sandboxed frame with its source a click away", async () => {
  const { root, stop } = await mounted();
  pillOf(root).fire("click");
  await page.settle();
  const viewer = pane(root);
  const tabs = () => viewer.find("button").filter((node) => node.getAttribute("role") === "tab");
  tabs()[0].fire("keydown", { key: "ArrowRight" });
  await page.settle();
  assert.equal(tabs()[1].getAttribute("aria-selected"), "true");
  assert.equal(tabs()[1].getAttribute("tabindex"), "0");
  assert.equal(viewer.find("tr").length, 40);
  assert.ok(viewer.find("button").some((node) => node.getAttribute("aria-label") === "Open numbers.csv full screen"));
  assert.ok(viewer.find("th")[0].textContent === "name");
  named(viewer, "Show all 60 lines").fire("click");
  assert.equal(viewer.find("tr").length, 60);

  tabs()[1].fire("keydown", { key: "ArrowRight" });
  await page.settle();
  const frame = viewer.find("iframe")[0];
  assert.equal(frame.getAttribute("sandbox"), "allow-scripts allow-forms allow-popups allow-modals");
  assert.equal(frame.getAttribute("src"), "/shared/s1/3/report.html?frame=1");
  const expand = () => viewer.find("button").find((node) => node.getAttribute("aria-label") === "Open report.html full screen");
  expand()!.fire("click");
  const full = page.body.find("dialog").find((node) => node.className === "lightbox")!;
  assert.equal(full.find("iframe")[0].getAttribute("src"), "/shared/s1/3/report.html?frame=1");
  assert.equal(full.find("h2")[0].textContent, "report.html (3 of 3)");
  assert.ok(full.find("button").some((node) => node.className === "lightbox-save"));
  full.find("button").find((node) => node.className === "lightbox-close")!.fire("click");
  named(viewer, "Show source").fire("click");
  await page.settle();
  assert.equal(viewer.find("iframe").length, 0);
  assert.equal(expand(), undefined);
  assert.ok(viewer.find("pre")[0].textContent.includes("<h1>source</h1>"));

  tabs()[2].fire("keydown", { key: "ArrowRight" });
  await page.settle();
  assert.equal(viewer.find("a").find((node) => node.textContent === "Download")!.getAttribute("href"), "/shared/s1/4/dump.bin?download=1");
  stop();
});

test("a failed read of a text file says so and offers the download", async () => {
  reset(shareWire(), { "/shared/s1/2/numbers.csv": () => ({ status: 500, body: { error: { code: "internal", message: "no" } } }) });
  const store = storeWith();
  const root = new TestElement("section", page.fake);
  const stop = mountPersona(root as unknown as HTMLElement, store, "dinesh");
  await page.settle();
  pillOf(root).fire("click");
  await page.settle();
  pane(root).find("button").filter((node) => node.getAttribute("role") === "tab")[1].fire("click");
  await page.settle();
  assert.ok(pane(root).textContent.includes("This file could not be read."));
  stop();
});

test("Remove asks again in plain words, sends once, closes the pane and leaves a removed line, with no Undo", async () => {
  const { root, store, stop } = await mounted();
  pillOf(root).fire("click");
  await page.settle();
  const viewer = pane(root);
  named(viewer, "Remove").fire("click");
  assert.ok(viewer.textContent.includes("This deletes the shared files from the app. It cannot be undone."));
  assert.equal(viewer.find("button").some((node) => node.textContent === "Undo"), false);
  named(viewer, "Cancel").fire("click");
  assert.equal(viewer.find("div").find((node) => node.className.includes("share-confirm"))!.hidden, true);
  named(viewer, "Remove").fire("click");
  named(viewer, "Remove share").fire("click");
  await page.settle();
  const sent = page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: { share_id: string } });
  assert.deepEqual(sent.map((call) => [call.type, call.payload.share_id]), [["share.remove", "s1"]]);
  assert.equal(viewer.hidden, true);
  assert.equal(store.shareById("s1")?.removedAt !== null, true);
  assert.equal(buttons(root).some((node) => node.className === "share-pill"), false);
  assert.ok(root.textContent.includes("Benchmark results was removed. The files are gone."));
  stop();
});

test("a share removed elsewhere turns its pill into the removed line and closes an open viewer", async () => {
  const { root, store, stop } = await mounted();
  store.shares = [parseShare(shareWire())!];
  pillOf(root).fire("click");
  await page.settle();
  store.ingest({ type: "share.removed", seq: 99, at: "2026-12-10T12:00:00Z", data: { share_id: "s1" } } as never);
  assert.equal(pane(root).hidden, true);
  assert.ok(root.textContent.includes("was removed"));
  stop();
});

test("a persona's reply loads a picture named by a path through the engine and keeps the words for an address", async () => {
  const { root, stop } = await mounted();
  const reply = root.find("div").find((node) => node.className.includes("said"))!;
  const pictures = reply.find("img");
  assert.deepEqual(pictures.map((node) => node.getAttribute("src")), ["/shared/ref?run=run-7&path=out%2Fchart.png"]);
  assert.ok(reply.textContent.includes("image: web (https://x.example/a.png)"));
  pictures[0].fire("error");
  assert.ok(reply.textContent.includes("image: chart (out/chart.png)"));
  assert.equal(reply.find("img").length, 0);
  stop();
});

test("a share event for the persona reloads the thread", async () => {
  const { store, stop } = await mounted();
  const before = page.calls.filter((call) => call.path.startsWith("/api/v1/snapshot/thread/")).length;
  store.ingest({ type: "share.added", seq: 100, at: "2026-12-10T12:00:00Z", data: { share_id: "s2", persona_id: "dinesh", run_id: "run-7", task_id: "", title: "More", note: "", files: [] } } as never);
  await new Promise((resolve) => setTimeout(resolve, 20));
  await page.settle();
  assert.ok(page.calls.filter((call) => call.path.startsWith("/api/v1/snapshot/thread/")).length > before);
  stop();
});

test("the task page lists its shares newest first and opens one in its own viewer", async () => {
  reset();
  const store = storeWith();
  store.shares = [parseShare(shareWire({ id: "old", task_id: "t1", title: "Older", created_at: "2026-12-10T08:00:00Z" }))!, parseShare(shareWire({ id: "new", task_id: "t1", title: "Newer", created_at: "2026-12-10T09:00:00Z" }))!, parseShare(shareWire({ id: "other", task_id: "t2", title: "Else" }))!];
  const shared = createTaskShares(store, "t1");
  const root = new TestElement("section", page.fake);
  root.append(shared.node as unknown as TestElement);
  assert.equal(shared.node.hidden, false);
  const pills = root.find("button").filter((node) => node.className === "share-pill");
  assert.deepEqual(pills.map((node) => node.find("span").find((span) => span.className === "share-pill-title")!.textContent), ["Newer", "Older"]);
  pills[0].fire("click");
  assert.equal(root.find("aside")[0].hidden, false);
  shared.close();
});

const paired = (extra: Record<string, unknown> = {}) => shareWire({ files: [file(1, "notes.md", "markdown"), ...pairFiles(2, 1, "Settings, dark"), ...pairFiles(4, 2, "Menu")], ...extra });
const shareLineOf = (root: TestElement) => only(root.find("li"), (node) => node.getAttribute("data-share") === "s1");
const newMessage = async (store: Store) => {
  store.ingest({ type: "share.added", seq: 100, at: "2026-12-10T12:00:00Z", data: { share_id: "s2", persona_id: "dinesh", run_id: "run-7", task_id: "", title: "More", note: "", files: [] } } as never);
  await new Promise((resolve) => setTimeout(resolve, 20));
  await page.settle();
};

test("the chat shows a share's sliders under its pill, one a pair", async () => {
  const { root, stop } = await mounted(paired());
  const line = shareLineOf(root);
  assert.equal(pillOf(line).getAttribute("aria-label"), "Dinesh shared Benchmark results. 1 file and 2 before and after pairs, 1.6 MB. Open");
  assert.deepEqual(rangesIn(line).map((range) => range.getAttribute("aria-label")), ["Settings, dark, before and after", "Menu, before and after"]);
  stop();
});

test("a slider left at 20% stays there, and is never taken off the page, when a new message arrives", async () => {
  const { root, store, stop } = await mounted(paired());
  const [range] = rangesIn(root);
  loadPictures(root);
  drag(range!, 20);
  range!.focus();
  const cuts = cutsOf(range!);
  const replies = root.find("div").filter((node) => node.className.includes("said"))[0];
  page.answers["/api/v1/snapshot/thread/"] = () => ({ status: 200, body: { ...thread(paired()), items: [...thread(paired()).items, { seq: 9, at: "2026-12-10T10:05:00Z", run_id: "run-7", message_id: "m9", text: "And another thing", kind: "persona", goal: null, task: null }] } });
  await newMessage(store);
  assert.ok(root.textContent.includes("And another thing"), "the chat did repaint");
  assert.notEqual(root.find("div").filter((node) => node.className.includes("said"))[0], replies);
  assert.equal(rangesIn(root)[0], range);
  assert.equal(range!.value, "20");
  assert.equal(cutsOf(range!), cuts);
  assert.equal(page.fake.activeElement, range);
  stop();
});

test("the viewer has a tab a plain file and one a pair, in the order of the numbers, and a pair's tab is its label", async () => {
  const { root, stop } = await mounted(paired());
  pillOf(root).fire("click");
  await page.settle();
  const viewer = pane(root);
  const tabs = () => viewer.find("button").filter((node) => node.getAttribute("role") === "tab");
  assert.deepEqual(tabs().map((tab) => tab.textContent), ["notes.md", "Settings, dark", "Menu"]);
  tabs()[1]!.fire("click");
  await page.settle();
  const [range] = rangesIn(viewer);
  assert.equal(range!.getAttribute("aria-label"), "Settings, dark, before and after");
  drag(range!, 30);
  tabs()[2]!.fire("click");
  await page.settle();
  assert.equal(rangesIn(viewer)[0]!.getAttribute("aria-label"), "Menu, before and after");
  tabs()[1]!.fire("click");
  await page.settle();
  assert.equal(rangesIn(viewer)[0], range);
  stop();
});

test("a text file still loading does not paint over a pair's tab picked meanwhile", async () => {
  const { root, stop } = await mounted(paired());
  pillOf(root).fire("click");
  const viewer = pane(root);
  const tabs = viewer.find("button").filter((node) => node.getAttribute("role") === "tab");
  tabs[1]!.fire("click");
  await page.settle();
  assert.equal(rangesIn(viewer).length, 1);
  assert.equal(viewer.textContent.includes("This file could not be read."), false);
  stop();
});

test("a removed share takes its sliders out of the chat", async () => {
  const { root, store, stop } = await mounted(paired());
  store.shares = [parseShare(paired())!];
  assert.equal(rangesIn(root).length, 2);
  store.ingest({ type: "share.removed", seq: 99, at: "2026-12-10T12:00:00Z", data: { share_id: "s1" } } as never);
  assert.equal(rangesIn(root).length, 0);
  assert.ok(root.textContent.includes("was removed"));
  stop();
});

test("Shared with you shows the sliders, keeps them through a new share and drops them with a removed one", () => {
  reset();
  const store = storeWith();
  const old = parseShare(paired({ task_id: "t1", created_at: "2026-12-10T08:00:00Z" }))!;
  store.shares = [old];
  const shared = createTaskShares(store, "t1");
  const root = new TestElement("section", page.fake);
  root.append(shared.node as unknown as TestElement);
  assert.equal(rangesIn(root).length, 2);
  assert.equal(shareLineOf(root).className, "share-line");
  const [range] = rangesIn(root);
  drag(range!, 20);
  const cuts = cutsOf(range!);
  store.shareRemoved(parseShare(shareWire({ id: "new", task_id: "t1", title: "Newer", created_at: "2026-12-10T09:00:00Z" }))!);
  assert.equal(root.find("button").filter((node) => node.className === "share-pill").length, 2);
  assert.equal(rangesIn(root)[0], range);
  assert.equal(cutsOf(range!), cuts);
  store.shareRemoved({ ...old, removedAt: "2026-12-10T12:00:00Z" });
  assert.equal(rangesIn(root).length, 0);
  shared.close();
});

test("a plain picture's full size view leaves out the pictures of a pair", async () => {
  const { root, stop } = await mounted(shareWire({ files: [file(1, "chart.png", "image"), ...pairFiles(2, 1, "Menu")] }));
  pillOf(root).fire("click");
  await page.settle();
  only(pane(root).find("button"), (node) => node.className === "share-zoom").fire("click");
  const dialog = page.body.find("dialog")[0]!;
  assert.equal(dialog.find("h2")[0]!.textContent, "chart.png");
  stop();
});

test("a plain file numbered after a pair has its tab after it", async () => {
  const { root, stop } = await mounted(shareWire({ files: [...pairFiles(1, 1, "Menu"), file(3, "notes.md", "markdown")] }));
  pillOf(root).fire("click");
  await page.settle();
  assert.deepEqual(pane(root).find("button").filter((node) => node.getAttribute("role") === "tab").map((tab) => tab.textContent), ["Menu", "notes.md"]);
  stop();
});

const boxed = (node: TestElement, y: number) => Object.assign(node, { box: { x: 0, y, width: 600, height: 0 } });

test("a picture arriving in a share that crosses the top edge leaves the words under it where they are", async () => {
  const { root, stop } = await mounted(paired());
  const scroller = only(root.find("div"), (node) => node.className === "scroller") as TestElement & { scrollTop: number; scrollHeight: number; clientHeight: number };
  Object.assign(scroller, { scrollTop: 300, scrollHeight: 2000, clientHeight: 400 });
  scroller.fire("scroll");
  boxed(scroller, 100);
  const [above, below] = root.find("figure");
  boxed(above!, 60);
  boxed(below!, 600);
  page.fake.sizeOf = (node) => ({ width: 0, height: node.getAttribute("data-shape") === null ? 30 : 500 });
  loadPictures(above!);
  assert.equal(scroller.scrollTop, 770);
  loadPictures(below!);
  assert.equal(scroller.scrollTop, 770);
  stop();
});

test("a second share's viewer shows its own pictures", () => {
  reset();
  const store = storeWith();
  const one = (id: string, label: string) => parseShare({ ...shareWire({ id, task_id: "t1", title: label }), files: pairFiles(1, 1, label) })!;
  store.shares = [one("a", "Menu"), one("b", "Settings")];
  const shared = createTaskShares(store, "t1");
  const root = new TestElement("section", page.fake);
  root.append(shared.node as unknown as TestElement);
  const viewer = () => root.find("aside")[0]!;
  const shown: string[] = [];
  for (const pill of root.find("button").filter((node) => node.className === "share-pill")) {
    pill.fire("click");
    shown.push(rangesIn(viewer())[0]!.getAttribute("aria-label")!);
  }
  assert.deepEqual(shown.sort(), ["Menu, before and after", "Settings, before and after"]);
  shared.close();
});

test("a renamed persona's share line takes the new name", async () => {
  const { root, store, stop } = await mounted(paired());
  const [range] = rangesIn(root);
  store.setPersonas([{ id: "dinesh", name: "Gilfoyle", role: "builder" }]);
  await page.settle();
  assert.match(pillOf(shareLineOf(root)).getAttribute("aria-label")!, /^Gilfoyle shared /);
  assert.equal(rangesIn(root)[0], range);
  stop();
});

test("a pair opened full size from Shared with you can be saved", () => {
  reset();
  const store = storeWith();
  store.shares = [parseShare(paired({ task_id: "t1" }))!];
  const shared = createTaskShares(store, "t1");
  const root = new TestElement("section", page.fake);
  root.append(shared.node as unknown as TestElement);
  only(root.find("button"), (node) => node.textContent === "Open the before picture").fire("click");
  const dialog = page.body.find("dialog").at(-1)!;
  assert.equal(only(dialog.find("button"), (node) => node.className === "lightbox-save").textContent, "Download");
  shared.close();
});
