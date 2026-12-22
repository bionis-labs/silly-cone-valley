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
import { needyStore, noon, snoozableKeys, snoozedEvent, wokenEvent } from "../testing/snoozekit.ts";
import { installPopovers, TestElement } from "../testing/testdom.ts";
import { createMobileInbox } from "./mobileinbox.ts";

const page = installPage();
installPopovers();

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

const phoneStops: (() => void)[] = [];
afterEach(() => {
  for (const stop of phoneStops.splice(0)) stop();
});

function openNeedy() {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { key: "x", until: new Date(noon + 3_600_000).toISOString() } } }) });
  const store = needyStore(parseAskList({ ...asksWire, past_deadline: [] }) as AskList);
  const screen = createMobileInbox(store);
  screen.render();
  const unsubscribe = store.subscribe(screen.render);
  phoneStops.push(() => (unsubscribe(), screen.stop(), store.stopSnoozeTimer()));
  const root = node(screen);
  return { store, screen, root, fold: root.find("details")[0] };
}

const snoozeTriggers = (root: TestElement) => root.find("button").filter((candidate) => candidate.className === "snooze-button");

async function keysOffered(root: TestElement): Promise<string[]> {
  const keys: string[] = [];
  for (const trigger of snoozeTriggers(root)) {
    page.calls = [];
    trigger.fire("click");
    trigger.parent!.find("button")[1].fire("click");
    await page.settle();
    keys.push(String((JSON.parse(page.commands()[0].body) as { payload: { key: string } }).payload.key));
  }
  return keys.sort();
}

test("every card the engine can snooze carries a Snooze button on the phone, and no other row or banner does", async () => {
  const { store, root } = openNeedy();

  assert.deepEqual(await keysOffered(root), snoozableKeys(store).sort());
});

test("a snoozed need leaves the phone's lists and sits in the Snoozed fold after the last card", () => {
  const { store, root, fold } = openNeedy();
  const keys = snoozableKeys(store);
  assert.equal(fold.hidden, true);

  for (const [at, key] of keys.entries()) store.ingest(snoozedEvent(key, at + 2));

  assert.equal(fold.hidden, false);
  assert.equal(fold.find("summary")[0].textContent, `Snoozed (${keys.length})`);
  assert.deepEqual(fold.find("li").map((row) => row.getAttribute("data-need")).sort(), [...keys].sort());
  const names = fold.find("li").map((row) => row.find("button")[0].getAttribute("aria-label"));
  assert.equal(new Set(names).size, names.length, "no two Wake now buttons share a name");
  assert.deepEqual(snoozeTriggers(root).map((trigger) => trigger.getAttribute("aria-label")), []);
  assert.equal(root.find("article").length, 0);
  const shown = root.children.filter((child): child is TestElement => child instanceof TestElement);
  assert.equal(shown.at(-1), fold, "the fold is the last thing on the screen");
});

test("a snoozed goal row links to its phone screen, and Wake now sends need.wake with the row's key", async () => {
  const { store, fold } = openNeedy();
  store.ingest(snoozedEvent("goal:g3:plan"));
  page.calls = [];
  const row = fold.find("li").find((candidate) => candidate.getAttribute("data-need") === "goal:g3:plan")!;

  assert.equal(row.find("a")[0].getAttribute("href"), "#/goal/g3");
  row.find("button")[0].fire("click");
  await page.settle();

  assert.deepEqual(page.commands().map((call) => JSON.parse(call.body)), [{ type: "need.wake", payload: { key: "goal:g3:plan" } }]);
});

test("snoozing the only request leaves the empty screen and the fold that holds it", () => {
  const { store, screen, stop } = open({ asks: false, confirmations: false, hires: false });
  const root = node(screen);
  const fold = root.find("details")[0];
  assert.equal(fold.hidden, true);

  store.ingest(snoozedEvent("approval:a1"));

  assert.equal(root.find("article").length, 0);
  assert.equal(emptyOf(root).hidden, false);
  assert.equal(fold.hidden, false);
  assert.equal(fold.find("summary")[0].textContent, "Snoozed (1)");
  store.stopSnoozeTimer();
  stop();
});

test("a draw that changes nothing keeps an open menu on the phone's rows open", () => {
  const { screen, root } = openNeedy();
  const trigger = snoozeTriggers(root).find((candidate) => candidate.parent!.parent!.parent!.find("a").some((link) => link.getAttribute("href") === "#/goal/g3"))!;
  trigger.fire("click");

  screen.render();

  assert.equal(trigger.isConnected, true);
  assert.equal(trigger.getAttribute("aria-expanded"), "true");
});

test("snoozing a goal's push takes its push confirmation card with it on the phone, and waking brings it back", () => {
  const { root, store } = openNeedy();
  const cards = () => root.find("section").filter((part) => part.getAttribute("data-confirmation") !== null).map((part) => part.getAttribute("data-confirmation")).sort();
  assert.deepEqual(cards(), ["c1", "c2"]);

  store.ingest(snoozedEvent("goal:g1:ship"));
  assert.deepEqual(cards(), ["c1"]);

  store.ingest(wokenEvent("goal:g1:ship"));
  assert.deepEqual(cards(), ["c1", "c2"]);
});

const phoneRedrawCases: [string, string, (store: Store) => void][] = [
  ["goals", "snooze-goals-goal:g1:ship-button", (store) => (store.goals = store.goals!.map((goal) => (goal.id === "g1" ? { ...goal, brief: "Brief g1 reworded" } : goal)))],
  ["tasks", "snooze-tasks-task:t1-button", (store) => (store.board = { ...store.board!, tasks: store.board!.tasks.map((item) => (item.id === "t1" ? { ...item, title: "Add a better limiter" } : item)) })],
  ["war rooms", "snooze-rooms-room:rm1-button", (store) => (store.rooms = store.rooms!.map((item) => (item.id === "rm1" ? { ...item, topic: "Who owns the cache now" } : item)))],
  ["people to hire", "snooze-hire-hire:builder-button", (store) => (store.board = { ...store.board!, hires: store.board!.hires.map((item) => ({ ...item, reason: "2 tasks are waiting for a builder." })) })],
];

for (const [list, id, change] of phoneRedrawCases)
  test(`focus on a Snooze button in the phone's ${list} list stays on it when the list is drawn again`, () => {
    const { root, store } = openNeedy();
    const before = snoozeTriggers(root).find((button) => button.id === id)!;
    before.focus();

    change(store);
    store.setConnection(store.connection);

    const after = snoozeTriggers(root).find((button) => button.id === id)!;
    assert.notEqual(after, before, "the list was drawn again");
    assert.equal(page.fake.activeElement, after);
  });

test("every phone Snooze button has an id of its own", () => {
  const { root } = openNeedy();
  const ids = snoozeTriggers(root).map((button) => button.id);

  assert.equal(new Set(ids).size, ids.length);
});

test("a paused lane and a blocked runtime show on the phone with no Snooze button on them", () => {
  page.reset({});
  const store = new Store();
  store.now = () => noon;
  store.setPersonas([{ id: "dinesh", name: "Dinesh", role: "builder", runtime: "claude" }] as never);
  const lane = { paused: true, reason: "usage_limit" as const, resumes_at: null, detail: "" };
  const missing = { state: "missing" as const, blocked: true, found: "", minimum: "2.1.332", tested: "2.1.332", path: "", printed: "" };
  store.load(deskOf([], lane, missing), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const screen = createMobileInbox(store);
  screen.render();
  phoneStops.push(() => screen.stop());
  const root = node(screen);

  assert.equal(store.attentionCount > 0, true, "the hold and the runtime wait for the owner");
  assert.equal(elsewhereOf(root).hidden, false, "the phone names them in its line about the rest");
  assert.equal(snoozeTriggers(root).length, 0);
});

for (const [list, id, change] of phoneRedrawCases.slice(0, 3))
  test(`an open Snooze menu in the phone's ${list} list, drawn again, leaves focus on that row's Snooze button`, () => {
    const { root, store } = openNeedy();
    snoozeTriggers(root).find((button) => button.id === id)!.fire("click");
    assert.equal((page.fake.activeElement as TestElement).getAttribute("role"), "menuitem");

    change(store);
    store.setConnection(store.connection);

    const focused = page.fake.activeElement as TestElement;
    assert.equal(focused.id, id);
    assert.equal(focused.className, "snooze-button");
    assert.equal(root.contains(focused), true);
  });

const suggesting = { id: "erlich", name: "Erlich", role: "host", suggestions: [{ id: "s1", brief: "Add a logo", at: null, project_id: "p" }] };
const note = { id: "n1", persona_id: "gilfoyle", run_id: "", title: "Review habit", text: "Ask for a failing test first.", state: "pending" as const, proposed_at: "2026-12-03T10:00:00Z", decided_at: null, record_id: "", reason: "" };
const shownHeadings = (root: TestElement) => root.find("h2").filter((heading) => !heading.hidden).map((heading) => heading.textContent);

function openBare() {
  const opened = open({ cards: false, asks: false, confirmations: false, hires: false });
  opened.store.setCapabilities(["suggestion.accept", "suggestion.dismiss", "memory.accept", "memory.reject"]);
  return opened;
}

test("suggested goals and notes are sections with working buttons, and neither counts as something to find elsewhere", async () => {
  const { store, screen, stop } = openBare();
  const root = node(screen);
  store.proposals = [note];
  store.upsertPersona(suggesting);

  assert.deepEqual(shownHeadings(root), ["Suggested goals (1)", "Notes to accept (1)"]);
  assert.equal(elsewhereOf(root).hidden, true);
  assert.equal(emptyOf(root).hidden, true);
  assert.equal(root.find("div").filter((part) => part.className === "actions snooze-row").length, 2);

  button(root, "Start goal").fire("click");
  button(root, "Accept").fire("click");
  await page.settle();

  assert.deepEqual(sent().map((call) => call.type), ["suggestion.accept", "memory.accept"]);
  stop();
});

test("a note alone is not an empty Inbox, and its persona link leads nowhere on the phone", () => {
  const { store, screen, stop } = openBare();
  const root = node(screen);

  store.proposals = [note];
  store.upsertPersona({ id: "gilfoyle", name: "Gilfoyle", role: "reviewer" });

  assert.equal(emptyOf(root).hidden, true);
  assert.equal(root.find("a").length, 0);
  assert.ok(root.textContent.includes("Gilfoyle proposed this"));
  stop();
});

test("a snoozed suggestion and note leave the phone's lists for the fold", () => {
  const { store, screen, stop } = openBare();
  const root = node(screen);
  store.proposals = [note];
  store.upsertPersona(suggesting);

  store.ingest(snoozedEvent("suggestion:s1"));
  store.ingest(snoozedEvent("note:n1", 3));

  assert.deepEqual(shownHeadings(root), []);
  assert.deepEqual(root.find("details")[0]!.find("li").map((row) => row.find("span")[0]!.textContent).sort(), ["Add a logo", "Review habit"]);
  store.stopSnoozeTimer();
  stop();
});
