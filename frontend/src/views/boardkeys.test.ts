import assert from "node:assert/strict";
import { test } from "node:test";

import type { Task } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, projectAt, rootAt, run, task as blankTask, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { parked } from "../testing/confirmkit.ts";
import { memoryPrefs } from "../testing/prefskit.ts";
import { TestElement } from "../testing/testdom.ts";
import type { Prefs } from "../prefs.ts";
import { mountTasks } from "./tasks.ts";

const page = installPage();

const roster = team("dinesh\tDinesh\tbuilder\nbighead\tBig Head\tbuilder\ngilfoyle\tGilfoyle\treviewer");

const t = (id: string, state: Task["state"], extra: Partial<Task> = {}) => blankTask(id, { state, title: id, objective: "o", criteria: [{ id: "c1", text: "x" }], ...extra });

function open(tasks: Task[], prefs: Partial<Prefs> = {}, answers: Record<string, () => { status: number; body: unknown }> = {}) {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { result: {} } }), ...answers });
  const store = new Store();
  store.setPersonas(roster);
  store.setCapabilities(["task.create"]);
  store.board = boardOf(tasks);
  store.goals = [];
  const host = new TestElement("section", page.fake);
  const stop = mountTasks(host as unknown as HTMLElement, store, memoryPrefs(prefs).prefs);
  return { store, host, stop };
}

type Host = TestElement;
const cards = (host: Host) => host.find("a").filter((node) => node.className === "task-card");
const card = (host: Host, id: string) => host.byId(`card-${id}`)!;
const moveButton = (host: Host, id: string) => host.byId(`move-${id}`)!;
const dialog = (host: Host) => host.find("dialog")[0];
const choices = (host: Host) => dialog(host).find("button").filter((node) => node.className === "move-choice");
const dialogText = (host: Host) => dialog(host).textContent;
const focused = () => page.fake.activeElement;
const press = (from: TestElement, key: string, mods: Record<string, boolean> = {}) =>
  (from.parent ?? from).fire("keydown", { key, ctrlKey: false, metaKey: false, altKey: false, shiftKey: false, ...mods });
const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, string> });
const said = () => page.region.textContent;
const problem = (host: Host) => host.byId("board-problem")!;
const tabindexes = (host: Host) => cards(host).map((node) => node.getAttribute("tabindex"));
const column = (host: Host, name: string) => host.find("section").find((node) => node.className === "column" && node.getAttribute("aria-label") === name)!;

test("one card is in the Tab order and the rest are reached by arrow keys, and clicking or focusing another card hands the stop to it", () => {
  const { host, stop } = open([t("a", "ready"), t("b", "ready"), t("c", "verified")]);

  assert.deepEqual(tabindexes(host), ["0", "-1", "-1"]);
  assert.deepEqual([moveButton(host, "a"), moveButton(host, "b")].map((node) => node.getAttribute("tabindex")), ["0", "-1"], "the Move to button follows its card");
  card(host, "c").focus();
  assert.deepEqual(tabindexes(host), ["-1", "-1", "0"]);
  assert.equal(moveButton(host, "c").getAttribute("tabindex"), "0");
  stop();
});

test("the stop stays on the card the keyboard was on across a snapshot refresh, and falls back to the first card when that card has left", () => {
  const { store, host, stop } = open([t("a", "ready"), t("b", "ready")]);

  card(host, "b").focus();
  store.board = boardOf([t("a", "ready"), t("b", "active")]);
  store.setCapabilities([]);
  assert.deepEqual(cards(host).map((node) => [node.id, node.getAttribute("tabindex")]), [["card-a", "-1"], ["card-b", "0"]]);

  store.board = boardOf([t("a", "ready")]);
  store.setCapabilities(["task.create"]);
  assert.deepEqual(tabindexes(host), ["0"]);
  stop();
});

test("arrow keys move between cards and columns, Home and End go to the ends of a column, and Enter is left to the link", () => {
  const { host, stop } = open([t("a", "draft"), t("b", "draft"), t("c", "draft"), t("d", "active"), t("e", "verified"), t("f", "verified")]);
  card(host, "a").focus();

  press(card(host, "a"), "ArrowDown");
  assert.equal(focused(), card(host, "b"));
  press(card(host, "b"), "End");
  assert.equal(focused(), card(host, "c"));
  press(card(host, "c"), "Home");
  assert.equal(focused(), card(host, "a"));
  press(card(host, "a"), "ArrowUp");
  assert.equal(focused(), card(host, "a"), "the top of a column stays put");
  press(card(host, "a"), "ArrowRight");
  assert.equal(focused(), card(host, "d"), "Ready and the empty column are skipped to Working");
  press(card(host, "d"), "ArrowRight");
  assert.equal(focused(), card(host, "e"));
  press(card(host, "e"), "ArrowLeft");
  assert.equal(focused(), card(host, "d"));
  const enter = press(card(host, "d"), "Enter");
  assert.ok(!enter.defaultPrevented, "Enter stays the link's own, so it opens the task");
  const arrow = press(card(host, "d"), "ArrowDown");
  assert.ok(arrow.defaultPrevented, "an arrow does not also scroll the page");
  stop();
});

test("a key pressed in a filter does nothing, because the keys belong to the cards", () => {
  const { host, stop } = open([t("a", "draft"), t("b", "draft")]);
  host.byId("board-kind")!.focus();

  host.byId("board-kind")!.fire("keydown", { key: "m", ctrlKey: false, metaKey: false, altKey: false, shiftKey: false });
  host.byId("board-kind")!.fire("keydown", { key: "ArrowDown", ctrlKey: false, metaKey: false, altKey: false, shiftKey: false });
  assert.ok(!dialog(host).open);
  assert.equal(focused(), host.byId("board-kind"));
  stop();
});

test("M opens Move to with only the legal targets, and says why each other column is out of reach", () => {
  const { host, stop } = open([t("a", "ready", { title: "Rate limiter" })]);
  card(host, "a").focus();

  const event = press(card(host, "a"), "m");
  assert.ok(event.defaultPrevented);
  assert.ok(dialog(host).open);
  assert.equal(dialog(host).find("h2")[0].textContent, "Move to…");
  assert.equal(dialog(host).byId("move-for")!.textContent, "Rate limiter");
  assert.equal(dialog(host).getAttribute("aria-labelledby"), "move-title move-for");
  assert.deepEqual(choices(host).map((node) => node.find("strong")[0].textContent), ["Working", "Deferred", "Cancelled"]);
  assert.deepEqual(dialog(host).find("li").filter((node) => node.parent?.className === "move-blocked").map((node) => node.textContent), [
    "Planning: A task can't go back to a draft.",
    "Checking: Checks start when a persona hands in work.",
    "Needs changes: Only a failed check or review sends a task back.",
    "Ready to push: A task gets here when every check passes.",
    "Done: It needs your approval to push, after every check passes.",
  ]);
  assert.equal(focused(), choices(host)[0], "the first choice has the focus");
  stop();
});

test("the Move to button opens the same menu for a pointer or a keyboard, with or without letter shortcuts", () => {
  for (const shortcuts of [true, false]) {
    const { host, stop } = open([t("a", "ready", { title: "Rate limiter" })], { shortcuts });
    const button = moveButton(host, "a");
    assert.equal(button.textContent, "Move to…");
    assert.equal(button.getAttribute("aria-label"), "Move to… Rate limiter");
    assert.equal(button.getAttribute("aria-keyshortcuts"), shortcuts ? "M" : null);
    assert.equal(button.getAttribute("type"), "button");
    button.fire("click");
    assert.ok(dialog(host).open);
    assert.deepEqual(choices(host).map((node) => node.find("strong")[0].textContent), ["Working", "Deferred", "Cancelled"]);
    stop();
  }
});

test("the card link stays a link and the button sits beside it, so Enter on the card opens the task", () => {
  const { host, stop } = open([t("a", "ready")]);
  const item = card(host, "a").parent!;
  assert.equal(item.tag, "li");
  assert.deepEqual(item.children.map((child) => (child as TestElement).tag), ["a", "button"]);
  assert.equal(card(host, "a").getAttribute("href"), "#/tasks/a");
  stop();
});

test("closing the menu, which is what Escape does, or pressing Close hands the focus back to the card that opened it", () => {
  const { host, stop } = open([t("a", "ready"), t("b", "ready")]);
  card(host, "b").focus();
  press(card(host, "b"), "m");
  assert.ok(dialog(host).open);

  dialog(host).close();
  assert.ok(!dialog(host).open);
  assert.equal(focused(), card(host, "b"));

  press(card(host, "b"), "m");
  host.byId("move-close")!.fire("click");
  assert.equal(focused(), card(host, "b"));
  stop();
});

test("Up, Down, Home and End move between the menu's choices", () => {
  const { host, stop } = open([t("a", "ready")]);
  card(host, "a").focus();
  press(card(host, "a"), "m");
  const keys = (key: string) => dialog(host).fire("keydown", { key });

  keys("ArrowDown");
  assert.equal(focused(), choices(host)[1]);
  keys("End");
  assert.equal(focused(), choices(host)[2]);
  keys("ArrowDown");
  assert.equal(focused(), choices(host)[0], "wraps");
  keys("ArrowUp");
  assert.equal(focused(), choices(host)[2]);
  keys("Home");
  assert.equal(focused(), choices(host)[0]);
  stop();
});

test("a move that needs nothing more sends the task page's own command, announces it, closes the menu and gives the card back the focus", async () => {
  const { host, stop } = open([t("a", "draft", { title: "Rate limiter" })]);
  card(host, "a").focus();
  press(card(host, "a"), "m");

  choices(host)[0].fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "task.ready", payload: { task_id: "a" } }]);
  assert.equal(said(), "Moved Rate limiter to Ready.");
  assert.ok(!dialog(host).open);
  assert.equal(focused(), card(host, "a"));
  assert.ok(problem(host).hidden);
  stop();
});

test("Deferred sends the command the task page's Defer button sends", async () => {
  const { host, stop } = open([t("a", "ready", { title: "Rate limiter" })]);
  card(host, "a").focus();
  press(card(host, "a"), "m");

  choices(host)[1].fire("click");
  await page.settle();
  assert.deepEqual(sent(), [{ type: "task.defer", payload: { task_id: "a" } }]);
  assert.equal(said(), "Moved Rate limiter to Deferred.");
  stop();
});

test("Start asks who works on it, lists only builders for a builder task, marks a busy one, and sends the choice", async () => {
  const { store, host, stop } = open([t("a", "ready", { title: "Rate limiter" })]);
  store.desk = deskOf([run("r1", "dinesh")]);
  card(host, "a").focus();
  press(card(host, "a"), "m");

  choices(host)[0].fire("click");
  assert.equal(dialog(host).find("h2")[0].textContent, "Who works on it?");
  const select = host.byId("move-persona")! as TestElement & { value: string };
  assert.deepEqual(select.find("option").map((option) => [option.textContent, option.attributes.has("disabled")]), [["Dinesh (busy)", true], ["Big Head", false]]);
  assert.equal(select.value, "bighead", "the first free builder is chosen");
  assert.equal(sent().length, 0, "nothing is sent before Start");

  host.byId("move-start")!.fire("click");
  await page.settle();
  assert.deepEqual(sent(), [{ type: "task.start", payload: { task_id: "a", persona_id: "bighead" } }]);
  assert.equal(said(), "Moved Rate limiter to Working.");
  assert.ok(!dialog(host).open);
  stop();
});

test("when every builder is busy Start says so and cannot be pressed", () => {
  const { store, host, stop } = open([t("a", "ready")]);
  store.desk = deskOf([run("r1", "dinesh"), run("r2", "bighead")]);
  card(host, "a").focus();
  press(card(host, "a"), "m");
  choices(host)[0].fire("click");

  assert.ok(dialogText(host).includes("Every builder is busy. Try again when one finishes."));
  assert.equal((host.byId("move-start") as TestElement & { disabled: boolean }).disabled, true);
  assert.equal(focused(), host.byId("move-back"));
  host.byId("move-back")!.fire("click");
  assert.equal(choices(host).length, 3, "Back returns to the menu");
  stop();
});

test("a task sent back to work offers Start again, and its last persona is the one chosen when free", () => {
  const { host, stop } = open([t("a", "changes_requested", { persona_id: "bighead" })]);
  card(host, "a").focus();
  press(card(host, "a"), "m");
  choices(host)[0].fire("click");

  assert.equal(host.byId("move-start")!.textContent, "Start again");
  assert.equal((host.byId("move-persona") as TestElement & { value: string }).value, "bighead");
  stop();
});

test("Done sends task.approve at once, and the engine's confirmation is the one question", async () => {
  const { host, stop } = open([t("a", "verified", { title: "Rate limiter", commit: "abcdef1234567", branch: "scv/a" })], {}, { "/api/v1/commands": parked({ command: "task.approve", text: "Send scv/a to the remote." }) });
  card(host, "a").focus();
  press(card(host, "a"), "m");
  assert.deepEqual(choices(host).map((node) => node.find("strong")[0].textContent), ["Done", "Cancelled"]);

  choices(host)[0].fire("click");
  await page.settle();
  assert.deepEqual(sent(), [{ type: "task.approve", payload: { task_id: "a" } }]);
  const asking = page.body.find("dialog")[0];
  assert.ok(asking.open);
  assert.ok(asking.textContent.includes("Confirm before it runs"));
  assert.ok(asking.textContent.includes("Send scv/a to the remote."));
  assert.ok(!dialog(host).open, "the move menu is closed under it");
  stop();
});

test("Done sends task.approve at once and says it moved when nothing needs confirming", async () => {
  const { store, host, stop } = open([t("a", "verified", { title: "Rate limiter", commit: "abcdef1234567", branch: "scv/a" })], {}, { "/api/v1/commands": () => ({ status: 200, body: { result: { task: {}, note: "" } } }) });
  card(host, "a").focus();
  press(card(host, "a"), "m");

  choices(host)[0].fire("click");
  await page.settle();
  assert.deepEqual(sent(), [{ type: "task.approve", payload: { task_id: "a" } }]);
  assert.equal(said(), "Moved Rate limiter to Done.");
  stop();
});

test("Cancelled asks first, and Keep task goes back without sending anything", async () => {
  const { host, stop } = open([t("a", "ready", { title: "Rate limiter" })]);
  card(host, "a").focus();
  press(card(host, "a"), "m");
  choices(host)[2].fire("click");

  assert.equal(dialog(host).find("h2")[0].textContent, "Cancel this task?");
  host.byId("move-back")!.fire("click");
  assert.equal(sent().length, 0);
  assert.equal(choices(host).length, 3);

  choices(host)[2].fire("click");
  host.byId("move-confirm")!.fire("click");
  await page.settle();
  assert.deepEqual(sent(), [{ type: "task.cancel", payload: { task_id: "a" } }]);
  assert.equal(said(), "Moved Rate limiter to Cancelled.");
  stop();
});

test("a move the engine refuses says why in the live region and on the page, the card stays where it was, and the focus comes back to it", async () => {
  const refuse = () => ({ status: 409, body: { error: { code: "run_busy", message: "busy" } } });
  const { host, stop } = open([t("a", "ready", { title: "Rate limiter" })], {}, { "/api/v1/commands": refuse });
  card(host, "a").focus();
  press(card(host, "a"), "m");
  choices(host)[0].fire("click");
  host.byId("move-start")!.fire("click");
  await page.settle();

  const why = "Rate limiter did not move to Working. That persona already has a live run, or every slot is in use. Try again when one finishes.";
  assert.equal(said(), why);
  assert.equal(problem(host).textContent, why);
  assert.ok(!problem(host).hidden);
  assert.ok(column(host, "Ready").contains(card(host, "a")), "still in Ready");
  assert.ok(!dialog(host).open);
  assert.equal(focused(), card(host, "a"));

  press(card(host, "a"), "m");
  assert.ok(problem(host).hidden, "opening the menu again clears the old message");
  stop();
});

test("Shift Right moves a draft to Ready at once, with no menu", async () => {
  const { host, stop } = open([t("a", "draft", { title: "Rate limiter" })]);
  card(host, "a").focus();

  const event = press(card(host, "a"), "ArrowRight", { shiftKey: true });
  await page.settle();
  assert.ok(event.defaultPrevented);
  assert.ok(!dialog(host).open);
  assert.deepEqual(sent(), [{ type: "task.ready", payload: { task_id: "a" } }]);
  assert.equal(said(), "Moved Rate limiter to Ready.");
  stop();
});

test("Shift Right on a ready task opens the persona picker, and on a verified one asks the engine to approve", async () => {
  const { host, stop } = open([t("a", "ready"), t("b", "verified")]);
  card(host, "a").focus();
  press(card(host, "a"), "ArrowRight", { shiftKey: true });
  assert.equal(dialog(host).find("h2")[0].textContent, "Who works on it?");
  dialog(host).close();

  press(card(host, "b"), "ArrowRight", { shiftKey: true });
  await page.settle();
  assert.deepEqual(sent(), [{ type: "task.approve", payload: { task_id: "b" } }]);
  stop();
});

test("Shift Left or Right toward a column that is out of reach sends nothing and says why", async () => {
  const { host, stop } = open([t("a", "ready", { title: "Rate limiter" }), t("b", "active", { title: "Cache" })]);
  card(host, "a").focus();

  press(card(host, "a"), "ArrowLeft", { shiftKey: true });
  await page.settle();
  const why = "Rate limiter can't move to Planning. A task can't go back to a draft.";
  assert.equal(said(), why);
  assert.equal(problem(host).textContent, why);
  assert.equal(sent().length, 0);
  assert.equal(focused(), card(host, "a"));

  press(card(host, "b"), "ArrowRight", { shiftKey: true });
  await page.settle();
  assert.equal(said(), "Cache can't move to Checking. Checks start when a persona hands in work.");
  press(card(host, "b"), "ArrowUp");
  assert.ok(problem(host).hidden, "the next key press clears the old message");
  stop();
});

test("N and Shift N go to the cards that need the owner and say so when none does", async () => {
  const { host, stop } = open([t("a", "ready"), t("b", "verified"), t("c", "ready"), t("d", "ready", { attention: "stalled" })]);
  card(host, "a").focus();

  press(card(host, "a"), "n");
  assert.equal(focused(), card(host, "d"), "Ready comes before Ready to push in reading order");
  press(card(host, "d"), "n");
  assert.equal(focused(), card(host, "b"));
  press(card(host, "b"), "n");
  assert.equal(focused(), card(host, "d"), "wraps");
  press(card(host, "d"), "N", { shiftKey: true });
  assert.equal(focused(), card(host, "b"));
  stop();

  const calm = open([t("a", "ready"), t("b", "ready")]);
  card(calm.host, "a").focus();
  press(card(calm.host, "a"), "n");
  await page.settle();
  assert.equal(said(), "No card on the board needs you.");
  calm.stop();

  const only = open([t("a", "verified"), t("b", "ready")]);
  card(only.host, "a").focus();
  press(card(only.host, "a"), "n");
  await page.settle();
  assert.equal(said(), "No other card on the board needs you.");
  only.stop();
});

test("F goes to the filters", () => {
  const { host, stop } = open([t("a", "ready")]);
  card(host, "a").focus();
  press(card(host, "a"), "f");
  assert.equal(focused(), host.byId("board-project"));
  stop();
});

test("with single-key shortcuts off the letters do nothing and the arrows, Shift arrows and the button still work", async () => {
  const { host, stop } = open([t("a", "draft", { title: "Rate limiter" }), t("b", "draft")], { shortcuts: false });
  card(host, "a").focus();

  for (const key of ["m", "M", "n", "N", "f"]) {
    const event = press(card(host, "a"), key, key === "N" ? { shiftKey: true } : {});
    assert.ok(!event.defaultPrevented, `${key} is left alone`);
  }
  assert.ok(!dialog(host).open);
  assert.equal(focused(), card(host, "a"));

  press(card(host, "a"), "ArrowDown");
  assert.equal(focused(), card(host, "b"));
  press(card(host, "b"), "ArrowRight", { shiftKey: true });
  await page.settle();
  assert.deepEqual(sent(), [{ type: "task.ready", payload: { task_id: "b" } }]);

  assert.equal(moveButton(host, "a").textContent, "Move to…");
  stop();
});

test("turning shortcuts on or off while the page is open changes the keys and the help at once", () => {
  const kit = memoryPrefs({ shortcuts: true });
  page.reset({});
  const store = new Store();
  store.setPersonas(roster);
  store.board = boardOf([t("a", "ready")]);
  store.goals = [];
  const host = new TestElement("section", page.fake);
  const stop = mountTasks(host as unknown as HTMLElement, store, kit.prefs);
  card(host, "a").focus();

  kit.prefs.set({ shortcuts: false });
  assert.equal(moveButton(host, "a").getAttribute("aria-keyshortcuts"), null);
  assert.ok(!press(card(host, "a"), "m").defaultPrevented);
  stop();
});

test("when the focused card leaves the board the focus goes to the next card in its column", () => {
  const { store, host, stop } = open([t("a", "ready"), t("b", "ready"), t("c", "ready")]);
  card(host, "a").focus();

  store.board = boardOf([t("a", "cancelled"), t("b", "ready"), t("c", "ready")]);
  store.setCapabilities([]);
  assert.equal(focused(), card(host, "b"));
  stop();
});

test("when it was the last card of its column the focus goes to the card before it", () => {
  const { store, host, stop } = open([t("a", "ready"), t("b", "ready")]);
  card(host, "b").focus();

  store.board = boardOf([t("a", "ready"), t("b", "frozen")]);
  store.setCapabilities([]);
  assert.equal(focused(), card(host, "a"));
  stop();
});

const readyHeading = (host: Host) => host.find("h2").find((node) => node.textContent.startsWith("Ready"));

test("when it was the only card of its column the focus goes to the column's heading, and stays there through the next refreshes", () => {
  const { store, host, stop } = open([t("a", "ready"), t("z", "draft")]);
  card(host, "a").focus();

  store.board = boardOf([t("a", "frozen"), t("z", "draft")]);
  store.setCapabilities([]);
  assert.equal(focused(), readyHeading(host));
  assert.equal(focused()?.getAttribute("tabindex"), "-1");

  store.board = boardOf([t("a", "frozen"), t("z", "draft"), t("y", "draft")]);
  store.setCapabilities(["task.create"]);
  assert.equal(focused(), readyHeading(host), "a refresh that rebuilds the columns keeps the focus on the heading");

  store.board = boardOf([t("a", "frozen"), t("z", "draft"), t("y", "draft"), t("x", "ready")]);
  store.setCapabilities([]);
  assert.equal(focused(), readyHeading(host), "even when a card arrives in that column");
  stop();
});

test("a heading with the focus goes to the page heading when its column has gone and there are no filters", () => {
  const { store, host, stop } = open([t("a", "ready")]);
  const group = host.byId("board-group")! as TestElement & { value: string };
  group.value = "project";
  group.fire("change");
  host.find("h4").find((node) => node.textContent.startsWith("Ready"))!.focus();

  store.board = boardOf([]);
  store.setCapabilities(["task.create", "x"]);
  assert.equal(focused(), host.find("h1")[0]);
  stop();
});

test("when the board has no card left the focus goes to the column heading, and to the page heading when even the columns and the filters are gone", () => {
  const { store, host, stop } = open([t("a", "ready"), t("z", "done")]);
  card(host, "a").focus();
  store.board = boardOf([t("a", "cancelled"), t("z", "cancelled")]);
  store.setCapabilities([]);
  assert.equal(focused(), host.find("h2").find((node) => node.textContent.startsWith("Ready")), "the column still has its heading");
  stop();

  const bare = open([t("a", "ready")]);
  const group = bare.host.byId("board-group")! as TestElement & { value: string };
  group.value = "project";
  group.fire("change");
  card(bare.host, "a").focus();
  bare.store.board = boardOf([]);
  bare.store.setCapabilities([]);
  assert.equal(focused(), bare.host.find("h1")[0]);
  bare.stop();
});

test("a card that is moved from the menu and leaves the board while the menu is open still leaves the focus on a real element", async () => {
  const { store, host, stop } = open([t("a", "ready", { title: "Rate limiter" }), t("b", "ready")]);
  card(host, "a").focus();
  press(card(host, "a"), "m");

  store.board = boardOf([t("a", "cancelled"), t("b", "ready")]);
  store.setCapabilities([]);
  dialog(host).close();
  assert.equal(focused(), card(host, "b"));
  stop();
});

test("a filter that hides the focused card moves the focus to the next card that still shows", () => {
  const { host, stop } = open([t("a", "ready", { project_id: "p" }), t("b", "ready", { project_id: "q" }), t("c", "ready", { project_id: "q" })]);
  card(host, "a").focus();

  const project = host.byId("board-project")! as TestElement & { value: string };
  project.value = "q";
  project.fire("change");
  assert.equal(focused()?.id, "card-b");
  stop();
});

test("grouped by project each group has its own Tab stop, and every card is reachable by arrows or Tab", () => {
  const { host, stop } = open([t("a", "draft", { project_id: "p" }), t("b", "ready", { project_id: "p" }), t("c", "draft", { project_id: "q" }), t("d", "draft", { project_id: "q" })]);
  const group = host.byId("board-group")! as TestElement & { value: string };
  group.value = "project";
  group.fire("change");

  const stops = () => cards(host).filter((node) => node.getAttribute("tabindex") === "0").map((node) => node.id);
  assert.deepEqual(stops(), ["card-a", "card-c"], "the first card of each group");
  card(host, "d").focus();
  assert.deepEqual(stops(), ["card-a", "card-d"], "the rover moves inside its own group only");
  assert.equal(moveButton(host, "d").getAttribute("tabindex"), "0");
  assert.equal(moveButton(host, "c").getAttribute("tabindex"), "-1");

  card(host, "a").focus();
  press(card(host, "a"), "ArrowRight");
  assert.equal(focused(), card(host, "b"));
  press(card(host, "b"), "ArrowRight");
  assert.equal(focused(), card(host, "b"), "arrows do not cross into the next project");
  const reached = new Set(["card-a"]);
  for (const id of ["a", "b", "c", "d"]) {
    card(host, id).focus();
    for (const key of ["ArrowDown", "ArrowUp", "ArrowRight", "ArrowLeft"]) {
      press(focused()!, key);
      reached.add(focused()!.id);
      card(host, id).focus();
    }
  }
  const tabbable = new Set(stops());
  for (const id of ["card-a", "card-b", "card-c", "card-d"]) assert.ok(reached.has(id) || tabbable.has(id), `${id} is reachable`);
  stop();
});

test("a persona with an interrupted run is free, one with a live run or an active task is busy", () => {
  const { store, host, stop } = open([t("a", "ready"), t("w", "active", { persona_id: "bighead" })]);
  store.desk = deskOf([run("r1", "dinesh", { state: "live" })]);
  card(host, "a").focus();
  press(card(host, "a"), "m");
  choices(host)[0].fire("click");
  assert.deepEqual((host.byId("move-persona") as TestElement).find("option").map((option) => [option.textContent, option.attributes.has("disabled")]), [["Dinesh (busy)", true], ["Big Head (busy)", true]]);
  dialog(host).close();

  store.desk = deskOf([run("r1", "dinesh", { state: "interrupted" })]);
  press(card(host, "a"), "m");
  choices(host)[0].fire("click");
  assert.deepEqual((host.byId("move-persona") as TestElement).find("option").map((option) => [option.textContent, option.attributes.has("disabled")]), [["Dinesh", false], ["Big Head (busy)", true]]);
  stop();
});

test("a quick second Shift Right on the same card sends nothing until the page shows the card's new state", async () => {
  const { store, host, stop } = open([t("a", "draft", { title: "Rate limiter" })]);
  card(host, "a").focus();

  press(card(host, "a"), "ArrowRight", { shiftKey: true });
  await page.settle();
  press(card(host, "a"), "ArrowRight", { shiftKey: true });
  press(card(host, "a"), "m");
  moveButton(host, "a").fire("click");
  await page.settle();
  assert.deepEqual(sent(), [{ type: "task.ready", payload: { task_id: "a" } }]);
  assert.ok(!dialog(host).open, "M and the button are held too");

  store.board = boardOf([t("a", "ready", { title: "Rate limiter" })]);
  store.setCapabilities([]);
  press(card(host, "a"), "m");
  assert.ok(dialog(host).open, "the card moves again once the page shows its new state");
  stop();
});

test("clicking a menu choice twice before the engine answers sends one command", async () => {
  const { host, stop } = open([t("a", "draft")]);
  card(host, "a").focus();
  press(card(host, "a"), "m");

  const choice = choices(host)[0];
  choice.fire("click");
  choice.fire("click");
  await page.settle();
  assert.equal(sent().length, 1);
  stop();
});

test("the old problem line clears when the menu opens from the button, not only from the key", async () => {
  const refuse = () => ({ status: 409, body: { error: { code: "run_busy", message: "busy" } } });
  const { host, stop } = open([t("a", "ready", { title: "Rate limiter" })], {}, { "/api/v1/commands": refuse });
  card(host, "a").focus();
  press(card(host, "a"), "m");
  choices(host)[1].fire("click");
  await page.settle();
  assert.ok(!problem(host).hidden);

  moveButton(host, "a").fire("click");
  assert.ok(problem(host).hidden);
  assert.ok(dialog(host).open);
  stop();
});

test("when nobody on the team has the task's role the picker says so, with the role's own word", () => {
  const { host, stop } = open([t("a", "ready", { role: "architect" })]);
  card(host, "a").focus();
  press(card(host, "a"), "m");
  choices(host)[0].fire("click");

  assert.ok(dialogText(host).includes("Nobody on the team has the architect role."));
  assert.equal((host.byId("move-start") as TestElement & { disabled: boolean }).disabled, true);
  stop();
});

test("N with nothing to find says so on the page as well as in the live region, and the next key clears it", async () => {
  const { host, stop } = open([t("a", "ready"), t("b", "ready")]);
  card(host, "a").focus();

  press(card(host, "a"), "n");
  await page.settle();
  assert.equal(host.byId("board-notice")!.textContent, "No card on the board needs you.");
  assert.ok(!host.byId("board-notice")!.hidden);
  press(card(host, "a"), "ArrowDown");
  assert.ok(host.byId("board-notice")!.hidden);
  stop();
});
