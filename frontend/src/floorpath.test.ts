import assert from "node:assert/strict";
import { test } from "node:test";

import { officeOf } from "./flooroffice.ts";
import { APPROACH_REACH, cellPath, clear, facingOf, FINDERS_KEPT, newPathFinder, PATHS_KEPT, pathFinder, smooth, type Facing, type Path, type PathFinder, type Waypoint } from "./floorpath.ts";
import { CELL, gridOf, mapOf, TOUCH, turned, WALKER, walkOf, type Block, type Box, type Grid, type Office, type Point } from "./floorwalk.ts";
import { deskSpots, showPack } from "./pack.ts";
import { FACING_STEPS } from "./voxelturn.ts";
const QUARTERS = [0, 1, 2, 3];
const STEP = 0.02;
const APPROACH = 3;
const OPEN_FLOOR_RATIO = 1.6;
const WORST_RATIO_BOUND = 8;

const block = (name: string, x0: number, y0: number, x1: number, y1: number): Block => ({ name, x0, y0, x1, y1 });
const wall = (x0: number, y0: number, x1: number, y1: number): Box => ({ x0, y0, x1, y1 });
const straight = (a: readonly [number, number], b: readonly [number, number]) => Math.hypot(b[0] - a[0], b[1] - a[1]);
const centreOf = (box: Box): Point => [(box.x0 + box.x1) / 2, (box.y0 + box.y1) / 2];

function hall(props: Block[] = []): Office {
  const door = { space: "Study", a: [6, 3] as Point, b: [6, 5] as Point, inward: [1, 0] as Point };
  return {
    name: "hall",
    w: 12,
    h: 8,
    walls: [wall(5.81, 0, 6.19, 3), wall(5.81, 5, 6.19, 8)],
    props,
    rooms: [block("Study", 6, 0, 12, 8)],
    doors: [door],
    entrance: { space: "entrance", a: [0, 3], b: [0, 5], inward: [1, 0] },
    stops: [],
  };
}

function crossings(grid: Grid, path: Path, stopAtFirst = false): number {
  let bad = 0;
  const free = (x: number, y: number) => {
    const i = Math.floor(x / CELL);
    const j = Math.floor(y / CELL);
    return i >= 0 && j >= 0 && i < grid.nx && j < grid.ny && grid.free[j * grid.nx + i] === 1;
  };
  for (let k = 0; k < path.length; k++) {
    if (!free(path[k][0], path[k][1])) bad++;
    if (k === 0) continue;
    const [a, b] = [path[k - 1], path[k]];
    const steps = Math.ceil(straight(a, b) / STEP);
    for (let s = 1; s < steps; s++) {
      if (!free(a[0] + ((b[0] - a[0]) * s) / steps, a[1] + ((b[1] - a[1]) * s) / steps)) bad++;
      if (stopAtFirst && bad > 0) return bad;
    }
    if (stopAtFirst && bad > 0) return bad;
  }
  return bad;
}

const sees = (grid: Grid, a: Point, b: Point) => crossings(grid, [a, b], true) === 0;

type Spot = { label: string; at: Point };

function spotsOf(office: Office): Spot[] {
  const out: Spot[] = [];
  const { grid, reached } = walkOf(office);
  const add = (label: string, centre: Point, window: Box) => {
    let best: Point | null = null;
    let nearest = Infinity;
    for (let j = Math.max(0, Math.floor(window.y0 / CELL)); j <= Math.min(grid.ny - 1, Math.ceil(window.y1 / CELL)); j++) {
      for (let i = Math.max(0, Math.floor(window.x0 / CELL)); i <= Math.min(grid.nx - 1, Math.ceil(window.x1 / CELL)); i++) {
        const at: Point = [(i + 0.5) * CELL, (j + 0.5) * CELL];
        if (reached[j * grid.nx + i] && straight(at, centre) < nearest) {
          nearest = straight(at, centre);
          best = at;
        }
      }
    }
    assert.ok(best, `${office.name}: no reached cell for ${label}`);
    out.push({ label, at: best });
  };
  const around = ([x, y]: Point, by: number): Box => ({ x0: x - by, y0: y - by, x1: x + by, y1: y + by });
  for (const stop of office.stops) add(stop.name, centreOf(stop), { x0: stop.x0 - TOUCH, y0: stop.y0 - TOUCH, x1: stop.x1 + TOUCH, y1: stop.y1 + TOUCH });
  for (const room of office.rooms) add(`${room.name} centre`, centreOf(room), around(centreOf(room), APPROACH));
  for (const door of [office.entrance, ...office.doors]) {
    const mid: Point = [(door.a[0] + door.b[0]) / 2, (door.a[1] + door.b[1]) / 2];
    add(`${door.space} doorway`, mid, around(mid, 0.5));
    add(`${door.space} doorway, inside`, [mid[0] + door.inward[0], mid[1] + door.inward[1]], around([mid[0] + door.inward[0], mid[1] + door.inward[1]], 0.5));
  }
  return out;
}

const worst = { ratio: 0, label: "", spare: 0 };
const band = (office: Office): Box => office.props.find((prop) => prop.name === "window wall")!;
const distanceTo = (box: Box, point: readonly [number, number]) => Math.hypot(Math.max(box.x0 - point[0], 0, point[0] - box.x1), Math.max(box.y0 - point[1], 0, point[1] - box.y1));
const worstOf: Record<string, number> = {};
const cellOf = (grid: Grid, p: Point) => Math.floor(p[1] / CELL) * grid.nx + Math.floor(p[0] / CELL);
const cellsLength = (cells: number[], nx: number) => cells.reduce((sum, c, i) => (i === 0 ? 0 : sum + (Math.abs((c % nx) - (cells[i - 1] % nx)) + Math.abs(Math.floor(c / nx) - Math.floor(cells[i - 1] / nx)) === 2 ? Math.SQRT2 : 1)), 0) * CELL;

const isCore = (spot: Spot) => /desk|war room seat|doorway/.test(spot.label);
const isHub = (spot: Spot) => /^entrance doorway$|war room seat host|^pong|^fridge|^Soft-serve machine centre$/.test(spot.label);
const NEIGHBOURS = [[1, 0], [-1, 0], [0, 1], [0, -1], [1, 1], [1, -1], [-1, 1], [-1, -1]];

const seatsOf = (office: Office): Point[] =>
  office.stops.flatMap((stop) => {
    const found = /^(?!desk at).*(?:desk|war room seat).* at ([\d.]+),([\d.]+)$/.exec(stop.name);
    return found ? [[Number(found[1]) + 1, Number(found[2]) - 0.5] as Point] : [];
  });

const turnedPoint = (base: Office, point: Point, turns: number): Point => {
  let [x, y, h] = [point[0], point[1], base.h];
  for (let t = 0; t < turns; t++) {
    [x, y] = [h - y, x];
    h = turned(base, t + 1).h;
  }
  return [x, y];
};

test("a tie between equally near cells goes to the cell behind the figure, then to the one on its left: the facing decides, so it is the same cell however the office is turned", () => {
  const finder = newPathFinder(hall([block("crate", 2, 4, 3, 5)]));
  const seat: Waypoint = [2.5, 4.5];
  const cell = (facing: Facing) => finder.approachOf(seat, facing)!.map((n) => Math.round(n * 100) / 100);
  assert.deepEqual(cell(0), [2.45, 3.25]);
  assert.deepEqual(cell(1), [3.75, 4.45]);
  assert.deepEqual(cell(2), [2.55, 5.75]);
  assert.deepEqual(cell(3), [1.25, 4.55]);
});

test("a seat nothing can reach within 2 tiles has no approach", () => {
  assert.equal(newPathFinder(hall([block("pen", 1, 1, 4, 4)])).approachOf([2.5, 2.5]), null);
});

test("the window wall is a band the walker keeps 0.75 tile from: a point inside it or just off it moves in, a point over a tile off it has no path, and no path runs closer than the margin allows", () => {
  const office = officeOf(showPack);
  const finder = pathFinder(office);
  const inside = finder.pathOf([16, 0.1], [16, 6])!;
  assert.ok(inside[0][1] >= WALKER - CELL / 2, `starts at y ${inside[0][1]}`);
  assert.ok(finder.snap([16, -0.2])![1] >= WALKER - CELL / 2);
  assert.equal(finder.pathOf([16, -0.6], [16, 6]), null);
  const along = finder.pathOf([12, 1], [26, 1])!;
  for (const [, y] of along) assert.ok(y >= WALKER - CELL / 2, `a point at y ${y}`);
});

test("the path-finder and the walk model agree on what can be reached from the entrance, in every rotation: reached cells have a path, the pockets the flood misses have none", () => {
  for (const turns of QUARTERS) {
    const office = turned(officeOf(showPack), turns);
    const finder = pathFinder(office);
    const walk = walkOf(office);
    const { grid, reached } = walk;
    const start = finder.snap([(office.entrance.a[0] + office.entrance.b[0]) / 2 + office.entrance.inward[0], (office.entrance.a[1] + office.entrance.b[1]) / 2 + office.entrance.inward[1]])!;
    const inside: number[] = [];
    const pockets: number[] = [];
    for (let cell = 0; cell < grid.free.length; cell++) {
      if (!grid.free[cell]) continue;
      (reached[cell] ? inside : pockets).push(cell);
    }
    assert.ok(pockets.length > 0, "the office has walled-off pockets, so the other half of this check has something to say");
    const at = (cell: number): Point => [((cell % grid.nx) + 0.5) * CELL, (Math.floor(cell / grid.nx) + 0.5) * CELL];
    for (let k = 0; k < inside.length; k += Math.ceil(inside.length / 40)) assert.ok(finder.pathOf(start, at(inside[k])), `turned ${turns}: no path to a reached cell ${at(inside[k])}`);
    for (let k = 0; k < pockets.length; k += Math.ceil(pockets.length / 15)) assert.equal(finder.pathOf(start, at(pockets[k])), null, `turned ${turns}: a path into the pocket at ${at(pockets[k])}`);
  }
});

test("a path from a point to itself is that one point", () => {
  const finder = pathFinder(hall());
  assert.deepEqual(finder.pathOf([2, 1], [2, 1]), [[2, 1]]);
  assert.equal(finder.lengthOf([[2, 1]]), 0);
});

test("two points in the same cell are joined by one straight segment", () => {
  const finder = pathFinder(hall());
  assert.deepEqual(finder.pathOf([2.01, 1.01], [2.04, 1.03]), [[2.01, 1.01], [2.04, 1.03]]);
});

test("in an open hall the path is the straight line, and through a doorway it bends at the doorway only", () => {
  const finder = pathFinder(hall());
  assert.deepEqual(finder.pathOf([1, 1], [4, 7]), [[1, 1], [4, 7]]);
  const through = finder.pathOf([1, 1], [10, 7])!;
  assert.ok(through.length >= 3 && through.length <= 4, JSON.stringify(through));
  const grid = gridOf(hall());
  assert.equal(crossings(grid, through), 0);
  const crossing = through.find((p, i) => i > 0 && (through[i - 1][0] - 6) * (p[0] - 6) <= 0);
  assert.ok(crossing);
  const gate = through.slice(1, -1).find((p) => Math.abs(p[0] - 6) < 1.3);
  assert.ok(gate && gate[1] > 3.7 && gate[1] < 5.3, `bends at ${gate}`);
});

test("a path goes round a prop, and keeps the walker's 0.75 tile away from it", () => {
  const rail = block("rail", 2.5, 2, 3.5, 6);
  const finder = pathFinder(hall([rail]));
  const path = finder.pathOf([1, 4], [5, 4])!;
  assert.ok(path.length >= 3);
  const length = finder.lengthOf(path);
  assert.ok(length > 4 && length < 4 * OPEN_FLOOR_RATIO + 2, `${length}`);
  for (const [x, y] of path) assert.ok(!(x > rail.x0 - WALKER && x < rail.x1 + WALKER && y > rail.y0 - WALKER && y < rail.y1 + WALKER), `${x},${y} is inside the prop's margin`);
});

test("a gap of 1.4 tiles is closed to the walker and a gap of 1.6 tiles is open: no path, then a path", () => {
  const closed = pathFinder(hall([block("rail", 8, 0, 9, 3.3), block("rail", 8, 4.7, 9, 8)]));
  assert.equal(closed.pathOf([7, 4], [11, 4]), null);
  const open = pathFinder(hall([block("rail", 8, 0, 9, 3.2), block("rail", 8, 4.8, 9, 8)]));
  assert.ok(open.pathOf([7, 4], [11, 4]));
});

test("a start or an end that is on no free cell snaps to the nearest free one within a tile, and is null beyond that", () => {
  const prop = block("crate", 2, 4, 3, 5);
  const finder = pathFinder(hall([prop]));
  const grid = gridOf(hall([prop]));
  const edge = finder.snap([3.7, 4.5])!;
  assert.ok(edge, "0.05 inside the margin snaps");
  assert.ok(Math.hypot(edge[0] - 3.7, edge[1] - 4.5) <= 1);
  assert.equal(crossings(grid, [edge]), 0);
  const path = finder.pathOf([3.7, 4.5], [1, 1])!;
  assert.deepEqual(path[0], edge);
  assert.equal(crossings(grid, path), 0);
  assert.equal(finder.snap([2.5, 4.5]), null);
  assert.equal(finder.pathOf([2.5, 4.5], [1, 1]), null);
  assert.equal(finder.pathOf([1, 1], [2.5, 4.5]), null);
  assert.ok(finder.snap([2.5, 4.5], 2));
  assert.equal(finder.snap([-5, -5]), null);
  assert.equal(finder.snap([40, 40]), null);
  assert.deepEqual(finder.snap([1, 7]), [1, 7]);
});

test("a point on a free cell is kept exactly as given", () => {
  const finder = pathFinder(hall());
  const path = finder.pathOf([1.234, 1.567], [10.321, 6.789])!;
  assert.deepEqual(path[0], [1.234, 1.567]);
  assert.deepEqual(path[path.length - 1], [10.321, 6.789]);
});

test("the answer does not depend on the camera rotation: turning the office and the points together gives a path of the same length, within three cells", () => {
  const base = officeOf(showPack);
  const pairs: [Point, Point][] = [[[29.15, 2.45], [3.35, 12.45]], [[3.35, 12.45], [20, 20]], [[13.4, 5], [30, 24]]];
  for (const [from, to] of pairs) {
    const lengths = QUARTERS.map((turns) => {
      let [a, b, h] = [from, to, base.h];
      for (let t = 0; t < turns; t++) {
        a = [h - a[1], a[0]];
        b = [h - b[1], b[0]];
        h = turned(base, t + 1).h;
      }
      const finder = pathFinder(turned(base, turns));
      const path = finder.pathOf(a, b);
      assert.ok(path, `turned ${turns}: ${a} to ${b}`);
      return finder.lengthOf(path);
    });
    assert.ok(Math.max(...lengths) - Math.min(...lengths) <= 3 * CELL, `${from} to ${to}: ${lengths.join(", ")}`);
  }
});

test("the same input gives the same output, from a fresh finder and from the cached one", () => {
  const office = officeOf(showPack);
  const finder = pathFinder(office);
  const spots = spotsOf(office);
  const pairs = spots.slice(0, 12).flatMap((a) => spots.slice(-12).map((b): [Point, Point] => [a.at, b.at]));
  const fresh = newPathFinder(office);
  for (const [a, b] of pairs) {
    const first = finder.pathOf(a, b);
    assert.deepEqual(fresh.pathOf(a, b), first);
    assert.deepEqual(newPathFinder(office).pathOf(a, b), first);
    assert.deepEqual(finder.pathOf(a, b), first);
  }
});

test("a path and its reverse are the same points in the other order", () => {
  const office = officeOf(showPack);
  const finder = pathFinder(office);
  const spots = spotsOf(office).filter((_, i) => i % 3 === 0);
  for (const [i, a] of spots.entries()) {
    for (const b of spots.slice(i + 1)) assert.deepEqual([...finder.pathOf(b.at, a.at)!].reverse(), finder.pathOf(a.at, b.at), `${a.label} to ${b.label}`);
  }
});

test("smoothing never makes a path longer or adds a point, keeps both ends, and never crosses a blocked cell", () => {
  const office = officeOf(showPack);
  const grid = gridOf(office);
  const finder = pathFinder(office);
  const spots = spotsOf(office);
  const cell = (p: Point) => Math.floor(p[1] / CELL) * grid.nx + Math.floor(p[0] / CELL);
  const centres = (cells: number[]): Waypoint[] => cells.map((c) => [((c % grid.nx) + 0.5) * CELL, (Math.floor(c / grid.nx) + 0.5) * CELL]);
  for (const [i, a] of spots.entries()) {
    for (const b of spots.slice(i + 1, i + 6)) {
      const cells = cellPath(grid, cell(a.at), cell(b.at))!;
      const raw = [a.at, ...centres(cells).slice(1, -1), b.at];
      const smoothed = smooth(grid, raw);
      assert.ok(finder.lengthOf(smoothed) <= finder.lengthOf(raw) + 1e-9, `${a.label} to ${b.label}`);
      assert.ok(smoothed.length <= raw.length);
      assert.deepEqual(smoothed[0], raw[0]);
      assert.deepEqual(smoothed[smoothed.length - 1], raw[raw.length - 1]);
      assert.equal(crossings(grid, smoothed), 0);
    }
  }
});

test("the line-of-sight check agrees with a dense walk along the segment on a thousand segments of the app's floor", () => {
  const office = officeOf(showPack);
  const grid = gridOf(office);
  let seed = 7;
  const next = () => (seed = (seed * 1103515245 + 12345) % 2147483648) / 2147483648;
  let blocked = 0;
  let strict = 0;
  for (let k = 0; k < 1000; k++) {
    const a: Point = [next() * office.w, next() * office.h];
    const b: Point = [a[0] + (next() - 0.5) * 6, a[1] + (next() - 0.5) * 6];
    const dense = sees(grid, a, b);
    const fast = clear(grid, a, b);
    if (fast) assert.ok(dense, `clear says yes where a dense walk hits a blocked cell: ${a} to ${b}`);
    if (!dense) blocked++;
    if (dense && !fast) strict++;
  }
  assert.ok(blocked > 100, `${blocked} blocked segments, so the check was tested on walls and props`);
  assert.ok(strict <= 20, `${strict} segments the dense walk allows and the fast check refuses`);
});

test("the crossing check has teeth: a path made on a floor with a prop taken away runs through that prop on the real floor", () => {
  const rail = block("rail", 2.5, 1, 3.5, 7);
  const real = hall([rail]);
  const without = hall([]);
  const shortcut = pathFinder(without).pathOf([1, 4], [5, 4])!;
  assert.equal(crossings(gridOf(without), shortcut), 0);
  assert.ok(crossings(gridOf(real), shortcut) > 0);
  const honest = pathFinder(real).pathOf([1, 4], [5, 4])!;
  assert.equal(crossings(gridOf(real), honest), 0);
});

test("the path cache returns the same object for a repeat and keeps the most recently used paths: a path read again survives an overflow, the oldest unread one does not", () => {
  const finder = newPathFinder(hall());
  const at = (k: number): [number, number] => [1 + (k % 50) * 0.1, 1 + Math.floor(k / 50) * 0.1];
  const oldest = finder.pathOf(at(0), [10, 7])!;
  const second = finder.pathOf(at(1), [10, 7])!;
  assert.equal(finder.pathOf(at(0), [10, 7]), oldest);
  for (let k = 2; k < PATHS_KEPT; k++) finder.pathOf(at(k), [10, 7]);
  assert.equal(finder.pathOf(at(0), [10, 7]), oldest, "read again, so it is the newest");
  for (let k = PATHS_KEPT; k < PATHS_KEPT + 5; k++) finder.pathOf(at(k), [10, 7]);
  assert.equal(finder.pathOf(at(0), [10, 7]), oldest, "the refreshed path survived the overflow");
  assert.notEqual(finder.pathOf(at(1), [10, 7]), second, "the oldest unread path was dropped");
  assert.deepEqual(finder.pathOf(at(1), [10, 7]), second);
});

test("a cached path cannot be changed by a caller, and a caller moving its own point cannot change what the next one reads", () => {
  const finder = newPathFinder(hall());
  const from: [number, number] = [1, 1];
  const path = finder.pathOf(from, [10, 7])!;
  const before = JSON.stringify(path);
  assert.throws(() => (path as Point[]).push([0, 0]), TypeError);
  assert.throws(() => {
    (path as Point[])[1][0] = -999;
  }, TypeError);
  assert.throws(() => {
    (path as Point[])[0][1] = -999;
  }, TypeError);
  from[0] += 5;
  from[1] += 5;
  assert.notEqual(path[0], from);
  assert.equal(JSON.stringify(finder.pathOf([1, 1], [10, 7])), before);
  const snapped = finder.snap(from)!;
  assert.notEqual(snapped, from);
  assert.throws(() => {
    (snapped as Point)[0] = 0;
  }, TypeError);
});

test("one finder is kept per office content, however the office object was made, and only a few are kept", () => {
  const office = officeOf(showPack);
  const copy: Office = JSON.parse(JSON.stringify(office));
  assert.equal(pathFinder(copy), pathFinder(office));
  assert.notEqual(pathFinder(turned(office, 1)), pathFinder(office));
  const kept = pathFinder(office);
  for (let k = 0; k < FINDERS_KEPT + 2; k++) pathFinder(hall([block("crate", 8 + k * 0.1, 1, 8.5 + k * 0.1, 1.5)]));
  assert.notEqual(pathFinder(office), kept, "the oldest finder was dropped");
  assert.deepEqual(pathFinder(office).pathOf([3.35, 12.45], [29.15, 2.45]), kept.pathOf([3.35, 12.45], [29.15, 2.45]));
});

test("facingOf names the quarter turn of a segment by world axes: 0 towards +y, 1 towards -x, 2 towards -y, 3 towards +x", () => {
  assert.equal(facingOf([5, 5], [5, 9]), 0);
  assert.equal(facingOf([5, 5], [1, 5]), 1);
  assert.equal(facingOf([5, 5], [5, 1]), 2);
  assert.equal(facingOf([5, 5], [9, 5]), 3);
});

test("facingOf on a diagonal takes the longer axis, and the vertical one when they tie; a point has facing 0", () => {
  assert.equal(facingOf([0, 0], [3, 1]), 3);
  assert.equal(facingOf([0, 0], [-3, 1]), 1);
  assert.equal(facingOf([0, 0], [1, 3]), 0);
  assert.equal(facingOf([0, 0], [1, -3]), 2);
  assert.equal(facingOf([0, 0], [2, 2]), 0);
  assert.equal(facingOf([0, 0], [-2, -2]), 2);
  assert.equal(facingOf([4, 4], [4, 4]), 0);
});

test("facingOf agrees with the figure renderer's own list of facing steps", () => {
  for (const [facing, [dx, dy]] of FACING_STEPS.entries()) assert.equal(facingOf([3, 3], [3 + 2 * dx, 3 + 2 * dy]), facing);
});

test("a quarter turn of the office adds one to the facing of every segment", () => {
  const office = hall();
  const turnedOnce = turned(office, 1);
  const point = ([x, y]: Point): Point => [office.h - y, x];
  const segments: [Point, Point][] = [[[5, 5], [5, 9]], [[5, 5], [1, 5]], [[5, 5], [5, 1]], [[5, 5], [9, 5]], [[0, 0], [3, 1]], [[0, 0], [-1, -3]]];
  for (const [a, b] of segments) assert.equal(facingOf(point(a), point(b)), (facingOf(a, b) + 1) % 4, `${a} to ${b}`);
  assert.equal(turnedOnce.w, office.h);
});

const median = (values: number[]) => [...values].sort((p, q) => p - q)[Math.floor(values.length / 2)];

test("approachesOf gives the opposite way round a seat when a clean step reaches it, and not when the step crosses a prop, and nothing for a sealed seat", () => {
  const open = newPathFinder(hall([block("crate", 2, 4, 3, 5)]));
  assert.equal(open.approachesOf([2.5, 4.5], 0).length, 2);
  const behind = newPathFinder(hall([block("crate", 2, 4, 3, 5), block("pillar", 3.1, 3.8, 3.2, 5.2)]));
  assert.equal(behind.approachesOf([2.5, 4.5], 0).length, 1, "the cell beyond the pillar is not offered: the step to it would cross it");
  assert.deepEqual(newPathFinder(hall([block("pen", 1, 1, 4, 4)])).approachesOf([2.5, 2.5]), []);
});
