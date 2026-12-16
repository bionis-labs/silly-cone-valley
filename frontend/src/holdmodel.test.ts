import assert from "node:assert/strict";
import { test } from "node:test";
import type { Goal, PlanCheck } from "./api.ts";
import { decodeEvent } from "./events.ts";
import { applyGoalEvent, goalsNeedingYou, noAutoApproval } from "./goalmodel.ts";
import {
  countdownText, defaultAutoApproval, heldUntil, holdNotices, holdTransitions, lastCheckText, noticeText, parseSettings, savedText, secondsLeft, settingsSummary, sizesUpTo,
} from "./holdmodel.ts";

const until = "2026-11-30T15:02:00Z";
const note = "Approved automatically by Erlich: 3 items, sizes S M S, rule: project auto-approval";

const goal = (extra: Partial<Goal> = {}): Goal => ({
  id: "g1", project_id: "p", brief: "Add a /version endpoint\nwith a test", state: "proposed", branch: "", problem: "", note: "", answer: "", answered: false,
  plan: { rationale: "", items: [] }, tasks: [], total: 0, merged: 0, cancelled: 0, pull_request: "", compare: "", published: false, plan_wait: "",
  auto_approval: noAutoApproval, ...extra,
});

const held = (extra: Partial<Goal> = {}) => goal({ auto_approval: { ...noAutoApproval, checked: true, held_until: until }, ...extra });
const auto = (extra: Partial<Goal> = {}) => goal({ state: "running", auto_approval: { ...noAutoApproval, checked: true, approved_by: "engine", note }, ...extra });

const event = (type: string, data: object) => {
  const decoded = decodeEvent({ seq: 1, type, v: 1, at: "2026-11-30T15:00:00Z", data });
  assert.ok(decoded);
  return decoded;
};

test("the countdown is minutes and seconds, rounds up, and says starting now at zero", () => {
  const now = Date.parse("2026-11-30T15:00:17.400Z");
  assert.equal(secondsLeft(until, now), 103);
  assert.equal(countdownText(103), "Starts in 1:43");
  assert.equal(countdownText(120), "Starts in 2:00");
  assert.equal(countdownText(9), "Starts in 0:09");
  assert.equal(countdownText(1), "Starts in 0:01");
  assert.equal(secondsLeft(until, Date.parse(until) + 5000), 0);
  assert.equal(countdownText(0), "Starting now");
});

test("only a proposed plan is held, whatever an old deadline says", () => {
  assert.equal(heldUntil(held()), until);
  assert.equal(heldUntil(held({ state: "running" })), null);
  assert.equal(heldUntil(goal()), null);
});

test("a held plan is a notification, not a need, and a plan with no hold still asks", () => {
  assert.deepEqual(goalsNeedingYou([held()], []), []);
  assert.equal(goalsNeedingYou([goal()], []).length, 1);
  assert.deepEqual(holdNotices([held(), goal({ id: "g2" }), auto({ id: "g3" }), auto({ id: "g4", state: "ready_to_ship" })]).map((n) => [n.goal.id, n.kind]), [["g1", "held"], ["g3", "approved"]]);
});

test("the notification lines name the goal by its first line in quotes", () => {
  const [hold, approved] = holdNotices([held(), auto({ id: "g3" })]);
  assert.equal(noticeText(hold), "Plan for “Add a /version endpoint” will start when its hold ends.");
  assert.equal(noticeText(approved), "Plan for “Add a /version endpoint” was approved automatically. Its tasks are running.");
});

test("the hold is announced once when it starts and once when it ends, never on the first load", () => {
  assert.deepEqual(holdTransitions(null, [held()]), []);
  assert.deepEqual(holdTransitions([goal()], [held()]), ["Plan for “Add a /version endpoint” qualified for auto-approval. It starts when its hold ends unless you stop it."]);
  assert.deepEqual(holdTransitions([held()], [held()]), []);
  assert.deepEqual(holdTransitions([held()], [auto()]), ["Plan for “Add a /version endpoint” was approved automatically. Its tasks are starting."]);
  assert.deepEqual(holdTransitions([held()], [goal()]), ["Auto-approval stopped for “Add a /version endpoint”. The plan waits for you."]);
  assert.deepEqual(holdTransitions([held()], [goal({ state: "running", auto_approval: { ...noAutoApproval, approved_by: "owner" } })]), []);
});

test("the goal events move the hold on the client without a reload", () => {
  let goals = applyGoalEvent([goal()], event("goal.auto_approval_held", { goal_id: "g1", until })).goals;
  assert.equal(heldUntil(goals[0]), until);
  goals = applyGoalEvent(goals, event("goal.auto_approval_stopped", { goal_id: "g1" })).goals;
  assert.equal(heldUntil(goals[0]), null);
  goals = applyGoalEvent([held()], event("goal.approved", { goal_id: "g1", task_ids: [], approved_by: "engine", note })).goals;
  assert.equal(goals[0].state, "running");
  assert.equal(goals[0].auto_approval.approved_by, "engine");
  assert.equal(goals[0].auto_approval.note, note);
  assert.equal(goals[0].auto_approval.held_until, null);
  const owner = applyGoalEvent([held()], event("goal.approved", { goal_id: "g1", task_ids: [], approved_by: "owner", note: "" })).goals;
  assert.equal(owner[0].auto_approval.approved_by, "owner");
});

test("the settings read as one plain sentence", () => {
  assert.equal(settingsSummary(defaultAutoApproval), "On. Plans of up to 12 tasks, each size S, M or L, with only code, document and research tasks, start after a 30 second hold.");
  assert.equal(settingsSummary({ on: true, max_items: 1, max_size: "S", kinds: ["research"], hold_seconds: 0 }), "On. Plans of 1 task, each size S, with only research tasks, start at once.");
  assert.equal(settingsSummary({ on: true, max_items: 2, max_size: "S", kinds: ["code"], hold_seconds: 1 }), "On. Plans of up to 2 tasks, each size S, with only code tasks, start after a 1 second hold.");
  assert.equal(settingsSummary({ ...defaultAutoApproval, on: false }), "Off. Every plan waits for you.");
  assert.equal(settingsSummary(defaultAutoApproval, false), "On. Plans of up to 12 tasks, each size S, M or L, with only code and document tasks, start after a 30 second hold.", "a project whose home is a folder cannot run research, so research is not listed");
  assert.equal(sizesUpTo("L"), "S, M or L");
});

test("the latest check says whether the plan qualified and why not, with its own words", () => {
  const check = (extra: Partial<PlanCheck>): PlanCheck => ({ goal_id: "g1", brief: "Add a /version endpoint\nmore", state: "running", qualified: true, reason: "", held: false, approved_by: "", ...extra });
  assert.equal(lastCheckText(null), null);
  assert.equal(lastCheckText(check({ state: "proposed", qualified: false, reason: "The plan has 6 items; this project allows up to 4" })), "The latest plan, “Add a /version endpoint”, waited for you: The plan has 6 items; this project allows up to 4.");
  assert.equal(lastCheckText(check({ state: "proposed", held: true })), "The latest plan, “Add a /version endpoint”, qualified and starts when its hold ends, unless you stop it.");
  assert.equal(lastCheckText(check({ state: "proposed" })), "The latest plan, “Add a /version endpoint”, qualified, but its hold was stopped, so it waits for you.");
  assert.equal(lastCheckText(check({ approved_by: "engine" })), "The latest plan, “Add a /version endpoint”, qualified and was approved automatically.");
  assert.equal(lastCheckText(check({ approved_by: "owner" })), "The latest plan, “Add a /version endpoint”, qualified, and you decided it yourself.");
  assert.equal(lastCheckText(check({ state: "cancelled" })), "The latest plan, “Add a /version endpoint”, qualified, and you decided it yourself.");
});

test("a save that turns the switch off says the plans it stopped wait for you", () => {
  const on = { ...defaultAutoApproval };
  const off = { ...defaultAutoApproval, on: false };
  assert.equal(savedText(off, 0), "Saved. Off. Every plan waits for you.");
  assert.equal(savedText(off, 1), "Saved. Off. Every plan waits for you. The plan that was about to start waits for you too.");
  assert.equal(savedText(off, 2), "Saved. Off. Every plan waits for you. The 2 plans that were about to start wait for you too.");
  assert.equal(savedText(on, 2), `Saved. ${settingsSummary(on)}`, "a switch left on keeps its holds");
});

test("the settings form checks each limit and the hold and keeps kinds in their own order", () => {
  assert.deepEqual(parseSettings({ on: true, maxItems: " 6 ", maxSize: "L", kinds: ["research", "code"], hold: " 45 " }), { settings: { on: true, max_items: 6, max_size: "L", kinds: ["code", "research"], hold_seconds: 45 } });
  for (const bad of ["0", "31", "2.5", "", "four"]) assert.equal("field" in parseSettings({ on: true, maxItems: bad, maxSize: "M", kinds: ["code"], hold: "30" }) ? "max-items" : "", "max-items", bad);
  assert.deepEqual(parseSettings({ on: true, maxItems: "1", maxSize: "XL", kinds: ["code"], hold: "30" }), { problem: "Pick the largest size: S, M or L.", field: "max-size" });
  assert.deepEqual(parseSettings({ on: true, maxItems: "12", maxSize: "M", kinds: [], hold: "30" }), { problem: "Pick at least one kind of task, or turn auto-approval off.", field: "kinds" });
  assert.deepEqual(parseSettings({ on: false, maxItems: "12", maxSize: "M", kinds: [], hold: "30" }), { problem: "Pick at least one kind of task, so the limits are ready when you turn auto-approval on.", field: "kinds" });
  assert.deepEqual(parseSettings({ on: false, maxItems: "30", maxSize: "S", kinds: ["code"], hold: "0" }), { settings: { on: false, max_items: 30, max_size: "S", kinds: ["code"], hold_seconds: 0 } });
  for (const bad of ["-1", "3601", "1.5", "", "soon"]) assert.deepEqual(parseSettings({ on: true, maxItems: "4", maxSize: "M", kinds: ["code"], hold: bad }), { problem: "Enter a whole number of seconds from 0 to 3600.", field: "hold" }, bad);
});
