import assert from "node:assert/strict";
import { test } from "node:test";

import { CELL, describeFindings, DOOR_MIN, enclosureOf, findingsOf, FRONT, keysOf, mapOf, turned, WALKER, walkOf, type Block, type Box, type Door, type Office } from "./floorwalk.ts";
import { deskSpots, showPack } from "./pack.ts";
import { hostSeat } from "./testing/floorkit.ts";
import { doorsOfPack, officeOf, wallBox } from "./flooroffice.ts";
import { entranceOf } from "./floorcast.ts";
import { DRILL_MAX, spotsOf } from "./floordrill.ts";
import { groundOf } from "./floorpetlife.ts";
import { pathFinder } from "./floorpath.ts";
const QUARTERS = [0, 1, 2, 3];

const block = (name: string, x0: number, y0: number, x1: number, y1: number): Block => ({ name, x0, y0, x1, y1 });

const wall = (x0: number, y0: number, x1: number, y1: number): Box => wallBox({ x0, y0, x1, y1, kind: "low", height: 8 });

function hall(options: { door?: [number, number]; props?: Block[]; stops?: Block[] } = {}): Office {
  const [from, to] = options.door ?? [3, 5];
  const door: Door = { space: "Study", a: [6, from], b: [6, to], inward: [1, 0] };
  const entrance: Door = { space: "entrance", a: [0, 3], b: [0, 5], inward: [1, 0] };
  return {
    name: "hall",
    w: 12,
    h: 8,
    walls: [wall(0, 0, 0, 3), wall(0, 5, 0, 8), wall(6, 0, 6, from), wall(6, to, 6, 8)],
    props: options.props ?? [],
    rooms: [block("Study", 6, 0, 12, 8)],
    doors: [door],
    entrance,
    stops: options.stops ?? [],
  };
}

const barrier = (gap: number): Block[] => [block("rail", 8, 0, 9, 4 - gap / 2), block("rail", 8, 4 + gap / 2, 9, 8)];

const behindIt = [block("desk behind the rail", 10, 3.5, 12, 4.5)];

const rules = (office: Office) => findingsOf(office).map((finding) => `${finding.space}: ${finding.rule}`);

test("an open hall with a doorway of 2 tiles has nothing to report, however it is turned", () => {
  for (const turns of QUARTERS) assert.deepEqual(describeFindings(findingsOf(turned(hall({ stops: behindIt }), turns))), [], `turned ${turns}`);
});

test("a doorway narrower than 2 tiles is named, with its width", () => {
  const found = findingsOf(hall({ door: [3.2, 4.8] }));
  assert.deepEqual(found.map((finding) => [finding.space, finding.rule]), [["Study", "doorway narrower than 2 tiles"]]);
  assert.match(found[0].detail, /1\.6 wide/);
  assert.equal(DOOR_MIN, 2);
});

test("a prop standing in front of a doorway, on either side of it, is named with its place", () => {
  for (const [side, at] of [["inside", 6.3], ["outside", 4.8]] as const) {
    const found = findingsOf(hall({ props: [block("plant", at, 3.4, at + 0.9, 4.3)] }));
    const front = found.filter((finding) => finding.rule === "something stands in front of the doorway");
    assert.equal(front.length, 1, side);
    assert.equal(front[0].space, "Study");
    assert.match(front[0].detail, new RegExp(`${side}.*plant`), side);
  }
});

test("a room whose doorway leads nowhere is named as unreachable, with the props near its doorway", () => {
  const wallOfProps = [block("crate", 7.1, 0, 7.9, 8)];
  const found = findingsOf(hall({ props: wallOfProps }));
  const names = found.map((finding) => `${finding.space}: ${finding.rule}`);
  assert.ok(names.includes("Study: no way in from the entrance"), names.join("\n"));
  assert.match(found.find((finding) => finding.space === "Study")!.detail, /crate/);
});

test("a gap of 1.6 tiles between two obstacles can be walked, and a gap of 1.4 cannot: corridors are at least 1.5 tiles", () => {
  assert.deepEqual(rules(hall({ props: barrier(1.6), stops: behindIt })), []);
  const found = findingsOf(hall({ props: barrier(1.4), stops: behindIt }));
  assert.deepEqual(found.map((finding) => finding.space), ["desk behind the rail"]);
  assert.equal(WALKER * 2, 1.5);
});

test("a walk can start from any box, which shows what is cut off from there", () => {
  const closed = hall({ props: [block("rail", 8, 0, 9, 8)], stops: behindIt });
  assert.ok(rules(closed).includes("desk behind the rail: no way in from the entrance"));
  const from = walkOf(closed, { x0: 10, y0: 3, x1: 11, y1: 5 }).findings;
  assert.ok(!from.some((finding) => finding.space === "desk behind the rail"));
  assert.ok(from.some((finding) => finding.space.startsWith("Study doorway")), describeFindings(from).join("\n"));
});

test("a room with a side missing from its walls is named with the side and how much is open, in any rotation", () => {
  const closedHall = (southTo: number): Office => ({ ...hall({ stops: behindIt }), walls: [...hall().walls, wall(12, 0, 12, 8), wall(0, 8, southTo, 8)], windowWall: { x0: 0, y0: 0, x1: 12, y1: 0 } });
  for (const turns of QUARTERS) assert.deepEqual(enclosureOf(turned(closedHall(12), turns)), [], `closed, turned ${turns}`);
  const open = enclosureOf(closedHall(9));
  assert.deepEqual(describeFindings(open), ["Study: a side is open to the outside (the south side is open for 2.97 tiles of 6)", "Floor plan: a side is open to the outside (the south side is open for 2.97 tiles of 12)"]);
  for (const turns of QUARTERS) assert.deepEqual(keysOf(enclosureOf(turned(closedHall(9), turns))), keysOf(open), `open, turned ${turns}`);
});

test("a quarter turn keeps the findings of a blocked hall: the same spaces fail for the same rule in every rotation", () => {
  const blocked = hall({ door: [3.2, 4.8], props: [...barrier(1.4), block("plant", 6.3, 3.4, 7.2, 4.3)], stops: behindIt });
  const upright = keysOf(findingsOf(blocked));
  assert.ok(upright.length >= 3, upright.join("\n"));
  for (const turns of QUARTERS) assert.deepEqual(keysOf(findingsOf(turned(blocked, turns))), upright, `turned ${turns}`);
});

test("every place in the queue can be walked to and keeps clear of doorways, desk fronts and the spots of drills, breaks and the pet", () => {
  const office = officeOf(showPack);
  const walk = walkOf(office);
  const { doors } = doorsOfPack(showPack);
  const taken = [...spotsOf(entranceOf(showPack), DRILL_MAX), ...showPack.leisure.map((spot) => spot.at), ...groundOf(showPack, walk, pathFinder(office)).spots.map((spot) => spot.at)];
  assert.equal(showPack.queue.length, 5);
  for (const { place: [x, y] } of showPack.queue) {
    const cell = Math.floor(y / CELL) * walk.grid.nx + Math.floor(x / CELL);
    assert.ok(walk.reached[cell] && walk.grid.free[cell], `${x},${y} is not free and reached`);
    for (const { a, b } of doors) {
      const [alongX, from, to, line, along, across] = a[1] === b[1] ? [true, a[0], b[0], a[1], x, y] : [false, a[1], b[1], a[0], y, x];
      assert.ok(!(along > from && along < to && Math.abs(across - line) < FRONT - 1e-6), `${x},${y} stands in the ${alongX ? "north or south" : "east or west"} doorway at ${line}`);
    }
    for (const [a, b] of taken) assert.ok(Math.hypot(a - x, b - y) >= 0.7, `${x},${y} is on the spot at ${a},${b}`);
    for (const [a, b] of deskSpots(showPack)) assert.ok(!(x > a - 0.5 && x < a + 2.5 && y > b + 0.5 && y < b + 2.5), `${x},${y} is in front of the desk at ${a},${b}`);
  }
});

test("moving up from a place to the next one stays on the hall, the walkway and the hallway and takes the short way", () => {
  const finder = pathFinder(officeOf(showPack));
  const places = showPack.queue.map(({ place }) => place);
  for (const [i, from] of places.entries()) {
    if (i === 0) continue;
    const path = finder.pathOf(from, places[i - 1])!;
    assert.ok(finder.lengthOf(path) <= 1.2 * Math.hypot(from[0] - places[i - 1][0], from[1] - places[i - 1][1]), `${from}: ${finder.lengthOf(path)}`);
    for (const [x, y] of path) assert.ok((x < 11 && y > 7.6 && y < 9.6) || (x > 9 && x < 11) || (y > 17.4 && y < 19.4), `${from} goes by ${x},${y}`);
  }
});
