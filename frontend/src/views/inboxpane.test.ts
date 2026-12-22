import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, test } from "node:test";

import { parseAskList, type AskList } from "../askmodel.ts";
import { Store } from "../store.ts";
import { approval, boardOf, deskOf, room, run, task, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { needyStore, noon, snoozableKeys, snoozedEvent, wokenEvent } from "../testing/snoozekit.ts";
import { installPopovers, TestElement } from "../testing/testdom.ts";
import { mountInbox } from "./inbox.ts";

const page = installPage();
installPopovers();

const asksWire = JSON.parse(readFileSync(new URL("../testdata/asks_wire.json", import.meta.url), "utf8")) as object;

function open() {
  page.reset({});
  const store = new Store();
  store.setPersonas(team("dinesh\tDinesh\tbuilder\ngilfoyle\tGilfoyle\treviewer"));
  store.load(deskOf([run("r1", "dinesh", { approvals: [approval("a1")] }), run("r2", "gilfoyle", { approvals: [approval("a2")] })]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const host = new TestElement("section", page.fake);
  const stop = mountInbox(host as unknown as HTMLElement, store);
  return { host, stop, store };
}

const pane = (host: TestElement) => host.find("div").find((node) => node.className === "detail")!;

test("the detail pane is a labelled region that shows the selected request, and a pick moves it", () => {
  const { host, stop } = open();

  assert.equal(pane(host).getAttribute("role"), "region");
  assert.equal(pane(host).getAttribute("aria-label"), "The selected request");
  assert.equal(pane(host).find("article")[0].getAttribute("data-approval"), "a1");

  host.byId("pick-a2")!.fire("click");
  assert.equal(pane(host).find("article")[0].getAttribute("data-approval"), "a2");
  assert.equal(host.byId("pick-a2")!.getAttribute("aria-pressed"), "true");
  assert.equal(host.byId("pick-a1")!.getAttribute("aria-pressed"), "false");
  stop();
});

test("a store update that changes nothing about the requests keeps the selection and the pane's card", () => {
  const { host, stop, store } = open();
  host.byId("pick-a2")!.fire("click");
  const card = pane(host).find("article")[0];

  store.setCapabilities(["task.create"]);

  assert.equal(host.byId("pick-a2")!.getAttribute("aria-pressed"), "true");
  assert.equal(pane(host).find("article")[0], card, "the same card, so what was typed in it stays");
  stop();
});

const snoozeTriggers = (root: TestElement) => root.find("button").filter((button) => button.className === "snooze-button");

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

const stops: (() => void)[] = [];
afterEach(() => {
  for (const stop of stops.splice(0)) stop();
});

function openNeedy() {
  page.reset({
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { key: "x", until: new Date(noon + 3_600_000).toISOString() } } }),
  });
  const store = needyStore(parseAskList({ ...asksWire, past_deadline: [] }) as AskList);
  const host = new TestElement("section", page.fake);
  const stopInbox = mountInbox(host as unknown as HTMLElement, store);
  stops.push(() => (stopInbox(), store.stopSnoozeTimer()));
  const fold = host.find("details")[0];
  return { host, store, fold };
}

test("every card the engine can snooze carries a Snooze button, and no other card, banner or amendment does", async () => {
  const { host, store } = openNeedy();

  assert.deepEqual(await keysOffered(host), snoozableKeys(store).sort());
});

test("a snoozed need leaves its list and sits in the Snoozed fold, the last of the Inbox sections", () => {
  const { host, store, fold } = openNeedy();
  const keys = snoozableKeys(store);
  assert.equal(fold.hidden, true);
  const waitingBefore = store.attentionCount;

  for (const [at, key] of keys.entries()) store.ingest(snoozedEvent(key, at + 2));

  assert.equal(store.attentionCount < waitingBefore, true);
  assert.equal(fold.hidden, false);
  assert.equal(fold.find("summary")[0].textContent, `Snoozed (${keys.length})`);
  assert.deepEqual(fold.find("li").map((row) => row.getAttribute("data-need")).sort(), [...keys].sort());
  assert.deepEqual(snoozeTriggers(host).map((trigger) => trigger.getAttribute("aria-label")), []);
  assert.equal(host.find("article").length, 0, "the request card is gone");
  const shown = host.children.filter((child): child is TestElement => child instanceof TestElement && !child.hidden);
  const figures = shown.findLast((child) => child.tag === "dl");
  assert.ok(figures);
  assert.ok(shown.indexOf(fold) > shown.indexOf(figures), "after the last section");
  const names = fold.find("li").map((row) => row.find("button")[0].getAttribute("aria-label"));
  assert.equal(new Set(names).size, names.length, "no two Wake now buttons share a name");
});

test("each snoozed need is gone from its own list, one kind at a time", () => {
  const { host, store } = openNeedy();
  const rowsWith = (text: string, className: string) => host.find("li").filter((row) => row.className.includes(className) && row.textContent.includes(text)).length;
  const cases: [string, string, string][] = [
    ["goal:g1:ship", "Approve the push.", "row-snoozable"],
    ["task:t1", "Add a limiter", "row-snoozable"],
    ["room:rm1", "Who owns the cache", "row-snoozable"],
    ["hire:builder", "1 task is waiting for a builder.", "hire-need"],
  ];
  for (const [at, [key, text, className]] of cases.entries()) {
    assert.equal(rowsWith(text, className), 1, `${key} is listed first`);
    store.ingest(snoozedEvent(key, at + 2));
    assert.equal(rowsWith(text, className), 0, `${key} is gone from its list`);
  }
});

test("Wake now in the fold sends need.wake with the row's key", async () => {
  const { store, fold } = openNeedy();
  store.ingest(snoozedEvent("goal:g3:plan"));
  store.ingest(snoozedEvent("task:t1", 3));
  page.calls = [];

  fold.find("li").find((row) => row.getAttribute("data-need") === "task:t1")!.find("button")[0].fire("click");
  await page.settle();

  assert.deepEqual(page.commands().map((call) => JSON.parse(call.body)), [{ type: "need.wake", payload: { key: "task:t1" } }]);
});

test("a question past its deadline is not offered a snooze, the waiting ones are", async () => {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { key: "x", until: new Date(noon + 3_600_000).toISOString() } } }) });
  const store = needyStore(parseAskList(asksWire) as AskList);
  const host = new TestElement("section", page.fake);
  const stopInbox = mountInbox(host as unknown as HTMLElement, store);
  stops.push(() => (stopInbox(), store.stopSnoozeTimer()));
  assert.ok(store.pastDeadlineAsks.length > 0);

  const offered = (await keysOffered(host)).filter((key) => key.startsWith("ask:"));

  assert.deepEqual(offered, store.asksWaiting.map((ask) => `ask:${ask.id}`).sort());
});

test("snoozing a question hands focus to another question's heading, not to the one that is about to leave", async () => {
  const { host, store } = openNeedy();
  const [first] = store.asksWaiting.map((ask) => host.find("section").find((part) => part.getAttribute("data-ask") === ask.id)!);
  const trigger = first.parent!.parent!.find("button").find((button) => button.className === "snooze-button")!;

  trigger.fire("click");
  trigger.parent!.find("button")[1].fire("click");
  await page.settle();

  const focused = page.fake.activeElement as TestElement;
  assert.equal(focused.className, "ask-heading");
  assert.equal(first.contains(focused), false);
});

const confirmationCards = (root: TestElement) => root.find("section").filter((part) => part.getAttribute("data-confirmation") !== null).map((part) => part.getAttribute("data-confirmation"));

test("snoozing a goal's push takes its push confirmation card with it and out of the count, and waking brings both back", () => {
  const { host, store } = openNeedy();
  assert.deepEqual(confirmationCards(host).sort(), ["c1", "c2"]);
  const before = store.attentionCount;

  store.ingest(snoozedEvent("goal:g1:ship"));

  assert.deepEqual(confirmationCards(host), ["c1"]);
  assert.equal(store.attentionCount, before - 2);

  store.ingest(wokenEvent("goal:g1:ship"));
  assert.deepEqual(confirmationCards(host).sort(), ["c1", "c2"]);
});

const triggerNamed = (root: TestElement, id: string) => snoozeTriggers(root).find((button) => button.id === id);

const redrawCases: [string, string, (store: Store) => void][] = [
  ["goals", "snooze-goals-goal:g1:ship-button", (store) => (store.goals = store.goals!.map((goal) => (goal.id === "g1" ? { ...goal, brief: "Brief g1 reworded" } : goal)))],
  ["tasks", "snooze-tasks-task:t1-button", (store) => (store.board = { ...store.board!, tasks: store.board!.tasks.map((item) => (item.id === "t1" ? { ...item, title: "Add a better limiter" } : item)) })],
  ["war rooms", "snooze-rooms-room:rm1-button", (store) => (store.rooms = store.rooms!.map((item) => (item.id === "rm1" ? { ...item, topic: "Who owns the cache now" } : item)))],
  ["people to hire", "snooze-hire-hire:builder-button", (store) => (store.board = { ...store.board!, hires: store.board!.hires.map((item) => ({ ...item, reason: "2 tasks are waiting for a builder." })) })],
];

for (const [list, id, change] of redrawCases)
  test(`focus on a Snooze button in the ${list} list stays on it when the list is drawn again`, () => {
    const { host, store } = openNeedy();
    const before = triggerNamed(host, id)!;
    before.focus();

    change(store);
    store.setConnection(store.connection);

    const after = triggerNamed(host, id)!;
    assert.notEqual(after, before, "the list was drawn again");
    assert.equal(page.fake.activeElement, after);
  });

test("an open Snooze menu in the people to hire list, drawn again, hands focus to the card's Snooze button and never to a Hire button", () => {
  const { host, store } = openNeedy();
  const id = "snooze-hire-hire:builder-button";
  const trigger = triggerNamed(host, id)!;
  trigger.fire("click");
  assert.equal((page.fake.activeElement as TestElement).getAttribute("role"), "menuitem");

  store.board = { ...store.board!, hires: store.board!.hires.map((item) => ({ ...item, reason: "2 tasks are waiting for a builder." })) };
  store.setConnection(store.connection);

  const focused = page.fake.activeElement as TestElement;
  assert.equal(focused.id, id);
  assert.equal(focused.id.startsWith("hire-need-"), false);
});

test("the same war room, offered on its task row and on its room row, gets a button with its own id on each", () => {
  const { host, store } = openNeedy();
  store.board = { ...store.board!, tasks: [...store.board!.tasks, task("t3", { title: "Pick a cache", attempts: 1, attention: "", waiting_needs_you: true })] };
  store.rooms = [...store.rooms!, room("rm3", { task_id: "t3", attempt: 1, state: "escalated", topic: "Pick a cache together" })];
  store.setConnection(store.connection);

  const ids = snoozeTriggers(host).map((button) => button.id);

  assert.equal(triggerNamed(host, "snooze-tasks-room:rm3-button")!.getAttribute("aria-label"), "Snooze Pick a cache, war room: Pick a cache together");
  assert.equal(triggerNamed(host, "snooze-rooms-room:rm3-button")!.getAttribute("aria-label"), "Snooze Pick a cache together");
  assert.ok(ids.includes("snooze-tasks-room:rm3-button"));
  assert.ok(ids.includes("snooze-rooms-room:rm3-button"));
  assert.equal(new Set(ids).size, ids.length);
});

test("a paused lane and a blocked runtime show their banner with no Snooze button, and nothing else on the page offers one", () => {
  page.reset({});
  const store = new Store();
  store.now = () => noon;
  store.setPersonas([{ id: "dinesh", name: "Dinesh", role: "builder", runtime: "claude" }] as never);
  const lane = { paused: true, reason: "usage_limit" as const, resumes_at: null, detail: "" };
  const missing = { state: "missing" as const, blocked: true, found: "", minimum: "2.1.332", tested: "2.1.332", path: "", printed: "" };
  store.load(deskOf([], lane, missing), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const host = new TestElement("section", page.fake);
  stops.push(mountInbox(host as unknown as HTMLElement, store));

  const banners = host.find("div").filter((node) => node.className === "banner");

  assert.equal(banners.length > 0, true, "the blocked runtime shows its banner");
  assert.equal(snoozeTriggers(host).length, 0);
  assert.equal(store.blockedRuntimes.length > 0, true);
});

for (const [list, id, change] of redrawCases.slice(0, 3))
  test(`an open Snooze menu in the ${list} list, drawn again, leaves focus on that row's Snooze button`, () => {
    const { host, store } = openNeedy();
    triggerNamed(host, id)!.fire("click");
    assert.equal((page.fake.activeElement as TestElement).getAttribute("role"), "menuitem");

    change(store);
    store.setConnection(store.connection);

    const focused = page.fake.activeElement as TestElement;
    assert.equal(focused.id, id);
    assert.equal(focused.className, "snooze-button");
    assert.equal(host.contains(focused), true);
  });
