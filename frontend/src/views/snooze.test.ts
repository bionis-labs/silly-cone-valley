import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { parseAskList, type AskList } from "../askmodel.ts";
import { parseConfirmationList } from "../confirmmodel.ts";
import { Store } from "../store.ts";
import { confirmationWire } from "../testing/confirmkit.ts";
import { needyStore } from "../testing/snoozekit.ts";
import { approval, boardOf, deskOf, goal, run, task } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { installPopovers, TestElement } from "../testing/testdom.ts";
import { requestCard } from "./request.ts";
import { snoozeButton, snoozedFold } from "./snooze.ts";

const page = installPage();
installPopovers();

const noon = new Date(2026, 11, 21, 12, 0).getTime();
const untilIso = new Date(2026, 11, 21, 13, 0).toISOString();

type Answer = () => { status: number; body: unknown };

function mount(key: string, answer: Answer = () => ({ status: 200, body: { accepted: true, result: { key, until: untilIso } } })) {
  page.reset({ "/api/v1/commands": answer });
  let snoozed = 0;
  const node = snoozeButton(key, { now: () => noon, place: "test", about: () => "Task t1", snoozed: () => (snoozed += 1) }) as unknown as TestElement;
  page.body.append(node);
  const trigger = node.find("button")[0];
  const items = () => node.find("button").slice(1);
  const menu = node.find("div").find((part) => part.getAttribute("role") === "menu")!;
  const problem = node.find("p")[0];
  return { node, trigger, items, menu, problem, snoozedCount: () => snoozed };
}

const press = (target: TestElement, key: string) => target.fire("keydown", { key, shiftKey: false, altKey: false, ctrlKey: false, metaKey: false });
const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, unknown> });

test("a need the engine cannot snooze gets no button, and one it can gets a button named Snooze", () => {
  page.reset({});
  assert.equal(snoozeButton("lane:usage_limit", { now: () => noon, place: "test", about: () => "" }), null);

  const { trigger } = mount("approval:a1");

  assert.equal(trigger.textContent, "Snooze");
  assert.equal(trigger.getAttribute("type"), "button");
});

test("the button's id comes from the card's key and place, so a redraw gives the same id", () => {
  page.reset({});
  const build = (place: string, key = "task:t1") => (snoozeButton(key, { now: () => noon, place, about: () => "Task t1" }) as unknown as TestElement).find("button")[0].id;

  assert.equal(build("tasks"), build("tasks"));
  assert.notEqual(build("tasks"), build("rooms"));
  assert.notEqual(build("tasks"), build("tasks", "task:t2"));
});

test("the button's name is read when it is used, and is never just Snooze", () => {
  page.reset({});
  let about = "First name";
  const node = snoozeButton("ask:q1", { now: () => noon, place: "ask", about: () => about }) as unknown as TestElement;
  page.body.append(node);
  const trigger = node.find("button")[0];
  assert.equal(trigger.getAttribute("aria-label"), "Snooze First name");

  about = "";
  trigger.fire("focus");

  assert.equal(trigger.getAttribute("aria-label"), "Snooze question");
});

test("the button is a menu button, closed at first, and its menu offers 1 hour, 4 hours and Tomorrow", () => {
  const { trigger, menu, items } = mount("approval:a1");

  assert.equal(trigger.getAttribute("aria-haspopup"), "menu");
  assert.equal(trigger.getAttribute("aria-expanded"), "false");
  assert.equal(trigger.getAttribute("aria-controls"), menu.id);
  assert.equal(menu.getAttribute("aria-labelledby"), trigger.id);
  assert.equal(menu.hidden, true);
  assert.deepEqual(items().map((item) => item.textContent), ["1 hour", "4 hours", "Tomorrow"]);
  assert.deepEqual(items().map((item) => item.getAttribute("role")), ["menuitem", "menuitem", "menuitem"]);
});

const viewport = window as unknown as { innerWidth: number; innerHeight: number };

function boxes(mounted: ReturnType<typeof mount>, trigger: { x: number; y: number; width: number; height: number }, menu = { width: 150, height: 120 }) {
  mounted.trigger.box = trigger;
  mounted.menu.box = { x: 0, y: 0, ...menu };
}

test("every popover sets its own height, because the browser's default can fill the window", () => {
  const css = readFileSync(new URL("../../public/style.css", import.meta.url), "utf8");
  const fixed = (name: string) => css.match(new RegExp(`^\\s*\\.${name} \\{ position: fixed;([^}]*)\\}`, "m"))![1];
  for (const name of ["snooze-menu", "nav-more-list", "toasts"]) assert.match(fixed(name), /\sheight: auto;/, name);
  for (const name of ["snooze-menu", "nav-more-list"]) assert.match(fixed(name), /align-content: start;/, name);
  assert.match(fixed("page-hand"), /\sheight: 96px;/);
});

test("the menu is a manual popover, shown in the top layer while open and taken out of it when closed", () => {
  const { trigger, menu, items } = mount("approval:a1");
  assert.equal(menu.getAttribute("popover"), "manual");
  assert.equal(menu.matches(":popover-open"), false);

  press(trigger, "Enter");
  assert.equal(menu.matches(":popover-open"), true);

  press(items()[0], "Escape");
  assert.equal(menu.matches(":popover-open"), false);

  trigger.fire("click");
  trigger.fire("click");
  assert.equal(menu.matches(":popover-open"), false);

  trigger.fire("click");
  page.clickAnywhere(page.body);
  assert.equal(menu.matches(":popover-open"), false);

  press(trigger, "Enter");
  press(items()[0], "Tab");
  assert.equal(menu.matches(":popover-open"), false);
});

test("choosing a time takes the menu out of the top layer", async () => {
  const { trigger, menu, items } = mount("approval:a1");
  press(trigger, "Enter");

  items()[0].fire("click");
  await page.settle();

  assert.equal(menu.matches(":popover-open"), false);
});

test("the menu is placed under the button from the button's rectangle, and above it when the viewport has no room below", () => {
  viewport.innerWidth = 1000;
  viewport.innerHeight = 600;
  const roomy = mount("approval:a1");
  boxes(roomy, { x: 100, y: 200, width: 80, height: 32 });
  roomy.trigger.fire("click");
  assert.deepEqual([roomy.menu.style.left, roomy.menu.style.top, roomy.menu.dataset.side], ["100px", "236px", "below"]);

  const low = mount("approval:a1");
  boxes(low, { x: 100, y: 500, width: 80, height: 32 });
  low.trigger.fire("click");
  assert.deepEqual([low.menu.style.left, low.menu.style.top, low.menu.dataset.side], ["100px", "376px", "above"]);
});

test("the menu is at least as wide as its button and is kept inside the viewport sideways", () => {
  viewport.innerWidth = 1000;
  viewport.innerHeight = 600;
  const mounted = mount("approval:a1");
  boxes(mounted, { x: 940, y: 200, width: 300, height: 32 }, { width: 150, height: 120 });

  mounted.trigger.fire("click");

  assert.equal(mounted.menu.style.minWidth, "max(9rem, 300px)");
  assert.equal(Number.parseFloat(mounted.menu.style.left) + 150 <= 1000 - 8, true);
});

test("a scroll or a resize while the menu is open puts it back under the button, and neither is listened for once it is closed", () => {
  viewport.innerWidth = 1000;
  viewport.innerHeight = 600;
  const mounted = mount("approval:a1");
  boxes(mounted, { x: 100, y: 200, width: 80, height: 32 });
  mounted.trigger.fire("click");

  mounted.trigger.box = { x: 100, y: 120, width: 80, height: 32 };
  page.fireWindow("scroll");
  assert.equal(mounted.menu.style.top, "156px");

  mounted.trigger.box = { x: 300, y: 120, width: 80, height: 32 };
  page.fireWindow("resize");
  assert.equal(mounted.menu.style.left, "300px");

  mounted.trigger.fire("click");
  assert.equal(page.listeners(page.windowListeners, "scroll"), 0);
  assert.equal(page.listeners(page.windowListeners, "resize"), 0);
});

test("when the page scrolls the button out of the viewport the menu closes and focus stays on the button", () => {
  viewport.innerWidth = 1000;
  viewport.innerHeight = 600;
  const mounted = mount("approval:a1");
  boxes(mounted, { x: 100, y: 200, width: 80, height: 32 });
  mounted.trigger.fire("click");

  mounted.trigger.box = { x: 100, y: -80, width: 80, height: 32 };
  page.fireWindow("scroll");

  assert.equal(mounted.menu.hidden, true);
  assert.equal(mounted.menu.matches(":popover-open"), false);
  assert.equal(page.fake.activeElement, mounted.trigger);
});

function openInRow() {
  viewport.innerWidth = 1000;
  viewport.innerHeight = 600;
  const mounted = mount("approval:a1");
  const row = new TestElement("li", page.fake);
  page.body.append(row);
  row.append(mounted.node);
  boxes(mounted, { x: 100, y: 200, width: 80, height: 32 });
  mounted.trigger.fire("click");
  assert.equal(mounted.menu.matches(":popover-open"), true);
  assert.equal(page.listeners(page.windowListeners, "scroll"), 1);
  row.remove();
  return mounted;
}

test("a redraw that removes an open menu leaves nothing listening once the page next scrolls or resizes", () => {
  for (const type of ["scroll", "resize"]) {
    const mounted = openInRow();
    assert.equal(mounted.menu.matches(":popover-open"), false, "a removed popover is not open");

    page.fireWindow(type);

    assert.equal(mounted.menu.hidden, true, type);
    assert.equal(page.listeners(page.windowListeners, "scroll"), 0, type);
    assert.equal(page.listeners(page.windowListeners, "resize"), 0, type);
    assert.equal(page.listeners(page.documentListeners, "click"), 0, type);
  }
});

test("a redraw that removes an open menu leaves nothing listening once the page is next clicked", () => {
  const mounted = openInRow();
  assert.equal(page.listeners(page.documentListeners, "click"), 1);

  page.clickAnywhere(page.body);

  assert.equal(mounted.menu.hidden, true);
  assert.equal(page.listeners(page.windowListeners, "scroll"), 0);
  assert.equal(page.listeners(page.windowListeners, "resize"), 0);
  assert.equal(page.listeners(page.documentListeners, "click"), 0);
});

test("Enter, Space and ArrowDown open the menu on its first choice", () => {
  for (const key of ["Enter", " ", "ArrowDown"]) {
    const { trigger, menu, items } = mount("approval:a1");

    const event = press(trigger, key);

    assert.equal(event.defaultPrevented, true, key);
    assert.equal(trigger.getAttribute("aria-expanded"), "true", key);
    assert.equal(menu.hidden, false, key);
    assert.equal(page.fake.activeElement, items()[0], key);
  }
});

test("ArrowUp opens the menu on its last choice", () => {
  const { trigger, items } = mount("approval:a1");

  press(trigger, "ArrowUp");

  assert.equal(page.fake.activeElement, items()[2]);
});

test("the arrows move through the choices and wrap, Home and End jump", () => {
  const { trigger, items } = mount("approval:a1");
  press(trigger, "Enter");
  const focused = () => items().indexOf(page.fake.activeElement as TestElement);

  press(items()[0], "ArrowDown");
  assert.equal(focused(), 1);
  press(items()[1], "ArrowDown");
  assert.equal(focused(), 2);
  press(items()[2], "ArrowDown");
  assert.equal(focused(), 0);
  press(items()[0], "ArrowUp");
  assert.equal(focused(), 2);
  press(items()[2], "Home");
  assert.equal(focused(), 0);
  press(items()[0], "End");
  assert.equal(focused(), 2);
});

test("Escape closes the menu and puts focus back on the button", () => {
  const { trigger, menu, items } = mount("approval:a1");
  press(trigger, "Enter");

  const event = press(items()[1], "Escape");

  assert.equal(event.propagationStopped, true, "an Escape that closes the menu closes nothing around it");
  assert.equal(menu.hidden, true);
  assert.equal(trigger.getAttribute("aria-expanded"), "false");
  assert.equal(page.fake.activeElement, trigger);
});

test("Tab closes the menu and leaves the button to take the focus on from", () => {
  const { trigger, menu, items } = mount("approval:a1");
  press(trigger, "Enter");

  const event = press(items()[0], "Tab");

  assert.equal(event.defaultPrevented, false);
  assert.equal(menu.hidden, true);
  assert.equal(page.fake.activeElement, trigger);
});

test("a click on the button opens and closes the menu, and a click anywhere else closes it", () => {
  const { trigger, menu } = mount("approval:a1");

  trigger.fire("click");
  assert.equal(menu.hidden, false);
  trigger.fire("click");
  assert.equal(menu.hidden, true);
  trigger.fire("click");
  page.clickAnywhere(page.body);

  assert.equal(menu.hidden, true);
  assert.equal(trigger.getAttribute("aria-expanded"), "false");
});

test("choosing a time sends need.snooze with the card's key, says until when, and closes the menu", async () => {
  const { trigger, menu, items, snoozedCount } = mount("ask:q1");
  press(trigger, "Enter");

  items()[1].fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "need.snooze", payload: { key: "ask:q1", for: "four_hours" } }]);
  assert.equal(page.region.textContent, "Snoozed until 13:00.");
  assert.equal(menu.hidden, true);
  assert.equal(snoozedCount(), 1);
});

test("each of the three choices sends its own length", async () => {
  const lengths: unknown[] = [];
  for (const index of [0, 1, 2]) {
    const { items } = mount("hire:qa");
    items()[index].fire("click");
    await page.settle();
    lengths.push(sent()[0].payload.for);
  }

  assert.deepEqual(lengths, ["hour", "four_hours", "tomorrow"]);
});

test("a refusal from the engine shows beside the button as Not snoozed, then the reason as a sentence, and leaves the button usable", async () => {
  const { trigger, items, problem, snoozedCount } = mount("task:t1", () => ({ status: 409, body: { error: { code: "conflict", message: "that is not waiting for you now" } } }));
  press(trigger, "Enter");

  items()[0].fire("click");
  await page.settle();

  assert.equal(problem.textContent, "Not snoozed. That is not waiting for you now.");
  assert.equal(problem.hidden, false);
  assert.equal(problem.getAttribute("role"), "alert");
  assert.equal(page.region.textContent, "");
  assert.equal(snoozedCount(), 0);
  assert.equal(trigger.getAttribute("aria-disabled"), null);

  press(trigger, "Enter");
  assert.equal(problem.hidden, true, "trying again clears the old refusal");
});

test("a second choice while the first is still going out sends nothing more", async () => {
  const { items } = mount("approval:a1");

  items()[0].fire("click");
  items()[1].fire("click");
  await page.settle();

  assert.equal(sent().length, 1);
});

function smallStore() {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }) });
  const store = new Store();
  store.now = () => noon;
  store.setPersonas([{ id: "dinesh", name: "Dinesh", role: "builder" }]);
  store.load(deskOf([run("r1", "dinesh", { approvals: [approval("a1")] })]), null, {
    board: { ...boardOf([task("t1", { attention: "blocked" })]), hires: [{ role: "qa", reason: "x", tasks: [{ id: "t1", title: "Task t1" }], candidates: [] }] },
    usage: {} as never,
    goals: [goal("g1", { state: "ready_to_ship" })],
  });
  return store;
}

const later = (hours: number) => new Date(noon + hours * 3_600_000).toISOString();

test("the fold is not shown while nothing is snoozed", () => {
  const store = smallStore();
  const fold = snoozedFold(store, { away: () => null });

  fold.render();

  assert.equal(fold.element.hidden, true);
  assert.equal(fold.element.find("li").length, 0);
});

test("the fold is a details named Snoozed with the count, with a row for each snoozed need", () => {
  const store = smallStore();
  store.snoozes = new Map([
    ["approval:a1", later(1)],
    ["hire:qa", later(4)],
  ]);
  const fold = snoozedFold(store, { away: () => null });

  fold.render();

  const element = fold.element as unknown as TestElement;
  assert.equal(element.tag, "details");
  assert.equal(element.hidden, false);
  assert.equal(element.find("summary")[0].textContent, "Snoozed (2)");
  const rows = element.find("li");
  assert.equal(rows.length, 2);
  assert.deepEqual(rows.map((row) => row.find("span")[0].textContent), ["Dinesh asks to run a command", "Needed: QA person"]);
  assert.deepEqual(rows.map((row) => row.find("span")[1].textContent), ["Wakes at 13:00", "Wakes at 16:00"]);
  assert.deepEqual(rows.map((row) => row.find("button")[0].textContent), ["Wake now", "Wake now"]);
});

test("rows whose page is the Inbox show their name as plain text, and rows with a page of their own link to it", () => {
  const store = smallStore();
  store.snoozes = new Map([
    ["approval:a1", later(1)],
    ["hire:qa", later(1)],
    ["goal:g1:ship", later(1)],
    ["task:t1", later(1)],
  ]);
  const fold = snoozedFold(store, { away: () => null });

  fold.render();

  const rows = (fold.element as unknown as TestElement).find("li");
  const linked = rows.map((row) => row.find("a").map((link) => [link.textContent, link.getAttribute("href")]));
  assert.deepEqual(linked, [[], [["Brief g1", "#/goals/g1"]], [["Task t1", "#/tasks/t1"]], []]);
});

test("every Wake now carries its own words first and then the name of its row, so no two buttons read alike", () => {
  const store = smallStore();
  store.snoozes = new Map([
    ["approval:a1", later(1)],
    ["hire:qa", later(1)],
    ["goal:g1:ship", later(1)],
    ["task:t1", later(1)],
  ]);
  const fold = snoozedFold(store, { away: () => null });

  fold.render();

  const names = (fold.element as unknown as TestElement).find("li").map((row) => row.find("button")[0].getAttribute("aria-label"));
  assert.deepEqual(names, ["Wake now: Dinesh asks to run a command", "Wake now: Brief g1", "Wake now: Task t1", "Wake now: Needed: QA person"]);
  assert.equal(new Set(names).size, names.length);
});

test("Wake now sends need.wake with the row's key and says the need is back", async () => {
  const store = smallStore();
  store.snoozes = new Map([
    ["approval:a1", later(1)],
    ["hire:qa", later(4)],
  ]);
  const fold = snoozedFold(store, { away: () => null });
  fold.render();

  (fold.element as unknown as TestElement).find("li")[1].find("button")[0].fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "need.wake", payload: { key: "hire:qa" } }]);
  assert.equal(page.region.textContent, "Back in your Inbox.");
});

test("a refusal to wake shows in the row and stays through the next draw", async () => {
  const store = smallStore();
  store.snoozes = new Map([["approval:a1", later(1)]]);
  page.reset({ "/api/v1/commands": () => ({ status: 409, body: { error: { code: "conflict", message: "that is not snoozed" } } }) });
  const fold = snoozedFold(store, { away: () => null });
  fold.render();

  (fold.element as unknown as TestElement).find("button")[0].fire("click");
  await page.settle();
  fold.render();

  const problem = (fold.element as unknown as TestElement).find("p")[0];
  assert.equal(problem.textContent, "Not woken. That is not snoozed.");
  assert.equal(problem.getAttribute("role"), "alert");
  assert.equal(page.region.textContent, "");
});

test("when a snooze ends the row goes, and the fold goes with the last one, handing focus to the page's heading", () => {
  const store = smallStore();
  const heading = new TestElement("h1", page.fake);
  page.body.append(heading);
  store.snoozes = new Map([["approval:a1", later(1)]]);
  const fold = snoozedFold(store, { away: () => heading as unknown as HTMLElement });
  page.body.append(fold.element as unknown as TestElement);
  fold.render();
  (fold.element as unknown as TestElement).find("button")[0].focus();

  store.snoozes = new Map();
  fold.render();

  assert.equal(fold.element.hidden, true);
  assert.equal(page.fake.activeElement, heading);
});

test("a row that is left when another goes keeps focus on the fold's summary", () => {
  const store = smallStore();
  store.snoozes = new Map([
    ["approval:a1", later(1)],
    ["hire:qa", later(4)],
  ]);
  const fold = snoozedFold(store, { away: () => null });
  page.body.append(fold.element as unknown as TestElement);
  fold.render();
  const element = fold.element as unknown as TestElement;
  element.find("li")[0].find("button")[0].focus();

  store.snoozes = new Map([["hire:qa", later(4)]]);
  fold.render();

  assert.equal(page.fake.activeElement, element.find("summary")[0]);
});

test("a request card carries the button only where the view asks for it, and never over an open confirmation", () => {
  const store = needyStore(parseAskList({ ...JSON.parse(readFileSync(new URL("../testdata/asks_wire.json", import.meta.url), "utf8")), past_deadline: [] }) as AskList);
  const card = store.openCards[0];
  const triggersOf = (node: HTMLElement) => (node as unknown as TestElement).find("button").filter((candidate) => candidate.className === "snooze-button");

  assert.equal(triggersOf(requestCard(card.run, card.approval, (id) => store.nameOf(id), undefined, store)).length, 0);
  const [trigger] = triggersOf(requestCard(card.run, card.approval, (id) => store.nameOf(id), undefined, store, true));
  assert.equal(trigger.getAttribute("aria-label"), "Snooze Dinesh asks to run a command");

  store.confirmations = parseConfirmationList({ as_of_seq: 5, open: [confirmationWire({ id: "c9", command: "approval.decide", text: "Dinesh asks to push.", persona_id: "dinesh", approval_id: card.approval.id })], recent: [] });
  assert.equal(triggersOf(requestCard(card.run, card.approval, (id) => store.nameOf(id), undefined, store, true)).length, 0);
  store.stopSnoozeTimer();
});
