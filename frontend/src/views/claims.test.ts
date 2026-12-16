import assert from "node:assert/strict";
import { test } from "node:test";

import type { Claim, Goal, Task } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, goal as blankGoal, task as blankTask, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountTasks } from "./tasks.ts";

const page = installPage();

const roster = team("dinesh\tDinesh\tbuilder\ngilfoyle\tGilfoyle\treviewer");

function open(tasks: Task[], claims: Claim[], goals: Goal[] = []) {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: blankTask("new", { title: "Created" }) } }) });
  const store = new Store();
  store.setPersonas(roster);
  store.setCapabilities(["task.create"]);
  store.board = { ...boardOf(tasks), claims };
  store.goals = goals;
  const host = new TestElement("section", page.fake);
  const stop = mountTasks(host as unknown as HTMLElement, store);
  return { store, host, stop };
}

type Field = TestElement & { value: string; checked: boolean };
const field = (host: TestElement, id: string) => host.byId(id) as Field;
const byClass = (host: TestElement, tag: string, name: string) => host.find(tag).filter((node) => node.className.split(" ").includes(name));
const cards = (host: TestElement) => byClass(host, "a", "task-card");
const titleOf = (card: TestElement) => card.find("strong")[0].textContent;
const cardNamed = (host: TestElement, name: string) => cards(host).find((card) => titleOf(card) === name)!;
const chipsOf = (node: TestElement) => node.find("span").filter((span) => span.className === "chip").map((span) => span.textContent);
const toggle = (host: TestElement, on: boolean) => {
  field(host, "board-claims").checked = on;
  field(host, "board-claims").fire("change");
};
const panel = (host: TestElement) => host.byId("board-claims-panel")!;
const t = (id: string, extra: Partial<Task> = {}) => blankTask(id, { title: id, state: "ready", scope: ["internal/**"], ...extra });
const claim = (first: string, second: string, ...patterns: [string, string][]): Claim => ({ first, second, patterns: patterns.map(([a, b]) => ({ first: a, second: b })) });

test("the claims are off by default: no panel, no marks, and a labelled switch that names how many overlaps there are", () => {
  const { host, stop } = open([t("a"), t("b")], [claim("a", "b", ["internal/**", "internal/api/*.go"])]);

  assert.ok(panel(host).hidden);
  assert.ok(chipsOf(cardNamed(host, "a")).every((text) => !text.includes("Overlap")));
  const label = host.find("label").find((candidate) => candidate.getAttribute("for") === "board-claims")!;
  assert.equal(label.textContent, "Show claims (1 overlap)");
  assert.equal(field(host, "board-claims").getAttribute("aria-controls"), "board-claims-panel");
  assert.equal(field(host, "board-claims").getAttribute("type"), "checkbox");
  stop();
});

test("turning the claims on marks both tasks with text and an icon, lists the pair with the patterns in conflict, and announces the count", async () => {
  const { host, stop } = open([t("a", { title: "Add limit" }), t("b", { title: "Tidy api" }), t("c", { title: "Apart", scope: ["cmd/**"] })], [claim("a", "b", ["internal/**", "internal/api/*.go"])]);

  toggle(host, true);

  assert.ok(!panel(host).hidden);
  assert.equal(panel(host).getAttribute("aria-labelledby"), "claims-heading");
  assert.equal(host.byId("claims-heading")!.textContent, "Claims");
  assert.equal(panel(host).getAttribute("aria-label"), null, "one name, from the heading");
  assert.deepEqual(chipsOf(cardNamed(host, "Add limit")), ["Overlap 1"]);
  assert.deepEqual(chipsOf(cardNamed(host, "Tidy api")), ["Overlap 1"]);
  assert.deepEqual(chipsOf(cardNamed(host, "Apart")), [], "a task that overlaps nobody has no mark");
  const mark = cardNamed(host, "Add limit").find("span").find((span) => span.className === "chip")!;
  assert.equal(mark.find("svg")[0].getAttribute("aria-hidden"), "true", "the icon is decoration, the words carry the meaning");
  assert.equal(mark.getAttribute("title"), "Overlaps with Tidy api");
  assert.equal(host.byId("claims-summary")!.textContent, "1 overlap between 2 tasks.");
  const pairs = byClass(panel(host), "ul", "claim-pairs")[0].find("li");
  assert.equal(pairs.length, 1);
  assert.equal(pairs[0].textContent, "Add limit and Tidy api both claim internal/** and internal/api/*.go");
  assert.deepEqual(pairs[0].find("a").map((link) => link.getAttribute("href")), ["#/tasks/a", "#/tasks/b"]);
  await page.settle();
  assert.equal(page.region.textContent, "1 overlap between 2 tasks.");
  stop();
});

test("tasks that overlap in a chain share one mark, and separate overlaps get their own", () => {
  const { host, stop } = open(
    [t("a"), t("b"), t("c"), t("d", { scope: ["docs/**"] }), t("e", { scope: ["docs/*.md"] })],
    [claim("a", "b", ["internal/**", "internal/**"]), claim("b", "c", ["internal/**", "internal/x"]), claim("d", "e", ["docs/**", "docs/*.md"])],
  );

  toggle(host, true);

  assert.deepEqual(["a", "b", "c", "d", "e"].map((id) => chipsOf(cardNamed(host, id))[0]), ["Overlap 1", "Overlap 1", "Overlap 1", "Overlap 2", "Overlap 2"]);
  assert.equal(host.byId("claims-summary")!.textContent, "3 overlaps between 5 tasks.");
  const groups = byClass(panel(host), "li", "claim-group");
  assert.equal(groups.length, 2);
  assert.equal(groups[0].find("li").length, 3, "the mark and the two pairs under it");
  assert.ok(groups[0].textContent.includes("a and b both claim internal/**"), "the same pattern on both sides is said once");
  stop();
});

test("with no overlap the panel says so, and counts the open tasks it could not compare", async () => {
  const { host, stop } = open([t("a"), t("b", { scope: ["cmd/**"] }), t("c", { scope: [] }), t("d", { scope: [], state: "cancelled" }), t("e", { scope: [], kind: "research" })], []);

  toggle(host, true);

  assert.equal(host.byId("claims-empty")!.textContent, "No two open tasks claim the same files. 1 open task has no file patterns, so it is not checked.");
  await page.settle();
  assert.equal(page.region.textContent, "No overlapping claims.");
  assert.equal(host.byId("claims-summary"), null);
  stop();
});

test("turning the claims off hides the panel and the marks and announces it", async () => {
  const { host, stop } = open([t("a"), t("b")], [claim("a", "b", ["internal/**", "internal/api/*.go"])]);
  toggle(host, true);

  toggle(host, false);

  assert.ok(panel(host).hidden);
  assert.deepEqual(chipsOf(cardNamed(host, "a")), []);
  await page.settle();
  assert.equal(page.region.textContent, "Claims hidden.");
  stop();
});

test("a claim that names a task the page does not know is left out", () => {
  const { host, stop } = open([t("a")], [claim("a", "ghost", ["internal/**", "internal/**"])]);

  toggle(host, true);

  assert.equal(host.byId("claims-summary"), null);
  assert.deepEqual(chipsOf(cardNamed(host, "a")), []);
  stop();
});

test("a task of a goal carries the mark in its goal group too", () => {
  const goal = blankGoal("gl", { project_id: "p", brief: "Ship it", tasks: [{ task_id: "g1", key: "g1", title: "g1", state: "active", persona_id: "", kind: "code", attempts: 1, attention: "" }] });
  const { host, stop } = open([t("g1", { goal_id: "gl", state: "active" }), t("solo")], [claim("g1", "solo", ["internal/**", "internal/**"])], [goal]);

  toggle(host, true);

  assert.ok(chipsOf(byClass(host, "section", "goal-group")[0]).includes("Overlap 1"));
  assert.deepEqual(chipsOf(cardNamed(host, "solo")), ["Overlap 1"]);
  stop();
});

test("a chip title names at most three partners and counts the rest", () => {
  const ids = ["a", "b", "c", "d", "e", "f"];
  const { host, stop } = open(ids.map((id) => t(id, { title: id.toUpperCase() })), ids.slice(1).map((id) => claim("a", id, ["internal/**", "internal/**"])));

  toggle(host, true);

  const titleOfChip = (name: string) => cardNamed(host, name).find("span").find((span) => span.className === "chip")!.getAttribute("title");
  assert.equal(titleOfChip("A"), "Overlaps with B, C, D and 2 more");
  assert.equal(titleOfChip("B"), "Overlaps with A");
  stop();
});

test("a group lists at most fifty pairs and says how many more there are", () => {
  const ids = Array.from({ length: 12 }, (_, index) => `t${index}`);
  const claims: Claim[] = [];
  for (let i = 0; i < ids.length; i++) for (let j = i + 1; j < ids.length; j++) claims.push(claim(ids[i], ids[j], ["internal/**", "internal/**"]));
  const { host, stop } = open(ids.map((id) => t(id)), claims);

  toggle(host, true);

  const pairs = byClass(panel(host), "ul", "claim-pairs")[0].find("li");
  assert.equal(pairs.length, 51, "fifty pairs and the line that counts the rest");
  assert.equal(pairs[50].textContent, "and 16 more pairs");
  assert.equal(host.byId("claims-summary")!.textContent, "66 overlaps between 12 tasks.");
  stop();
});

test("when the engine says there were too many scopes to compare the panel says so and no card is marked", async () => {
  page.reset({});
  const store = new Store();
  store.setPersonas(roster);
  store.board = { ...boardOf([t("a"), t("b")]), claims: [], claims_too_many: true };
  const host = new TestElement("section", page.fake);
  const stop = mountTasks(host as unknown as HTMLElement, store);

  toggle(host, true);

  assert.ok(host.byId("claims-too-many")!.textContent.startsWith("Too many scopes to compare."));
  assert.equal(host.byId("claims-empty"), null, "it does not claim there is no overlap");
  assert.equal(host.byId("claims-summary"), null);
  assert.deepEqual(chipsOf(cardNamed(host, "a")), []);
  const label = host.find("label").find((candidate) => candidate.getAttribute("for") === "board-claims")!;
  assert.equal(label.textContent, "Show claims (too many scopes to compare)");
  await page.settle();
  assert.ok(page.region.textContent.startsWith("Too many scopes to compare."));
  stop();
});

test("a refreshed board keeps the switch on and updates the marks and the list", () => {
  const { store, host, stop } = open([t("a"), t("b")], [claim("a", "b", ["internal/**", "internal/**"])]);
  toggle(host, true);

  store.board = { ...boardOf([t("a"), t("b")]), claims: [] };
  store.setPersonas(roster);

  assert.ok(field(host, "board-claims").checked);
  assert.deepEqual(chipsOf(cardNamed(host, "a")), []);
  assert.ok(host.byId("claims-empty"));
  assert.equal(field(host, "board-claims").getAttribute("aria-controls"), "board-claims-panel");
  stop();
});

test("a card shows its work type and size as chips and its owner by name", () => {
  const { host, stop } = open([t("a", { work_type: "fix", size: "XL", owner: "dinesh" }), t("b")], []);

  assert.deepEqual(chipsOf(cardNamed(host, "a")), ["Type: Fix", "Size XL"]);
  assert.ok(cardNamed(host, "a").textContent.includes("Owner: Dinesh"));
  assert.deepEqual(chipsOf(cardNamed(host, "b")), []);
  assert.ok(!cardNamed(host, "b").textContent.includes("Owner"));
  stop();
});

test("the filters narrow the board by work type, owner and size, and clearing them brings every task back", () => {
  const { host, stop } = open(
    [t("a", { work_type: "fix", owner: "dinesh", size: "S" }), t("b", { work_type: "feature", owner: "gilfoyle", size: "XL" }), t("c")],
    [],
  );
  const shown = () => cards(host).map(titleOf);
  const choose = (id: string, value: string) => {
    field(host, id).value = value;
    field(host, id).fire("change");
  };

  choose("board-work-type", "fix");
  assert.deepEqual(shown(), ["a"]);
  choose("board-work-type", "");
  choose("board-owner", "gilfoyle");
  assert.deepEqual(shown(), ["b"]);
  choose("board-owner", "");
  choose("board-size", "XL");
  assert.deepEqual(shown(), ["b"]);
  assert.equal(host.byId("board-summary")!.textContent, "1 filter on. Showing 1 of 3 tasks.");
  choose("board-size", "S");
  choose("board-work-type", "feature");
  assert.deepEqual(shown(), []);
  host.byId("board-clear")!.fire("click");
  assert.deepEqual(shown(), ["a", "b", "c"]);
  for (const id of ["board-work-type", "board-owner", "board-size"]) {
    assert.ok(host.find("label").some((label) => label.getAttribute("for") === id), `${id} has a label`);
    assert.equal(field(host, id).value, "");
  }
  stop();
});

test("the owner filter lists only owners that hold a task, by name", () => {
  const { host, stop } = open([t("a", { owner: "dinesh" }), t("b")], []);

  assert.deepEqual(field(host, "board-owner").find("option").map((option) => option.textContent), ["Any owner", "Dinesh"]);
  stop();
});

test("the new task form offers the three optional fields with labels and sends only the ones that are chosen", async () => {
  const { host, stop } = open([t("a")], []);
  for (const id of ["task-work-type", "task-owner", "task-size"]) {
    assert.ok(host.find("label").some((label) => label.getAttribute("for") === id), `${id} has a label`);
    assert.equal(field(host, id).value, "");
  }
  assert.deepEqual(field(host, "task-work-type").find("option").map((option) => option.textContent), ["No type", "Feature", "Fix", "Refactor", "Tests", "Chore", "Spike"]);
  assert.deepEqual(field(host, "task-size").find("option").map((option) => option.textContent), ["No size", "S", "M", "L", "XL"]);
  assert.deepEqual(field(host, "task-owner").find("option").map((option) => option.textContent), ["No owner", "Dinesh (Builder)"]);
  field(host, "task-title").value = "New one";
  field(host, "task-objective").value = "It works";
  field(host, "task-criteria").value = "It passes";

  host.find("form")[0].fire("submit");
  await page.settle();

  const plain = JSON.parse(page.commands()[0].body) as { type: string; payload: Record<string, unknown> };
  assert.equal(plain.type, "task.create");
  for (const name of ["work_type", "owner", "size"]) assert.ok(!(name in plain.payload), `${name} is left out when nothing is chosen`);

  field(host, "task-work-type").value = "docs";
  field(host, "task-owner").value = "dinesh";
  field(host, "task-size").value = "XL";
  host.find("form")[0].fire("submit");
  await page.settle();

  const labelled = JSON.parse(page.commands()[1].body) as { payload: Record<string, unknown> };
  assert.equal(labelled.payload.work_type, "docs");
  assert.equal(labelled.payload.owner, "dinesh");
  assert.equal(labelled.payload.size, "XL");
  assert.notEqual(page.commands()[0].key, page.commands()[1].key, "a different request is a different attempt");
  stop();
});

test("a claim that has more patterns than were sent says how many more", () => {
  const { host, stop } = open([t("a"), t("b")], [{ ...claim("a", "b", ["internal/**", "internal/x.go"]), more: 3 }]);

  toggle(host, true);

  const pairs = byClass(panel(host), "ul", "claim-pairs")[0].find("li");
  assert.equal(pairs[0].textContent, "a and b both claim internal/** and internal/x.go and 3 more patterns");
  stop();
});

test("the claims are not worked out while the switch is off, and once per board while it is on", () => {
  const { store, host, stop } = open([t("a"), t("b")], []);
  let worked = 0;
  const claims = [claim("a", "b", ["internal/**", "internal/**"])];
  Object.assign(claims, { filter: () => { worked++; return []; } });
  store.board = { ...boardOf([t("a"), t("b")]), claims };
  for (let i = 0; i < 4; i++) store.setPersonas(roster);

  assert.equal(worked, 0, "nothing is compared or listed with the switch off");
  assert.equal(host.find("label").find((candidate) => candidate.getAttribute("for") === "board-claims")!.textContent, "Show claims (1 overlap)");

  toggle(host, true);
  const once = worked;
  for (let i = 0; i < 4; i++) store.setPersonas(roster);

  assert.equal(once, 1);
  assert.equal(worked, once, "the same board is not worked out again");
  stop();
});
