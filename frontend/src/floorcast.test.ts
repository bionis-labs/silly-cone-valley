import assert from "node:assert/strict";
import { test } from "node:test";

import { admit, crowdOf, enter, entranceOf, exitTarget, reap, type Crowd } from "./floorcast.ts";
import { officeOf } from "./flooroffice.ts";
import { pathFinder } from "./floorpath.ts";
import { advance, isWalking, seatTarget, settle } from "./floorwalker.ts";
import { showPack } from "./pack.ts";
import type { Look } from "./voxel.js";

const none: Crowd = { joined: new Set(), left: new Set() };
const finder = pathFinder(officeOf(showPack));
const desk = showPack.desks.find((candidate) => candidate.own === "richard")!;

test("the entrance is the doorway in the plan's wall, and in and out are opposite ways", () => {
  const entrance = entranceOf(showPack);
  assert.deepEqual(entrance.place, [0, 18.3]);
  assert.equal(entrance.inward, 3);
  assert.equal(entrance.outward, 1);
  assert.deepEqual(exitTarget(entrance), { place: [0, 18.3], facing: 1, seated: true });
});

test("a newcomer is a figure at the doorway who walks to the desk, in through the free floor, and sits facing the desk's way", () => {
  const entrance = entranceOf(showPack);
  const targets = new Map([["richard", seatTarget(desk.at)]]);
  let state = enter(settle(new Map()), "richard", entrance);
  assert.deepEqual(state.figures.get("richard")!.pos, entrance.place);
  assert.equal(isWalking(state), false, "planted, not yet planned");
  state = advance(state, 0, targets, finder);
  assert.equal(isWalking(state), true);
  const first = state.figures.get("richard")!;
  assert.deepEqual(first.walk!.points[0], entrance.place, "the route starts at the door");
  let frames = 0;
  while (isWalking(state) && frames++ < 2000) state = advance(state, 0.05, targets, finder);
  assert.deepEqual(state.figures.get("richard")!.pos, seatTarget(desk.at).place);
  assert.equal(state.figures.get("richard")!.facing, 0);
});

test("a person sent home walks to the doorway and is gone the moment they arrive, never before", () => {
  const entrance = entranceOf(showPack);
  const exit = new Map([["richard", exitTarget(entrance)]]);
  let state = settle(new Map([["richard", seatTarget(desk.at)]]));
  state = advance(state, 0, exit, finder);
  assert.equal(isWalking(state), true);
  assert.deepEqual(reap(state, new Set(["richard"])).gone, [], "on the way, not reaped");
  let frames = 0;
  while (isWalking(state) && frames++ < 2000) {
    state = advance(state, 0.05, exit, finder);
    if (isWalking(state)) assert.deepEqual(reap(state, new Set(["richard"])).gone, []);
  }
  assert.deepEqual(state.figures.get("richard")!.pos, entrance.place);
  const reaped = reap(state, new Set(["richard"]));
  assert.deepEqual(reaped.gone, ["richard"]);
  assert.equal(reaped.state.figures.has("richard"), false);
  assert.equal(reap(state, new Set()).state, state, "nobody leaving, same state");
});

test("who joined and who left comes from two views, and the very first view walks nobody in", () => {
  assert.deepEqual(crowdOf(null, new Set(["a", "b"])), none);
  const crowd = crowdOf(new Set(["a", "b"]), new Set(["b", "c"]));
  assert.deepEqual([...crowd.joined], ["c"]);
  assert.deepEqual([...crowd.left], ["a"]);
  assert.deepEqual(crowdOf(new Set(["a"]), new Set(["a"])), none);
});

const look = (hair: string): Look => ({ ...showPack.fallbackLook, hair });

test("admitting a crowd: a newcomer is planted at the door, nobody who is held, known or walking out is, and a leaver becomes a ghost in the latest look", () => {
  const entrance = entranceOf(showPack);
  const seatedNow = settle(new Map([["old", seatTarget(desk.at)], ["held", seatTarget(desk.at)]]));
  const crowd: Crowd = { joined: new Set(["new", "held", "carried", "old", "back"]), left: new Set(["gone", "unseen"]) };
  const gone = settle(new Map([["gone", seatTarget(desk.at)]]));
  const state = { ...seatedNow, figures: new Map([...seatedNow.figures, ...gone.figures]) };
  const admitted = admit(state, crowd, new Map([["back", look("ghost")]]), new Map([["gone", look("latest")], ["unseen", look("x")]]), new Set(["held", "carried"]), entrance);
  assert.deepEqual(admitted.state.figures.get("new")!.pos, entrance.place, "planted at the door");
  assert.equal(admitted.state.figures.get("held"), state.figures.get("held"), "a carried person keeps their own figure");
  assert.equal(admitted.state.figures.has("carried"), false, "a newcomer who is being carried is not planted at the door either");
  assert.equal(admitted.state.figures.get("old"), state.figures.get("old"), "someone with a figure is not planted again");
  assert.equal(admitted.state.figures.has("back"), false, "someone walking out who is hired again is not planted, the figure they have walks to the desk");
  assert.deepEqual([...admitted.ghosts.keys()], ["gone"], "back left the ghosts, gone joined them, unseen had no figure");
  assert.equal(admitted.ghosts.get("gone")!.hair, "latest");
  assert.equal(admitted.state.figures.get("gone"), state.figures.get("gone"), "and keeps walking from where they were");
});
