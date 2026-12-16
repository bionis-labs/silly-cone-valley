import assert from "node:assert/strict";
import { test } from "node:test";

import type { Board, Desk, Goal, Task } from "./api.ts";
import { Store } from "./store.ts";
import { goalViewKey, taskViewKey } from "./viewkeys.ts";

const task = (id: string, extra: Partial<Task> = {}): Task => ({
  id, project_id: "p", title: `Task ${id}`, objective: "o", criteria: [], constraints: [], scope: [], state: "ready", persona_id: "", run_id: "", attempts: 0,
  branch: "", blocker: "", frozen: "", base: "", commit: "", checklist: [], pull_request: "", compare: "", attention: "",
  goal_id: "", deps: [], role: "", size: "", stalled: "", merge: "", waiting: "", waiting_needs_you: false, ...extra,
});

const board = (name: string, tasks: Task[] = []): Board => ({ as_of_seq: 1, projects: [{ id: "p", name, repository: "/r", base_branch: "main" }], tasks });

const desk = (state: "live" | "ended" = "live", extraRuns = 0): Desk => ({
  as_of_seq: 1, lane_paused: false, lane: { paused: false, reason: "", resumes_at: null, detail: "" }, runtimes: { claude: { state: "ok", blocked: false, found: "2.1.332", minimum: "2.1.332", tested: "2.1.332", path: "/usr/local/bin/claude", printed: "" } }, first_run: { state: "open" }, owner: { look: null }, chip: false, max_live: 4,
  runs: Array.from({ length: 1 + extraRuns }, (_, i) => ({ id: `r${i + 1}`, persona_id: "erlich", state: i === 0 ? state : "live", waiting: false, turn_running: false, turns: 1, model: "m", workspace: "w", confined: true, ended_as: "", session: "", resumes_session: false, approvals: [] })),
});

const goal = (brief: string): Goal => ({ id: "g1", project_id: "p", brief } as Goal);

function store(parts: { people?: boolean; board?: Board; goals?: Goal[]; desk?: Desk } = {}): Store {
  const s = new Store();
  if (parts.people) s.setPersonas([{ id: "erlich", name: "Erlich", role: "host" }]);
  s.load(parts.desk ?? desk(), null, { board: parts.board ?? board("Demo"), usage: {} as never, goals: parts.goals ?? [] });
  return s;
}

test("a task page opened by a deep link redraws when the roster arrives, so Who works on it is not empty", () => {
  const t = task("t1", { state: "ready" });
  const s = new Store();
  s.load(desk(), null, { board: board("Demo", [t]), usage: {} as never, goals: [] });
  const before = taskViewKey(s, t);

  s.setPersonas([{ id: "erlich", name: "Erlich", role: "host" }]);

  assert.notEqual(taskViewKey(s, t), before);
});

test("a task page redraws when its project, goal or run changes", () => {
  const t = task("t1", { goal_id: "g1", run_id: "r1" });
  const base = taskViewKey(store({ people: true, board: board("Demo", [t]), goals: [goal("ship it")] }), t);

  assert.notEqual(taskViewKey(store({ people: true, board: board("Renamed", [t]), goals: [goal("ship it")] }), t), base, "project name");
  assert.notEqual(taskViewKey(store({ people: true, board: board("Demo", [t]), goals: [goal("ship it differently")] }), t), base, "goal title");
  assert.notEqual(taskViewKey(store({ people: true, board: board("Demo", [t]), goals: [goal("ship it")], desk: desk("ended") }), t), base, "run state");
});

test("a task page does not redraw for changes it does not draw", () => {
  const t = task("t1", { run_id: "r1" });
  const base = taskViewKey(store({ people: true, board: board("Demo", [t]) }), t);

  assert.equal(taskViewKey(store({ people: true, board: board("Demo", [t, task("other")]), desk: desk("live", 2) }), t), base);
});

test("a goal page opened by a deep link redraws when the projects arrive, so the breadcrumb is not Unknown project", () => {
  const g = goal("ship it");
  const s = new Store();
  s.load(desk(), null, { board: { as_of_seq: 1, projects: [], tasks: [] }, usage: {} as never, goals: [g] });
  const before = goalViewKey(s, g);

  s.load(desk(), null, { board: board("Demo"), usage: {} as never, goals: [g] });

  assert.notEqual(goalViewKey(s, g), before);
});

test("a goal page redraws when one of its tasks changes and not when another goal's task does", () => {
  const g = goal("ship it");
  const mine = task("t1", { goal_id: "g1" });
  const base = goalViewKey(store({ people: true, board: board("Demo", [mine]) }), g);

  assert.notEqual(goalViewKey(store({ people: true, board: board("Demo", [{ ...mine, state: "done" }]) }), g), base);
  assert.equal(goalViewKey(store({ people: true, board: board("Demo", [mine, task("t2", { goal_id: "g2" })]) }), g), base);
});
