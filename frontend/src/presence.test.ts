import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { ThreadItem } from "./api.ts";
import { bustCells, toTheWaist } from "./bust.ts";
import { floorOf, stateWord } from "./floormodel.ts";
import { showPack } from "./pack.ts";
import { PRESENCE_FRAME_MS, landedKey, leanStep, nextFrameIn, poseAt, presenceOf } from "./presence.ts";
import { approval, inputOf, room, run, task, team } from "./testing/floorkit.ts";

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const t0 = Date.parse("2026-11-27T12:00:00Z");

const of = (id: string, world: Parameters<typeof inputOf>[0] = {}) => presenceOf(floorOf(inputOf({ roster, now: t0, ...world })), id, showPack);
const working = { runs: [run("r1", "dinesh")], tasks: [task("t1", { persona_id: "dinesh", state: "active", run_id: "r1" })] };

test("a working person types, with two frames that swap", () => {
  const presence = of("dinesh", working)!;

  assert.equal(presence.kind, "working");
  assert.equal(presence.word, "Working");
  assert.deepEqual(presence.frames, ["work0", "work1"]);
  assert.equal(presence.animated, true);
});

test("an idle person sleeps and never animates", () => {
  const presence = of("dinesh")!;

  assert.equal(presence.word, "Idle");
  assert.deepEqual(presence.frames, ["sleep", "sleep"]);
  assert.equal(presence.animated, false);
});

test("a person who needs you waves", () => {
  const presence = of("dinesh", { runs: [run("r1", "dinesh", { approvals: [approval("a1")] })] })!;

  assert.equal(presence.kind, "needs_you");
  assert.deepEqual(presence.frames, ["wave0", "wave1"]);
  assert.equal(presence.animated, true);
});

test("a person in a war room stands still, and the word is the Floor's", () => {
  const presence = of("dinesh", { rooms: [room("w1", { state: "open", topic: "Retries" })] })!;

  assert.equal(presence.kind, "in_war_room");
  assert.equal(presence.word, stateWord({ kind: "in_war_room" }));
  assert.deepEqual(presence.frames, ["still", "still"]);
  assert.equal(presence.animated, false);
});

test("a person sent home or unknown has no presence", () => {
  const home = floorOf(inputOf({ roster: roster.filter((persona) => persona.id !== "dinesh"), now: t0 }));

  assert.equal(presenceOf(home, "dinesh", showPack), null);
  assert.equal(of("nobody"), null);
});

test("every state's frames are the Floor's own rest pose, flipped only where the Floor flips", () => {
  const presence = of("dinesh", working)!;

  assert.equal(presence.frames[0], showPack.art.states.working.pose);
});

test("with Motion off the frame stays on the first pose", () => {
  const presence = of("dinesh", working)!;

  assert.equal(poseAt(presence, 0, true), "work0");
  assert.equal(poseAt(presence, 1, true), "work1");
  assert.equal(poseAt(presence, 1, false), "work0");
  assert.equal(poseAt(of("dinesh")!, 1, true), "sleep");
});

test("a frame swap is scheduled only while it animates, Motion is on and the page is visible", () => {
  const typing = of("dinesh", working)!;

  assert.equal(nextFrameIn(typing, true, true), PRESENCE_FRAME_MS);
  assert.equal(nextFrameIn(typing, false, true), null);
  assert.equal(nextFrameIn(typing, true, false), null);
  assert.equal(nextFrameIn(of("dinesh")!, true, true), null);
  assert.equal(nextFrameIn(null, true, true), null);
});

const item = (kind: ThreadItem["kind"], seq: number, text = "hello"): ThreadItem => ({ seq, at: null, run_id: "r1", message_id: `m${seq}`, text, kind, goal: null, task: null }) as ThreadItem;

test("the landed reply is the newest finished reply of the persona", () => {
  assert.equal(landedKey([]), "");
  assert.equal(landedKey([item("owner", 1)]), "");
  assert.equal(landedKey([item("persona", 1), item("owner", 2)]), landedKey([item("persona", 1)]));
  assert.notEqual(landedKey([item("persona", 1), item("persona", 3)]), landedKey([item("persona", 1)]));
  assert.equal(landedKey([item("persona", 1, "   ")]), "");
});

test("the lean plays once for a new reply and never on the first load", () => {
  const first = leanStep(null, landedKey([item("persona", 1)]), true);
  assert.deepEqual(first, { seen: landedKey([item("persona", 1)]), lean: false });

  const same = leanStep(first.seen, landedKey([item("persona", 1)]), true);
  assert.equal(same.lean, false);

  const fresh = leanStep(first.seen, landedKey([item("persona", 1), item("persona", 2)]), true);
  assert.equal(fresh.lean, true);
  assert.equal(leanStep(fresh.seen, landedKey([item("persona", 1), item("persona", 2)]), true).lean, false);
});

test("an unloaded thread, an empty one and an owner message never lean", () => {
  assert.deepEqual(leanStep(null, "x", false), { seen: null, lean: false });
  const baseline = leanStep(null, "", true);
  assert.deepEqual(baseline, { seen: "", lean: false });
  assert.equal(leanStep(baseline.seen, "", true).lean, false);
  assert.equal(leanStep("persona:r1:1", "", true).lean, false);
  assert.equal(leanStep("", "persona:r1:1", true).lean, true);
});

test("the two frames of a flipping pose draw differently in the bust, and a still pose draws once", () => {
  const look = of("dinesh", working)!.look;

  assert.notDeepEqual(bustCells(look, toTheWaist("work0")), bustCells(look, toTheWaist("work1")));
  assert.notDeepEqual(bustCells(look, toTheWaist("wave0")), bustCells(look, toTheWaist("wave1")));
  assert.deepEqual(bustCells(look), bustCells(look, { pose: "work0", from: 7 }));
});
