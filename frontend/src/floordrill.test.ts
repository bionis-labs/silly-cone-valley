import assert from "node:assert/strict";
import { test } from "node:test";

import { entranceOf } from "./floorcast.ts";
import { DRILL_MAX, DRILL_STAY, drillOver, drillTargets, spotsOf, startDrill } from "./floordrill.ts";
import { officeOf } from "./flooroffice.ts";
import { pathFinder } from "./floorpath.ts";
import { advance, isWalking, seatTarget, settle } from "./floorwalker.ts";
import { showPack } from "./pack.ts";

const entrance = entranceOf(showPack);
const finder = pathFinder(officeOf(showPack));

test("nobody calm means no drill, and at most eight people go, in a fixed order", () => {
  assert.equal(startDrill(null, 0, []), null);
  const many = Array.from({ length: 12 }, (_, k) => `p${String(11 - k).padStart(2, "0")}`);
  const drill = startDrill(null, 5, many)!;
  assert.equal(drill.ids.length, DRILL_MAX);
  assert.deepEqual(drill.ids, [...drill.ids].sort());
  assert.equal(drill.since, 5);
});

test("a second siren inside a running drill starts nothing and a finished drill can start again", () => {
  const drill = startDrill(null, 0, ["a"])!;
  assert.equal(startDrill(drill, DRILL_STAY - 1, ["a", "b"]), null);
  assert.deepEqual(startDrill(drill, DRILL_STAY, ["a", "b"])!.ids, ["a", "b"]);
});

test("targets exist for about twenty seconds and then the people go home", () => {
  const drill = startDrill(null, 10, ["a", "b"])!;
  assert.equal(drillTargets(drill, 10 + DRILL_STAY - 0.1, entrance).size, 2);
  assert.equal(drillTargets(drill, 10 + DRILL_STAY, entrance).size, 0);
  assert.equal(drillOver(drill, 10 + DRILL_STAY), true);
  assert.equal(drillTargets(null, 0, entrance).size, 0);
});

test("every spot is standing room next to the entrance, apart from the others, and a person from a desk can walk to it and back", () => {
  const spots = spotsOf(entrance, DRILL_MAX);
  const keys = new Set(spots.map(([x, y]) => `${x},${y}`));
  assert.equal(keys.size, DRILL_MAX);
  const desk = showPack.desks.find((candidate) => candidate.own === "richard")!;
  const out = drillTargets({ since: 0, ids: ["richard"] }, 0, entrance).get("richard")!;
  assert.equal(out.seated, false);
  let state = settle(new Map([["richard", seatTarget(desk.at)]]));
  const there = new Map([["richard", out]]);
  let frames = 0;
  state = advance(state, 0, there, finder);
  while (isWalking(state) && frames++ < 3000) state = advance(state, 0.05, there, finder);
  assert.deepEqual(state.figures.get("richard")!.pos, out.place, "arrives at the spot and does not snap");
  const home = new Map([["richard", seatTarget(desk.at)]]);
  state = advance(state, 0, home, finder);
  frames = 0;
  while (isWalking(state) && frames++ < 3000) state = advance(state, 0.05, home, finder);
  assert.deepEqual(state.figures.get("richard")!.pos, seatTarget(desk.at).place);
});

test("all eight spots are reachable exactly, none is snapped to another place", () => {
  const desk = showPack.desks.find((candidate) => candidate.own === "richard")!;
  const ids = Array.from({ length: DRILL_MAX }, (_, k) => `p${k}`);
  const targets = drillTargets({ since: 0, ids }, 0, entrance);
  for (const [id, target] of targets) {
    let state = advance(settle(new Map([[id, seatTarget(desk.at)]])), 0, new Map([[id, target]]), finder);
    let frames = 0;
    while (isWalking(state) && frames++ < 3000) state = advance(state, 0.05, new Map([[id, target]]), finder);
    assert.deepEqual(state.figures.get(id)!.pos, target.place, id);
    assert.deepEqual(state.unreachable, []);
  }
});
