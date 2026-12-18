import assert from "node:assert/strict";
import { test } from "node:test";

import { newcomer, seatedMover, targetsOf } from "./deskmove.ts";
import { apply, fallPose, FALL_MS, GRIP, gripOf, HAND_ART, HAND_SCALE, HAND_STATES, handState, hangOf, heldPose, HOTSPOT, landsAt, RISE_MS, shadowOf, spriteAt, swingStep, turnAbout, wiggleAt, type HandInput } from "./floorhand.ts";
import { fitCamera, layoutOf, planOf } from "./floorscene.ts";
import { floorOf } from "./floormodel.ts";
import { seatTarget } from "./floorwalker.ts";
import { showPack } from "./pack.ts";
import { inputOf, team } from "./testing/floorkit.ts";

const plan = planOf(showPack);
const layout = layoutOf(plan, 1000, 760, fitCamera(plan));
const idle: HandInput = { carrying: false, dragging: false, shift: false, opening: false, pressed: false, over: false };

test("the six sprites are the pack's six names, each 32 art pixels drawn at an integer 2x", () => {
  assert.deepEqual([...HAND_STATES], ["point-auto", "hover-pointer", "click", "grab", "hand-open", "zoom-inspect"]);
  assert.equal(HAND_ART, 32);
  assert.equal(HAND_SCALE, 2);
  assert.ok(Number.isInteger(HAND_ART * HAND_SCALE));
});

test("every sprite is drawn from one corner, so the click point is the pointer whatever the state", () => {
  assert.deepEqual(HOTSPOT, { x: 2, y: 0 });
  const pointer = { x: 300, y: 200 };
  const corner = spriteAt(pointer);
  assert.deepEqual(corner, { x: 296, y: 200 });
  assert.deepEqual({ x: corner.x + HOTSPOT.x * HAND_SCALE, y: corner.y + HOTSPOT.y * HAND_SCALE }, pointer, "the hotspot pixel lands on the pointer");
  assert.deepEqual(spriteAt({ x: 300.4, y: 199.6 }), { x: 296, y: 200 }, "the corner is a whole pixel, so nearest-neighbour stays crisp");
});

test("a carried person's head top is the grip pixel of the grab sprite: pointer minus the hotspot plus the grip, both at 2x", () => {
  assert.deepEqual(GRIP, { x: 14, y: 22 });
  assert.deepEqual(gripOf({ x: 300, y: 200 }), { x: 300 - 2 * 2 + 14 * 2, y: 200 - 0 * 2 + 22 * 2 });
  const feet = hangOf(layout, { x: 300, y: 200 });
  assert.equal(feet.x, gripOf({ x: 300, y: 200 }).x, "the person hangs straight under the grip");
  assert.ok(feet.y > gripOf({ x: 300, y: 200 }).y + layout.voxel * 10, "with their feet a body's height below it");
});

test("the hand state: carrying beats Shift beats the open hand beats a press beats hovering", () => {
  assert.equal(handState(idle), "point-auto");
  assert.equal(handState({ ...idle, over: true }), "hover-pointer");
  assert.equal(handState({ ...idle, over: true, pressed: true }), "click");
  assert.equal(handState({ ...idle, pressed: true }), "click", "a press on nothing clickable is still a click");
  assert.equal(handState({ ...idle, pressed: true, opening: true }), "hand-open");
  assert.equal(handState({ ...idle, opening: true, shift: true }), "zoom-inspect");
  assert.equal(handState({ carrying: true, dragging: false, shift: true, opening: true, pressed: true, over: true }), "grab");
});

test("turning or panning the office is a grab, over anything and with Shift held, and the hand lets go with the drag", () => {
  assert.equal(handState({ ...idle, dragging: true }), "grab");
  assert.equal(handState({ ...idle, dragging: true, over: true, pressed: true, shift: true, opening: true }), "grab");
  assert.equal(handState({ ...idle, dragging: false, over: true }), "hover-pointer");
});

test("the rise: from the desk to under the hand over 160 ms, easing out, with the hand at the pointer and no swing until it is done", () => {
  const pointer = { x: 400, y: 300 };
  const from = { x: 200, y: 500 };
  const start = heldPose({ layout, pointer, from, ms: 0, motion: true, swing: 0.3, seconds: 1 });
  assert.deepEqual(start.feet, from);
  assert.equal(start.person, 0);
  assert.equal(start.hand, 0);
  const half = heldPose({ layout, pointer, from, ms: RISE_MS / 2, motion: true, swing: 0.3, seconds: 1 });
  const hang = hangOf(layout, pointer);
  const k = (half.feet.x - from.x) / (hang.x - from.x);
  assert.ok(Math.abs(k - 0.75) < 1e-9, `ease-out puts it three quarters of the way at half time, got ${k}`);
  const done = heldPose({ layout, pointer, from, ms: RISE_MS, motion: true, swing: 0.3, seconds: 1 });
  assert.deepEqual(done.feet, hang);
  assert.deepEqual(done.pivot, gripOf(pointer));
  assert.equal(done.hand, 0.3, "the swing turns the hand");
  assert.ok(Math.abs(done.person - (0.3 + wiggleAt(1))) < 1e-12, "and the person, with the wiggle on top");
});

test("a newcomer from the tray has no desk to rise from: they hang at once", () => {
  const pose = heldPose({ layout, pointer: { x: 400, y: 300 }, from: null, ms: 0, motion: true, swing: 0, seconds: 0 });
  assert.deepEqual(pose.feet, hangOf(layout, { x: 400, y: 300 }));
});

test("the swing lags the pointer's speed by 0.03 a pixel, is held to half a radian and eases in by 0.18 a frame", () => {
  assert.equal(swingStep(0, 0), 0);
  assert.ok(Math.abs(swingStep(0, 10) - -0.3 * 0.18) < 1e-12, "moving right swings the other way");
  assert.ok(Math.abs(swingStep(0, -1000) - 0.5 * 0.18) < 1e-12, "held to half a radian");
  let swing = 0;
  for (let k = 0; k < 200; k++) swing = swingStep(swing, 10);
  assert.ok(Math.abs(swing - -0.3) < 1e-9);
});

test("the wiggle is sin(13 t) times 0.045 radians", () => {
  assert.equal(wiggleAt(0), 0);
  assert.ok(Math.abs(wiggleAt(Math.PI / 26) - 0.045) < 1e-12);
});

test("the fall: from where they hung to the seat over 300 ms, easing in, upright as they land, the shadow growing to full", () => {
  const from = { x: 500, y: 200 };
  const pivot = { x: 510, y: 150 };
  const to = { x: 300, y: 400 };
  const falling = { from, pivot, turn: 0.4, to, motion: true };
  const start = fallPose({ ...falling, ms: 0 });
  assert.deepEqual([start.feet, start.pivot, start.turn], [from, pivot, 0.4], "the fall starts exactly where and how they were carried");
  const half = fallPose({ ...falling, ms: FALL_MS / 2 });
  assert.deepEqual(half.feet, { x: 500 - 200 * 0.25, y: 200 + 200 * 0.25 }, "ease-in: a quarter of the way at half time");
  assert.deepEqual(half.pivot, { x: 510 - 200 * 0.25, y: 150 + 200 * 0.25 }, "the head comes down with the feet");
  assert.ok(Math.abs(half.turn - 0.3) < 1e-12, "and the swing straightens as they fall");
  const end = fallPose({ ...falling, ms: FALL_MS });
  assert.deepEqual(end.feet, to);
  assert.equal(end.turn, 0);
  assert.equal(end.shadow, 0);
  assert.ok(start.shadow > half.shadow);
  assert.ok(shadowOf(layout, start.shadow).rx < shadowOf(layout, end.shadow).rx);
  assert.ok(shadowOf(layout, start.shadow).alpha < shadowOf(layout, end.shadow).alpha);
});

test("reduced motion or Motion off: no rise, no fall, no swing and no wiggle, everything is where it ends at once", () => {
  const pointer = { x: 400, y: 300 };
  const pose = heldPose({ layout, pointer, from: { x: 1, y: 1 }, ms: 0, motion: false, swing: 0.4, seconds: 0.3 });
  assert.deepEqual(pose.feet, hangOf(layout, pointer));
  assert.equal(pose.person, 0);
  assert.equal(pose.hand, 0);
  const landed = fallPose({ from: { x: 0, y: 0 }, pivot: { x: 0, y: -40 }, turn: 0.4, to: { x: 9, y: 9 }, ms: 0, motion: false });
  assert.deepEqual([landed.feet, landed.turn], [{ x: 9, y: 9 }, 0]);
});

test("a drop lands on the desk under the pointer when it is free or held, and back on their own desk otherwise; a newcomer has no own desk", () => {
  const view = floorOf(inputOf({ roster: team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder\njared\tJared\tarchitect") }));
  const home = seatTarget(view.desks.find((desk) => desk.personaId === "dinesh")!.at!).place;
  const targets = targetsOf(showPack, view, seatedMover("dinesh", "Dinesh", "builder"));
  const of = (verdict: string) => targets.find((target) => target.verdict === verdict)!;
  assert.deepEqual(landsAt(of("free"), home), seatTarget(of("free").desk.at).place);
  assert.deepEqual(landsAt(of("swap"), home), seatTarget(of("swap").desk.at).place);
  assert.deepEqual(landsAt(of("blocked"), home), home);
  assert.deepEqual(landsAt(of("here"), home), home);
  assert.deepEqual(landsAt(null, home), home);
  const fresh = targetsOf(showPack, view, newcomer("bighead", "Big Head", "builder"));
  assert.equal(landsAt(fresh.find((target) => target.verdict === "blocked")!, null), null);
  assert.equal(landsAt(null, null), null);
});

test("turning a drawing about a pivot keeps the pivot where it is and turns everything else around it", () => {
  const slice = [2, 0.3, -0.4, 1.8, 120, 340] as const;
  assert.deepEqual(turnAbout({ x: 50, y: 60 }, 0, slice), [...slice]);
  const pivot = { x: 130, y: 300 };
  const turned = turnAbout(pivot, Math.PI / 2, [1, 0, 0, 1, 0, 0]);
  const at = (x: number, y: number) => apply(turned, x, y).map((v) => Math.round(v * 1e9) / 1e9);
  assert.deepEqual(at(130, 300), [130, 300]);
  assert.deepEqual(at(140, 300), [130, 310], "a quarter turn clockwise on screen takes right to down");
  const both = turnAbout(pivot, 0.3, slice);
  const [x, y] = apply(slice, 1, 1);
  const [tx, ty] = apply(both, 1, 1);
  assert.ok(Math.abs(Math.hypot(tx - pivot.x, ty - pivot.y) - Math.hypot(x - pivot.x, y - pivot.y)) < 1e-9, "distances to the pivot are kept");
});

test("a drop that is on no desk lands on the floor where the shadow fell when it can, and on their own desk when that floor is not walkable", () => {
  const view = floorOf(inputOf({ roster: team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder") }));
  const home = seatTarget(view.desks.find((desk) => desk.personaId === "dinesh")!.at!).place;
  const floor: [number, number] = [12.5, 6.1];
  assert.deepEqual(landsAt(null, home, floor), floor);
  assert.deepEqual(landsAt(null, home, null), home);
  const blocked = targetsOf(showPack, view, seatedMover("dinesh", "Dinesh", "builder")).find((target) => target.verdict === "blocked")!;
  assert.deepEqual(landsAt(blocked, home, floor), home, "a refused desk is not a floor");
});
