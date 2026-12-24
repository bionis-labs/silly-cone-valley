import assert from "node:assert/strict";
import { test } from "node:test";
import { decodeEvent } from "./events.ts";
import { blockBanner, historyOf, lineOf } from "./taskfeed.ts";

const at = "2026-11-25T12:00:00Z";
const event = (type: string, data: object, seq = 1) => {
  const decoded = decodeEvent({ seq, type, v: 1, at, data });
  assert.ok(decoded);
  return decoded;
};

test("task events read as short plain lines", () => {
  const name = (id: string) => (id === "erlich" ? "Erlich" : id);
  assert.equal(lineOf(event("task.started", { task_id: "t", run_id: "r", persona_id: "erlich", attempt: 2, base: "b", profile: "p" }), name)?.text, "Erlich started attempt 2");
  assert.equal(lineOf(event("task.submitted", { task_id: "t", run_id: "r", commit: "c3c3c3c3c3c3c3c3c3", tree: "x", checklist: [] }))?.text, "Work handed in as c3c3c3c3c3c3");
  assert.equal(lineOf(event("receipt.recorded", { task_id: "t", receipt_id: "i", gate: "build", profile: "p", commit: "c", verdict: "fail" }))?.text, "Check build failed");
  assert.equal(lineOf(event("receipt.recorded", { task_id: "t", receipt_id: "i", root: "notes", gate: "guard", profile: "p", commit: "c", verdict: "pass" }))?.text, "Check guard in notes passed");
  assert.equal(lineOf(event("task.changes_requested", { task_id: "t", gate: "test", commit: "c" }))?.text, "Needs changes: test failed");
  assert.equal(lineOf(event("task.check_stalled", { task_id: "t", gate: "review", commit: "c", reason: "no reviewer is free" }))?.text, "Check review could not finish: no reviewer is free");
  const landing = (root: string, pull_request: string) => ({ root, branch: "b", pushed: true, pull_request, compare: pull_request === "" ? "https://x/c" : "" });
  assert.equal(lineOf(event("task.landed", { task_id: "t", landings: [landing("r", "https://x/1")] }))?.text, "Pushed with a pull request");
  assert.equal(lineOf(event("task.landed", { task_id: "t", landings: [landing("r", "")] }))?.text, "Pushed");
  assert.equal(lineOf(event("task.landed", { task_id: "t", landings: [landing("api", "https://x/1"), landing("web", "https://x/2")] }))?.text, "Pushed with 2 pull requests");
  assert.equal(lineOf(event("task.released", { task_id: "t", run_id: "r", reason: "run_failed" }))?.text, "The run ended without handing its work in");
  assert.equal(lineOf(event("task.released", { task_id: "t", run_id: "r", reason: "run_not_started" }))?.text, "The run could not start, so the attempt was given back");
});

test("a wait for a person says whether it is a reviewer or a consult", () => {
  assert.equal(lineOf(event("task.review_waiting", { task_id: "t", commit: "c", role: "reviewer" }))?.text, "Waiting for a reviewer");
  assert.equal(lineOf(event("task.review_waiting", { task_id: "t", commit: "c", role: "ux" }))?.text, "Waiting for a UX designer to consult");
});

test("an edit that moved the task says which role it went to", () => {
  const contract = { title: "T", objective: "o", criteria: ["c"], constraints: [], scope: [] };
  assert.equal(lineOf(event("task.edited", { task_id: "t", contract }))?.text, "Contract edited");
  assert.equal(lineOf(event("task.edited", { task_id: "t", contract, role: "qa" }))?.text, "Contract edited, and the task moved to qa");
});

test("an event that is not about a task has no line, and the line keeps its place in the log", () => {
  assert.equal(lineOf(event("run.hibernated", { run_id: "r" })), undefined);
  assert.deepEqual(lineOf(event("task.ready", { task_id: "t" }, 7)), { seq: 7, at, text: "Made ready" });
});

test("a task of a goal tells when it was created by the plan, merged, or sent back by the merge", () => {
  const created = { task_id: "t", project_id: "p", goal_id: "g", deps: [], role: "builder", size: "S", priority: 3, contract: { title: "T", objective: "o", criteria: ["c"], constraints: [], scope: [] } };
  assert.equal(lineOf(event("task.goal_created", created))?.text, "Task created from the plan");
  assert.equal(lineOf(event("task.merged", { task_id: "t", goal_id: "g", commit: "c" }))?.text, "Merged into the goal branch");
  assert.equal(lineOf(event("task.merge_failed", { task_id: "t", report: "r", base: "b" }))?.text, "Sent back: it did not merge cleanly with the other tasks");
});

test("a gate-failure freeze reads as the freeze alone, and a trip of the breakers while off says nothing was done", () => {
  const trip = (enforced: boolean) => event("task.breaker_tripped", { task_id: "t", breaker: "gate_failures", action: "freeze", count: 3, detail: "three gate failures in a row", enforced });
  assert.equal(lineOf(trip(true)), undefined);
  assert.equal(lineOf(trip(false))?.text, "A circuit breaker would have acted, the breakers are off: three gate failures in a row");
  assert.equal(lineOf(event("task.frozen", { task_id: "t", reason: "three gate failures in a row" }))?.text, "Frozen: three gate failures in a row");
});

test("a research task tells it was published to Records and names the record", () => {
  assert.equal(
    lineOf(event("task.published", { task_id: "t", goal_id: "g", record: "research/2026-11-27-compare-libraries", commit: "c" }))?.text,
    "Published to Records as research/2026-11-27-compare-libraries",
  );
});

test("a task history keeps the lines in order, the last stall reason and the last merge report", () => {
  const raw = (type: string, data: object, seq: number) => ({ seq, type, v: 1, at, data });
  const history = historyOf([
    raw("task.ready", { task_id: "t" }, 1),
    raw("task.check_stalled", { task_id: "t", gate: "review", commit: "c", reason: "no reviewer is free" }, 2),
    raw("run.hibernated", { run_id: "r" }, 3),
    raw("task.check_stalled", { task_id: "t", gate: "review", commit: "c", reason: "the reviewer timed out" }, 4),
    raw("task.merge_failed", { task_id: "t", report: "first conflict", base: "b" }, 5),
    raw("task.merge_failed", { task_id: "t", report: "second conflict", base: "b" }, 6),
  ]);
  assert.deepEqual(history.lines.map((line) => line.seq), [1, 2, 4, 5, 6]);
  assert.equal(history.stalledReason, "the reviewer timed out");
  assert.equal(history.earlierMerge, "second conflict");
});

test("a task history skips an event it cannot read and keeps the rest", () => {
  const history = historyOf([{ seq: 1, type: "task.started", v: 1, at, data: { task_id: "t" } }, { seq: 2, type: "task.ready", v: 1, at, data: { task_id: "t" } }, "junk"]);
  assert.deepEqual(history.lines.map((line) => line.text), ["Made ready"]);
});

test("a task that changed only folders hands in recorded changes and is done with nothing to merge, and a mixed one names its changed roots and merges", () => {
  const raw = (type: string, data: object, seq: number) => ({ seq, type, v: 1, at, data });
  const submitted = (delivery: object[], seq: number) => raw("task.submitted", { task_id: "t", run_id: "r", commit: "d4d4d4d4d4d4d4d4d4", tree: "x", checklist: [], delivery }, seq);
  const changes = { added: ["a.md"], changed: [], removed: [], left: 0 };
  const folder = historyOf([submitted([{ root: "notes", commit: "d4", tree: "x", changes }], 1), raw("task.merged", { task_id: "t", goal_id: "g", commit: "d4" }, 2)]);
  assert.deepEqual(folder.lines.map((line) => line.text), ["Work handed in: changes recorded in place", "Done: its changes stay in place, with nothing to merge"]);
  const mixed = historyOf([submitted([{ root: "api", commit: "c3", tree: "y" }, { root: "notes", commit: "d4", tree: "x", changes }], 1), raw("task.merged", { task_id: "t", goal_id: "g", commit: "c3" }, 2)]);
  assert.deepEqual(mixed.lines.map((line) => line.text), ["Work handed in with changes in api and notes", "Merged into the goal branch"]);
  const partly = historyOf([submitted([{ root: "api", commit: "c3", tree: "y" }, { root: "web" }], 1)]);
  assert.deepEqual(partly.lines.map((line) => line.text), ["Work handed in with changes in api"]);
});

test("an empty task history has no stall reason and no merge report", () => {
  assert.deepEqual(historyOf([]), { lines: [], stalledReason: "", earlierMerge: "" });
});

test("an engine stop reads as a stop and a reported block keeps its question wording", () => {
  assert.equal(blockBanner("Stopped: repeated the same call 8 times"), "Stopped: repeated the same call 8 times. The engine stopped the run. Read its feed, then edit the contract or start the task again.");
  assert.equal(blockBanner("the API key is missing"), "Blocked: the API key is missing. Edit the contract or start it again when the question is answered.");
});

test("a freeze caught while the run was working reads as the freeze with its reason", () => {
  const caught = "the task changed its own checks or removed tests (caught while the run was working)";
  assert.equal(lineOf(event("task.frozen", { task_id: "t", reason: caught }))?.text, `Frozen: ${caught}`);
});

test("only the started line names a person, and says who", () => {
  const name = (id: string) => (id === "erlich" ? "Erlich" : id);
  assert.deepEqual(lineOf(event("task.started", { task_id: "t", run_id: "r", persona_id: "erlich", attempt: 2, base: "b", profile: "p" }), name)?.who, { personaId: "erlich", name: "Erlich" });
  assert.equal(lineOf(event("task.ready", { task_id: "t" }), name)?.who, undefined);
});

test("a task sent back with comments says so and keeps what was written", () => {
  const comments = [{ path: "a.ts", side: "old", line: 3, quote: "const a = 1;", text: "Keep it." }];
  const { lines } = historyOf([{ seq: 1, at: "2026-12-24T10:00:00Z", type: "task.sent_back", data: { task_id: "task-1", commit: "d".repeat(40), comments } }]);
  assert.deepEqual(lines.map((line) => [line.text, line.comments]), [["Sent back with your comments", comments]]);
});
