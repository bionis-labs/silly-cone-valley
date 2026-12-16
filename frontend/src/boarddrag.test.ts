import assert from "node:assert/strict";
import { test } from "node:test";

import type { Task } from "./api.ts";
import { refusal } from "./boardnav.ts";
import { blockedTargets, moveTargets, stages, stageOf, type Stage } from "./board.ts";
import { captionFor, edgeScroll, holdMs, liftedText, offerReasons, otherProjectReason, press, slop, step, verdictFor, zoneAt, type Drag, type Input, type Outcome, type Zone } from "./boarddrag.ts";

const base: Task = {
  id: "t", project_id: "p", title: "T", objective: "o", criteria: [], constraints: [], scope: [], state: "draft", persona_id: "", run_id: "",
  attempts: 0, branch: "", blocker: "", frozen: "", base: "", commit: "", checklist: [], pull_request: "", compare: "", attention: "",
  goal_id: "", deps: [], role: "", size: "", stalled: "", merge: "", waiting: "", waiting_needs_you: false, state_since: "",
};
const task = (state: Task["state"], extra: Partial<Task> = {}): Task => ({ ...base, state, ...extra });

const columns = (group = ""): Zone[] => stages.filter((stage) => stage.id !== "off").map((stage, index) => ({ group, stage: stage.id, rect: { left: index * 100, top: 0, right: index * 100 + 90, bottom: 400 } }));
const zones = columns();
const at = (stage: Stage) => {
  const zone = zones.find((candidate) => candidate.stage === stage)!;
  return { x: zone.rect.left + 10, y: 50 };
};

function run(start: Drag, inputs: Input[], list: () => Zone[] = () => zones): { state: Drag; outcomes: Outcome[] } {
  let state = start;
  const outcomes: Outcome[] = [];
  for (const input of inputs) {
    const result = step(state, input, list);
    state = result.state;
    outcomes.push(result.outcome);
  }
  return { state, outcomes };
}

const mouse = press("t", "", 1, "mouse", { x: 10, y: 10 });
const touch = press("t", "", 2, "touch", { x: 10, y: 10 });

test("a point is in a column inside its edges, and a gap between columns is nowhere", () => {
  assert.equal(zoneAt(zones, { x: 0, y: 0 })?.stage, "plan");
  assert.equal(zoneAt(zones, { x: 89, y: 399 })?.stage, "plan");
  assert.equal(zoneAt(zones, { x: 90, y: 10 }), null, "the right edge is outside");
  assert.equal(zoneAt(zones, { x: 10, y: 400 }), null, "the bottom edge is outside");
  assert.equal(zoneAt(zones, { x: 150, y: 10 })?.stage, "ready");
  assert.equal(zoneAt(zones, { x: -1, y: 10 }), null);
});

test("a mouse press becomes a drag only after it moves past the slop, and a release before that is a plain click", () => {
  const small = run(mouse, [{ type: "move", at: { x: 10 + slop.mouse - 1, y: 10 } }, { type: "release", at: { x: 12, y: 10 } }]);
  assert.deepEqual(small.outcomes.map((outcome) => outcome.kind), ["none", "tap"]);
  assert.equal(small.state.phase, "idle");

  const far = run(mouse, [{ type: "move", at: { x: 10 + slop.mouse, y: 10 } }]);
  assert.deepEqual(far.outcomes, [{ kind: "lifted" }]);
  assert.equal(far.state.phase, "dragging");
  const diagonal = run(mouse, [{ type: "move", at: { x: 13, y: 14 } }]);
  assert.equal(diagonal.state.phase, "dragging", "the slop is a distance, not a per-axis limit");
});

test("a drag follows the pointer, names the column under it, and a release there drops on it", () => {
  const result = run(mouse, [{ type: "move", at: at("ready") }, { type: "move", at: { x: 195, y: 50 } }, { type: "move", at: at("working") }, { type: "release", at: at("working") }]);
  assert.deepEqual(result.outcomes.map((outcome) => outcome.kind), ["lifted", "moved", "moved", "drop"]);
  const drop = result.outcomes[3];
  assert.ok(drop.kind === "drop" && drop.on?.stage === "working");
  assert.equal(result.state.phase, "idle");

  const between = run(mouse, [{ type: "move", at: at("ready") }, { type: "move", at: { x: 195, y: 50 } }]);
  assert.ok(between.state.phase === "dragging" && between.state.over === null, "in the gap there is no target");
  const outside = run(mouse, [{ type: "move", at: at("ready") }, { type: "release", at: { x: 195, y: 50 } }]);
  assert.deepEqual(outside.outcomes[1], { kind: "drop", on: null });
});

test("a touch that moves before the hold is a scroll, and a hold lifts the card where the finger is", () => {
  const scroll = run(touch, [{ type: "move", at: { x: 10, y: 10 + slop.touch - 1 } }, { type: "move", at: { x: 10, y: 10 + slop.touch } }]);
  assert.deepEqual(scroll.outcomes.map((outcome) => outcome.kind), ["none", "scroll"]);
  assert.equal(scroll.state.phase, "idle", "the page is left to scroll");

  const held = run(touch, [{ type: "hold" }]);
  assert.deepEqual(held.outcomes, [{ kind: "lifted" }]);
  assert.ok(held.state.phase === "dragging" && held.state.at.x === 10 && held.state.at.y === 10);
  const afterHold = run(touch, [{ type: "hold" }, { type: "move", at: at("working") }, { type: "release", at: at("working") }]);
  assert.deepEqual(afterHold.outcomes.map((outcome) => outcome.kind), ["lifted", "moved", "drop"], "once lifted, a touch drags with no slop");
  assert.ok(holdMs >= 250 && holdMs <= 500, "long enough that a tap or a swipe never lifts, short enough to feel like a hold");
});

test("a mouse ignores the hold timer and a release without a lift is a tap", () => {
  const held = run(mouse, [{ type: "hold" }]);
  assert.equal(held.outcomes[0].kind, "none");
  assert.equal(held.state.phase, "pressed");
  assert.equal(run(touch, [{ type: "release", at: { x: 10, y: 10 } }]).outcomes[0].kind, "tap");
});

test("an abort ends a press or a drag and says whether the card was lifted, and an idle state ignores everything", () => {
  assert.deepEqual(run(mouse, [{ type: "abort", why: "escape" }]).outcomes, [{ kind: "abort", why: "escape", lifted: false }]);
  const lifted = run(mouse, [{ type: "move", at: at("ready") }, { type: "abort", why: "cancelled" }]);
  assert.deepEqual(lifted.outcomes[1], { kind: "abort", why: "cancelled", lifted: true });
  assert.equal(lifted.state.phase, "idle");
  const idle = run({ phase: "idle" }, [{ type: "move", at: at("ready") }, { type: "hold" }, { type: "release", at: at("ready") }, { type: "abort", why: "escape" }, { type: "look" }]);
  assert.ok(idle.outcomes.every((outcome) => outcome.kind === "none"));
});

test("looking again finds the new column under a pointer that has not moved, as after the page scrolls", () => {
  let list = zones;
  const dragging = run(mouse, [{ type: "move", at: at("ready") }], () => list);
  assert.ok(dragging.state.phase === "dragging" && dragging.state.over?.stage === "ready");
  list = columns().map((zone) => ({ ...zone, rect: { ...zone.rect, left: zone.rect.left - 100, right: zone.rect.right - 100 } }));
  const looked = step(dragging.state, { type: "look" }, () => list);
  assert.ok(looked.state.phase === "dragging" && looked.state.over?.stage === "working");
  assert.deepEqual(looked.outcome, { kind: "moved" });
});

test("the page scrolls only near the top or bottom edge, faster the closer the pointer is", () => {
  assert.equal(edgeScroll(300, 800), 0);
  assert.ok(edgeScroll(40, 800) < 0 && edgeScroll(780, 800) > 0);
  assert.ok(edgeScroll(10, 800) < edgeScroll(40, 800), "nearer the top is faster up");
  assert.ok(edgeScroll(790, 800) > edgeScroll(760, 800), "nearer the bottom is faster down");
  assert.equal(edgeScroll(-200, 800), edgeScroll(0, 800), "past the edge is as fast as the edge");
  assert.equal(edgeScroll(50, 100), 0, "a short viewport still has a middle, the bands are a quarter each");
  assert.ok(edgeScroll(10, 100) < 0 && edgeScroll(90, 100) > 0);
});

const states: Task["state"][] = ["draft", "deferred", "ready", "active", "verifying", "changes_requested", "verified", "done", "frozen", "cancelled"];

test("a column is home, a legal target or refused with a reason in every state, from the same table as the Move to menu", () => {
  for (const state of states) {
    const subject = task(state, { criteria: [{ id: "c1", text: "x" }], objective: "o" });
    const legal = new Map(moveTargets(subject).map((target) => [target.to as string, target]));
    const blocked = new Map(blockedTargets(subject).map((entry) => [entry.stage as string, entry.reason]));
    for (const zone of zones) {
      const verdict = verdictFor(subject, "", zone);
      if (zone.stage === stageOf(subject)) assert.deepEqual(verdict, { kind: "home" }, `${state} in ${zone.stage}`);
      else if (legal.has(zone.stage)) assert.deepEqual(verdict, { kind: "legal", target: legal.get(zone.stage) }, `${state} to ${zone.stage}`);
      else assert.deepEqual(verdict, { kind: "refused", reason: blocked.get(zone.stage) }, `${state} to ${zone.stage}`);
    }
  }
});

test("only the columns a drag can reach are legal: Ready, Working and Done, never Checking, and Deferred or Cancelled have no column", () => {
  const reachable = (subject: Task) => zones.filter((zone) => verdictFor(subject, "", zone).kind === "legal").map((zone) => zone.stage);
  assert.deepEqual(reachable(task("draft", { objective: "o", criteria: [{ id: "c1", text: "x" }] })), ["ready"]);
  assert.deepEqual(reachable(task("ready")), ["working"]);
  assert.deepEqual(reachable(task("changes_requested")), ["working"]);
  assert.deepEqual(reachable(task("verified")), ["done"]);
  assert.deepEqual(reachable(task("active")), []);
  assert.deepEqual(reachable(task("verifying")), []);
  assert.deepEqual(reachable(task("done")), []);
});

test("a task that needs a merge, not an approval, cannot be dropped on Done and the reason says so", () => {
  const verdict = verdictFor(task("verified", { goal_id: "g" }), "", zones.find((zone) => zone.stage === "done")!);
  assert.deepEqual(verdict, { kind: "refused", reason: "It needs a merge into the goal." });
});

test("a task is refused in another project's columns and may stay in its own", () => {
  const theirs = columns("other");
  assert.deepEqual(verdictFor(task("ready"), "mine", theirs.find((zone) => zone.stage === "working")!), { kind: "refused", reason: otherProjectReason });
  assert.deepEqual(verdictFor(task("ready"), "mine", theirs.find((zone) => zone.stage === "ready")!), { kind: "refused", reason: otherProjectReason }, "even its own stage");
  assert.equal(verdictFor(task("ready"), "mine", columns("mine").find((zone) => zone.stage === "working")!).kind, "legal");
});

test("the caption says what a drop does, who decides next, or why it is refused", () => {
  const zone = (stage: Stage) => zones.find((candidate) => candidate.stage === stage)!;
  const caption = (subject: Task, stage: Stage) => captionFor(zone(stage), verdictFor(subject, "", zone(stage)));
  assert.equal(caption(task("draft", { objective: "o", criteria: [{ id: "c1", text: "x" }] }), "ready"), "Drop to move to Ready.");
  assert.equal(caption(task("ready"), "working"), "Drop to move to Working. You pick who works on it.");
  assert.equal(caption(task("verified"), "done"), "Drop to move to Done. You confirm first.");
  assert.equal(caption(task("verified"), "push"), "Drop to leave it where it is.");
  assert.equal(caption(task("ready"), "done"), "Done: It needs your approval to push, after every check passes.");
  assert.equal(caption(task("ready"), "checking"), "Checking: Checks start when a persona hands in work.");
});

const offerZone = (stage: "deferred" | "cancelled", group = ""): Zone => ({ group, stage, rect: { left: 0, top: 700, right: 100, bottom: 760 } });

test("a Defer or Cancel zone says legal exactly when the menu offers the move, whatever project group the card is in", () => {
  assert.deepEqual(verdictFor(task("ready"), "p1", offerZone("deferred")), { kind: "legal", target: moveTargets(task("ready")).find((target) => target.move === "defer")! });
  assert.deepEqual(verdictFor(task("ready"), "p1", offerZone("cancelled")), { kind: "legal", target: moveTargets(task("ready")).find((target) => target.move === "cancel")! });
  assert.deepEqual(verdictFor(task("verified"), "", offerZone("deferred")), { kind: "refused", reason: offerReasons.deferred });
  assert.deepEqual(verdictFor(task("done"), "", offerZone("cancelled")), { kind: "refused", reason: offerReasons.cancelled });
});

test("the captions and refusals for the two targets are in plain words and say what a drop does", () => {
  const ready = task("ready", { title: "Rate limiter" });
  assert.equal(captionFor(offerZone("deferred"), verdictFor(ready, "", offerZone("deferred"))), "Drop to set it aside for later. Bring it back from Off the board.");
  assert.equal(captionFor(offerZone("cancelled"), verdictFor(ready, "", offerZone("cancelled"))), "Drop to cancel it. You confirm first, and it can't be undone.");
  assert.equal(captionFor(offerZone("deferred"), { kind: "refused", reason: offerReasons.deferred }), "Defer: Only a ready task can be set aside.");
  assert.equal(refusal(ready, "deferred", offerReasons.deferred), "Rate limiter can't be set aside. Only a ready task can be set aside.");
  assert.equal(refusal(ready, "cancelled", offerReasons.cancelled), "Rate limiter can't be cancelled. A done, cancelled or running task can't be cancelled here.");
});

test("the lifted words name the targets on offer, and are unchanged when there are none", () => {
  assert.equal(liftedText("T", "mouse"), "Dragging T. Drop on a highlighted column, or on its own column to leave it. Press Escape to put it back.");
  assert.equal(liftedText("T", "touch", ["deferred", "cancelled"]), "Dragging T. Drop on a highlighted column, or on its own column to leave it. At the bottom of the screen: Defer and Cancel.");
  assert.equal(liftedText("T", "mouse", ["cancelled"]), "Dragging T. Drop on a highlighted column, or on its own column to leave it. At the bottom of the screen: Cancel. Press Escape to put it back.");
});

test("the first zone under the pointer wins, so a target listed first beats a column it overlaps", () => {
  const over = { left: 0, top: 0, right: 90, bottom: 400 };
  const first: Zone = { ...offerZone("deferred"), rect: over };
  assert.equal(zoneAt([first, ...zones], { x: 10, y: 10 })?.stage, "deferred");
  assert.equal(zoneAt([...zones, first], { x: 10, y: 10 })?.stage, "plan");
});
