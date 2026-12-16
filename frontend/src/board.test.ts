import assert from "node:assert/strict";
import { test } from "node:test";
import type { Task } from "./api.ts";
import { readFileSync } from "node:fs";
import { applyFilters, blockedTargets, checkFact, groupByProject, groupByStage, isFiltering, legalMoves, moveTargets, needsYouCount, noFilters, offBoardOf, offersFor, personasOnTasks, reviewFacts, sizeFact, stageOf, stages, startChoices, type Move } from "./board.ts";

const base: Task = {
  id: "t", project_id: "p", title: "T", objective: "o", criteria: [], constraints: [], scope: [], state: "draft", persona_id: "", run_id: "",
  attempts: 0, branch: "", blocker: "", frozen: "", base: "", commit: "", checklist: [], pull_request: "", compare: "", attention: "",
  goal_id: "", deps: [], role: "", size: "", stalled: "", merge: "", waiting: "", waiting_needs_you: false, state_since: "",
};
const task = (state: Task["state"], extra: Partial<Task> = {}): Task => ({ ...base, state, ...extra });

test("every task state has a stage, and deferred, frozen and cancelled ones are off the board", () => {
  const stages = ["draft", "deferred", "ready", "active", "verifying", "changes_requested", "verified", "done", "frozen", "cancelled"].map((state) => stageOf(task(state as Task["state"])));
  assert.deepEqual(stages, ["plan", "off", "ready", "working", "checking", "changes", "push", "done", "off", "off"]);
});

test("tasks are grouped by stage and keep their order", () => {
  const groups = groupByStage([task("ready", { id: "a" }), task("ready", { id: "b" }), task("verified", { id: "c" })]);
  assert.deepEqual(groups.ready.map((t) => t.id), ["a", "b"]);
  assert.deepEqual(groups.push.map((t) => t.id), ["c"]);
  assert.equal(groups.plan.length, 0);
});

const goSource = readFileSync(new URL("../../domain/task.go", import.meta.url), "utf8");
const stateNames = new Map([...goSource.matchAll(/(TaskState\w+)\s+TaskState = "(\w+)"/g)].map((match) => [match[1], match[2]]));
const allStates = [...stateNames.values()] as Task["state"][];
const domainMethods: Record<string, Move> = { MakeReady: "ready", Edit: "edit", Start: "start", Defer: "defer", Undefer: "undefer", Unfreeze: "unfreeze", Cancel: "cancel", Land: "approve" };

function statesThatAllow(method: string): string[] {
  const body = goSource.match(new RegExp(`func \\(t Task\\) ${method}\\([^)]*\\)[^{]*\\{\\s*(?:if err := )?t\\.require\\("[^"]*",([^)]*)\\)`));
  assert.ok(body, `${method} requires states in domain/task.go`);
  return [...body[1].matchAll(/TaskState\w+/g)].map((match) => stateNames.get(match[0]) ?? match[0]);
}

test("a task can be moved exactly where the domain's own transitions allow it", () => {
  assert.equal(allStates.length, 10);
  for (const [method, move] of Object.entries(domainMethods)) {
    const allowed = statesThatAllow(method).sort();
    const offered = allStates.filter((state) => legalMoves(task(state, { goal_id: "", objective: "o", criteria: [{ id: "c", text: "c" }] })).has(move)).sort();
    assert.deepEqual(offered, allowed, `${method} as ${move}`);
  }
});

test("making ready needs a complete contract, because the domain checks it", () => {
  const complete = { objective: "Do it", criteria: [{ id: "c1", text: "Works" }] };
  assert.ok(legalMoves(task("draft", complete)).has("ready"));
  assert.ok(!legalMoves(task("draft", { ...complete, objective: "  " })).has("ready"));
  assert.ok(!legalMoves(task("draft", { ...complete, criteria: [] })).has("ready"));
  assert.ok(legalMoves(task("draft", { ...complete, criteria: [] })).has("edit"), "an incomplete draft can still be edited");
});

test("nobody approves a verified task of a goal, and a done task accepts nothing", () => {
  assert.ok(!legalMoves(task("verified", { goal_id: "g" })).has("approve"));
  assert.ok(legalMoves(task("verified")).has("approve"));
  assert.equal(legalMoves(task("done")).size, 0);
  assert.equal(legalMoves(task("active")).size, 0, "a running task is stopped, not moved");
});

const mine = (id: string, extra: Partial<Task> = {}) => task("ready", { id, ...extra });

test("filters combine, and every filter off keeps every task", () => {
  const tasks = [
    mine("a", { project_id: "p1", persona_id: "x", kind: "code" }),
    mine("b", { project_id: "p2", persona_id: "x", kind: "document" }),
    mine("c", { project_id: "p1", persona_id: "y", kind: "research", attention: "blocked" }),
  ];
  const ids = (filters: Partial<typeof noFilters>) => applyFilters(tasks, { ...noFilters, ...filters }).map((t) => t.id);
  assert.deepEqual(ids({}), ["a", "b", "c"]);
  assert.deepEqual(ids({ project: "p1" }), ["a", "c"]);
  assert.deepEqual(ids({ persona: "x" }), ["a", "b"]);
  assert.deepEqual(ids({ kind: "research" }), ["c"]);
  assert.deepEqual(ids({ project: "p1", persona: "x" }), ["a"]);
  assert.deepEqual(ids({ needsYou: true }), ["c"]);
  assert.deepEqual(ids({ needsYou: true, kind: "code" }), []);
  assert.equal(isFiltering(noFilters), false);
  assert.equal(isFiltering({ ...noFilters, group: "project" }), false, "grouping is not a filter");
  assert.equal(isFiltering({ ...noFilters, needsYou: true }), true);
});

test("a task of no stated kind counts as code", () => {
  const plain = { ...mine("a"), kind: undefined } as unknown as Task;
  assert.equal(applyFilters([plain], { ...noFilters, kind: "code" }).length, 1);
});

test("needs you follows attention, a waiting line for the owner and a verified standalone task", () => {
  const tasks = [
    mine("a", { attention: "stalled" }),
    mine("b", { waiting_needs_you: true, waiting: "a question" }),
    task("verified", { id: "c" }),
    task("verified", { id: "d", goal_id: "g" }),
    mine("e"),
  ];
  assert.deepEqual(applyFilters(tasks, { ...noFilters, needsYou: true }).map((t) => t.id), ["a", "b", "c"]);
});

test("the needs you count ignores the needs you switch but follows the other filters", () => {
  const tasks = [mine("a", { project_id: "p1", attention: "blocked" }), mine("b", { project_id: "p2", attention: "blocked" }), mine("c", { project_id: "p1" })];
  assert.equal(needsYouCount(tasks, { ...noFilters, project: "p1" }), 1);
  assert.equal(needsYouCount(tasks, { ...noFilters, project: "p1", needsYou: true }), 1);
  assert.equal(needsYouCount(tasks, noFilters), 2);
});

test("personas offered are those on a task, and the chosen one stays offered", () => {
  const tasks = [mine("a", { persona_id: "x" }), mine("b", { persona_id: "x" }), mine("c", { persona_id: "y" }), mine("d")];
  assert.deepEqual(personasOnTasks(tasks, ""), ["x", "y"]);
  assert.deepEqual(personasOnTasks(tasks, "z"), ["x", "y", "z"]);
});

test("grouping by project keeps the project order, skips empty projects and keeps unknown ones last", () => {
  const tasks = [mine("a", { project_id: "p2" }), mine("b", { project_id: "p1" }), mine("c", { project_id: "gone" }), mine("d", { project_id: "p2" })];
  const columns = groupByProject(tasks, ["p1", "p2", "p3"]);
  assert.deepEqual(columns.map((c) => [c.projectId, c.tasks.map((t) => t.id)]), [["p1", ["b"]], ["p2", ["a", "d"]], ["gone", ["c"]]]);
});

test("deferred, frozen and cancelled tasks are counted for the drawer and never land in a column", () => {
  const tasks = [task("deferred", { id: "a" }), task("frozen", { id: "b" }), task("cancelled", { id: "c" }), task("cancelled", { id: "d" }), task("ready", { id: "e" })];
  const off = offBoardOf(tasks);
  assert.deepEqual([off.deferred.length, off.frozen.length, off.cancelled.length], [1, 1, 2]);
  assert.deepEqual(off.all.map((t) => t.id), ["a", "b", "c", "d"]);
  const columns = groupByStage(tasks);
  assert.deepEqual(columns.off.map((t) => t.id), ["a", "b", "c", "d"]);
  assert.deepEqual(columns.plan.map((t) => t.id), []);
});

const full = (criteria: { id: string }[], metIds: string[]) => criteria.map((c) => ({ criterion: c.id, met: metIds.includes(c.id), evidence: `evidence for ${c.id}` }));

test("a chip appears for a task with no review or a light one, and one per consult, never for the default", () => {
  assert.deepEqual(reviewFacts(task("ready")), []);
  assert.deepEqual(reviewFacts(task("ready", { review: { level: "full", by: "host", reason: "" } })), []);
  assert.deepEqual(reviewFacts(task("ready", { review: { level: "none", by: "host", reason: "" } })), [{ text: "No review", tone: "idle" }]);
  assert.deepEqual(reviewFacts(task("ready", { review: { level: "light", by: "owner", reason: "", consults: [{ role: "ux", ask: "Is it clear?" }] } })), [{ text: "Light review", tone: "idle" }, { text: "UX consult", tone: "idle" }]);
  assert.deepEqual(reviewFacts(task("ready", { review: { level: "full", by: "owner", reason: "", consults: [{ role: "qa", ask: "Is it tested?" }] } })), [{ text: "QA consult", tone: "idle" }]);
});

test("a size shows when the snapshot has one", () => {
  assert.equal(sizeFact(task("ready")), null);
  assert.deepEqual(sizeFact(task("ready", { size: "M" })), { text: "Size M", tone: "idle" });
});

test("the check chip counts what the last submission reported, only in the states that follow a submission", () => {
  const criteria = [{ id: "c1", text: "a" }, { id: "c2", text: "b" }, { id: "c3", text: "c" }];
  const some = full(criteria, ["c1", "c2"]);
  assert.equal(checkFact(task("verifying", { criteria })), null, "nothing reported yet");
  for (const state of ["ready", "active", "draft", "deferred", "frozen", "cancelled"] as const) assert.equal(checkFact(task(state, { criteria, checklist: some })), null, `${state} keeps an old checklist but is not checked`);
  assert.deepEqual(checkFact(task("verifying", { criteria, checklist: full(criteria, criteria.map((c) => c.id)) })), { text: "3 of 3 criteria met", tone: "idle" }, "not settled yet");
  assert.deepEqual(checkFact(task("changes_requested", { criteria, checklist: some })), { text: "2 of 3 criteria met", tone: "danger" });
  assert.deepEqual(checkFact(task("verified", { criteria, checklist: full(criteria, criteria.map((c) => c.id)) })), { text: "3 of 3 criteria met", tone: "ok" });
  assert.deepEqual(checkFact(task("done", { criteria, checklist: full(criteria, criteria.map((c) => c.id)) })), { text: "3 of 3 criteria met", tone: "ok" });
});

const complete = { objective: "o", criteria: [{ id: "c1", text: "a" }] };

test("the move targets are the table's moves except Edit, in the order ready, working, done, deferred, cancelled", () => {
  const pairs = (one: Task) => moveTargets(one).map((target) => [target.label, target.move]);
  assert.deepEqual(pairs(task("ready", complete)), [["Working", "start"], ["Deferred", "defer"], ["Cancelled", "cancel"]]);
  assert.deepEqual(pairs(task("draft", complete)), [["Ready", "ready"], ["Cancelled", "cancel"]]);
  assert.deepEqual(pairs(task("verified")), [["Done", "approve"], ["Cancelled", "cancel"]]);
  assert.deepEqual(pairs(task("deferred")), [["Ready", "undefer"], ["Cancelled", "cancel"]]);
  assert.deepEqual(pairs(task("frozen")), [["Ready", "unfreeze"], ["Cancelled", "cancel"]]);
  assert.deepEqual(pairs(task("changes_requested")), [["Working", "start"], ["Cancelled", "cancel"]]);
  for (const state of allStates) {
    const moves = moveTargets(task(state, complete)).map((target) => target.move);
    assert.deepEqual([...moves].sort(), [...legalMoves(task(state, complete))].filter((move) => move !== "edit").sort(), state);
  }
});

test("a goal task is never offered Done, because only the goal's merge finishes it", () => {
  assert.ok(!moveTargets(task("verified", { goal_id: "g" })).some((target) => target.to === "done"));
  assert.equal(blockedTargets(task("verified", { goal_id: "g" })).find((entry) => entry.stage === "done")?.reason, "It needs a merge into the goal.");
});

test("every column is the task's own, a legal target or blocked with a reason, in every state", () => {
  for (const state of allStates) {
    const one = task(state, state === "draft" ? complete : {});
    const legal = new Set<string>(moveTargets(one).map((target) => target.to));
    const columns: string[] = stages.map((stage) => stage.id);
    const covered = [...columns.filter((id) => id === stageOf(one)), ...columns.filter((id) => legal.has(id)), ...blockedTargets(one).map((entry) => entry.stage)];
    assert.deepEqual(covered.sort(), [...columns].sort(), `${state} covers every column once`);
    for (const entry of blockedTargets(one)) assert.notEqual(entry.reason, "", `${state} to ${entry.label} says why`);
  }
});

test("the reasons name what is true of the state, one by one", () => {
  const why = (one: Task, stage: string) => blockedTargets(one).find((entry) => entry.stage === stage)?.reason;
  assert.equal(why(task("ready"), "done"), "It needs your approval to push, after every check passes.");
  assert.equal(why(task("verifying"), "done"), "It needs your approval to push, after every check passes.");
  assert.equal(why(task("ready"), "plan"), "A task can't go back to a draft.");
  assert.equal(why(task("ready"), "checking"), "Checks start when a persona hands in work.");
  assert.equal(why(task("ready"), "changes"), "Only a failed check or review sends a task back.");
  assert.equal(why(task("ready"), "push"), "A task gets here when every check passes.");
  assert.equal(why(task("draft"), "working"), "Make it ready first.");
  assert.equal(why(task("draft"), "ready"), "Add what should be true and a criterion first.");
  assert.equal(why(task("active"), "ready"), "Stop it on its page to make it ready again.");
  assert.equal(why(task("verifying"), "working"), "Its work is already handed in.");
  assert.equal(why(task("verified"), "ready"), "Ready is for tasks nobody has started.");
  assert.equal(why(task("cancelled"), "ready"), "A cancelled task can't be brought back.");
  assert.equal(why(task("deferred"), "working"), "Bring it back first.", "a deferred task was never handed in");
  assert.equal(why(task("frozen"), "working"), "Unfreeze it first.");
  for (const stage of ["plan", "ready", "working", "checking", "changes", "push"]) assert.equal(why(task("done"), stage), "It is pushed. A done task stays done.", `done to ${stage}`);
});

test("Start offers the personas of the task's role and marks the busy ones", () => {
  const roster = [{ id: "a", name: "A", role: "builder" }, { id: "b", name: "B", role: "builder" }, { id: "g", name: "G", role: "reviewer" }, { id: "l", name: "L", role: "researcher" }];
  const busy = (id: string) => id === "b";
  assert.deepEqual(startChoices(task("ready"), roster, busy).map((choice) => [choice.persona.id, choice.busy]), [["a", false], ["b", true]], "a task of no stated role is the builder's");
  assert.deepEqual(startChoices(task("ready", { role: "researcher" }), roster, busy).map((choice) => choice.persona.id), ["l"]);
  assert.deepEqual(startChoices(task("ready", { role: "architect" }), roster, busy), []);
});

test("a task is offered Defer and Cancel exactly where the legal table allows them, so a drop target is never a promise the engine breaks", () => {
  const states: Task["state"][] = ["draft", "ready", "active", "verifying", "changes_requested", "verified", "done", "frozen", "deferred", "cancelled"];
  for (const state of states) {
    const moves = legalMoves(task(state));
    const want = [...(moves.has("defer") ? ["deferred"] : []), ...(moves.has("cancel") ? ["cancelled"] : [])];
    assert.deepEqual(offersFor(task(state)), want, state);
  }
  assert.deepEqual(offersFor(task("ready")), ["deferred", "cancelled"]);
  assert.deepEqual(offersFor(task("done")), []);
});
