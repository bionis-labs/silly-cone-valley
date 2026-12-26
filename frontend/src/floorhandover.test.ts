import assert from "node:assert/strict";
import { test } from "node:test";

import type { AnyEvent } from "./events.ts";
import { RECEIVE_MS } from "./floorcelebrate.ts";
import { carrying, errandOf, HAND_DELAY, HAND_PAUSE, noteHand, roomIn, stepErrands, visitTarget, type Errand, type HandMark } from "./floorhandover.ts";
import { floorOf, type FloorView } from "./floormodel.ts";
import { officeOf } from "./flooroffice.ts";
import { pathFinder } from "./floorpath.ts";
import type { Walking } from "./floorwalker.ts";
import { showPack } from "./pack.ts";
import type { Persona, Task } from "./api.ts";
import { inputOf, room, task, team } from "./testing/floorkit.ts";

const WALL = Date.parse("2026-12-04T12:00:00Z");
const roster = team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder\ncarla\tCarla\tbuilder\ngilfoyle\tGilfoyle\treviewer\n");
const free = () => true;
const nobody: ReadonlySet<string> = new Set();

const event = (type: string, data: Record<string, unknown>, age = 0, seq = 7): AnyEvent => ({ seq, type, v: 1, at: new Date(WALL - age).toISOString(), data }) as AnyEvent;
const submitted = (age = 0, seq = 7) => event("task.submitted", { task_id: "t1", run_id: "r", commit: "c", tree: "t", checklist: [] }, age, seq);
const changes = (gate: string) => event("task.changes_requested", { task_id: "t1", gate, commit: "c" });

const view = (tasks: Task[] = [task("t1", { state: "verifying", persona_id: "dinesh" })], people: Persona[] = roster): FloorView => floorOf(inputOf({ roster: people, tasks }));
const mark = (way: HandMark["way"]): HandMark => ({ id: `m-${way}`, at: WALL, way, taskId: "t1" });

test("a submitted task is noted to walk out, and a request for changes of the review gate to walk back", () => {
  assert.deepEqual(noteHand([], submitted(), WALL), [{ id: "task.submitted#7", at: WALL, way: "submitted", taskId: "t1" }]);
  assert.deepEqual(noteHand([], changes("review"), WALL), [{ id: "task.changes_requested#7", at: WALL, way: "returned", taskId: "t1" }], "the review gate has one id for a full review, a light review and several roots");
});

test("the other gates of a task and of a consult give nothing", () => {
  for (const gate of ["guard", "checklist", "artifact", "consult-qa", "consult-legal"]) assert.deepEqual(noteHand([], changes(gate), WALL), [], gate);
  assert.deepEqual(noteHand([], event("task.verified", { task_id: "t1", commit: "c" }), WALL), []);
});

test("an event older than ten seconds or seen before is not noted", () => {
  assert.deepEqual(noteHand([], submitted(RECEIVE_MS + 1), WALL), []);
  const once = noteHand([], submitted(RECEIVE_MS), WALL);
  assert.equal(once.length, 1);
  assert.equal(noteHand(once, submitted(RECEIVE_MS), WALL), once);
});

test("the folder goes from the builder to the reviewer on a submit and comes back on a request for changes", () => {
  const out = errandOf(mark("submitted"), view(), nobody, free)!;
  assert.deepEqual([out.carrier, out.to, out.taskId, out.arrived], ["dinesh", "gilfoyle", "t1", null]);
  const returned = errandOf(mark("returned"), view([task("t1", { state: "changes_requested", persona_id: "dinesh" })]), nobody, free)!;
  assert.deepEqual([returned.carrier, returned.to], ["gilfoyle", "dinesh"]);
  const seat = view().desks.find((desk) => desk.personaId === "gilfoyle")!.seat!.at;
  assert.deepEqual(out.target, visitTarget(seat, free));
});

test("nobody walks without a reviewer, a review, a task in review or a place to stand", () => {
  const asked = (given: FloorView, way: HandMark["way"] = "submitted", busy = nobody, room = free) => errandOf(mark(way), given, busy, room);
  assert.equal(asked(view(undefined, roster.filter((persona) => persona.role !== "reviewer"))), null, "no reviewer");
  assert.equal(asked(view([task("t1", { state: "verifying", persona_id: "gilfoyle" })])), null, "the reviewer's own task");
  assert.equal(asked(view([task("t1", { state: "verifying", persona_id: "dinesh", review: { level: "none" } as Task["review"] })])), null, "review none");
  assert.equal(asked(view([task("t1", { state: "active", persona_id: "dinesh" })])), null, "no longer verifying");
  assert.equal(asked(view([])), null, "a task the page does not know");
  assert.equal(asked(view(), "submitted", new Set(["dinesh"])), null, "the carrier is busy");
  assert.equal(asked(view(), "submitted", new Set(["gilfoyle"])), null, "the receiver is busy");
  assert.equal(asked(view(), "submitted", nobody, () => false), null, "nowhere to stand");
});

test("nobody walks to or from a war room, or to or from someone without a desk", () => {
  for (const id of ["dinesh", "gilfoyle"]) {
    const meeting = floorOf(inputOf({ roster, tasks: [task("t1", { state: "verifying", persona_id: "dinesh" })], rooms: [room("w", { parties: [{ id, name: id }, { id: "carla", name: "carla" }] as never })] }));
    assert.equal(errandOf(mark("submitted"), meeting, nobody, free), null, `${id} in a war room`);
    const plain = view();
    const unseated = { ...plain, desks: plain.desks.map((desk) => (desk.personaId === id ? { ...desk, seat: null, at: null } : desk)) };
    assert.equal(errandOf(mark("submitted"), unseated, nobody, free), null, `${id} without a desk`);
  }
});

test("the visitor stands in front of the desk facing it, else at its side, else nowhere", () => {
  assert.deepEqual(visitTarget([10, 4], free), { place: [11, 5.7], facing: 2, seated: false });
  assert.deepEqual(visitTarget([10, 4], ([x]) => x < 10), { place: [8.9, 4.35], facing: 3, seated: false });
  assert.equal(visitTarget([10, 4], () => false), null);
});

test("every desk of the pack has a place for a visitor in the walking model, at the side for the three booths", () => {
  const walkable = roomIn(pathFinder(officeOf(showPack)));
  assert.equal(showPack.desks.length, 16);
  for (const desk of showPack.desks) {
    const target = visitTarget(desk.at, walkable);
    assert.notEqual(target, null, desk.id);
    assert.equal(target!.facing, ["goethe", "bansuri", "fife"].includes(desk.id) ? 3 : 2, desk.id);
  }
});

test("an errand ends one second after its carrier arrives", () => {
  const errand: Errand = { id: "m", carrier: "dinesh", to: "gilfoyle", taskId: "t1", target: visitTarget([10, 4], free)!, arrived: null };
  const walking = stepErrands([errand], new Set(), 100);
  assert.equal(walking[0].arrived, null);
  const there = stepErrands(walking, new Set(["dinesh"]), 110);
  assert.equal(there[0].arrived, 110);
  assert.equal(stepErrands(there, new Set(["dinesh"]), 110 + HAND_PAUSE - 0.01).length, 1);
  assert.deepEqual(stepErrands(there, new Set(["dinesh"]), 110 + HAND_PAUSE), []);
  assert.equal(HAND_DELAY, 3);
});

test("only a carrier on the way to the desk is drawn with the folder, in the same stride as the walk", () => {
  const at = (pose: Walking["pose"]): Walking => ({ pos: [1, 1], facing: 0, pose, from: [1, 1], progress: 1 });
  const errand: Errand = { id: "m", carrier: "dinesh", to: "gilfoyle", taskId: "t1", target: visitTarget([10, 4], free)!, arrived: null };
  for (const [walk, carry] of [["walk0", "carry0"], ["walk1", "carry1"], ["still", "carry0"]] as const) {
    const shown = carrying(new Map([["dinesh", at(walk)], ["carla", at(walk)]]), [errand]);
    assert.equal(shown.get("dinesh")!.pose, carry, walk);
    assert.equal(shown.get("carla")!.pose, walk, walk);
  }
});

test("the reviewer's desk holds a folder for as long as a task with a review is in review", () => {
  const folders = (tasks: Task[]) => view(tasks).desks.filter((desk) => desk.folder).map((desk) => desk.personaId);
  assert.deepEqual(folders([task("t1", { state: "verifying", persona_id: "dinesh" })]), ["gilfoyle"]);
  assert.deepEqual(folders([task("t1", { state: "verifying", persona_id: "dinesh", review: { level: "light" } as Task["review"] })]), ["gilfoyle"]);
  assert.deepEqual(folders([task("t1", { state: "verifying", persona_id: "dinesh", review: { level: "none" } as Task["review"] })]), []);
  assert.deepEqual(folders([task("t1", { state: "active", persona_id: "dinesh" })]), []);
});
