import assert from "node:assert/strict";
import { test } from "node:test";

import type { Goal, PlanItem, TaskState } from "./api.ts";
import { EXIT_ID } from "./dungeonlayout.ts";
import { dungeonOf, endsPublished, roomLabel, summaryOf, type RoomTask } from "./dungeonstate.ts";

const item = (key: string, deps: string[] = [], kind: PlanItem["kind"] = "code"): PlanItem => ({
  key, title: `Task ${key}`, objective: "", criteria: [], constraints: [], scope: [], size: "S", role: "builder", kind, depends_on: [], depends_on_keys: deps, task_id: `id-${key}`,
});
const task = (state: TaskState, extra: Partial<RoomTask> = {}): RoomTask => ({ state, persona_id: "p1", attention: "", waiting_needs_you: false, ...extra });
const goalOf = (state: Goal["state"], items: PlanItem[], extra: Partial<Goal> = {}) =>
  ({ state, plan: { rationale: "", items }, published: false, folder_roots: [], tasks: [], ...extra }) as Pick<Goal, "state" | "plan" | "published" | "folder_roots" | "tasks">;
const build = (goal: ReturnType<typeof goalOf>, tasks: Record<string, RoomTask>, publishes = false) => dungeonOf(goal, (id) => tasks[id.replace("id-", "")], (id) => `Person ${id}`, publishes);
const stateOf = (input: ReturnType<typeof build>, id: string) => input.views.find((view) => view.id === id)!.state;

test("a running goal shows each task's state and only the person at work", () => {
  const input = build(goalOf("running", [item("a"), item("b", ["a"]), item("c", ["a"]), item("d", ["b", "c"]), item("e"), item("f", ["e"])]), {
    a: task("done"), b: task("active"), c: task("verifying"), d: task("ready"), e: task("changes_requested"), f: task("draft"),
  });
  assert.deepEqual(["a", "b", "c", "d", "e", "f"].map((id) => stateOf(input, id)), ["cleared", "working", "checking", "waiting", "sent_back", "waiting"]);
  assert.equal(input.views.find((view) => view.id === "b")!.person, "Person p1");
  assert.equal(input.views.filter((view) => view.personId !== "").length, 1);
  assert.equal(stateOf(input, EXIT_ID), "closed");
});

test("a ready task whose dependencies are all cleared is a lit empty room", () => {
  const input = build(goalOf("running", [item("a"), item("b", ["a"])]), { a: task("verified"), b: task("ready") });
  assert.equal(stateOf(input, "b"), "ready");
});

test("attention and freezes win over the task's own state", () => {
  const input = build(goalOf("running", [item("a"), item("b"), item("c"), item("d")]), {
    a: task("active", { attention: "blocked" }), b: task("ready", { waiting_needs_you: true }), c: task("active", { attention: "frozen" }), d: task("frozen"),
  });
  assert.deepEqual(["a", "b", "c", "d"].map((id) => stateOf(input, id)), ["needs_you", "needs_you", "frozen", "frozen"]);
  assert.equal(input.views.filter((view) => view.personId !== "").length, 0);
});

test("the push room is closed while the goal runs, open when ready, pushed when shipped", () => {
  const items = [item("a")];
  const done = { a: task("done") };
  assert.equal(stateOf(build(goalOf("running", items), done), EXIT_ID), "closed");
  const open = build(goalOf("ready_to_ship", items), done);
  assert.equal(stateOf(open, EXIT_ID), "open");
  assert.match(open.views.at(-1)!.label, /waiting for you to push/);
  const shipped = build(goalOf("shipped", items), done);
  assert.equal(stateOf(shipped, EXIT_ID), "done");
  assert.equal(shipped.views.at(-1)!.title, "Pushed");
});

test("a goal that ends published says publish, not push", () => {
  const items = [item("a", [], "research")];
  const done = { a: task("done") };
  assert.equal(build(goalOf("running", items), done, true).views.at(-1)!.title, "Publish");
  assert.equal(build(goalOf("shipped", items, { published: true }), done, true).views.at(-1)!.title, "Published");
  assert.equal(build(goalOf("shipped", items, { published: true, folder_roots: ["/x"] }), done, true).views.at(-1)!.title, "Done");
  assert.match(build(goalOf("ready_to_ship", items), done, true).views.at(-1)!.label, /publish/);
});

test("which goals end published", () => {
  assert.equal(endsPublished([{ kind: "research", state: "active" }], [{ kind: "repository" }]), true);
  assert.equal(endsPublished([{ kind: "code", state: "active" }], [{ kind: "folder" }]), true);
  assert.equal(endsPublished([{ kind: "code", state: "active" }, { kind: "research", state: "active" }], [{ kind: "repository" }]), false);
  assert.equal(endsPublished([], []), false);
});

test("a proposed or planning goal shows its plan as undiscovered rooms", () => {
  const items = [item("a"), item("b", ["a"])];
  for (const state of ["proposed", "planning"] as const) {
    const input = build(goalOf(state, items), {});
    assert.deepEqual(input.views.map((view) => view.state), ["undiscovered", "undiscovered", "undiscovered"]);
    assert.ok(input.planned);
  }
});

test("a goal still planning with no plan has three unnamed dark rooms", () => {
  const input = build(goalOf("planning", []), {});
  assert.equal(input.planned, false);
  assert.equal(input.items.length, 3);
  assert.match(summaryOf(input, "planning"), /still planning/);
});

test("the summary counts what is in each state and says where the push stands", () => {
  const input = build(goalOf("running", [item("a"), item("b"), item("c"), item("d"), item("e"), item("f"), item("g")]), {
    a: task("done"), b: task("done"), c: task("verified"), d: task("active"), e: task("ready", { waiting_needs_you: false }), f: task("draft"), g: task("draft"),
  });
  assert.equal(summaryOf(input, "running"), "Map of 7 tasks: 3 cleared, 1 working, 1 ready to start, 2 waiting, push closed");
  assert.equal(summaryOf(build(goalOf("ready_to_ship", [item("a")]), { a: task("done") }), "ready_to_ship"), "Map of 1 task: 1 cleared, push open, waiting for you");
  assert.equal(summaryOf(build(goalOf("shipped", [item("a")]), { a: task("done") }), "shipped"), "Map of 1 task: 1 cleared, pushed");
  assert.equal(summaryOf(build(goalOf("proposed", [item("a"), item("b")]), {}), "proposed"), "Map of 2 tasks: the plan is not approved yet, nothing has started.");
});

test("a room's spoken label names the task, its kind, its state and who works on it", () => {
  const input = build(goalOf("running", [item("a", [], "document")]), { a: task("active") });
  assert.equal(roomLabel(input.views[0]), "Task a, Document task, Working, Person p1 is working on it");
});

test("after a change the map keeps the dropped task as a cancelled room and draws the added one behind its dependency", () => {
  const input = build(goalOf("running", [item("a"), item("b", ["a"]), item("docs", ["b"]), item("faq", ["a"])]), {
    a: task("done"), b: task("active"), docs: task("cancelled"), faq: task("ready"),
  });

  assert.deepEqual(["a", "b", "docs", "faq"].map((id) => stateOf(input, id)), ["cleared", "working", "cancelled", "ready"]);
  assert.deepEqual(input.items.find((entry) => entry.id === "faq")?.deps, ["a"]);
  assert.match(input.summary, /1 cancelled/);
  assert.match(input.summary, /Map of 4 tasks/);
});
