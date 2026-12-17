import assert from "node:assert/strict";
import { test } from "node:test";

import type { Board, Goal, Task } from "../api.ts";
import { noFilters } from "../board.ts";
import { Store } from "../store.ts";
import { boardOf, goal as blankGoal, task as blankTask, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountTasks } from "./tasks.ts";

const page = installPage();

const roster = team("dinesh\tDinesh\tbuilder\ngilfoyle\tGilfoyle\treviewer");
const withTwoProjects = (board: Board): Board => ({ ...board, projects: [board.projects[0], { ...board.projects[0], id: "q", name: "Other" }] });

function open(tasks: Task[], goals: Goal[] = []) {
  page.reset({});
  const store = new Store();
  store.setPersonas(roster);
  store.setCapabilities(["task.create"]);
  store.board = withTwoProjects(boardOf(tasks));
  store.goals = goals;
  const host = new TestElement("section", page.fake);
  const stop = mountTasks(host as unknown as HTMLElement, store);
  return { store, host, stop };
}

const byClass = (host: TestElement, tag: string, name: string) => host.find(tag).filter((node) => node.className.split(" ").includes(name));
const columns = (host: TestElement) => byClass(host, "section", "column");
const column = (host: TestElement, name: string) => columns(host).find((node) => node.getAttribute("aria-label")?.endsWith(name))!;
const cards = (node: TestElement) => byClass(node, "a", "task-card");
const titleOf = (card: TestElement) => card.find("strong")[0].textContent;
const titlesIn = (node: TestElement) => cards(node).map(titleOf);
const cardNamed = (host: TestElement, name: string) => cards(host).find((card) => titleOf(card) === name)!;
const field = (host: TestElement, id: string) => host.byId(id) as TestElement & { value: string; checked: boolean };
const choose = (host: TestElement, id: string, value: string) => {
  field(host, id).value = value;
  field(host, id).fire("change");
};
const needsSwitch = (host: TestElement, on: boolean) => {
  field(host, "board-needs-you").checked = on;
  field(host, "board-needs-you").fire("change");
};
const drawer = (host: TestElement) => byClass(host, "details", "off-board")[0];
const chipsOf = (node: TestElement) => node.find("span").filter((span) => span.className === "chip").map((span) => span.textContent);
const empty = (host: TestElement) => byClass(host, "div", "empty-state")[0];
const t = (id: string, state: Task["state"], extra: Partial<Task> = {}) => blankTask(id, { state, title: id, ...extra });
const inGoal = (id: string, state: Task["state"], extra: Partial<Task> = {}) => t(id, state, { goal_id: "gl", project_id: "q", ...extra });
const goalOf = (...ids: [string, Task["state"]][]) =>
  blankGoal("gl", { project_id: "q", brief: "Ship it", tasks: ids.map(([id, state]) => ({ task_id: id, key: id, title: id, state, persona_id: "", kind: "code", attempts: 1, attention: "" })) });

test("with no filter every task shows in its column, and deferred, frozen and cancelled ones wait in a closed drawer with counts", () => {
  const { host, stop } = open([t("a", "draft"), t("b", "ready"), t("c", "verified"), t("d", "deferred"), t("e", "frozen", { frozen: "three gate failures in a row", attention: "frozen" }), t("f", "cancelled"), t("g", "cancelled")]);

  assert.deepEqual(columns(host).map((node) => node.find("h2")[0].textContent.replace(/\d+$/, "").trim()), ["Planning", "Ready", "Working", "Checking", "Needs changes", "Ready to push", "Done"]);
  assert.deepEqual(titlesIn(column(host, "Planning")), ["a"], "a deferred task is not planning");
  assert.deepEqual(titlesIn(column(host, "Ready")), ["b"]);
  assert.deepEqual(titlesIn(column(host, "Ready to push")), ["c"]);
  const off = drawer(host);
  assert.ok(!off.hidden);
  assert.ok(!off.attributes.has("open"), "closed by default");
  assert.ok(off.find("summary")[0].textContent.startsWith("Off the board"));
  assert.deepEqual(chipsOf(off.find("summary")[0]), ["1 deferred", "1 frozen", "2 cancelled", "1 needs you"]);
  assert.deepEqual(off.find("li").map((row) => row.find("strong")[0].textContent), ["d", "e", "f", "g"]);
  assert.ok(off.find("li")[1].textContent.includes("Three gate failures in a row"));
  assert.equal(field(host, "board-summary").textContent, "7 tasks.");
  stop();
});

test("the Done column shows the 12 most recent tasks and a control for the rest, and its heading counts all of them", () => {
  const done = Array.from({ length: 15 }, (_, index) => t(`d${String(index).padStart(2, "0")}`, "done", { state_since: `2026-12-${String(index + 1).padStart(2, "0")}T10:00:00Z` }));
  const { host, stop } = open(done);

  const col = () => column(host, "Done");
  assert.equal(col().find("h2")[0].textContent.replace(/\D+/g, ""), "15");
  assert.equal(cards(col()).length, 12);
  assert.deepEqual(titlesIn(col()).slice(0, 2), ["d14", "d13"], "newest first");
  assert.ok(!titlesIn(col()).includes("d00"));
  const more = host.byId("done-more-all")!;
  assert.equal(more.textContent, "Show 3 more");

  more.fire("click");
  assert.equal(cards(col()).length, 15);
  assert.equal(host.byId("done-more-all")!.textContent, "Show fewer");

  host.byId("done-more-all")!.fire("click");
  assert.equal(cards(col()).length, 12);
  stop();
});

test("the Done column of the goals board is capped the same way", () => {
  const done = Array.from({ length: 14 }, (_, index) => inGoal(`g${String(index).padStart(2, "0")}`, "done", { state_since: `2026-12-${String(index + 1).padStart(2, "0")}T10:00:00Z` }));
  page.reset({});
  const store = new Store();
  store.setPersonas(roster);
  store.board = withTwoProjects(boardOf(done));
  store.goals = [goalOf(...done.map((task) => [task.id, "done"] as [string, Task["state"]]))];
  const host = new TestElement("section", page.fake);
  const stop = mountTasks(host as unknown as HTMLElement, store, undefined, undefined, undefined, { filters: { ...noFilters, goals: "board" }, create: false });

  const col = () => columns(host).find((node) => node.getAttribute("aria-label") === "Done")!;
  assert.equal(cards(col()).length, 12);
  assert.equal(host.byId("done-more-goal-board")!.textContent, "Show 2 more");
  stop();
});

test("a Done column within the limit has no control, and the page marks itself as the wide board while it is mounted", () => {
  const { host, stop } = open([t("a", "done"), t("b", "done")]);

  assert.equal(host.byId("done-more-all"), null);
  assert.equal(host.getAttribute("data-page"), "board");
  stop();
  assert.equal(host.getAttribute("data-page"), null);
});

test("with nothing off the board the drawer is hidden, and with no tasks there is no filter bar", () => {
  const some = open([t("a", "ready")]);
  assert.ok(drawer(some.host).hidden);
  some.stop();

  const none = open([]);
  assert.ok(byClass(none.host, "div", "board-filters")[0].hidden);
  assert.equal(columns(none.host).length, 7, "the empty columns still show as before");
  assert.ok(empty(none.host).hidden, "an empty board is not a filtered-empty one");
  none.stop();
});

const reported = (ids: string[], met: string[]) => ids.map((id) => ({ criterion: id, met: met.includes(id), evidence: `evidence for ${id}` }));

test("a card shows its check chip once the task is being checked, and not before", () => {
  const criteria = [{ id: "c1", text: "one" }, { id: "c2", text: "two" }];
  const checklist = reported(["c1", "c2"], ["c1"]);
  const { host, stop } = open([t("a", "changes_requested", { criteria, checklist }), t("b", "ready", { criteria, checklist }), t("c", "verified", { criteria, checklist: reported(["c1", "c2"], ["c1", "c2"]) })]);

  assert.deepEqual(chipsOf(cardNamed(host, "a")), ["1 of 2 criteria met"]);
  assert.deepEqual(chipsOf(cardNamed(host, "b")), [], "a ready task keeps an old checklist but is not being checked");
  assert.deepEqual(chipsOf(cardNamed(host, "c")), ["2 of 2 criteria met"]);
  stop();
});

test("a task of a goal stays in its goal group, with size and checks, and not on the columns", () => {
  const criteria = [{ id: "c", text: "x" }];
  const { host, stop } = open([inGoal("g1", "verifying", { size: "S", criteria, checklist: reported(["c"], ["c"]) }), t("solo", "ready")], [goalOf(["g1", "verifying"])]);

  assert.deepEqual(cards(host).map(titleOf), ["solo"]);
  const group = byClass(host, "section", "goal-group")[0];
  assert.ok(group.textContent.includes("g1"));
  assert.ok(chipsOf(group).includes("Size S"));
  assert.ok(chipsOf(group).includes("1 of 1 criteria met"));
  stop();
});

test("each filter narrows the board and the goal groups, and says how many tasks are shown", () => {
  const { host, stop } = open(
    [
      t("a", "ready", { project_id: "p", persona_id: "dinesh", kind: "code" }),
      t("b", "ready", { project_id: "q", persona_id: "dinesh", kind: "document" }),
      t("c", "ready", { project_id: "q", persona_id: "gilfoyle", kind: "research" }),
      inGoal("w", "active", { persona_id: "gilfoyle", kind: "code" }),
    ],
    [goalOf(["w", "active"])],
  );
  const shown = () => cards(host).map(titleOf);
  const groups = () => byClass(host, "section", "goal-group").length;

  assert.deepEqual(shown(), ["a", "b", "c"]);
  assert.equal(groups(), 1);

  choose(host, "board-project", "p");
  assert.deepEqual(shown(), ["a"]);
  assert.equal(groups(), 0, "a goal with no matching task shows no group");
  assert.equal(field(host, "board-summary").textContent, "1 filter on. Showing 1 of 4 tasks.");

  choose(host, "board-project", "q");
  choose(host, "board-persona", "gilfoyle");
  assert.deepEqual(shown(), ["c"]);
  assert.equal(groups(), 1, "a task of a goal answers to the same filters");

  choose(host, "board-kind", "research");
  assert.deepEqual(shown(), ["c"]);
  assert.equal(groups(), 0);

  choose(host, "board-kind", "document");
  assert.deepEqual(shown(), [], "gilfoyle holds no document");
  stop();
});

test("the personas offered are those holding a task, and the projects are the board's", () => {
  const { host, stop } = open([t("a", "active", { persona_id: "dinesh" })]);

  const options = (id: string) => host.byId(id)!.find("option").map((option) => option.textContent);
  assert.deepEqual(options("board-persona"), ["Anyone", "Dinesh"]);
  assert.deepEqual(options("board-project"), ["Any project", "Demo", "Other"]);
  assert.deepEqual(options("board-kind"), ["Any kind", "Code", "Document", "Research"]);
  stop();
});

test("Needs you only keeps what waits for the owner, and its count follows the other filters", () => {
  const { host, stop } = open([t("a", "ready", { attention: "blocked" }), t("b", "verified"), t("c", "ready"), t("d", "ready", { project_id: "q", waiting_needs_you: true, waiting: "a question" })]);
  const label = () => field(host, "board-needs-you").parent!.textContent;

  assert.ok(label().includes("Needs you only (3)"), label());
  needsSwitch(host, true);
  assert.deepEqual(cards(host).map(titleOf).sort(), ["a", "b", "d"]);
  choose(host, "board-project", "p");
  assert.deepEqual(cards(host).map(titleOf).sort(), ["a", "b"]);
  assert.ok(label().includes("Needs you only (2)"), label());
  stop();
});

test("when no task matches the page says so, hides the board, and Clear filters brings every task back and moves the focus to the first filter", () => {
  const { host, stop } = open([t("a", "ready", { project_id: "p" }), t("b", "ready", { project_id: "p" })]);

  choose(host, "board-project", "q");
  assert.ok(!empty(host).hidden);
  assert.ok(empty(host).textContent.startsWith("No tasks match these filters"));
  assert.ok(byClass(host, "div", "board")[0].hidden);
  assert.ok(drawer(host).hidden);
  assert.equal(field(host, "board-summary").textContent, "1 filter on. Showing 0 of 2 tasks.");

  host.byId("board-clear")!.fire("click");
  assert.ok(empty(host).hidden);
  assert.ok(!byClass(host, "div", "board")[0].hidden);
  assert.deepEqual(cards(host).map(titleOf), ["a", "b"]);
  assert.equal(page.fake.activeElement, host.byId("board-project"));
  assert.equal(field(host, "board-project").value, "");
  stop();
});

test("grouping by project puts the columns under each project's name, and grouping by none puts them back", () => {
  const { host, stop } = open([t("a", "ready", { project_id: "p" }), t("b", "active", { project_id: "q" }), t("c", "ready", { project_id: "q" })]);

  choose(host, "board-group", "project");
  assert.deepEqual(host.find("h3").map((node) => node.textContent), ["Demo", "Other"]);
  const boards = byClass(host, "div", "board");
  assert.deepEqual(boards.map((board) => titlesIn(board).sort()), [["a"], ["b", "c"]]);
  assert.ok(columns(host).every((node) => node.getAttribute("aria-label")!.includes(", ")), "a column says which project it is in");
  assert.equal(host.find("h4").length, 14);

  choose(host, "board-group", "none");
  assert.equal(host.find("h3").length, 0);
  assert.equal(columns(host).length, 7);
  assert.deepEqual(cards(host).map(titleOf).sort(), ["a", "b", "c"]);
  stop();
});

test("a snapshot refresh that moves a card keeps the keyboard on that card, and keeps the keyboard on a filter", () => {
  const { store, host, stop } = open([t("a", "ready"), t("b", "ready")]);

  cardNamed(host, "b").focus();
  store.board = withTwoProjects(boardOf([t("a", "ready"), t("b", "active")]));
  store.setCapabilities(["task.create"]);
  assert.equal(page.fake.activeElement, cardNamed(host, "b"), "the focus followed the card to Working");
  assert.ok(column(host, "Working").contains(cardNamed(host, "b")));

  const filter = host.byId("board-kind")!;
  filter.focus();
  store.board = withTwoProjects(boardOf([t("a", "ready"), t("b", "verifying")]));
  store.setCapabilities([]);
  assert.equal(page.fake.activeElement, filter);
  stop();
});

test("the drawer keeps its open state when the board refreshes", () => {
  const { store, host, stop } = open([t("d", "deferred")]);
  const off = drawer(host);

  off.setAttribute("open", "");
  store.board = withTwoProjects(boardOf([t("d", "deferred"), t("e", "cancelled")]));
  store.setCapabilities([]);
  assert.equal(drawer(host), off, "the same element, so the browser keeps it open");
  assert.ok(off.attributes.has("open"));
  assert.deepEqual(chipsOf(off.find("summary")[0]), ["1 deferred", "1 cancelled"]);
  stop();
});

test("while a filter is set an empty column says no task matches, and without one it keeps its own words", () => {
  const { host, stop } = open([t("a", "ready", { persona_id: "dinesh" })]);
  const words = () => column(host, "Working").find("p")[0].textContent;

  assert.equal(words(), "No task here is being worked on.");
  choose(host, "board-persona", "dinesh");
  assert.equal(words(), "No matching tasks.");
  stop();
});

test("grouping by project keeps a Single tasks heading above the groups, and says so when there is nothing to group", () => {
  const { host, stop } = open([t("a", "ready", { project_id: "p" })]);
  const title = () => host.find("h2").find((node) => node.textContent.startsWith("Single tasks"))!;

  assert.ok(title().hidden, "with no goal the plain board needs no heading");
  choose(host, "board-group", "project");
  assert.ok(!title().hidden);
  assert.equal(host.find("h3").length, 1);

  const { host: bare, stop: stopBare } = open([t("d", "deferred")]);
  choose(bare, "board-group", "project");
  assert.ok(bare.find("p").some((node) => node.textContent === "No single tasks to group by project."));
  assert.equal(bare.find("h3").length, 0);
  stop();
  stopBare();
});

test("Clear filters says how many tasks are shown again", async () => {
  const { host, stop } = open([t("a", "ready", { project_id: "p" }), t("b", "ready", { project_id: "p" })]);

  choose(host, "board-project", "q");
  host.byId("board-clear")!.fire("click");
  await page.settle();
  assert.equal(page.region.textContent, "2 tasks.");
  stop();
});

const taskTitles = (node: TestElement) => node.find("a").filter((link) => link.getAttribute("href")?.startsWith("#/tasks/") === true).map((link) => (link.className === "task-card" ? titleOf(link) : link.textContent));

test("a goal can be chosen as a filter, and the page opens already filtered when it is given one", () => {
  const goals = [goalOf(["b", "active"]), blankGoal("g2", { project_id: "q", brief: "Second goal\nmore", tasks: [] })];
  const { host, store, stop } = open([t("a", "active"), inGoal("b", "active"), inGoal("c", "active", { goal_id: "g2" })], goals);
  const options = (id: string) => host.byId(id)!.find("option").map((option) => option.textContent);

  assert.deepEqual(options("board-goal"), ["Any goal", "Ship it", "Second goal"]);
  assert.deepEqual(taskTitles(host).sort(), ["a", "b", "c"]);
  choose(host, "board-goal", "g2");
  assert.deepEqual(taskTitles(host), ["c"]);
  assert.equal(field(host, "board-summary").textContent, "1 filter on. Showing 1 of 3 tasks.");
  stop();

  const filtered = new TestElement("section", page.fake);
  const stopFiltered = mountTasks(filtered as unknown as HTMLElement, store, undefined, undefined, undefined, { filters: { ...noFilters, goal: "gl" }, create: false });
  assert.deepEqual(taskTitles(filtered), ["b"]);
  assert.equal(field(filtered, "board-goal").value, "gl");
  stopFiltered();
});

test("the filters are kept in the address as they change, and the Clear filters button appears only while one is on", async () => {
  const replaced: string[] = [];
  const saved = { history: (globalThis as { history?: unknown }).history, location: (globalThis as { location?: unknown }).location };
  const where = { hash: "#/tasks" };
  (globalThis as { history?: unknown }).history = { replaceState: (_state: unknown, _title: string, hash: string) => void (replaced.push(hash), (where.hash = hash)) };
  (globalThis as { location?: unknown }).location = where;
  try {
    const goals = [goalOf(["b", "active"])];
    const { host, stop } = open([t("a", "active"), inGoal("b", "active")], goals);
    assert.equal(host.byId("board-clear-all")!.hidden, true);
    choose(host, "board-goal", "gl");
    assert.deepEqual(replaced, ["#/tasks?goal=gl"]);
    assert.equal(host.byId("board-clear-all")!.hidden, false);
    host.byId("board-clear-all")!.fire("click");
    await page.settle();
    assert.deepEqual(replaced, ["#/tasks?goal=gl", "#/tasks"]);
    assert.equal(host.byId("board-clear-all")!.hidden, true);
    stop();
  } finally {
    (globalThis as { history?: unknown }).history = saved.history;
    (globalThis as { location?: unknown }).location = saved.location;
  }
});

test("the tasks of goals can be shown as columns by stage, each card showing only its own title and facts, and the list comes back with the same switch", () => {
  const { host, stop } = open([inGoal("a", "ready"), inGoal("b", "active"), inGoal("c", "deferred"), t("s", "ready")], [goalOf(["a", "ready"], ["b", "active"], ["c", "deferred"])]);
  assert.equal(columns(host).length, 7, "only the single tasks have columns at first");
  assert.equal(field(host, "goal-view-list").checked, true);

  field(host, "goal-view-board").checked = true;
  field(host, "goal-view-board").fire("change");
  const goalBoard = byClass(host, "div", "goal-board")[0];
  const goalColumns = byClass(goalBoard, "section", "column");
  assert.deepEqual(goalColumns.map((node) => node.getAttribute("aria-label")), ["Planning", "Ready", "Working", "Checking", "Needs changes", "Ready to push", "Done"]);
  assert.deepEqual(titlesIn(goalColumns[1]), ["a"]);
  assert.deepEqual(titlesIn(goalColumns[2]), ["b"]);
  assert.equal(goalColumns[1].textContent.includes("Ship it"), false, "the card does not repeat the goal's long brief");
  assert.ok(goalBoard.textContent.includes("1 task is deferred, frozen or cancelled"));
  assert.equal(host.find("button").some((node) => node.className.includes("card-move") && goalBoard.contains(node)), false, "goal tasks have no Move to menu");
  assert.equal(byClass(host, "div", "goal-groups").length, 0);

  field(host, "goal-view-list").checked = true;
  field(host, "goal-view-list").fire("change");
  assert.equal(byClass(host, "div", "goal-board").length, 0);
  assert.equal(byClass(host, "section", "goal-group").length, 1);
  stop();
});

test("the New task form groups each label with its control in a field, and the short fields share one grid", () => {
  const { host, stop } = open([t("a", "draft")]);
  const form = host.byId("task-form")!;

  assert.ok(form.className.split(" ").includes("task-form"));
  const fields = byClass(form, "div", "field");
  const labelled = ["task-project", "task-title", "task-objective", "task-criteria", "task-constraints", "task-scope", "task-work-type", "task-owner", "task-size", "task-review"];
  for (const id of labelled) {
    const group = field(host, id).parent!;
    assert.ok(fields.includes(group), `${id} sits in a field`);
    assert.equal(group.find("label")[0].getAttribute("for"), id, `${id} keeps its label`);
  }
  const grids = byClass(form, "div", "field-grid");
  assert.equal(grids.length, 1);
  assert.deepEqual(byClass(grids[0], "div", "field").map((group) => group.find("label")[0].getAttribute("for")), ["task-work-type", "task-owner", "task-size", "task-review"]);
  assert.equal(form.find("button").filter((button) => button.className.split(" ").includes("primary")).length, 1);
  stop();
});
