import assert from "node:assert/strict";
import { test } from "node:test";
import type { Goal, Receipt, Task } from "./api.ts";
import { decodeEvent } from "./events.ts";
import {
  applyGoalEvent, briefBeyondTitle, categoryResultLabel, clampTitle, dependencyTitles, waitingNote, droppedNote, findingPlace, firstLine, goalIdOf, goalTitle, goalTitleFull, goalStateLabel, goalStateTone, goalTaskStateLabel, goalsNeedingYou,
  needOf, kindLabel, openTasksOf, taskButton, partitionTasks, tasksNeedingYou, taskNeedText, progressOf, progressText, progressMeterLabel, countText, hasRepositoryWork, hasResearch, publishedDoneText, publishedTasks, readyText, shipIntro, reviewVerdictLabel, sentence, severityInfo, splitReceipts, taskNeedsYou, guardNotes,
} from "./goalmodel.ts";

const goal = (extra: Partial<Goal> = {}): Goal => ({
  id: "g1", project_id: "p", brief: "Add a /version endpoint\nwith a test", state: "running", branch: "scv/goal-g1", problem: "", note: "", answer: "", answered: false,
  plan: { rationale: "", items: [] }, tasks: [], total: 0, merged: 0, cancelled: 0, landings: [], published: false, ...extra,
});

const task = (id: string, extra: Partial<Task> = {}): Task => ({
  id, project_id: "p", title: `Task ${id}`, objective: "o", criteria: [], constraints: [], scope: [], state: "ready", persona_id: "", run_id: "", attempts: 0,
  branch: "", blocker: "", frozen: "", bases: [], commit: "", delivery: [], landings: [], checklist: [], attention: "",
  goal_id: "g1", deps: [], role: "builder", kind: "code", size: "S", stalled: "", merge: "", waiting: "", waiting_needs_you: false, ...extra,
});

const at = "2026-11-26T12:00:00Z";
const event = (type: string, data: object, seq = 1) => {
  const decoded = decodeEvent({ seq, type, v: 1, at, data });
  assert.ok(decoded);
  return decoded;
};

const plan = {
  rationale: "a first",
  items: [
    { key: "a", contract: { title: "Task a", objective: "do a", criteria: ["a exists"], constraints: [], scope: [] }, role: "builder", size: "S", depends_on: [] },
    { key: "b", contract: { title: "Task b", objective: "do b", criteria: ["b exists"], constraints: ["keep it small"], scope: ["b/**"] }, role: "builder", size: "M", depends_on: ["a"] },
  ],
};

test("a plan item sent without a kind is code and one that names a kind keeps it", () => {
  const withKinds = {
    ...plan,
    items: [plan.items[0], { ...plan.items[1], kind: "document" }, { ...plan.items[1], key: "c", kind: "research" }, { ...plan.items[1], key: "d", kind: "poetry" }],
  };

  const goals = applyGoalEvent([goal({ state: "planning" })], event("goal.plan_proposed", { goal_id: "g1", plan: withKinds })).goals;

  assert.deepEqual(goals[0].plan.items.map((item) => item.kind), ["code", "document", "research", "code"]);

  const approved = applyGoalEvent(goals, event("goal.approved", { goal_id: "g1", task_ids: ["t1", "t2", "t3", "t4"], approved_by: "owner", note: "" })).goals;

  assert.deepEqual(approved[0].tasks.map((t) => t.kind), ["code", "document", "research", "code"]);
});

test("a sentence starts with a capital letter and an empty one stays empty", () => {
  assert.equal(sentence("waiting for Task a and 1 more"), "Waiting for Task a and 1 more");
  assert.equal(sentence("no idle builder"), "No idle builder");
  assert.equal(sentence("the usage lane is paused"), "The usage lane is paused");
  assert.equal(sentence(""), "");
});

test("the title of a goal is the first line of its brief", () => {
  assert.equal(firstLine("  Add a /version endpoint\nwith a test"), "Add a /version endpoint");
  assert.equal(firstLine(""), "");
});

test("a long first line is clamped at a word boundary with an ellipsis, and the full line stays available", () => {
  const long = "Add a version endpoint to the public API so that deploy tooling can read the running build and compare it with the release";
  const title = goalTitle(long);
  assert.ok([...title].length <= 91, title);
  assert.ok(title.endsWith("…"));
  assert.ok(long.startsWith(title.slice(0, -1)), "the clamped title is a prefix of the line");
  assert.ok(!/\s…$/.test(title), "no dangling space before the ellipsis");
  assert.equal(long[title.length - 1], " ", "it ends on a whole word");
  assert.equal(goalTitleFull(long), long);
  assert.equal(goalTitle("Short title\nand a body"), "Short title");
  assert.equal(goalTitle("   "), "Untitled goal");
  assert.equal(clampTitle("x".repeat(200)), `${"x".repeat(90)}…`, "an unbroken line is cut at the limit");
});

test("the goal section shows only when the brief holds more than the title", () => {
  assert.equal(briefBeyondTitle("Add a /version endpoint"), false);
  assert.equal(briefBeyondTitle("  Add a /version endpoint \n"), false);
  assert.equal(briefBeyondTitle("Add a /version endpoint\nwith a test"), true);
  assert.equal(briefBeyondTitle("word ".repeat(40)), true, "a single clamped line is shown in full below");
  assert.equal(briefBeyondTitle(""), false);
});

const member = (id: string) => ({ task_id: id, key: id, title: `Task ${id}`, state: "ready", persona_id: "", attempts: 0, attention: "" });

test("a goal says how many of its tasks are merged, counting only the tasks of the approved plan and falling back to the snapshot", () => {
  const tasks = [task("1", { state: "done" }), task("2", { state: "done" }), task("3"), task("4", { state: "cancelled" }), task("x", { goal_id: "other", state: "done" }), task("orphan", { state: "done" })];
  const approved = goal({ tasks: ["1", "2", "3", "4"].map(member) });
  assert.deepEqual(progressOf(approved, tasks), { done: 2, merged: 2, published: 0, inPlace: 0, research: 0, total: 4, cancelled: 1, folders: false }, "a task left behind by an earlier plan is not counted");
  assert.equal(progressText(progressOf(approved, tasks)), "2 of 4 merged, 1 cancelled");
  assert.equal(progressText({ done: 0, merged: 0, published: 0, inPlace: 0, research: 0, total: 5, cancelled: 0, folders: false }), "0 of 5 merged");
  assert.deepEqual(progressOf(goal({ merged: 1, total: 3, cancelled: 0 }), []), { done: 1, merged: 1, published: 0, inPlace: 0, research: 0, total: 3, cancelled: 0, folders: false });
  assert.deepEqual(progressOf(goal({ tasks: ["1"].map(member), merged: 1, total: 1 }), [task("orphan", { state: "done" })]), { done: 1, merged: 1, published: 0, inPlace: 0, research: 0, total: 1, cancelled: 0, folders: false }, "no task of the plan on the board yet: the snapshot answers");
});

test("progress says published for research and merged for code, in a goal of either kind or of both", () => {
  const research = (id: string, state: Task["state"]) => task(id, { kind: "research", state, role: "researcher" });
  const done = (id: string, kind: Task["kind"] = "code") => task(id, { state: "done", kind });
  const only = goal({ tasks: ["1", "2"].map(member) });
  const mixed = goal({ tasks: ["1", "2", "3", "4"].map(member) });

  assert.equal(progressText(progressOf(only, [research("1", "done"), research("2", "active")])), "1 of 2 published");
  assert.equal(progressText(progressOf(only, [research("1", "active"), research("2", "ready")])), "0 of 2 published", "a research goal says published before anything is");
  assert.equal(progressText(progressOf(mixed, [research("1", "active"), done("2", "code"), task("3"), task("4")])), "1 of 4 done: 1 merged, 0 published");
  assert.equal(progressText(progressOf(mixed, [research("1", "active"), task("2"), task("3"), task("4")])), "0 of 4 done");
  assert.equal(progressText(progressOf(only, [done("1"), done("2", "document")])), "2 of 2 merged");
  assert.equal(progressText(progressOf(mixed, [research("1", "done"), done("2"), task("3"), task("4", { state: "cancelled" })])), "2 of 4 done: 1 merged, 1 published, 1 cancelled");
  assert.deepEqual(progressOf(mixed, [research("1", "done"), done("2"), task("3"), task("4")]), { done: 2, merged: 1, published: 1, inPlace: 0, research: 1, total: 4, cancelled: 0, folders: false });
  assert.equal(progressText(progressOf(goal({ tasks: [{ ...member("1"), kind: "research", state: "done" }, { ...member("2"), kind: "research", state: "done" }], merged: 2, total: 2 }), [])), "2 of 2 published", "a goal read from the snapshot alone says published too");
  assert.equal(progressMeterLabel({ done: 1, merged: 0, published: 1, inPlace: 0, research: 2, total: 2, cancelled: 0, folders: false }), "Tasks published", "by the kinds of the goal, not by what is done yet");
  assert.equal(progressMeterLabel({ done: 1, merged: 1, published: 0, inPlace: 0, research: 0, total: 2, cancelled: 0, folders: false }), "Tasks merged");
  assert.equal(progressMeterLabel({ done: 0, merged: 0, published: 0, inPlace: 0, research: 1, total: 2, cancelled: 0, folders: false }), "Tasks done");
});

test("progress says done, never merged, for tasks that changed only folders in place", () => {
  const folder = { kind: "folder" as const };
  const repository = { kind: "repository" as const };
  const inPlace = (id: string) => task(id, { state: "done", delivery: [{ root: "notes", commit: "d", tree: "t", changes: { added: ["a.md"], changed: [], removed: [], left: 0 } }] });
  const merged = (id: string) => task(id, { state: "done", delivery: [{ root: "api", commit: "c", tree: "t" }, { root: "notes" }] });
  const two = goal({ tasks: ["1", "2"].map(member) });
  const three = goal({ tasks: ["1", "2", "3"].map(member) });

  assert.equal(progressText(progressOf(two, [task("1"), task("2")], [folder])), "0 of 2 done", "a project of folders says done before anything is");
  assert.equal(progressText(progressOf(two, [inPlace("1"), inPlace("2")], [folder])), "2 of 2 done");
  assert.equal(progressText(progressOf(goal({ merged: 2, total: 2 }), [], [folder])), "2 of 2 done", "read from the snapshot alone");
  assert.equal(progressMeterLabel(progressOf(two, [inPlace("1"), task("2")], [folder])), "Tasks done");
  assert.equal(progressText(progressOf(three, [inPlace("1"), merged("2"), task("3")], [repository, folder])), "2 of 3 done: 1 merged, 1 changed in place");
  assert.equal(progressText(progressOf(three, [inPlace("1"), task("2"), task("3")], [repository, folder])), "1 of 3 done");
  assert.equal(progressText(progressOf(three, [merged("1"), task("2"), task("3")], [repository, folder])), "1 of 3 merged", "a mixed project keeps merged while only repositories changed");
});

test("a goal with research says so in its ready, ship and running texts, and a goal without research keeps the words it had", () => {
  const code = [{ kind: "code" as const }, { kind: "document" as const }];
  const mixed = [{ kind: "code" as const }, { kind: "research" as const }];

  assert.equal(readyText(code), "Every task is merged. The goal is ready to push.");
  assert.equal(readyText(mixed), "Every task is done. The research is in Records. The goal is ready to push.");
  assert.equal(shipIntro(code), "Every task is merged into");
  assert.equal(shipIntro(mixed), "Every code and document task is merged into");
  assert.equal(hasRepositoryWork([{ kind: "research" }]), false);
  assert.equal(hasRepositoryWork(mixed), true);
  assert.equal(hasResearch(code), false);
  assert.equal(countText(1, "task was", "tasks were"), "1 task was");
  assert.equal(countText(2, "task was", "tasks were"), "2 tasks were");
});

test("the published tasks of a goal are its research tasks that have a record, in the order of the goal", () => {
  const tasks = [
    { task_id: "t1", title: "Survey", kind: "research" as const, record: "research/2026-11-28-survey" },
    { task_id: "t2", title: "Code", kind: "code" as const, record: "research/2026-11-28-not-a-research-task" },
    { task_id: "t3", title: "Unfinished", kind: "research" as const },
    { task_id: "t4", title: "Empty", kind: "research" as const, record: "" },
    { task_id: "t5", title: "Compare", kind: "research" as const, record: "research/2026-11-28-compare" },
  ];

  assert.deepEqual(publishedTasks(tasks), [
    { task_id: "t1", title: "Survey", record: "research/2026-11-28-survey" },
    { task_id: "t5", title: "Compare", record: "research/2026-11-28-compare" },
  ]);
  assert.equal(publishedDoneText([], true), "Done. The research is in Records. Nothing was pushed.");
  assert.equal(publishedDoneText(["notes"], false), "Done. The folder notes was changed in place. Nothing in it is pushed.");
  assert.equal(publishedDoneText(["notes"], true), "Done. The research is in Records. The folder notes was changed in place. Nothing in it is pushed.");
});

test("a task needs the owner when it is blocked, frozen, stalled or out of attempts, and a task that only waits does not", () => {
  assert.equal(taskNeedsYou(task("1", { attention: "stalled" })), true);
  assert.equal(taskNeedsYou(task("1", { attention: "blocked" })), true);
  assert.equal(taskNeedsYou(task("1", { attention: "frozen" })), true);
  assert.equal(taskNeedsYou(task("1", { waiting: "it has used its 3 attempts", waiting_needs_you: true })), true);
  assert.equal(taskNeedsYou(task("1", { waiting: "waiting for Task a" })), false);
  assert.equal(taskNeedsYou(task("1", { waiting: "needs you: whatever the words say" })), false, "the flag decides, never the words");
  assert.equal(taskNeedsYou(task("1", { attention: "approve" })), false);
  assert.equal(taskNeedsYou(task("1")), false);
});

test("the one thing a goal needs from the owner follows its state", () => {
  assert.deepEqual(needOf(goal({ state: "proposed" }), []), { kind: "plan", text: "Read the plan and approve it." });
  assert.deepEqual(needOf(goal({ state: "ready_to_ship" }), []), { kind: "ship", text: "Approve the push." });
  assert.equal(needOf(goal({ state: "planning" }), []), null);
  assert.deepEqual(needOf(goal({ state: "planning", problem: "a cycle" }), []), { kind: "plan_failed", text: "Planning failed. Retry it or cancel the goal." });
  const running = goal({ state: "running", tasks: [member("1"), member("2")] });
  assert.equal(needOf(running, [task("1")]), null);
  assert.deepEqual(needOf(running, [task("1", { attention: "stalled" })]), { kind: "tasks", text: "1 task needs you." });
  assert.equal(needOf(running, [task("1", { attention: "stalled" }), task("2", { attention: "blocked" })])?.text, "2 tasks need you.");
  assert.equal(needOf(running, [task("1"), task("orphan", { attention: "stalled" })]), null, "a task the plan does not hold is not the goal's to ask about");
  assert.equal(needOf(goal({ state: "shipped" }), []), null);
  assert.equal(needOf(goal({ state: "cancelled" }), []), null);
});

test("the inbox lists goals that wait for a plan, a retry or a push, and leaves stalled tasks to the task list", () => {
  const goals = [goal({ id: "a", state: "proposed" }), goal({ id: "b", state: "running" }), goal({ id: "c", state: "ready_to_ship" }), goal({ id: "d", state: "planning", problem: "x" })];
  const stalled = [task("1", { goal_id: "b", attention: "stalled" })];

  assert.deepEqual(goalsNeedingYou(goals, stalled).map(({ goal: g }) => g.id), ["a", "c", "d"]);
});

test("goal and task states read as plain words", () => {
  assert.equal(goalStateLabel(goal({ state: "ready_to_ship" })), "Ready to push");
  assert.equal(goalStateLabel(goal({ state: "planning", problem: "x" })), "Planning failed");
  assert.equal(goalStateLabel(goal({ state: "proposed" })), "Plan ready");
  assert.equal(goalTaskStateLabel({ state: "done" }), "Merged");
  assert.equal(goalTaskStateLabel({ state: "done", kind: "code" }), "Merged");
  assert.equal(goalTaskStateLabel({ state: "done", kind: "document" }), "Merged");
  assert.equal(goalTaskStateLabel({ state: "done", kind: "research" }), "Published", "a research task is published to Records, never merged");
  const changes = { added: ["a.md"], changed: [], removed: [], left: 0 };
  assert.equal(goalTaskStateLabel({ state: "done", kind: "code", delivery: [{ root: "notes", commit: "d", tree: "t", changes }] }), "Done", "a task that changed only a folder is done in place, never merged");
  assert.equal(goalTaskStateLabel({ state: "done", kind: "code", delivery: [{ root: "api", commit: "c", tree: "t" }, { root: "notes", commit: "d", tree: "t", changes }] }), "Merged");
  assert.equal(goalTaskStateLabel({ state: "verified", kind: "research" }), "Publishing", "a verified research task is being published, not merged");
  assert.equal(goalTaskStateLabel({ state: "verified" }), "Merging");
  assert.equal(goalTaskStateLabel({ state: "changes_requested" }), "Needs changes");
});

test("goal tasks are grouped under their goal in plan order, newest goal first, and single tasks stay apart", () => {
  const first = goal({ id: "g1", tasks: [{ task_id: "2", key: "b", title: "", state: "ready", persona_id: "", attempts: 0, attention: "" }, { task_id: "1", key: "a", title: "", state: "ready", persona_id: "", attempts: 0, attention: "" }] });
  const second = goal({ id: "g2" });
  const tasks = [task("1"), task("2"), task("s", { goal_id: "" }), task("9", { goal_id: "g2" }), task("o", { goal_id: "gone" })];

  const { standalone, groups } = partitionTasks(tasks, [first, second]);

  assert.deepEqual(standalone.map((t) => t.id), ["s"]);
  assert.deepEqual(groups.map((g) => [g.goalId, g.tasks.map((t) => t.id)]), [["g2", ["9"]], ["g1", ["2", "1"]], ["gone", ["o"]]]);
  assert.equal(groups[2].goal, undefined);
});

test("a goal with no tasks yet has no group", () => {
  assert.deepEqual(partitionTasks([], [goal()]).groups, []);
});

test("dependency titles name the task, and say so when the task is not on the board", () => {
  const tasks = [task("1"), task("2", { deps: ["1", "zz"] })];
  assert.deepEqual(dependencyTitles(tasks[1], tasks), ["Task 1", "another task"]);
});

test("the waiting line is dropped when it only repeats the tasks a task waits for", () => {
  const blocked = task("2", { deps: ["1"], waiting: "waiting for Task 1" });
  assert.equal(waitingNote(blocked), null);
  assert.equal(waitingNote(task("2", { deps: ["1"], waiting: "waiting for Task 1 and 1 more" })), null);
  assert.equal(waitingNote(task("2", { deps: ["1"], waiting: "waiting on Task 1, which is frozen" })), "waiting on Task 1, which is frozen");
  assert.equal(waitingNote(task("2", { deps: ["1"], waiting: "the reviewer role takes no tasks yet" })), "the reviewer role takes no tasks yet");
  assert.equal(waitingNote(task("2", { deps: [], waiting: "waiting for a question" })), "waiting for a question");
  assert.equal(waitingNote(task("2", { deps: ["1"], waiting: "waiting for your answer", waiting_needs_you: true })), "waiting for your answer");
  assert.equal(waitingNote(task("2", { waiting: "" })), null);
});

test("every finding shows its place, and its severity has a word and a shape as well as a color", () => {
  assert.equal(findingPlace({ path: "limit.go", line: 4 }), "limit.go:4");
  assert.deepEqual(severityInfo("blocker"), { label: "Blocker", tone: "danger", icon: "alert" });
  assert.deepEqual(severityInfo("major"), { label: "Major", tone: "interrupted", icon: "diamond" });
  assert.deepEqual(severityInfo("minor"), { label: "Minor", tone: "idle", icon: "dot" });
  assert.equal(severityInfo("odd").label, "Odd");
  const icons = new Set(["blocker", "major", "minor"].map((s) => severityInfo(s).icon));
  assert.equal(icons.size, 3);
});

test("a review verdict and a category result read as a word with a mark", () => {
  assert.deepEqual(reviewVerdictLabel("approved"), { label: "Approved", tone: "ok", icon: "check" });
  assert.deepEqual(reviewVerdictLabel("changes_requested"), { label: "Changes requested", tone: "danger", icon: "close" });
  assert.deepEqual(categoryResultLabel("pass"), { label: "Passed", tone: "ok", icon: "check" });
  assert.deepEqual(categoryResultLabel("fail"), { label: "Failed", tone: "danger", icon: "close" });
});

test("dropped findings are explained, and nothing is said when none were dropped", () => {
  assert.equal(droppedNote(0), "");
  assert.equal(droppedNote(1), "1 finding was dropped because it named no file and line that exist.");
  assert.equal(droppedNote(3), "3 findings were dropped because they named no file and line that exist.");
});

const receipt = (gate: string, commit: string, extra: Partial<Receipt> = {}): Receipt => ({
  id: `${gate}-${commit}`, gate, verdict: "pass", commit, started_at: at, ended_at: at, evidence: [], review: null, ...extra,
});

test("receipts split into the gates on the task's own commit and the review", () => {
  const review = { verdict: "approved" as const, categories: [], findings: [], dropped: 0, reasoning: "" };
  const receipts = [
    receipt("build", "old"), receipt("build", "c1", { verdict: "fail" }), receipt("build", "c1"), receipt("test", "c1"),
    receipt("review", "old", { review: { ...review, verdict: "changes_requested" } }), receipt("review", "c1", { review }),
  ];

  const split = splitReceipts(receipts, "c1");

  assert.deepEqual(split.own.map((r) => `${r.gate}@${r.commit}:${r.verdict}`), ["build@c1:pass", "test@c1:pass"], "the latest check of each gate on this commit, and no review");
  assert.equal(split.review?.commit, "c1");
  assert.equal(split.reviewIsCurrent, true);
  assert.deepEqual(split.earlierReviews.map((r) => r.commit), ["old"], "the review that sent the task back stays on the page");
});

test("with several roots each root's gates bind to that root's delivered commit and the task-wide gates to the task's digest", () => {
  const delivery = [{ root: "api", commit: "a1", tree: "ta" }, { root: "web", commit: "w1", tree: "tw" }, { root: "docs" }];
  const receipts = [
    receipt("test", "a0", { root: "api" }), receipt("test", "a1", { root: "api" }), receipt("test", "w1", { root: "web" }),
    receipt("checklist", "digest"), receipt("test", "a1", { root: "web" }),
  ];

  const split = splitReceipts(receipts, "digest", delivery);

  assert.deepEqual(split.own.map((r) => `${r.root ?? ""}:${r.gate}@${r.commit}`), ["api:test@a1", "web:test@w1", ":checklist@digest"], "the same gate in two roots is two rows, and a commit of another root does not count");
});

test("the guard's notes of the receipts shown are listed once each, in order", () => {
  const diff = (notes: string[]) => ({ kind: "diff", ref: "", summary: "", notes });
  const receipts = [
    receipt("guard", "c1", { evidence: [diff(["a", "b"])] }),
    receipt("guard", "c1", { evidence: [diff(["b"]), diff(["c"])] }),
    receipt("build", "c1"),
  ];

  assert.deepEqual(guardNotes(receipts), ["a", "b", "c"]);
  assert.deepEqual(guardNotes([]), []);
});

test("a review of an earlier commit is shown and marked as not current", () => {
  const review = { verdict: "changes_requested" as const, categories: [], findings: [], dropped: 0, reasoning: "" };
  const split = splitReceipts([receipt("review", "old", { review })], "c2");

  assert.equal(split.review?.commit, "old");
  assert.equal(split.reviewIsCurrent, false);
  assert.deepEqual(splitReceipts([], "c2"), { own: [], review: undefined, reviewIsCurrent: false, earlierReviews: [], consults: [] });
});

test("a consult's receipts are kept apart from the review, so the review shown is always the reviewer's", () => {
  const review = { verdict: "approved" as const, categories: [], findings: [], dropped: 0, reasoning: "" };
  const split = splitReceipts([receipt("review", "c1", { review }), receipt("consult-ux", "c1", { review: { ...review, verdict: "changes_requested" }, verdict: "fail" })], "c1");

  assert.equal(split.review?.gate, "review");
  assert.equal(split.review?.review?.verdict, "approved");
  assert.deepEqual(split.earlierReviews, []);
  assert.deepEqual(split.consults.map((r) => r.gate), ["consult-ux"]);
});

test("every goal event updates the goal list the way the engine records it", () => {
  const submitted = event("goal.submitted", { goal_id: "g1", project_id: "p", brief: "Add a thing" });
  let goals = applyGoalEvent([], submitted).goals;
  assert.deepEqual(goals.map((g) => [g.id, g.state, g.brief]), [["g1", "planning", "Add a thing"]]);
  assert.equal(applyGoalEvent(goals, submitted).goals.length, 1, "the same event twice adds nothing");

  goals = applyGoalEvent(goals, event("goal.plan_failed", { goal_id: "g1", problem: "a cycle" })).goals;
  assert.deepEqual([goals[0].state, goals[0].problem], ["planning", "a cycle"]);

  goals = applyGoalEvent(goals, event("goal.replanning", { goal_id: "g1" })).goals;
  assert.deepEqual([goals[0].state, goals[0].problem], ["planning", ""], "a new host run clears the old failure");
  assert.equal(needOf(goals[0], []), null, "so the page shows the host planning, not a retry button");

  goals = applyGoalEvent(goals, event("goal.plan_proposed", { goal_id: "g1", plan })).goals;
  assert.deepEqual([goals[0].state, goals[0].problem, goals[0].plan.rationale], ["proposed", "", "a first"]);
  assert.deepEqual(goals[0].plan.items.map((i) => [i.key, i.title, i.size, i.depends_on, i.depends_on_keys]), [["a", "Task a", "S", [], []], ["b", "Task b", "M", ["Task a"], ["a"]]]);
  assert.deepEqual(goals[0].plan.items[1].scope, ["b/**"]);

  goals = applyGoalEvent(goals, event("goal.plan_sent_back", { goal_id: "g1", note: "split b" })).goals;
  assert.deepEqual([goals[0].state, goals[0].note, goals[0].plan.items.length], ["planning", "split b", 2]);

  goals = applyGoalEvent(applyGoalEvent(goals, event("goal.plan_proposed", { goal_id: "g1", plan })).goals, event("goal.approved", { goal_id: "g1", task_ids: ["t1", "t2"], approved_by: "owner", note: "" })).goals;
  assert.deepEqual([goals[0].state, goals[0].total, goals[0].tasks.map((t) => [t.task_id, t.key, t.state])], ["running", 2, [["t1", "a", "ready"], ["t2", "b", "ready"]]]);
  assert.equal(goals[0].plan.items[1].task_id, "t2");

  goals = applyGoalEvent(goals, event("goal.ready", { goal_id: "g1" })).goals;
  assert.equal(goals[0].state, "ready_to_ship");

  const landings = [{ root: "r", branch: "scv/goal-g1", pushed: true, pull_request: "", compare: "https://github.com/o/r/compare/main...x" }, { root: "web", branch: "scv/goal-g1", pushed: true, pull_request: "https://github.com/o/web/pull/2", compare: "" }];
  goals = applyGoalEvent(goals, event("goal.shipped", { goal_id: "g1", landings })).goals;
  assert.deepEqual([goals[0].state, goals[0].landings], ["shipped", landings]);

  goals = applyGoalEvent(goals, event("goal.cancelled", { goal_id: "g1" })).goals;
  assert.equal(goals[0].state, "cancelled");
});

test("a goal the host answered waits for the owner to close it or ask for a plan, and keeps its answer after either", () => {
  let goals = applyGoalEvent([], event("goal.submitted", { goal_id: "g1", project_id: "p", brief: "Which port?" })).goals;
  goals = applyGoalEvent(goals, event("goal.replied", { goal_id: "g1", answer: "Port **8080**." })).goals;

  assert.deepEqual([goals[0].state, goals[0].answer, goals[0].answered], ["planning", "Port **8080**.", true]);
  assert.deepEqual(needOf(goals[0], []), { kind: "answered", text: "The host answered instead of planning. Close the goal or ask for a plan." });
  assert.deepEqual([goalStateLabel(goals[0]), goalStateTone(goals[0])], ["Answered", "signal"]);
  assert.deepEqual(goalsNeedingYou(goals, []).map(({ need }) => need.kind), ["answered"]);

  const closed = applyGoalEvent(goals, event("goal.cancelled", { goal_id: "g1" })).goals;
  assert.deepEqual([closed[0].answer, needOf(closed[0], []), goalStateLabel(closed[0]), goalStateTone(closed[0])], ["Port **8080**.", null, "Closed", "idle"]);

  const planned = applyGoalEvent(goals, event("goal.replanning", { goal_id: "g1" })).goals;
  assert.deepEqual([planned[0].answer, planned[0].answered, needOf(planned[0], []), goalStateLabel(planned[0])], ["Port **8080**.", false, null, "Planning"]);
});

test("a goal that was published is shipped and has no pull request and no compare link, because nothing was pushed", () => {
  const goals = applyGoalEvent([goal()], event("goal.published", { goal_id: "g1" })).goals;

  assert.deepEqual([goals[0].state, goals[0].landings, goals[0].published], ["shipped", [], true]);
  assert.equal(goalStateLabel(goals[0]), "Published");
});

test("a goal that was pushed is labelled Pushed and is not published, and a published one never says pushed", () => {
  const pushed = applyGoalEvent([goal()], event("goal.shipped", { goal_id: "g1", landings: [{ root: "r", branch: "b", pushed: true, pull_request: "", compare: "https://github.com/o/r/compare/main...b" }] })).goals[0];

  assert.deepEqual([pushed.published, goalStateLabel(pushed)], [false, "Pushed"]);
  assert.equal(goalStateLabel(goal({ state: "shipped", published: true })), "Published");
  assert.notEqual(goalStateLabel(goal({ state: "ready_to_ship" })), "Published");
});

test("an event about a goal the client does not know asks for a reload, and an event about something else changes nothing", () => {
  const unknown = applyGoalEvent([goal()], event("goal.ready", { goal_id: "nope" }));
  assert.equal(unknown.refresh, true);
  assert.equal(unknown.goals[0].state, "running");
  const other = applyGoalEvent([goal()], event("task.ready", { task_id: "t" }));
  assert.deepEqual([other.refresh, other.goals[0].state], [false, "running"]);
});

test("the goal an event belongs to comes from the event, or from the task it is about", () => {
  const taskGoal = (id: string) => (id === "t1" ? "g9" : "");
  assert.equal(goalIdOf(event("goal.cancelled", { goal_id: "g1" }), taskGoal), "g1");
  assert.equal(goalIdOf(event("task.merged", { task_id: "t1", goal_id: "g2", commit: "c" }), taskGoal), "g2");
  assert.equal(goalIdOf(event("task.published", { task_id: "t1", goal_id: "g3", record: "research/x", commit: "c" }), taskGoal), "g3");
  assert.equal(goalIdOf(event("task.started", { task_id: "t1", run_id: "r", persona_id: "p", attempt: 1, base: "b" }), taskGoal), "g9");
  assert.equal(goalIdOf(event("task.ready", { task_id: "standalone" }), taskGoal), "");
  assert.equal(goalIdOf(event("run.hibernated", { run_id: "r" }), taskGoal), "");
});

const spent = task("t", { state: "changes_requested", waiting: "needs you: it has used its 3 attempts", waiting_needs_you: true });
const orphaned = task("u", { waiting: "needs you: waiting on Build alpha, which was cancelled. Cancel this task too to finish the goal without it, or cancel the goal.", waiting_needs_you: true });

test("a goal task that used its attempts needs the owner and so does a dependent of a task the owner cancelled", () => {
  const running = goal({ tasks: [member("t"), member("u")] });

  assert.equal(taskNeedsYou(spent), true);
  assert.equal(taskNeedsYou(orphaned), true);
  assert.deepEqual(needOf(running, [spent]), { kind: "tasks", text: "1 task needs you." });
  assert.deepEqual(needOf(running, [spent, orphaned]), { kind: "tasks", text: "2 tasks need you." });
});

test("the tasks that need the owner are one list for the inbox, the badge and the announcement: single tasks to approve, and every goal task that is stuck", () => {
  const single = task("single", { goal_id: "", state: "verified", attention: "approve" });
  const merging = task("merging", { state: "verified" });
  const stuck = task("stuck", { state: "verifying", attention: "stalled" });
  const waits = task("waits", { waiting: "waiting for Task a" });

  assert.deepEqual(tasksNeedingYou([single, merging, stuck, waits, spent, orphaned]).map((t) => t.id), ["single", "stuck", "t", "u"]);
});

test("what a task needs is said in the words of the attention or of the waiting reason", () => {
  assert.equal(taskNeedText(task("1", { attention: "stalled" })), "A check could not finish");
  assert.equal(taskNeedText(task("1", { attention: "approve", goal_id: "", state: "verified" })), "Needs your approval");
  assert.equal(taskNeedText(spent), "Needs you: it has used its 3 attempts");
  assert.equal(taskNeedText(task("1", { waiting: "its run stopped, resume or stop it", waiting_needs_you: true })), "Its run stopped, resume or stop it");
  assert.equal(taskNeedText(task("1", { waiting: "needs you: but the flag says no" })), "");
});

test("a cancelled goal that still has open tasks needs the owner to cancel again, and one with none does not", () => {
  const cancelled = goal({ state: "cancelled", tasks: [member("1"), member("2")] });
  const tasks = [task("1", { state: "cancelled" }), task("2", { state: "active" })];

  assert.deepEqual(openTasksOf(cancelled, tasks).map((t) => t.id), ["2"]);
  assert.deepEqual(needOf(cancelled, tasks), { kind: "cancel_open", text: "The goal is cancelled but 1 task is still open. Cancel it again." });
  assert.deepEqual(goalsNeedingYou([cancelled], tasks).map(({ need }) => need.kind), ["cancel_open"]);
  assert.equal(needOf(cancelled, [task("1", { state: "cancelled" }), task("2", { state: "done" })]), null);
  assert.equal(needOf(goal({ state: "cancelled" }), []), null);
});

test("every per-task button has an id of its own and a label that names the task", () => {
  assert.deepEqual(taskButton("Check again", { id: "t1", title: "Build alpha" }), { id: "check-again-t1", aria: "Check again: Build alpha" });
  const ids = new Set([taskButton("Check again", { id: "t1", title: "A" }).id, taskButton("Check again", { id: "t2", title: "A" }).id, taskButton("Stop", { id: "t1", title: "A" }).id]);
  assert.equal(ids.size, 3, "the same verb on two tasks, and two verbs on one task, never share an id");
});

test("a kind chip names a document and a research task and leaves a code task, or an unknown kind, without one", () => {
  assert.equal(kindLabel("code"), "");
  assert.equal(kindLabel("document"), "Document");
  assert.equal(kindLabel("research"), "Research");
  assert.equal(kindLabel(undefined), "");
  assert.equal(kindLabel("poetry" as never), "", "a kind this client does not know shows no chip");
});
