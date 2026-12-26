import assert from "node:assert/strict";
import { test } from "node:test";

import type { Thread, ThreadItem } from "../api.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { readFileSync } from "node:fs";
import { parseAskList, type AskList } from "../askmodel.ts";
import { createThreadPane, type ThreadPaneOptions } from "./threadpane.ts";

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

const item = (seq: number, kind: string, text: string, extra: Record<string, unknown> = {}) => ({ seq, at: null, run_id: "r1", message_id: `m${seq}`, text, kind, goal: null, task: null, room: null, ...extra }) as unknown as ThreadItem;

const share = { id: "s1", persona_id: "dinesh", run_id: "r1", task_id: "", title: "Report", note: "", created_at: "2026-12-03T10:00:00Z", removed_at: "", files: [{ n: 1, name: "report.html", kind: "html", media: "text/html", size: 2048, table: false, url: "/shared/s1/1/report.html" }] };

const threadOf = (items: ThreadItem[], liveRun = ""): Thread => ({
  persona_id: "dinesh", role: "builder", conversation: "c1", live: liveRun !== "", live_run_id: liveRun, chat: false, takes_messages: false, turn_running: false, background: [],
  context_tokens: 0, context_window: 0, suggestions: [], items,
});

const wire = JSON.parse(readFileSync(new URL("../testdata/asks_wire.json", import.meta.url), "utf8")) as Parameters<typeof parseAskList>[0];

async function open(items: ThreadItem[], mobile?: boolean, askHref?: string, liveRun = "", at = 0) {
  page.reset({ "/api/v1/snapshot/thread/": () => ({ status: 200, body: threadOf(items, liveRun) }) });
  const store = new Store();
  store.setPersonas([{ id: "dinesh", name: "Dinesh", role: "builder" }]);
  store.now = () => Date.parse("2026-12-08T14:30:00Z");
  store.asks = parseAskList(wire) as AskList;
  const options: ThreadPaneOptions = { composerId: "c", render: () => pane.paint(), announceHolds: false, at, ...(mobile === undefined ? {} : { mobile }), ...(askHref === undefined ? {} : { askHref }) };
  const pane = createThreadPane(store, "dinesh", options);
  const host = new TestElement("div", page.fake);
  host.append(pane.viewer.element as unknown as TestElement, pane.node as unknown as TestElement);
  await page.settle();
  return { pane, host, store };
}

const linkText = "See [the docs](https://pkg.go.dev/net/http).";

test("by default a reply's web link is a button that opens it through the engine, and the share viewer stands beside the thread", async () => {
  const { pane, host } = await open([item(1, "persona", linkText)]);
  assert.equal(host.find("button").filter((node) => node.className === "md-open").length, 1);
  assert.equal(host.find("aside").filter((node) => node.className === "share-pane").length, 1);
  pane.close();
});

test("with mobile on there is no share viewer, and a reply's link shows its address as plain text with no button", async () => {
  const { pane, host } = await open([item(1, "persona", linkText)], true);
  assert.equal(host.find("aside").filter((node) => node.className === "share-pane").length, 0);
  assert.equal(host.find("button").filter((node) => node.className === "md-open").length, 0);
  assert.ok(host.textContent.includes("the docs (https://pkg.go.dev/net/http)"));
  pane.close();
});

test("with mobile on a share is a card with a download link per file, never a button that opens a frame", async () => {
  const { pane, host } = await open([item(2, "share", "", { share })], true);
  assert.equal(host.find("button").filter((node) => node.className === "share-pill").length, 0);
  const links = host.find("a").filter((node) => node.getAttribute("href")?.startsWith("/shared/s1/1/report.html") === true);
  assert.equal(links.length, 1);
  assert.equal(links[0]!.getAttribute("href"), "/shared/s1/1/report.html?download=1");
  assert.ok(links[0]!.textContent.includes("report.html"));
  assert.equal(host.find("iframe").length, 0);
  pane.close();
});

test("by default a share is the pill that opens the viewer", async () => {
  const { pane, host } = await open([item(2, "share", "", { share })]);
  assert.equal(host.find("button").filter((node) => node.className === "share-pill").length, 1);
  pane.close();
});

test("with mobile on a goal, a task and a room card name the work without a link to a page the phone does not have", async () => {
  const goal = { id: "g1", brief: "Ship it", state: "planning", problem: "", plan_wait: "", total: 0, tasks: [], auto_approval: { note: "" }, auto: { held_until: null }, project_id: "p1" };
  const task = { id: "t1", title: "Fix the build", state: "working", attempts: 1, review_verdict: "" };
  const room = { id: "rm1", topic: "Which database", state: "open", role: "builder", decision: "", moderator: { id: "x" }, parties: [] };
  const { pane, host } = await open([item(3, "goal", "", { goal }), item(4, "task", "", { task }), item(5, "room", "", { room })], true);
  for (const words of ["Ship it", "Fix the build", "Which database"]) assert.ok(host.textContent.includes(words), words);
  assert.equal(host.find("a").length, 0);
  pane.close();
  const desktop = await open([item(3, "goal", "", { goal }), item(4, "task", "", { task }), item(5, "room", "", { room })]);
  assert.equal(desktop.host.find("a").length, 3);
  desktop.pane.close();
});

const askItem = (id: string, state: string) => item(6, "ask", "", { ask: { id, kind: "question", title: "Database", state } });

test("with mobile on a waiting question the Needs screen lists is a link there, and one it does not list or a closed one has no link", async () => {
  const listed = await open([askItem("ask-db", "open")], true, "#/needs");
  const links = listed.host.find("a");
  assert.deepEqual(links.map((link) => [link.getAttribute("href"), link.textContent]), [["#/needs", "Answer"]]);
  assert.equal(listed.host.find("button").filter((node) => node.className === "ask-open").length, 0);
  listed.pane.close();

  const unlisted = await open([askItem("ask-nowhere", "open")], true, "#/needs");
  assert.equal(unlisted.host.find("a").length, 0);
  assert.equal(unlisted.host.find("button").filter((node) => node.className === "ask-open").length, 0);
  unlisted.pane.close();

  const closed = await open([askItem("ask-db", "answered")], true, "#/needs");
  assert.ok(!closed.host.find("a").some((link) => link.textContent.startsWith("Open")));
  closed.pane.close();
});

test("by default a closed question keeps its Open the question link", async () => {
  const { pane, host } = await open([askItem("ask-gone", "answered")]);
  assert.ok(host.find("a").some((link) => link.textContent === "Open the question"));
  pane.close();
});

test("with mobile on the composer asks the keyboard for a Send key, and by default it does not", async () => {
  const phone = await open([], true);
  assert.equal(phone.pane.composer.text.getAttribute("enterkeyhint"), "send");
  phone.pane.close();
  const desk = await open([]);
  assert.equal(desk.pane.composer.text.getAttribute("enterkeyhint"), null);
  desk.pane.close();
});

test("with mobile on the thread has no minimap, and by default it has one; the presence bust stays on both", async () => {
  const shown = async (mobile?: boolean) => {
    const { pane, host } = await open([item(1, "persona", "Retries live in the client.")], mobile);
    const seen = {
      minimap: host.find("div").filter((node) => node.className === "minimap" || node.className === "scroll-frame").length,
      presence: host.find("div").filter((node) => node.className === "presence").length,
    };
    pane.close();
    return seen;
  };
  assert.deepEqual(await shown(true), { minimap: 0, presence: 1 });
  assert.deepEqual(await shown(), { minimap: 2, presence: 1 });
});

test("the presence column holds its place from the first frame, drawn before the thread has loaded, and a persona the roster does not know has none", async () => {
  page.reset({ "/api/v1/snapshot/thread/": () => ({ status: 200, body: threadOf([]) }) });
  const column = (store: Store, personaId: string) => {
    const pane = createThreadPane(store, personaId, { composerId: "c", render: () => pane.paint(), announceHolds: false, mobile: true });
    const node = pane.node.find("div").filter((candidate) => candidate.className === "presence")[0]!;
    const seen = { hidden: node.hidden, drawn: node.find("span").some((span) => span.className === "presence-word" && span.textContent !== "") };
    pane.close();
    return seen;
  };
  const known = new Store();
  known.setPersonas([{ id: "dinesh", name: "Dinesh", role: "builder" }]);
  assert.deepEqual(column(known, "dinesh"), { hidden: false, drawn: true });
  assert.deepEqual(column(known, "nobody"), { hidden: true, drawn: false });
  assert.deepEqual(column(new Store(), "dinesh"), { hidden: false, drawn: false });
});

test("a goal a colleague asked the host for names who asked and starts on the project they were working in, and one with no project waits for the owner to pick one", async () => {
  const thread = { ...threadOf([]), persona_id: "erlich", role: "host", suggestions: [{ id: "s1", brief: "Redo the header", at: null, from: "dinesh", project_id: "p2" }, { id: "s2", brief: "Add a logo", at: null }] };
  page.reset({ "/api/v1/snapshot/thread/": () => ({ status: 200, body: thread }) });
  const store = new Store();
  store.setPersonas([{ id: "erlich", name: "Erlich", role: "host" }, { id: "dinesh", name: "Dinesh", role: "builder" }]);
  store.now = () => Date.parse("2026-12-08T14:30:00Z");
  store.setCapabilities(["suggestion.accept", "suggestion.dismiss"]);
  store.board = { projects: [{ id: "p1", name: "Portfolio" }, { id: "p2", name: "Shop" }] } as unknown as Store["board"];
  const options: ThreadPaneOptions = { composerId: "c", render: () => pane.paint(), announceHolds: false };
  const pane = createThreadPane(store, "erlich", options);
  const host = new TestElement("div", page.fake);
  host.append(pane.node as unknown as TestElement);
  await page.settle();

  const cards = host.find("div").filter((node) => node.getAttribute("data-kind") === "suggestion");
  assert.equal(cards.length, 2);
  assert.ok(cards[0]!.textContent.includes("Dinesh asks Erlich for work"));
  assert.equal(cards[0]!.find("select")[0]!.value, "p2");
  assert.ok(cards[1]!.textContent.includes("Erlich suggests a goal"));
  const startOf = (card: TestElement) => card.find("button").find((node) => node.textContent === "Start goal")!;
  assert.equal(startOf(cards[0]!).disabled, false);
  assert.equal(cards[1]!.find("select")[0]!.value, "", "nothing is picked for the owner");
  assert.equal(startOf(cards[1]!).disabled, true);
  assert.ok(cards[1]!.find("span").some((node) => node.textContent === "Choose a project to start it." && !node.hidden));
  const pick = cards[1]!.find("select")[0]!;
  pick.value = "p1";
  pick.fire("change");
  assert.equal(startOf(cards[1]!).disabled, false);
  assert.ok(cards[1]!.find("span").some((node) => node.textContent === "Choose a project to start it." && node.hidden));
  pane.close();
});

test("pressing Start goal twice while the answer is on its way sends one command and marks the button unavailable", async () => {
  const thread = { ...threadOf([]), persona_id: "erlich", role: "host", suggestions: [{ id: "s1", brief: "Redo the header", at: null, project_id: "p1" }] };
  page.reset({ "/api/v1/snapshot/thread/": () => ({ status: 200, body: thread }), "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }) });
  const store = new Store();
  store.setPersonas([{ id: "erlich", name: "Erlich", role: "host" }]);
  store.setCapabilities(["suggestion.accept", "suggestion.dismiss"]);
  store.board = { projects: [{ id: "p1", name: "Portfolio" }] } as unknown as Store["board"];
  const options: ThreadPaneOptions = { composerId: "c", render: () => pane.paint(), announceHolds: false };
  const pane = createThreadPane(store, "erlich", options);
  const host = new TestElement("div", page.fake);
  host.append(pane.node as unknown as TestElement);
  await page.settle();
  let release = () => {};
  page.gate = new Promise<void>((resolve) => (release = resolve));
  const start = () => host.byId("suggestion-start-s1")!;

  start().fire("click");
  start().fire("click");

  assert.equal(page.commands().length, 1);
  assert.equal(start().getAttribute("aria-disabled"), "true");
  release();
  await page.settle();
  pane.close();
});

const toolCall = (seq: number, tool: string, input = "{}") => ({ seq, type: "tool.requested", v: 1, at: "2026-12-08T14:00:00Z", data: { run_id: "r1", tool_use_id: `t${seq}`, tool, input, input_hash: `h${seq}`, verdict: "allow", tier: "T0" } });
const toolDone = (seq: number, useId: string, isError: boolean, output = "") => ({ seq, type: "tool.completed", v: 1, at: "2026-12-08T14:00:01Z", data: { run_id: "r1", tool_use_id: useId, is_error: isError, size: 1, preview: output } });

const callsRun = [toolCall(11, "Read", JSON.stringify({ file_path: "/repo/main.go" })), toolDone(12, "t11", false, "package main"), toolCall(13, "Bash", JSON.stringify({ command: "go test ./..." })), toolDone(14, "t13", true, "FAIL: TestX")];

async function openWithCalls(mobile?: boolean) {
  const opened = await open([item(10, "persona", "First"), item(20, "persona", "Second")], mobile);
  page.reset({ "/api/v1/snapshot/run/r1": () => ({ status: 200, body: { run: {}, events: callsRun, next_after: 14, more: false } }) });
  opened.store.barcodeFor("r1");
  await page.settle();
  opened.pane.paint();
  return opened;
}

test("the tool calls a run made between two messages show as a line of dots that opens into one row per call, with the tool, its command and its output", async () => {
  const { pane, host } = await openWithCalls();

  const lines = host.find("li").filter((node) => node.className === "calls-line");
  assert.equal(lines.length, 1);
  const line = lines[0]!;
  assert.equal(line.find("i").length, 2);
  assert.equal(line.find("button")[0]!.textContent.includes("2 tool calls, 1 failed"), true);
  const feed = host.find("ol").filter((node) => node.className === "feed")[0]!;
  const order = feed.children.map((child) => (child as TestElement).className);
  assert.deepEqual(order.slice(0, 3), ["msg assistant", "calls-line", "msg assistant"]);
  assert.equal(line.find("ol")[0]!.hidden, true);
  line.find("button")[0]!.fire("click");
  assert.equal(line.find("ol")[0]!.hidden, false);
  const rows = line.find("li").filter((row) => row.className.startsWith("calls-row"));
  assert.deepEqual(rows.map((row) => [row.find("span")[0]!.textContent, row.find("code")[0]!.textContent, row.find("span")[1]!.textContent]), [["Read", "/repo/main.go", "Done"], ["Bash", "go test ./...", "Failed"]]);
  const detail = rows[1]!.find("div")[0]!;
  assert.equal(detail.hidden, true, "a row starts closed");
  rows[1]!.find("button")[0]!.fire("click");
  assert.equal(detail.hidden, false);
  assert.deepEqual(detail.find("pre").map((pre) => pre.textContent), ["go test ./...", "FAIL: TestX"]);
  assert.deepEqual(line.find("a").map((link) => [link.textContent, link.getAttribute("href")]), [["Open the run log", "#/runs/r1"]]);
  pane.close();
});

test("an opened row colours the command like a shell line and a JSON body or output like data", async () => {
  const json = JSON.stringify({ file_path: "/repo/main.go", limit: 20 });
  const events = [toolCall(11, "Read", json), toolDone(12, "t11", false, '{"ok": true, "n": 3}'), toolCall(13, "Bash", JSON.stringify({ command: "go test -run X ./..." })), toolDone(14, "t13", false, "ok")];
  const { pane, host, store } = await open([item(10, "persona", "First"), item(20, "persona", "Second")]);
  page.reset({ "/api/v1/snapshot/run/r1": () => ({ status: 200, body: { run: {}, events, next_after: 14, more: false } }) });
  store.barcodeFor("r1");
  await page.settle();
  pane.paint();

  const line = host.find("li").filter((node) => node.className === "calls-line")[0]!;
  line.find("button")[0]!.fire("click");
  const rows = line.find("li").filter((row) => row.className.startsWith("calls-row"));
  rows[0]!.find("button")[0]!.fire("click");
  rows[1]!.find("button")[0]!.fire("click");
  const kinds = (row: TestElement, pre: string) => row.find("pre").filter((node) => node.className === pre)[0]!.find("span").map((span) => span.className);
  assert.deepEqual(kinds(rows[0]!, "calls-input"), ["cx-str", "cx-str", "cx-str", "cx-num"]);
  assert.deepEqual(kinds(rows[0]!, "calls-output"), ["cx-str", "cx-kw", "cx-str", "cx-num"]);
  assert.ok(kinds(rows[1]!, "calls-input").includes("sh-cmd"));
  assert.deepEqual(kinds(rows[1]!, "calls-output"), []);
  pane.close();
});

test("a run still going shows its calls in the chat before it has said anything", async () => {
  const { pane, host, store } = await open([item(1, "owner", "Plan this goal", { run_id: "" })], false, undefined, "r1");
  page.reset({ "/api/v1/snapshot/run/r1": () => ({ status: 200, body: { run: {}, events: callsRun, next_after: 14, more: false } }) });
  store.barcodeFor("r1");
  await page.settle();
  pane.paint();

  const feed = host.find("ol").filter((node) => node.className === "feed")[0]!;
  const order = feed.children.map((child) => (child as TestElement).className);
  assert.deepEqual(order.slice(0, 2), ["msg owner", "calls-line"]);
  assert.equal(host.find("li").filter((node) => node.className === "calls-line")[0]!.find("i").length, 2);
  pane.close();
});

test("a run that was interrupted or ended a turn in error says so as a quiet line between the messages", async () => {
  const events = [toolCall(11, "Bash", JSON.stringify({ command: "ls" })), toolDone(12, "t11", false), { seq: 15, type: "run.interrupted", v: 1, at: "2026-12-08T14:00:05Z", data: { run_id: "r1", reason: "shutdown" } }];
  const { pane, host, store } = await open([item(10, "persona", "First"), item(20, "persona", "Second")]);
  page.reset({ "/api/v1/snapshot/run/r1": () => ({ status: 200, body: { run: {}, events, next_after: 15, more: false } }) });
  store.barcodeFor("r1");
  await page.settle();
  pane.paint();

  const feed = host.find("ol").filter((node) => node.className === "feed")[0]!;
  const order = feed.children.map((child) => (child as TestElement).className);
  assert.deepEqual(order.slice(0, 4), ["msg assistant", "calls-line", "calls-note step is-problem", "msg assistant"]);
  assert.match((feed.children[2] as TestElement).textContent, /^Run interrupted: /);
  pane.close();
});

test("with mobile on the rows stay labels with no command and no output", async () => {
  const { pane, host } = await openWithCalls(true);

  const line = host.find("li").filter((node) => node.className === "calls-line")[0]!;
  line.find("button")[0]!.fire("click");
  const rows = line.find("li").filter((row) => row.className === "calls-row");
  assert.deepEqual(rows.map((row) => row.find("span").map((span) => span.textContent).join("|")), ["Reading main.go|Done", "Running tests|Failed"]);
  assert.equal(line.find("code").length, 0);
  assert.equal(line.find("pre").length, 0);
  assert.equal(line.find("a").length, 0);
  pane.close();
});

test("a picture in a reply opens full size, and the arrows go through the pictures of that reply", async () => {
  const text = "![First](shots/a.png)\n\n![Second](shots/b.png)";
  const { pane, host } = await open([item(1, "persona", text)]);

  const buttons = host.find("button").filter((node) => node.className === "md-image-open");
  assert.equal(buttons.length, 2);
  assert.equal(buttons[0]!.getAttribute("aria-label"), "Open First full size");
  const lightboxes = () => page.fake.body.find("dialog").filter((node) => node.className === "lightbox");
  buttons[1]!.fire("click");
  assert.equal(lightboxes().length, 1);
  assert.ok(lightboxes()[0]!.textContent.includes("Second (2 of 2)"));
  assert.ok(lightboxes()[0]!.find("a").some((link) => link.className === "link-button lightbox-save"));
  pane.close();
});

const feedOf = (host: TestElement) => host.find("ol").filter((node) => node.className === "feed")[0]!;

test("a day divider opens the first day and every later change of day, naming Yesterday and Today, and none is drawn inside one day", async () => {
  const now = Date.parse("2026-12-08T14:30:00Z");
  const day = 86_400_000;
  const at = (back: number) => new Date(now - back).toISOString();
  const { pane, host } = await open([
    item(1, "owner", "Three days ago", { at: at(3 * day) }),
    item(2, "persona", "Same day, later", { at: at(3 * day - 60_000) }),
    item(3, "owner", "Yesterday", { at: at(day) }),
    item(4, "persona", "Now", { at: at(60_000) }),
    item(5, "owner", "Right after", { at: at(30_000) }),
  ]);

  const rows = feedOf(host).children as TestElement[];
  assert.deepEqual(rows.slice(0, 8).map((row) => row.className), ["day-divider", "msg owner", "msg assistant", "day-divider", "msg owner", "day-divider", "msg assistant", "msg owner"]);
  assert.equal(rows[0]!.tag, "li");
  const labels = [rows[0]!, rows[3]!, rows[5]!].map((row) => row.textContent);
  assert.equal(labels[1], "Yesterday");
  assert.equal(labels[2], "Today");
  assert.notEqual(labels[0], "Today");
  assert.equal(new Set(labels).size, 3);
  pane.close();
});

test("a message time shows hours and minutes only and carries the full date and time on hover", async () => {
  const stamp = "2026-12-08T14:29:45Z";
  const { pane, host } = await open([item(1, "persona", "Hello", { at: stamp }), item(2, "owner", "Hi", { at: stamp })]);

  const times = host.find("time").filter((node) => node.getAttribute("title") !== null);
  assert.equal(times.length, 2);
  for (const time of times) {
    assert.match(time.textContent, /^\d{2}:\d{2}(\s?[AP]M)?$/i, "no seconds");
    assert.ok((time.getAttribute("title") ?? "").includes("2026"), "the title is the full date");
  }
  pane.close();
});

test("a message with no time draws no divider and does not move the day on", async () => {
  const { pane, host } = await open([item(1, "persona", "Dated", { at: "2026-12-08T14:20:00Z" }), item(2, "owner", "Undated"), item(3, "persona", "Same day", { at: "2026-12-08T14:25:00Z" })]);

  const rows = feedOf(host).children as TestElement[];
  assert.deepEqual(rows.slice(0, 4).map((row) => row.className), ["day-divider", "msg assistant", "msg owner", "msg assistant"]);
  pane.close();
});

test("every message starts its head line with a face: yours and the persona's are different pictures, and yours has the owner class for the tint and the right-hand side", async () => {
  const { host } = await open([item(1, "owner", "Hello"), item(2, "persona", "Hi there")]);

  const rows = (feedOf(host).children as TestElement[]).filter((row) => row.className === "msg owner" || row.className === "msg assistant");
  assert.equal(rows.length, 2);
  const heads = rows.map((row) => (row.children as TestElement[])[0]!);
  for (const head of heads) {
    assert.equal(head.className, "who");
    assert.equal((head.children as TestElement[])[0]!.className.startsWith("bust"), true);
  }
});

test("the send button is an arrow, and an hourglass named Queue while the message would only wait", async () => {
  const idle = await open([item(1, "persona", "hi")]);
  const idleButton = idle.host.find("button").find((node) => node.className === "primary send-button")!;
  assert.equal(idleButton.getAttribute("aria-label"), "Send");
  idle.pane.close();
  const busy = await open([item(1, "persona", "hi")], undefined, undefined, "r1");
  const busyButton = busy.host.find("button").find((node) => node.className === "primary send-button")!;
  assert.equal(busyButton.getAttribute("aria-label"), "Queue");
  assert.equal(busyButton.getAttribute("title"), "Queue");
  busy.pane.close();
});

const watched = { id: "sch1", name: "Error watch", every: 15, action: "tell", instructions: "Look.", on: true, made_by: "host", state: "waiting", failure: "", next_at: null, last_check_at: null, last_run_at: null, last_goal: "", readings: null };
const scheduleItem = item(1, "schedule", "", { run_id: "", schedule: { id: "sch1", name: "Error watch", change: "made", current: watched } });

async function withOlderCard() {
  const opened = await open([scheduleItem]);
  opened.store.capabilities = ["schedule.switch"];
  page.answers["/api/v1/snapshot/thread/"] = () => ({ status: 200, body: { ...threadOf([item(40, "persona", "Later.")]), from_seq: 30 } });
  await opened.pane.load();
  const toggle = () => opened.host.find("button").find((node) => node.id === "schedule-switch-sch1")!;
  return { ...opened, toggle };
}

test("turning off a schedule from a card older than the newest page shows the new state", async () => {
  const { pane, toggle } = await withOlderCard();
  page.answers["/api/v1/commands"] = () => ({ status: 200, body: { accepted: true, result: { ...watched, on: false, state: "off" } } });
  toggle().click();
  await page.settle();
  assert.equal(toggle().textContent, "Turn on");
  pane.close();
});

test("an older schedule card follows the schedule on the next read of the thread", async () => {
  const { pane, toggle, host } = await withOlderCard();
  const listed = (schedules: unknown[]) => () => ({ status: 200, body: { as_of_seq: 2, signals_folder: "/s", schedules } });
  page.answers["/api/v1/snapshot/schedules"] = listed([{ ...watched, on: false, state: "off" }]);
  await pane.load();
  assert.equal(toggle().textContent, "Turn on");
  page.answers["/api/v1/snapshot/schedules"] = listed([]);
  await pane.load();
  assert.equal(toggle(), undefined);
  assert.ok(host.textContent.includes("Schedule removed"));
  pane.close();
});

test("turning off a schedule that is gone says so on its card", async () => {
  const { pane, toggle, host } = await withOlderCard();
  page.answers["/api/v1/commands"] = () => ({ status: 404, body: { error: { code: "not_found", message: "not found: schedule sch1" } } });
  toggle().click();
  await page.settle();
  assert.ok(host.textContent.includes("Schedule removed"));
  assert.ok(!host.textContent.includes("not found"));
  pane.close();
});

test("a schedule's message says its name and not You, and what it read stays open through a repaint", async () => {
  const notice = item(3, "schedule_notice", "Look at the log.", { notice: { name: "Error watch", read: "count: 7, holds" } });
  const { host, pane } = await open([notice, item(4, "schedule_notice", "Summarise the week.", { notice: { name: "Friday" } })]);
  const rows = () => host.find("li").filter((node) => node.className.includes("is-schedule"));
  const who = rows()[0]!.find("p").find((node) => node.className === "who")!;
  assert.ok(who.textContent.startsWith("Scheduled: Error watch"));
  assert.ok(!rows()[0]!.textContent.includes("You"));
  assert.equal(rows()[1]!.find("details").length, 0);
  const details = () => rows()[0]!.find("details")[0]!;
  assert.ok(!details().open);
  const before = rows()[0];
  details().setAttribute("open", "");
  page.answers["/api/v1/snapshot/thread/"] = () => ({ status: 200, body: threadOf([notice, item(5, "persona", "Done.")]) });
  await pane.load();
  assert.ok(host.textContent.includes("Done."));
  assert.equal(rows()[0], before);
  assert.ok(details().open);
  pane.close();
});

test("a search hit on a schedule's message opens what it read", async () => {
  const { host, pane } = await open([item(3, "schedule_notice", "Look at the log.", { notice: { name: "Error watch", read: "count: 7, holds" } })], undefined, undefined, "", 3);
  const [details] = host.find("details");
  assert.ok(details!.open);
  assert.equal(details!.find("pre")[0]!.getAttribute("tabindex"), "0");
  pane.close();
});
