import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Task } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, task as blankTask, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { memoryPrefs } from "../testing/prefskit.ts";
import type { Prefs } from "../prefs.ts";
import { TestElement } from "../testing/testdom.ts";
import type { DragEnv } from "./boarddrag.ts";
import { mountTasks } from "./tasks.ts";

const page = installPage();

const roster = team("dinesh\tDinesh\tbuilder\ngilfoyle\tGilfoyle\treviewer");

const t = (id: string, state: Task["state"], extra: Partial<Task> = {}) => blankTask(id, { state, title: id, objective: "o", criteria: [{ id: "c1", text: "x" }], ...extra });

function open(tasks: Task[], prefs: Partial<Prefs> = {}, answers: Record<string, () => { status: number; body: unknown }> = {}) {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { result: {} } }), ...answers });
  const store = new Store();
  store.setPersonas(roster);
  store.setCapabilities(["task.create"]);
  store.board = boardOf(tasks);
  store.goals = [];
  const host = new TestElement("section", page.fake);
  const listening: string[] = [];
  const env = {
    on: (type: string) => {
      listening.push(type);
      return () => {};
    },
    body: () => new TestElement("body", page.fake),
    rectOf: () => ({ left: 0, top: 0, right: 10, bottom: 10 }),
    viewportHeight: () => 800,
    scrollBy: () => false,
    hidden: () => false,
    later: () => () => {},
    frame: () => () => {},
  } as unknown as DragEnv;
  const stop = mountTasks(host as unknown as HTMLElement, store, memoryPrefs(prefs).prefs, env);
  return { store, host, stop, listening };
}

type Host = TestElement;
const card = (host: Host, id: string) => host.byId(`card-${id}`)!;
const item = (host: Host, id: string) => card(host, id).parent!;
const moveButton = (host: Host, id: string) => host.byId(`move-${id}`)!;
const drawer = (host: Host) => host.find("details").find((node) => node.className === "off-board")!;
const openDrawer = (host: Host) => {
  drawer(host).setAttribute("open", "");
  drawer(host).fire("toggle");
};
const closeDrawer = (host: Host) => {
  drawer(host).removeAttribute("open");
  drawer(host).fire("toggle");
};
const dialog = (host: Host) => host.find("dialog")[0];
const choices = (host: Host) => dialog(host).find("button").filter((node) => node.className === "move-choice");
const press = (from: TestElement, key: string, mods: Record<string, boolean> = {}) =>
  (from.parent ?? from).fire("keydown", { key, ctrlKey: false, metaKey: false, altKey: false, shiftKey: false, ...mods });
const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, string> });
const said = () => page.region.textContent;
const problem = (host: Host) => host.byId("board-problem")!;
const stops = (host: Host, ids: string[]) => ids.map((id) => card(host, id).getAttribute("tabindex"));

const offBoard = () => [t("d1", "deferred", { title: "Deferred one" }), t("f1", "frozen", { title: "Frozen one", frozen: "safety stop", attention: "frozen" }), t("c1", "cancelled", { title: "Cancelled one" })];

test("every task off the board is a card with its own Move to button, its state and the reason it is frozen", () => {
  const { host, stop } = open(offBoard());

  const list = drawer(host).find("ul")[0];
  assert.equal(list.find("li").filter((node) => node.className === "board-card").length, 3);
  assert.equal(moveButton(host, "d1").textContent, "Move to…");
  assert.equal(moveButton(host, "d1").getAttribute("aria-label"), "Move to… Deferred one");
  assert.ok(card(host, "d1").textContent.includes("Deferred"));
  assert.ok(card(host, "c1").textContent.includes("Cancelled"));
  assert.ok(card(host, "f1").textContent.includes("Frozen"));
  assert.ok(card(host, "f1").textContent.includes("Safety stop"));
  stop();
});

test("while the drawer is closed none of its cards or buttons is a tab stop, and opening it gives it one stop of its own", () => {
  const { host, stop } = open([t("a", "ready"), ...offBoard()]);

  assert.deepEqual(stops(host, ["a", "d1", "f1", "c1"]), ["0", "-1", "-1", "-1"]);
  assert.deepEqual(["d1", "f1", "c1"].map((id) => moveButton(host, id).getAttribute("tabindex")), ["-1", "-1", "-1"]);

  openDrawer(host);
  assert.deepEqual(stops(host, ["a", "d1", "f1", "c1"]), ["0", "0", "-1", "-1"], "the board keeps its stop and the drawer adds one");
  assert.equal(moveButton(host, "d1").getAttribute("tabindex"), "0");

  closeDrawer(host);
  assert.deepEqual(stops(host, ["a", "d1", "f1", "c1"]), ["0", "-1", "-1", "-1"]);
  stop();
});

test("arrow keys, Home and End walk every card of the drawer exactly once, and never leave it for the board", () => {
  const { host, stop } = open([t("a", "ready"), ...offBoard()]);
  openDrawer(host);
  card(host, "d1").focus();
  const seen: string[] = [card(host, "d1").id];

  press(card(host, "d1"), "ArrowDown");
  seen.push(page.fake.activeElement!.id);
  press(page.fake.activeElement!, "ArrowDown");
  seen.push(page.fake.activeElement!.id);
  press(page.fake.activeElement!, "ArrowDown");
  assert.deepEqual(seen, ["card-d1", "card-f1", "card-c1"]);
  assert.equal(page.fake.activeElement, card(host, "c1"), "Down on the last card stays on it");
  press(card(host, "c1"), "Home");
  assert.equal(page.fake.activeElement, card(host, "d1"));
  press(card(host, "d1"), "End");
  assert.equal(page.fake.activeElement, card(host, "c1"));
  press(card(host, "c1"), "ArrowUp");
  assert.equal(page.fake.activeElement, card(host, "f1"));
  press(card(host, "f1"), "ArrowLeft");
  press(card(host, "f1"), "ArrowRight");
  assert.equal(page.fake.activeElement, card(host, "f1"), "the drawer is one column, so sideways has nowhere to go");
  assert.deepEqual(stops(host, ["a", "d1", "f1", "c1"]), ["0", "-1", "0", "-1"], "the drawer's stop follows its focus");
  stop();
});

test("M on a deferred card offers Bring back and Cancel, and says why the other columns are out of reach", () => {
  const { host, stop } = open(offBoard());
  openDrawer(host);
  card(host, "d1").focus();

  press(card(host, "d1"), "m");

  assert.ok(dialog(host).open);
  assert.deepEqual(choices(host).map((node) => [node.find("strong")[0].textContent, node.find("span")[0].textContent]), [["Ready", "Bring back"], ["Cancelled", "Can't be undone"]]);
  assert.ok(dialog(host).textContent.includes("Working: Bring it back first."));
  stop();
});

test("Bring back sends the task page's undefer command and announces it", async () => {
  const { host, stop } = open(offBoard());
  openDrawer(host);

  moveButton(host, "d1").fire("click");
  choices(host)[0].fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "task.undefer", payload: { task_id: "d1" } }]);
  assert.equal(said(), "Moved Deferred one to Ready.");
  assert.ok(!dialog(host).open);
  stop();
});

test("a frozen card offers Unfreeze, which sends task.unfreeze, and Cancel", async () => {
  const { host, stop } = open(offBoard());
  openDrawer(host);

  moveButton(host, "f1").fire("click");
  assert.deepEqual(choices(host).map((node) => node.find("strong")[0].textContent), ["Ready", "Cancelled"]);
  assert.equal(choices(host)[0].find("span")[0].textContent, "Unfreeze");
  choices(host)[0].fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "task.unfreeze", payload: { task_id: "f1" } }]);
  stop();
});

test("Cancel from the drawer asks first, Keep task sends nothing, and only Cancel task cancels", async () => {
  const { host, stop } = open(offBoard());
  openDrawer(host);

  moveButton(host, "d1").fire("click");
  choices(host)[1].fire("click");
  assert.equal(dialog(host).find("h2")[0].textContent, "Cancel this task?");
  assert.equal(sent().length, 0);
  host.byId("move-back")!.fire("click");
  assert.equal(choices(host).length, 2, "Keep task goes back to the list");
  assert.equal(sent().length, 0);

  choices(host)[1].fire("click");
  host.byId("move-confirm")!.fire("click");
  await page.settle();
  assert.deepEqual(sent(), [{ type: "task.cancel", payload: { task_id: "d1" } }]);
  stop();
});

test("a cancelled card has no way back, and its menu says so in the same words as everywhere", () => {
  const { host, stop } = open(offBoard());
  openDrawer(host);

  moveButton(host, "c1").fire("click");

  assert.equal(choices(host).length, 0);
  assert.ok(dialog(host).textContent.includes("Nothing can move this task right now."));
  assert.ok(dialog(host).textContent.includes("A cancelled task can't be brought back."));
  assert.equal(sent().length, 0);
  stop();
});

test("closing the menu hands the focus back to the card in the drawer that opened it", () => {
  const { host, stop } = open(offBoard());
  openDrawer(host);
  card(host, "f1").focus();

  press(card(host, "f1"), "M");
  dialog(host).fire("close");

  assert.equal(page.fake.activeElement, card(host, "f1"));
  stop();
});

test("Shift Left or Right on a card off the board refuses in words and sends nothing", async () => {
  const { host, stop } = open(offBoard());
  openDrawer(host);
  card(host, "d1").focus();

  press(card(host, "d1"), "ArrowRight", { shiftKey: true });
  await page.settle();

  assert.equal(sent().length, 0);
  assert.equal(problem(host).textContent, "Deferred one is off the board. Use the Move to button to bring it back or cancel it.");
  assert.equal(said(), problem(host).textContent);
  stop();
});

test("with single-key shortcuts off M does nothing in the drawer and the button still opens the menu", () => {
  const { host, stop } = open(offBoard(), { shortcuts: false });
  openDrawer(host);
  card(host, "d1").focus();

  press(card(host, "d1"), "m");
  assert.ok(!dialog(host).open);
  assert.equal(moveButton(host, "d1").getAttribute("aria-keyshortcuts"), null);
  press(card(host, "d1"), "ArrowDown");
  assert.equal(page.fake.activeElement, card(host, "f1"), "arrows are not letter shortcuts");
  moveButton(host, "d1").fire("click");
  assert.ok(dialog(host).open);
  stop();
});

test("N and Shift N reach a frozen card in an open drawer, and skip it while the drawer is closed", () => {
  const { host, stop } = open([t("a", "ready"), t("b", "verified"), ...offBoard()]);
  card(host, "a").focus();

  press(card(host, "a"), "n");
  assert.equal(page.fake.activeElement, card(host, "b"), "the only card that needs you with the drawer closed");
  press(card(host, "b"), "n");
  assert.equal(host.byId("board-notice")!.textContent, "No other card on the board needs you. 1 in Off the board does.");

  openDrawer(host);
  press(card(host, "b"), "n");
  assert.equal(page.fake.activeElement, card(host, "f1"));
  press(card(host, "f1"), "n");
  assert.equal(page.fake.activeElement, card(host, "b"));
  stop();
});

test("a card in the drawer cannot be dragged, so nothing listens on the page and the board's drag is untouched", () => {
  const { host, stop, listening } = open([t("a", "ready"), ...offBoard()]);
  openDrawer(host);

  item(host, "d1").fire("pointerdown", { pointerId: 1, pointerType: "mouse", isPrimary: true, button: 0, buttons: 1, clientX: 5, clientY: 5, target: card(host, "d1") });
  assert.deepEqual(listening, []);

  item(host, "a").fire("pointerdown", { pointerId: 1, pointerType: "mouse", isPrimary: true, button: 0, buttons: 1, clientX: 5, clientY: 5, target: card(host, "a") });
  assert.ok(listening.length > 0, "a board card still starts a press");
  stop();
});

test("a refresh keeps the drawer's card, its focus and its stop when nothing about it changed", () => {
  const { store, host, stop } = open(offBoard());
  openDrawer(host);
  card(host, "f1").focus();
  const before = card(host, "f1");

  store.board = boardOf(offBoard());
  store.setCapabilities([]);

  assert.equal(card(host, "f1"), before);
  assert.equal(page.fake.activeElement, before);
  assert.equal(before.getAttribute("tabindex"), "0");
  stop();
});

test("a card that leaves the drawer for a column keeps the focus, in its new place", () => {
  const { store, host, stop } = open([t("a", "ready"), t("d1", "deferred", { title: "Deferred one" }), t("d2", "deferred", { title: "Deferred two" })]);
  openDrawer(host);
  card(host, "d1").focus();

  store.board = boardOf([t("a", "ready"), t("d1", "ready", { title: "Deferred one" }), t("d2", "deferred", { title: "Deferred two" })]);
  store.setCapabilities([]);

  assert.ok(page.fake.activeElement === card(host, "d1"));
  const ready = host.find("section").find((node) => node.className === "column" && node.getAttribute("aria-label") === "Ready")!;
  assert.ok(ready.contains(card(host, "d1")), "it is in the Ready column now");
  assert.equal(card(host, "d1").getAttribute("tabindex"), "0");
  assert.equal(card(host, "d2").getAttribute("tabindex"), "0", "the drawer keeps its own stop, on its first card");
  stop();
});

test("a filter that hides the focused drawer card moves the focus to the next card that still shows, and to the filters when the drawer empties", () => {
  const { host, stop } = open([t("a", "ready"), t("d1", "deferred", { title: "Deferred one" }), t("d2", "deferred", { title: "Deferred two", kind: "research" })]);
  const kind = host.byId("board-kind")! as TestElement & { value: string };
  openDrawer(host);
  card(host, "d1").focus();

  kind.value = "research";
  kind.fire("change");
  assert.ok(page.fake.activeElement === card(host, "d2"));
  assert.equal(card(host, "d2").getAttribute("tabindex"), "0");

  kind.value = "document";
  kind.fire("change");
  assert.ok(drawer(host).hidden);
  assert.ok(page.fake.activeElement === host.byId("board-project"), "with the drawer gone the focus goes to the first filter");
  stop();
});

test("a board card that is cancelled leaves the focus on its neighbour in the column, whether the drawer is open or closed, and never inside a closed drawer", () => {
  for (const opened of [false, true]) {
    const { store, host, stop } = open([t("a", "ready"), t("b", "ready"), t("d1", "deferred")]);
    if (opened) openDrawer(host);
    card(host, "a").focus();

    store.board = boardOf([t("a", "cancelled"), t("b", "ready"), t("d1", "deferred")]);
    store.setCapabilities([]);

    assert.ok(page.fake.activeElement === card(host, "b"), opened ? "drawer open" : "drawer closed");
    stop();
  }
});

test("the menu on a card that moves into a closed drawer hands the focus to its neighbour, not to the hidden card", () => {
  const { store, host, stop } = open([t("a", "ready", { title: "Rate limiter" }), t("b", "ready")]);
  card(host, "a").focus();
  press(card(host, "a"), "m");

  store.board = boardOf([t("a", "cancelled"), t("b", "ready")]);
  store.setCapabilities([]);
  dialog(host).fire("close");

  assert.ok(page.fake.activeElement === card(host, "b"));
  stop();
});

test("N with nothing on the board that needs you says what waits in a closed drawer, and says nothing extra when the drawer is open or holds none", async () => {
  const { host, stop } = open([t("a", "ready"), ...offBoard(), t("f2", "frozen", { title: "Frozen two", frozen: "again", attention: "frozen" })]);
  card(host, "a").focus();

  press(card(host, "a"), "n");
  await page.settle();
  assert.equal(host.byId("board-notice")!.textContent, "No card on the board needs you. 2 in Off the board do.");
  assert.equal(said(), "No card on the board needs you. 2 in Off the board do.");

  openDrawer(host);
  card(host, "a").focus();
  press(card(host, "a"), "n");
  assert.ok(page.fake.activeElement === card(host, "f1"), "an open drawer's cards are visited");
  stop();

  const quiet = open([t("a", "ready"), t("d1", "deferred")]);
  card(quiet.host, "a").focus();
  press(card(quiet.host, "a"), "n");
  assert.equal(quiet.host.byId("board-notice")!.textContent, "No card on the board needs you.");
  quiet.stop();
});

test("the drawer is drawn as one column, because its keys treat it as one: Up and Down are the only directions", () => {
  const css = readFileSync(new URL("../../public/style.css", import.meta.url), "utf8");
  const rule = css.split("\n").find((line) => line.startsWith(".off-board > .task-list"));

  assert.ok(rule !== undefined, "the drawer list has a rule");
  assert.ok(!/grid|flex-direction: row|columns/.test(rule), rule);
  assert.ok(/\.task-list \{ display: flex; flex-direction: column;/.test(css), "and it is the stack the board's lists use");
});
