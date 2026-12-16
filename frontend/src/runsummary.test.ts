import assert from "node:assert/strict";
import { test } from "node:test";

import type { Receipt } from "./api.ts";
import type { AnyEvent } from "./events.ts";
import { cardLine, cardOf, taskRunOf, type TaskFacts } from "./runsummary.ts";

const at = (minutes: number) => new Date(Date.parse("2026-12-15T10:00:00Z") + minutes * 60_000).toISOString();

const event = (type: string, minutes: number, data: object = {}): AnyEvent => ({ seq: minutes + 1, type, v: 1, at: at(minutes), data }) as unknown as AnyEvent;

const receipt = (gate: string, verdict: string, commit = "c2", withReview = false): Receipt => ({
  id: `${gate}-${verdict}-${commit}`,
  gate,
  verdict,
  commit,
  started_at: at(0),
  ended_at: at(1),
  evidence: [],
  review: withReview ? { verdict: verdict === "pass" ? "approved" : "changes_requested", categories: [], findings: [], dropped: 0, reasoning: "" } : null,
});

function facts(over: Partial<TaskFacts["task"]> = {}, rest: Partial<TaskFacts> = {}): TaskFacts {
  return {
    task: { state: "verified", attempts: 2, kind: "code", delivery: [{ root: "app", commit: "c2" }], commit: "c2", record: "", review: undefined, state_since: at(14), persona_id: "dinesh", ...over },
    receipts: [receipt("guard", "pass"), receipt("checklist", "pass"), receipt("review", "fail", "c1", true), receipt("review", "pass", "c2", true)],
    events: [event("task.started", 0, { persona_id: "dinesh", attempt: 1 }), event("task.started", 8, { persona_id: "dinesh", attempt: 2 }), event("task.verified", 14)],
    review: { files: [1, 2, 3].map((n) => ({ path: `f${n}`, kind: "modified", added: 1, removed: 0 })), truncated: false },
    ...rest,
  };
}

test("a task that is not verified has no card", () => {
  for (const state of ["active", "verifying", "changes_requested", "ready", "cancelled"] as const) assert.equal(taskRunOf(facts({ state })), null);
});

test("attempts come from the task, bounces from the failed review receipts and time from the events", () => {
  const run = taskRunOf(facts());
  assert.ok(run);
  const card = cardOf([run], 1);
  assert.ok(card);
  assert.equal(cardLine(card), "2 attempts, 1 bounce, 14 min elapsed");
  assert.deepEqual(card.personaIds, ["dinesh"]);
});

test("a first-try task says one attempt and no bounces", () => {
  const run = taskRunOf(facts({ attempts: 1 }, { receipts: [receipt("guard", "pass"), receipt("review", "pass", "c2", true)], events: [event("task.started", 0), event("task.verified", 3)] }));
  assert.ok(run);
  assert.equal(cardLine(cardOf([run], 1)!), "1 attempt, 0 bounces, 3 min elapsed");
});

test("with no verified event the time of a verified task ends at its last state change, and a done task shows no time", () => {
  const noVerified = { events: [event("task.started", 0)] };
  assert.match(cardLine(cardOf([taskRunOf(facts({}, noVerified))!], 1)!), /14 min elapsed/);
  assert.doesNotMatch(cardLine(cardOf([taskRunOf(facts({ state: "done" }, noVerified))!], 1)!), /elapsed/);
});

test("the gates it passed are named with the review level, and a failed one is not named", () => {
  const run = taskRunOf(facts({ review: { level: "light", reason: "" } as never }, { receipts: [receipt("guard", "pass"), receipt("checklist", "fail"), receipt("review", "pass", "c2", true)] }));
  assert.equal(cardOf([run!], 1)!.gates, "Passed protected files and review (light).");
});

test("a task with no review says so", () => {
  const run = taskRunOf(facts({ review: { level: "none", reason: "" } as never }, { receipts: [receipt("guard", "pass"), receipt("checklist", "pass")] }));
  assert.equal(cardOf([run!], 1)!.gates, "Passed protected files and acceptance checklist. It had no review.");
});

test("files and roots come from the review and the delivery", () => {
  const one = taskRunOf(facts())!;
  assert.equal(cardOf([one], 1)!.where, "3 files changed.");
  const two = taskRunOf(facts({ delivery: [{ root: "app", commit: "c2" }, { root: "docs", commit: "d1" }] }))!;
  assert.equal(cardOf([two], 2)!.where, "3 files changed in 2 roots.");
  const cut = taskRunOf(facts({}, { review: { files: [{ path: "a", kind: "modified", added: 1, removed: 0 }], truncated: true } }))!;
  assert.equal(cardOf([cut], 1)!.where, "At least 1 file changed.");
});

test("a folder root says it was changed in place", () => {
  const run = taskRunOf(facts({ delivery: [{ root: "notes", changes: { added: ["a"], changed: [], removed: [], left: 0 } }] }, { review: null }))!;
  assert.equal(cardOf([run], 2)!.where, "Files changed in 1 root. A folder was changed in place.");
});

test("a research task points at Records and a task with nothing delivered says it changed no files", () => {
  const research = taskRunOf(facts({ kind: "research", record: "rec1", delivery: [] }))!;
  assert.equal(cardOf([research], 1)!.where, "The report is in Records.");
  const empty = taskRunOf(facts({ delivery: [{ root: "app" }] }))!;
  assert.equal(cardOf([empty], 1)!.where, "It changed no files.");
});

test("a shipped goal sums its tasks and spans from the first start to the last verification", () => {
  const first = taskRunOf(facts({ persona_id: "dinesh" }))!;
  const second = taskRunOf(facts({ persona_id: "jared", attempts: 1 }, { receipts: [receipt("guard", "pass"), receipt("checklist", "pass"), receipt("review", "pass", "c2", true)], events: [event("task.started", 5), event("task.verified", 30)], review: null }))!;
  const card = cardOf([first, second], 2)!;

  assert.equal(cardLine(card), "2 tasks, 3 attempts, 1 bounce, 30 min elapsed");
  assert.deepEqual(card.personaIds, ["dinesh", "jared"]);
  assert.equal(card.gates, "Every task passed protected files, acceptance checklist and review (full).");
  assert.equal(card.where, "Files changed in 1 root.");
  assert.equal(cardOf([first, second], 1)!.where, "");
});

test("a card keeps no tokens and no money", () => {
  const card = cardOf([taskRunOf(facts())!], 1)!;
  assert.doesNotMatch(JSON.stringify(card), /token|\$|cost|price/i);
});

test("no tasks, no card", () => {
  assert.equal(cardOf([], 1), null);
});
