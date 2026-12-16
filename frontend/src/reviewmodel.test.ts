import assert from "node:assert/strict";
import { test } from "node:test";
import { decodeEvent } from "./events.ts";
import { applyGoalEvent } from "./goalmodel.ts";
import {
  askCountText, askProblem, canSetReview, changeLine, checkWord, choiceLine, consultAddedLine, consultChoices, consultLines, consultRemovedLine, consultsWith, consultsWithout, takesConsults, levelOf, levelWord, meaningOf, noPicks, pickedLevel, reviewsToSend, savedLine, stopsHold, verifiedLine, withPick,
} from "./reviewmodel.ts";
import { lineOf } from "./taskfeed.ts";

const items = [{ key: "a" }, { key: "b" }, { key: "c" }];

test("a missing or unknown level reads as full", () => {
  assert.equal(levelOf(undefined), "full");
  assert.equal(levelOf({ level: "" }), "full");
  assert.equal(levelOf({ level: "none" }), "none");
  assert.equal(levelOf({ level: "light" }), "light");
});

test("the words say what each level does", () => {
  assert.equal(levelWord("none"), "No review");
  assert.equal(levelWord("light"), "Light review");
  assert.match(meaningOf("none"), /^No reviewer reads this task\./);
  assert.match(meaningOf("light"), /blocker or a major/);
});

test("the choice line names who chose and keeps the reason", () => {
  assert.deepEqual(choiceLine({ level: "light", by: "host", reason: "A small endpoint." }), { summary: "Light review, chosen by the host", reason: "A small endpoint." });
  assert.equal(choiceLine({ level: "full", by: "engine", reason: "" }).summary, "Full review, raised by the engine");
  assert.equal(choiceLine({ level: "none", by: "owner", reason: "" }).summary, "No review, set by you");
  assert.equal(choiceLine({ level: "full", by: "", reason: "" }).summary, "Full review");
  assert.equal(choiceLine(undefined).summary, "Full review");
});

test("only a level that differs from the host's is sent with the approval", () => {
  let picks = withPick(noPicks, "a", "none", "light");
  picks = withPick(picks, "b", "full", "full");
  assert.deepEqual(reviewsToSend(items, picks), { a: "none" });
  assert.equal(reviewsToSend(items, noPicks), undefined);
  assert.equal(reviewsToSend(items, withPick(picks, "a", "light", "light")), undefined);
  assert.equal(pickedLevel({ key: "a", review: { level: "light", by: "host", reason: "r" } }, picks), "none");
  assert.equal(pickedLevel({ key: "c", review: { level: "light", by: "host", reason: "r" } }, picks), "light");
});

test("a changed pick stops an auto-approval hold, an unchanged one does not", () => {
  const changed = withPick(noPicks, "a", "none", "light");
  assert.equal(stopsHold(noPicks, changed), true);
  assert.equal(stopsHold(changed, changed), false);
  assert.equal(stopsHold(changed, withPick(changed, "a", "light", "light")), true);
});

test("the level can be changed until the task is verified", () => {
  for (const state of ["draft", "ready", "active", "verifying", "changes_requested", "frozen", "deferred"]) assert.equal(canSetReview({ state }), true, state);
  for (const state of ["verified", "done", "cancelled"]) assert.equal(canSetReview({ state }), false, state);
});

test("saving says what changed, and says it plainly for none", () => {
  assert.equal(savedLine("light"), "Review set to light.");
  assert.equal(savedLine("none"), "Review set to none. No reviewer will read this task.");
});

test("a change in the history names who made it", () => {
  assert.equal(changeLine({ to: "none", by: "owner", reason: "" }), "You set the review to none");
  assert.equal(changeLine({ to: "full", by: "engine", reason: "A test was deleted." }), "The engine raised the review to full: A test was deleted.");
  assert.equal(changeLine({ to: "full", by: "builder", reason: "" }), "The builder raised the review to full");
});

test("the history says when a task was verified without a review", () => {
  assert.equal(verifiedLine("none"), "Verified without a review");
  assert.equal(verifiedLine("light"), "All checks passed");
  assert.equal(verifiedLine(undefined), "All checks passed");
});

test("the task feed shows review changes and an unreviewed verification", () => {
  const at = "2026-12-10T12:00:00Z";
  const set = decodeEvent({ seq: 1, type: "task.review_set", v: 1, at, data: { task_id: "t", from: "light", to: "full", by: "engine", reason: "A test was deleted." } });
  assert.equal(set && lineOf(set)?.text, "The engine raised the review to full: A test was deleted.");
  const verified = decodeEvent({ seq: 2, type: "task.verified", v: 1, at, data: { task_id: "t", commit: "abc", review: "none" } });
  assert.equal(verified && lineOf(verified)?.text, "Verified without a review");
});

const emptyState = "Does the empty state say what to do next?";

test("each consult is a line with its role's title, its question and where it stands on this commit", () => {
  const consults = [{ role: "ux", ask: emptyState }, { role: "qa", ask: "What input breaks the parser?" }, { role: "legal", ask: "Is the licence fine?" }];
  const receipts = [
    { gate: "review", verdict: "pass", commit: "c1" },
    { gate: "consult-ux", verdict: "fail", commit: "c1" },
    { gate: "consult-qa", verdict: "pass", commit: "c1" },
    { gate: "review", verdict: "pass", commit: "c2" },
  ];

  const lines = consultLines(consults, receipts, "c2");

  assert.deepEqual(lines.map((l) => [l.title, l.ask, l.label, l.tone]), [
    ["UX consult", emptyState, "Not read yet", "idle"],
    ["QA consult", "What input breaks the parser?", "Approved", "ok"],
    ["Legal consult", "Is the licence fine?", "Not read yet", "idle"],
  ], "a consult that sent an earlier commit back reads the new one after the review, and one that approved is not asked again");
  assert.equal(lines[0]?.receipt?.verdict, "fail", "what it said on the earlier commit stays readable");
  assert.equal(consultLines(consults, receipts, "c1")[0]?.label, "Asked for changes");
  assert.equal(consultLines(consults, [...receipts, { gate: "consult-ux", verdict: "pass", commit: "c2" }], "c2")[0]?.label, "Approved");
  assert.deepEqual(consultLines(undefined, receipts, "c2"), []);
});

test("a stalled check is named by its gate, and a consult by its role", () => {
  assert.equal(checkWord("review"), "review");
  assert.equal(checkWord("consult-ux"), "UX consult");
});

test("the history says who asked for or set the consults, which keep the review level", () => {
  const consults = [{ role: "ux", ask: emptyState }];
  assert.equal(changeLine({ from: "full", to: "full", by: "builder", reason: "", consults }), "The builder asked for a consult. Consults: UX");
  assert.equal(changeLine({ from: "light", to: "light", by: "owner", reason: "", consults: [...consults, { role: "qa", ask: "Edge cases?" }] }), "You set the consults: UX, QA");
  assert.equal(changeLine({ from: "light", to: "light", by: "owner", reason: "" }), "You removed the consults");
  assert.equal(changeLine({ from: "light", to: "full", by: "builder", reason: "", consults }), "The builder raised the review to full", "a raise that keeps the consults is a raise");
  const at = "2026-12-10T12:00:00Z";
  const set = decodeEvent({ seq: 1, type: "task.review_set", v: 1, at, data: { task_id: "t", from: "full", to: "full", by: "builder", reason: "", consults } });
  assert.equal(set && lineOf(set)?.text, "The builder asked for a consult. Consults: UX");
});

test("a proposed plan keeps each item's review for the card", () => {
  const plan = {
    rationale: "r",
    items: [
      { key: "a", contract: { title: "A", objective: "o", criteria: ["c"], constraints: [], scope: [] }, role: "builder", size: "S", depends_on: [], review: { level: "none", by: "host", reason: "A typo." } },
      { key: "b", contract: { title: "B", objective: "o", criteria: ["c"], constraints: [], scope: [] }, role: "builder", size: "S", depends_on: [], review: { level: "full", by: "host", reason: "A page.", consults: [{ role: "ux", ask: emptyState }] } },
    ],
  };
  const event = decodeEvent({ seq: 1, type: "goal.plan_proposed", v: 1, at: "2026-12-10T12:00:00Z", data: { goal_id: "g1", plan } });
  assert.ok(event);
  const goals = [{ id: "g1", project_id: "p", brief: "b", state: "planning", branch: "", problem: "", note: "", plan: { rationale: "", items: [] }, tasks: [], total: 0, merged: 0, cancelled: 0, landings: [], published: false, folder_roots: [], plan_wait: "", auto_approval: { checked: false, reason: "", held_until: null, approved_by: "", note: "" } }] as never[];
  const changed = applyGoalEvent(goals, event);
  assert.deepEqual(changed.goals[0]?.plan.items[0]?.review, { level: "none", by: "host", reason: "A typo." });
  assert.deepEqual(changed.goals[0]?.plan.items[1]?.review?.consults, [{ role: "ux", ask: emptyState }]);
  assert.throws(() => decodeEvent({ seq: 2, type: "goal.plan_proposed", v: 1, at: "2026-12-10T12:00:00Z", data: { goal_id: "g1", plan: { ...plan, items: [{ ...plan.items[1], review: { level: "full", by: "host", reason: "", consults: [{ role: 7 }] } }] } } }), /plan is not a plan/, "a consult of the wrong shape is refused");
});

test("consult roles leave out the task's own role, the host, the reviewer and a role already asked", () => {
  assert.deepEqual(consultChoices({ role: "builder", kind: "code" }), ["architect", "researcher", "pm", "qa", "legal", "growth", "devops", "ux"]);
  assert.deepEqual(consultChoices({ role: "", kind: "code" }), consultChoices({ role: "builder", kind: "code" }));
  assert.deepEqual(consultChoices({ role: "qa", kind: "document", review: { level: "full", by: "host", reason: "", consults: [{ role: "ux", ask: "?" }] } }), ["architect", "builder", "researcher", "pm", "legal", "growth", "devops"]);
  assert.deepEqual(consultChoices({ role: "researcher", kind: "research" }), []);
});

test("consults are taken until the task is verified, and never on research", () => {
  assert.equal(takesConsults({ kind: "code", state: "changes_requested" }), true);
  assert.equal(takesConsults({ kind: "document", state: "verifying" }), true);
  assert.equal(takesConsults({ kind: "code", state: "verified" }), false);
  assert.equal(takesConsults({ kind: "research", state: "ready" }), false);
});

test("the question is counted in characters and must be one non-empty line of at most 200", () => {
  assert.equal(askCountText("  héllo "), "5 of 200");
  assert.equal(askCountText("😀😀"), "2 of 200");
  assert.equal(askProblem(""), "Write the question the consult answers.");
  assert.equal(askProblem("   "), "Write the question the consult answers.");
  assert.equal(askProblem("a\nb"), "The question must be on one line.");
  assert.equal(askProblem("x".repeat(200)), "");
  assert.equal(askProblem("x".repeat(203)), "The question is 3 characters too long. It takes 200.");
});

test("adding and removing a consult builds the whole list and its words", () => {
  const one = consultsWith(undefined, "ux", "  Clear?  ");
  assert.deepEqual(one, [{ role: "ux", ask: "Clear?" }]);
  const two = consultsWith(one, "qa", "Edges?");
  assert.deepEqual(consultsWithout(two, "ux"), [{ role: "qa", ask: "Edges?" }]);
  assert.deepEqual(consultsWithout(one, "ux"), []);
  assert.equal(consultAddedLine("ux"), "UX consult added.");
  assert.equal(consultRemovedLine("qa"), "QA consult removed.");
});
