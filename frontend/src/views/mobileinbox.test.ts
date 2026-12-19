import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, test } from "node:test";

import type { Board, Hirable, HireNeed } from "../api.ts";
import { parseAskList, type AskList } from "../askmodel.ts";
import { parseConfirmationList } from "../confirmmodel.ts";
import { Store } from "../store.ts";
import { confirmationWire, longRequest } from "../testing/confirmkit.ts";
import { approval, boardOf, deskOf, run, task } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createMobileInbox } from "./mobileinbox.ts";

const page = installPage();

type Wire = { as_of_seq: number; open: { id: string }[]; past_deadline: unknown[]; recent: unknown[] };
const asksWire = JSON.parse(readFileSync(new URL("../testdata/asks_wire.json", import.meta.url), "utf8")) as Wire;

const hirable: Hirable[] = [{ id: "bighead", name: "Big Head", role: "builder", dismissed: false }];
const builderNeed: HireNeed = { role: "builder", reason: "1 task is waiting for a builder.", tasks: [{ id: "t1", title: "Add a limiter" }], candidates: ["bighead"] };

type Watcher = { callback: (entries: { isIntersecting: boolean; intersectionRatio: number }[]) => void };
const watchers: Watcher[] = [];

function stubObserver() {
  watchers.length = 0;
  (globalThis as { IntersectionObserver?: unknown }).IntersectionObserver = class {
    constructor(callback: Watcher["callback"]) {
      watchers.push({ callback });
    }
    observe() {}
    disconnect() {}
  };
}

afterEach(() => {
  delete (globalThis as { IntersectionObserver?: unknown }).IntersectionObserver;
});

type Answer = () => { status: number; body: unknown };

type Setup = { tasks?: ReturnType<typeof task>[]; cards?: boolean; asks?: boolean; confirmations?: boolean; hires?: boolean; commands?: Answer; input?: string };

function open(options: Setup = {}) {
  page.reset({
    "/api/v1/commands": options.commands ?? (() => ({ status: 200, body: { accepted: true, result: { id: "bighead", name: "Big Head", role: "builder" } } })),
    "/api/v1/snapshot/confirmations": () => ({ status: 200, body: { as_of_seq: 1, open: [], recent: [] } }),
    "/api/v1/snapshot/asks": () => ({ status: 200, body: { ...asksWire, open: [] } }),
    "/api/v1/snapshot/board": () => ({ status: 200, body: { ...boardOf([]), as_of_seq: 9, hires: [] } }),
  });
  const store = new Store();
  store.now = () => Date.parse("2026-12-08T14:30:00Z");
  store.setPersonas([
    { id: "erlich", name: "Erlich", role: "host" },
    { id: "dinesh", name: "Dinesh", role: "builder" },
    { id: "gilfoyle", name: "Gilfoyle", role: "reviewer" },
    { id: "laurie", name: "Laurie", role: "researcher" },
    { id: "jared", name: "Jared", role: "pm" },
  ]);
  store.setCapabilities(["approval.decide", "ask.answer", "ask.dismiss", "persona.hire"]);
  store.setHirable(hirable);
  const runs = options.cards === false ? [] : [run("r1", "dinesh", { approvals: [approval("a1", options.input === undefined ? {} : { input: options.input })] })];
  const board: Board = { ...boardOf(options.tasks ?? []), hires: options.hires === false ? [] : [builderNeed] };
  store.load(deskOf(runs), null, { board, usage: {} as never, goals: [] });
  store.asks = parseAskList(options.asks === false ? { ...asksWire, open: [], past_deadline: [] } : asksWire) as AskList;
  store.confirmations = parseConfirmationList({ as_of_seq: 3, open: options.confirmations === false ? [] : [confirmationWire({ id: "c1", command: "goal.ship", text: "Push the goal \"Add a cache\"." })], recent: [] });
  const screen = createMobileInbox(store);
  screen.render();
  const stop = store.subscribe(screen.render);
  return { store, screen, stop: () => (stop(), screen.stop()) };
}

const node = (screen: { node: HTMLElement }) => screen.node as unknown as TestElement;
const button = (root: TestElement, text: string) => root.find("button").find((candidate) => candidate.textContent === text) as TestElement & { disabled: boolean };
const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, unknown> });

test("the screen has one top heading and lists confirmations, requests, questions and plans, then people to hire, in the Inbox's order", () => {
  const { screen, stop } = open();
  const root = node(screen);

  assert.equal(root.tag, "section");
  assert.equal(root.className.includes("mobile-screen"), true);
  assert.equal(root.find("h1").length, 1);
  assert.equal(root.find("h1")[0]!.textContent, "Inbox");
  assert.equal(root.getAttribute("aria-labelledby"), root.find("h1")[0]!.id);
  assert.deepEqual(root.find("h2").filter((heading) => !heading.hidden).map((heading) => heading.textContent.replace(/\s*\(\d+\)$/, "")), ["Confirm before it runs", "Requests from Claude Code", "Questions and plans", "People to hire"]);

  const text = root.textContent;
  const at = (needle: string) => text.indexOf(needle);
  assert.ok(at("Push the goal") >= 0 && at("Push the goal") < at("echo a1"));
  assert.ok(at("echo a1") < at("Which database should the cache layer use?"));
  assert.ok(at("Which database should the cache layer use?") < at("Cache layer review plan"));
  assert.ok(at("Cache layer review plan") < at("Needed: builder"));
  assert.equal(root.find("div").find((div) => div.className.includes("empty-state"))!.hidden, true);
  stop();
});

test("with nothing waiting it says so plainly", () => {
  const { screen, stop } = open({ cards: false, asks: false, confirmations: false, hires: false });
  const root = node(screen);

  const empty = root.find("div").find((div) => div.className.includes("empty-state"))!;
  assert.equal(empty.hidden, false);
  assert.equal(empty.find("p")[0]!.textContent, "Nothing needs you.");
  assert.deepEqual(root.find("h2").filter((heading) => !heading.hidden), []);
  stop();
});

test("a request that is decided goes, and the empty state comes back when the last thing is gone", () => {
  const { store, screen, stop } = open({ asks: false, confirmations: false, hires: false });
  const root = node(screen);
  assert.equal(root.find("article").length, 1);

  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  assert.equal(root.find("article").length, 0);
  assert.equal(root.find("div").find((div) => div.className.includes("empty-state"))!.hidden, false);
  stop();
});

test("deciding a request sends the Inbox's own command", async () => {
  const { screen, stop } = open({ asks: false, confirmations: false, hires: false });

  button(node(screen), "Allow once").fire("click");
  await page.settle();

  assert.deepEqual(sent().at(-1), { type: "approval.decide", payload: { approval_id: "a1", decision: "allow", note: "" } });
  stop();
});

test("answering a question sends the Inbox's own command", async () => {
  const { screen, stop } = open({ cards: false, confirmations: false, hires: false });
  const root = node(screen);
  const question = root.find("section").find((candidate) => candidate.getAttribute("data-ask") === "ask-db")!;

  button(question, "Send answers").fire("click");
  await page.settle();

  const last = sent().at(-1)!;
  assert.equal(last.type, "ask.answer");
  assert.equal(last.payload.ask_id, "ask-db");
  stop();
});

test("a plan shows as text, and any link in it goes to a phone screen", () => {
  const { screen, stop } = open({ cards: false, confirmations: false, hires: false });
  const root = node(screen);
  const plan = root.find("section").find((candidate) => candidate.getAttribute("data-ask") === "ask-plan")!;

  assert.ok(plan.textContent.includes("Cache layer review plan"));
  assert.deepEqual(plan.find("a").filter((link) => !(link.getAttribute("href") ?? "").startsWith("#/task/")), []);
  assert.equal(plan.find("iframe").length, 0);
  stop();
});

test("every link on the screen leads to a phone screen, and the words stay", () => {
  const { screen, stop } = open();
  const root = node(screen);

  assert.deepEqual(root.find("a").map((link) => link.getAttribute("href")), ["#/task/task-cache", "#/task/task-research", "#/task/task-cache", "#/task/t1"]);
  assert.ok(root.textContent.includes("Add a limiter"));
  stop();
});

test("hiring from the screen sends the Inbox's own command", async () => {
  const { screen, stop } = open({ cards: false, asks: false, confirmations: false });

  button(node(screen), "Hire Big Head").fire("click");
  await page.settle();

  assert.equal(sent().at(-1)!.type, "persona.hire");
  stop();
});

test("a push card's Allow opens the same confirmation dialog, and Allow waits for the end of the request", async () => {
  stubObserver();
  const { screen, stop } = open({
    asks: false,
    confirmations: false,
    hires: false,
    input: JSON.stringify({ command: "git push origin main" }),
    commands: () => ({ status: 202, body: { accepted: false, code: "confirmation_required", confirmation: confirmationWire({ command: "approval.decide", text: longRequest(95), persona_id: "dinesh", approval_id: "a1" }) } }),
  });

  button(node(screen), "Allow once").fire("click");
  await page.settle();

  const dialog = page.body.find("dialog")[0]!;
  assert.equal(dialog.open, true);
  assert.equal(dialog.find("h2")[0]!.textContent, "Confirm before it runs");
  assert.equal(button(dialog, "Allow").disabled, true);
  assert.equal(button(dialog, "Deny").disabled, false);
  watchers[0]!.callback([{ isIntersecting: true, intersectionRatio: 1 }]);
  assert.equal(button(dialog, "Allow").disabled, false);
  stop();
});

test("the expiry words of a request are refreshed by the screen's own timer", async () => {
  const { screen, stop } = open({ asks: false, confirmations: false, hires: false });
  const expiry = node(screen).find("span").find((span) => span.getAttribute("data-expires") !== null)!;
  expiry.textContent = "stale";

  await page.refresh();

  assert.equal(expiry.textContent, "Expired");
  stop();
});

const emptyOf = (root: TestElement) => root.find("div").find((div) => div.className.includes("empty-state"))!;
const elsewhereOf = (root: TestElement) => root.find("p").find((p) => p.className === "mobile-elsewhere")!;
const waitingTask = task("t1", { state: "verified", attention: "approve" });

const rowsOf = (root: TestElement) => root.find("a").filter((link) => link.getAttribute("href")?.startsWith("#/task/") === true);

test("a task that needs the owner is listed as a row with its project and leaves nothing elsewhere", () => {
  const { screen, store, stop } = open({ cards: false, asks: false, confirmations: false, hires: false, tasks: [waitingTask] });
  const root = node(screen);

  assert.equal(store.attentionCount, 1);
  assert.equal(emptyOf(root).hidden, true);
  assert.equal(elsewhereOf(root).hidden, true);
  assert.equal(rowsOf(root).length, 1);
  stop();
});

test("a card and a task: the card shows and so does the task row", () => {
  const { screen, stop } = open({ asks: false, confirmations: false, hires: false, tasks: [waitingTask] });
  const root = node(screen);

  assert.equal(root.find("article").length, 1);
  assert.equal(rowsOf(root).length, 1);
  assert.equal(elsewhereOf(root).hidden, true);
  stop();
});

test("two tasks are two rows", () => {
  const { screen, stop } = open({ cards: false, asks: false, confirmations: false, hires: false, tasks: [waitingTask, task("t2", { state: "verified", attention: "approve" })] });

  assert.equal(rowsOf(node(screen)).length, 2);
  stop();
});

test("a card that has an open confirmation is listed twice and leaves nothing elsewhere", () => {
  const { screen, store, stop } = open({
    asks: false,
    hires: false,
    confirmations: false,
  });
  store.confirmations = parseConfirmationList({ as_of_seq: 4, open: [confirmationWire({ id: "c9", command: "approval.decide", text: "Dinesh asks to push.", persona_id: "dinesh", approval_id: "a1" })], recent: [] });
  screen.render();
  const root = node(screen);

  assert.equal(root.find("article").length, 1);
  assert.equal(elsewhereOf(root).hidden, true);
  assert.equal(emptyOf(root).hidden, true);
  stop();
});

test("with everything listed on the screen there is no line about the rest, and the tab count is the store's own", () => {
  const { screen, store, stop } = open();

  assert.equal(elsewhereOf(node(screen)).hidden, true);
  assert.ok(store.attentionCount > 0);
  stop();
});
