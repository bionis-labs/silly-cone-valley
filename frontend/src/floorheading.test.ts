import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { createDrawer } from "./floordraw.ts";
import { enter, entranceOf } from "./floorcast.ts";
import { floorOf } from "./floormodel.ts";
import { officeOf } from "./flooroffice.ts";
import { spotTarget } from "./flooridle.ts";
import { headingOf, pathFinder, type Path, type Waypoint } from "./floorpath.ts";
import { ATLAS_PAD, ATLAS_SCALE, depthOrder, figureFoot, fitCamera, headingFoot, layoutOf, planOf, project, sceneOf, SQUASH, withCarried, withWalkers, type Layout, type Scene, type SceneObject } from "./floorscene.ts";
import { advance, arcBetween, emptyWalk, isWalking, placed, quarterHeading, seatTarget, settle, TURN_RATE, turnToward, walkingOf, type Figure, type Finder, type Target, type WalkState, type Walking } from "./floorwalker.ts";
import { showPack } from "./pack.ts";
import { inputOf, team } from "./testing/floorkit.ts";
import { asContext, recordingCanvas, recordingFactory } from "./testing/recording.ts";
import type { Look, Pose } from "./voxel.js";

const owner = { activeElement: null };
const FRAME = 1 / 60;
const TAU = 2 * Math.PI;
const plain: Look = { skin: "#f6d6bd", hair: "#4a3426", style: "part", shirt: "#4b5a86", acc: [] };
const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const view = floorOf(inputOf({ roster }));
const base = sceneOf(showPack, view);
const plan = planOf(showPack);
const layoutAt = (r: number, zoom = 1): Layout => layoutOf(plan, 1000, 760, { ...fitCamera(plan), r, k: zoom });
const only = (id: string, target: Target): ReadonlyMap<string, Target> => new Map([[id, target]]);
const target = (place: Waypoint, facing: 0 | 1 | 2 | 3 = 0): Target => ({ place, facing, seated: true });
const loose = (place: Waypoint): Target => ({ place, facing: 0, seated: false });
const figureOf = (state: WalkState, id = "p"): Figure => state.figures.get(id)!;
const lengthOf = (points: readonly Waypoint[]): number => points.reduce((sum, point, i) => (i === 0 ? 0 : sum + Math.hypot(point[0] - points[i - 1][0], point[1] - points[i - 1][1])), 0);

function through(points: Waypoint[], open = false): { finder: Finder } {
  return {
    finder: {
      approachesOf: (seat) => [Math.hypot(seat[0] - points[0][0], seat[1] - points[0][1]) < 1e-6 ? points[1] : points[points.length - 2]],
      pathOf: () => (open ? points.slice(1) : points.slice(1, -1)),
      lengthOf: (path: Path) => lengthOf(path),
    },
  };
}

function frames(state: WalkState, goal: ReadonlyMap<string, Target>, using: Finder, seconds = FRAME, limit = 30): WalkState[] {
  const out: WalkState[] = [];
  for (let time = 0; isWalking(state) && time < limit; time += seconds) {
    state = advance(state, seconds, goal, using);
    out.push(state);
  }
  return out;
}

const apart = (a: number, b: number): number => Math.abs(arcBetween(a, b));

test("a heading is the world angle of a segment, the quarter convention continued: 0 towards +y, a quarter towards -x, two towards -y, three towards +x", () => {
  const o: Waypoint = [5, 5];
  assert.ok(apart(headingOf(o, [5, 6]), 0) < 1e-12);
  assert.ok(apart(headingOf(o, [4, 5]), Math.PI / 2) < 1e-12);
  assert.ok(apart(headingOf(o, [5, 4]), Math.PI) < 1e-12);
  assert.ok(apart(headingOf(o, [6, 5]), (3 * Math.PI) / 2) < 1e-12);
  assert.ok(apart(headingOf(o, [5 + Math.sin(0.5), 5 + Math.cos(0.5)]), TAU - 0.5) < 1e-12);
  for (const quarter of [0, 1, 2, 3] as const) assert.equal(quarterHeading(quarter), (quarter * Math.PI) / 2);
});

test("turning takes the shortest arc, also across the 0 and 2 pi seam, never turns more than the limit and lands on the target when it is within the limit", () => {
  assert.ok(Math.abs(arcBetween(0.1, TAU - 0.1) + 0.2) < 1e-12);
  assert.ok(Math.abs(arcBetween(TAU - 0.1, 0.1) - 0.2) < 1e-12);
  assert.ok(Math.abs(turnToward(0.1, TAU - 0.1, 0.05) - 0.05) < 1e-12, "down across the seam");
  assert.ok(Math.abs(turnToward(TAU - 0.1, 0.1, 0.05) - (TAU - 0.05)) < 1e-12, "up across the seam");
  assert.ok(Math.abs(turnToward(0.1, 0.1 + 1, 0.3) - 0.4) < 1e-12);
  assert.ok(Math.abs(turnToward(1, 0.5, 0.3) - 0.7) < 1e-12, "down without a seam");
  assert.equal(turnToward(1, 1.2, 0.5), 1.2);
  assert.equal(turnToward(0.1, TAU - 0.1, 0.5), TAU - 0.1);
  for (let k = 0; k < 400; k++) {
    const from = (k * 0.7919) % TAU;
    const to = (k * 1.3187) % TAU;
    const next = turnToward(from, to, 0.1);
    assert.ok(next >= 0 && next < TAU);
    assert.ok(apart(from, next) <= 0.1 + 1e-12);
    assert.ok(apart(next, to) <= apart(from, to) + 1e-12);
  }
});

const diagonal: Waypoint[] = [[10, 10], [10, 11], [13, 12.7320508], [13, 15], [10, 15], [10, 14]];

test("a figure on a diagonal segment ends up at the segment's own angle, eased in at the rate limit, and it never turns faster than the rate in any frame", () => {
  const using = through(diagonal);
  const into = target(diagonal[diagonal.length - 1], 1);
  const first = advance(settle(only("p", target(diagonal[0]))), 0, only("p", into), using.finder);
  const run = [first, ...frames(first, only("p", into), using.finder)];
  const seen = new Map<number, number>();
  let worst = 0;
  run.forEach((state, k) => {
    const now = figureOf(state);
    if (now.walk === null) return;
    if (k > 0 && figureOf(run[k - 1]).walk !== null) {
      const turn = apart(figureOf(run[k - 1]).heading, now.heading);
      const seatStep = now.walk.index === diagonal.length - 2;
      if (!seatStep) worst = Math.max(worst, turn - TURN_RATE * FRAME);
    }
    seen.set(now.walk.index, now.heading);
  });
  assert.ok(worst < 1e-9, `a frame turned ${worst} rad more than the rate allows`);
  const angle = headingOf(diagonal[1], diagonal[2]);
  assert.ok(apart(angle, Math.atan2(-3, 1.7320508)) < 1e-9);
  assert.ok(Math.abs(angle - (TAU - Math.PI / 3)) < 1e-6, `the segment is 60 degrees off the +y way, to the +x side`);
  assert.ok(apart(seen.get(1)!, angle) < 1e-9, `on the diagonal the heading is the segment's angle, not a quarter: ${seen.get(1)}`);
  assert.ok(apart(seen.get(2)!, headingOf(diagonal[2], diagonal[3])) < 1e-9);
});

test("turning a quarter at a corner takes about 75 ms, half of the 150 ms a half turn takes, not one frame and not a second", () => {
  const route: Waypoint[] = [[10, 10], [10, 11], [10, 14], [7, 14], [7, 12]];
  const using = through(route);
  const into = target(route[route.length - 1], 2);
  const first = advance(settle(only("p", target(route[0]))), 0, only("p", into), using.finder);
  const run = [first, ...frames(first, only("p", into), using.finder, 0.001)];
  const corner = run.findIndex((state) => figureOf(state).walk?.index === 2);
  const wanted = headingOf(route[2], route[3]);
  const settled = run.findIndex((state, k) => k >= corner && figureOf(state).walk !== null && apart(figureOf(state).heading, wanted) < 1e-9);
  const took = (settled - corner) / 1000;
  assert.ok(took > 0.06 && took < 0.09, `a quarter turn took ${took}s`);
});

test("a figure that sets off from a seat starts at the seat's quarter heading and turns to the way of travel; it never starts at the segment's angle with a jump", () => {
  for (const quarter of [0, 1, 2, 3] as const) {
    const route: Waypoint[] = [[10, 10], [11, 10], [13, 12]];
    const using = through(route);
    const first = advance(settle(only("p", target(route[0], quarter))), 0, only("p", target(route[2])), using.finder);
    assert.equal(figureOf(first).heading, quarterHeading(quarter));
    const after = advance(first, FRAME, only("p", target(route[2])), using.finder);
    assert.ok(apart(figureOf(after).heading, quarterHeading(quarter)) <= TURN_RATE * FRAME + 1e-9, `facing ${quarter}`);
  }
});

test("the last step into a seat arrives at the seat's quarter heading exactly, from any incoming angle, by the time the figure sits, and the walk leaves no heading behind", () => {
  for (const quarter of [0, 1, 2, 3] as const)
    for (const [dx, dy] of [[3, 1.7], [-2, 2], [0, 3], [2, -1]]) {
      const route: Waypoint[] = [[10, 10], [10, 11], [10 + dx, 11 + dy], [11 + dx, 11.5 + dy]];
      const using = through(route);
      const into = target(route[route.length - 1], quarter);
      const first = advance(settle(only("p", target(route[0]))), 0, only("p", into), using.finder);
      const run = frames(first, only("p", into), using.finder, 0.013);
      const last = run[run.length - 1];
      assert.equal(figureOf(last).walk, null);
      assert.equal(figureOf(last).heading, quarterHeading(quarter), `facing ${quarter}`);
      assert.equal(walkingOf(last).size, 0, "after the walk the scene has no heading to draw, only the quarter facing");
    }
});

test("a seat step shorter than the time a half turn takes stretches the turn over the whole step: no frame turns more than a fair share of it, and the frame before arrival is already near the seat's heading", () => {
  const route: Waypoint[] = [[10, 10], [10, 11], [10.2, 11]];
  const using = through(route);
  const into = target(route[route.length - 1], 2);
  const first = advance(settle(only("p", target(route[0]))), 0, only("p", into), using.finder);
  const run = frames(first, only("p", into), using.finder, 0.01);
  const step = run.filter((state) => figureOf(state).walk?.index === 1);
  assert.ok(step.length >= 6 && step.length < 12, `${step.length} frames on the step`);
  const gaps = step.map((state) => apart(figureOf(state).heading, quarterHeading(2)));
  gaps.forEach((gap, k) => k > 0 && assert.ok(gaps[k - 1] - gap < (Math.PI / step.length) * 2, `frame ${k} turned ${gaps[k - 1] - gap}`));
  assert.ok(gaps[gaps.length - 1] < 0.5, `the last frame on the step is ${gaps[gaps.length - 1]} rad off`);
  assert.equal(figureOf(run[run.length - 1]).heading, quarterHeading(2));
});

test("a seat step keeps the seat's heading as its target at every frame: the heading moves monotonically towards it, and is on it for the part of the step after the turn is done", () => {
  const route: Waypoint[] = [[10, 10], [10, 11], [10, 13], [11, 15]];
  const using = through(route);
  const into = target(route[route.length - 1], 1);
  const first = advance(settle(only("p", target(route[0]))), 0, only("p", into), using.finder);
  const run = frames(first, only("p", into), using.finder, 0.01);
  const stepping = run.filter((state) => figureOf(state).walk?.index === route.length - 2);
  assert.ok(stepping.length > 5);
  const seatHeading = quarterHeading(1);
  const distances = stepping.map((state) => apart(figureOf(state).heading, seatHeading));
  distances.forEach((value, k) => k > 0 && assert.ok(value <= distances[k - 1] + 1e-12, `frame ${k} moved away from the seat's heading`));
  assert.ok(distances[distances.length - 1] < 0.15, `the step ends ${distances[distances.length - 1]} rad off`);
});

test("a target that is not a seat is walked to at the heading of the last segment, and at arrival the figure sits at the quarter facing it always had", () => {
  const route: Waypoint[] = [[10, 10], [13, 12]];
  const using = through(route);
  const first = advance(settle(only("p", target(route[0]))), 0, only("p", loose(route[1])), using.finder);
  const run = frames(first, only("p", loose(route[1])), using.finder);
  const mid = figureOf(run[Math.floor(run.length / 2)]);
  assert.ok(apart(mid.heading, headingOf(route[0], route[1])) < 1e-9);
  const end = figureOf(run[run.length - 1]);
  assert.equal(end.walk, null);
  assert.equal(end.heading, quarterHeading(end.facing));
});

test("a walk to a spot that is not a seat aims at the spot's facing only over the last turn's worth of path, so a long last segment is not walked sideways, and the heading is on the facing when the figure arrives", () => {
  const route: Waypoint[] = [[10, 10], [20, 10]];
  const using = through(route, true);
  const spot = { place: route[1], facing: 2 as const, seated: false };
  const first = advance(settle(only("p", target(route[0]))), 0, only("p", spot), using.finder);
  const run = frames(first, only("p", spot), using.finder, 0.005);
  const speed = figureOf(first).walk!.speed;
  const reach = 0.15 * speed;
  const along = headingOf(route[0], route[1]);
  const early = run.filter((state) => figureOf(state).walk !== null && route[1][0] - figureOf(state).pos[0] > reach + 0.05);
  const late = run.filter((state) => figureOf(state).walk !== null && route[1][0] - figureOf(state).pos[0] <= reach);
  assert.ok(early.length > 100 && late.length > 20, `${early.length} early and ${late.length} late frames`);
  early.slice(20).forEach((state) => assert.ok(apart(figureOf(state).heading, along) < 1e-9, "walking along the line until the last turn's worth"));
  const gaps = late.map((state) => apart(figureOf(state).heading, quarterHeading(2)));
  gaps.forEach((gap, k) => k > 0 && assert.ok(gap <= gaps[k - 1] + 1e-12, "turning towards the spot's facing"));
  assert.ok(gaps[gaps.length - 1] < 0.2);
  assert.equal(figureOf(run[run.length - 1]).heading, quarterHeading(2));
});

test("a last segment shorter than a turn's worth aims at the spot's facing from its start and still arrives exactly on it", () => {
  const route: Waypoint[] = [[10, 10], [9, 10], [9, 10.2]];
  const using = through(route, true);
  const spot = { place: route[2], facing: 3 as const, seated: false };
  const first = advance(settle(only("p", target(route[0]))), 0, only("p", spot), using.finder);
  const run = frames(first, only("p", spot), using.finder, 0.004);
  assert.equal(figureOf(run[run.length - 1]).heading, quarterHeading(3));
  const last = [...run].reverse().find((state) => figureOf(state).walk !== null)!;
  assert.ok(apart(figureOf(last).heading, quarterHeading(3)) < 0.3, `${apart(figureOf(last).heading, quarterHeading(3))} rad off one frame before arrival`);
});

const arrivals = () => {
  const finder = pathFinder(officeOf(showPack));
  const standing = showPack.leisure.filter((spot) => spot.activity !== "sit" && spot.activity !== "nap");
  return { finder, standing, seats: [...showPack.leisure.filter((spot) => spot.activity === "sit" || spot.activity === "nap").map(spotTarget), ...Object.values(showPack.warRoomSeats).map((seat) => seatTarget(seat.at))] };
};

function lastFrame(finder: Finder, from: Target, to: Target, dt: number): { last: Figure; arrived: Figure } {
  let state = advance(settle(only("p", from)), 0, only("p", to), finder);
  let last = figureOf(state);
  for (let k = 0; k < 4000 && isWalking(state); k++) {
    last = figureOf(state);
    state = advance(state, dt, only("p", to), finder);
  }
  return { last, arrived: figureOf(state) };
}

test("arriving at a standing spot (the soft-serve machine, the fridge, both ping-pong ends, the four Always Blue spots) from all 16 desks, the heading on the last walking frame is within one frame's turn of the spot's facing; before, it was a quarter or more off", () => {
  const { finder, standing } = arrivals();
  assert.equal(standing.length, 8);
  let checked = 0;
  for (const spot of standing)
    for (const desk of showPack.desks) {
      const { last, arrived } = lastFrame(finder, seatTarget(desk.at), spotTarget(spot), FRAME);
      const points = last.walk!.points;
      const finalLength = Math.hypot(points[points.length - 1][0] - points[points.length - 2][0], points[points.length - 1][1] - points[points.length - 2][1]);
      const reach = Math.min(0.15 * last.walk!.speed, finalLength);
      const bound = Math.max(TURN_RATE * FRAME, (Math.PI * last.walk!.speed * FRAME) / reach) + 1e-9;
      assert.ok(apart(last.heading, quarterHeading(spot.facing)) <= bound, `${desk.id} to ${spot.id}: ${apart(last.heading, quarterHeading(spot.facing))} rad off one frame before arrival`);
      assert.equal(arrived.heading, quarterHeading(spot.facing));
      checked++;
    }
  assert.equal(checked, 128);
});

test("arriving at a seat (war room chairs, couches, stools, nap pods) from all 16 desks still ends exactly on the seat's quarter, and the frame before is within the stretch of the step", () => {
  const { finder, seats } = arrivals();
  let checked = 0;
  for (const to of seats)
    for (const desk of showPack.desks.slice(0, 8)) {
      const { last, arrived } = lastFrame(finder, seatTarget(desk.at), to, FRAME);
      assert.equal(arrived.heading, quarterHeading(to.facing));
      const points = last.walk!.points;
      const step = Math.hypot(points[points.length - 1][0] - points[points.length - 2][0], points[points.length - 1][1] - points[points.length - 2][1]);
      assert.ok(apart(last.heading, quarterHeading(to.facing)) <= Math.max(TURN_RATE * FRAME, (Math.PI * last.walk!.speed * FRAME) / step) + 1e-9, `${desk.id} to ${to.place.join(",")}`);
      checked++;
    }
  assert.ok(checked >= 8 * (seats.length - 1));
});

test("on the app's office every walk between desks, leisure spots and war room chairs keeps every heading finite and inside one turn, turns at most at the rate off the seat steps, and ends on the quarter", () => {
  const finder = pathFinder(officeOf(showPack));
  const targets = [...showPack.desks.slice(0, 3).map((desk) => seatTarget(desk.at)), ...showPack.leisure.map(spotTarget), ...Object.values(showPack.warRoomSeats).slice(0, 2).map((seat) => seatTarget(seat.at))];
  const dt = 1 / 30;
  let checked = 0;
  let diagonals = 0;
  for (const from of targets)
    for (const to of targets) {
      if (from === to) continue;
      let state = advance(settle(only("p", from)), 0, only("p", to), finder);
      let previous = figureOf(state);
      for (let k = 0; k < 4000 && isWalking(state); k++) {
        state = advance(state, dt, only("p", to), finder);
        const now = figureOf(state);
        assert.ok(Number.isFinite(now.heading) && now.heading >= 0 && now.heading < TAU + 1e-12);
        if (now.walk !== null && previous.walk !== null && previous.walk.index === now.walk.index) {
          const points = now.walk.points;
          const last = now.walk.index === points.length - 2;
          const seatStep = (now.walk.into && last) || (now.walk.out && now.walk.index === 0);
          const finalLength = Math.hypot(points[points.length - 1][0] - points[points.length - 2][0], points[points.length - 1][1] - points[points.length - 2][1]);
          if (!seatStep && !(last && finalLength <= 0.15 * now.walk.speed + 1e-6)) assert.ok(apart(previous.heading, now.heading) <= TURN_RATE * dt + 1e-9 || last, "turned faster than the rate away from the end of the walk");
          if (now.walk.index > 0 && !last && apart(now.heading, now.facing * (Math.PI / 2)) > 0.2) diagonals++;
        }
        checked++;
        previous = now;
      }
      assert.equal(figureOf(state).heading, quarterHeading(figureOf(state).facing));
    }
  assert.ok(checked > 5000, `${checked} frames`);
  assert.ok(diagonals > 300, `${diagonals} frames on a segment off every quarter`);
});

const bodyCorners = (x: number, y: number, heading: number, half = [0.5, 0.4375]): [number, number][] =>
  [[-1, -1], [1, -1], [1, 1], [-1, 1]].map(([u, v]) => [x + (u * half[0]) * Math.cos(heading) - (v * half[1]) * Math.sin(heading), y + (u * half[0]) * Math.sin(heading) + (v * half[1]) * Math.cos(heading)]);

test("the footprint of a heading is exactly the box around the rotated 8 by 7 body, not a voxel smaller or larger: a quarter is the quarter footprint, and every corner of every voxel cell of every look, at any heading, lies inside it", () => {
  for (const quarter of [0, 1, 2, 3]) assert.deepEqual(headingFoot(10, 10, quarterHeading(quarter as 0)), figureFoot(10, 10, quarter));
  assert.deepEqual(headingFoot(10, 10, TAU), figureFoot(10, 10, 0));
  assert.deepEqual(headingFoot(10, 10, Math.PI / 2 + 1e-12), figureFoot(10, 10, 1));
  for (let heading = 0.03; heading < TAU; heading += 0.11) {
    const foot = headingFoot(7, 3, heading);
    const box = bodyCorners(7, 3, heading);
    assert.ok(Math.abs(foot.x0 - Math.min(...box.map((p) => p[0]))) < 1e-12, `x0 at ${heading}`);
    assert.ok(Math.abs(foot.x1 - Math.max(...box.map((p) => p[0]))) < 1e-12, `x1 at ${heading}`);
    assert.ok(Math.abs(foot.y0 - Math.min(...box.map((p) => p[1]))) < 1e-12, `y0 at ${heading}`);
    assert.ok(Math.abs(foot.y1 - Math.max(...box.map((p) => p[1]))) < 1e-12, `y1 at ${heading}`);
  }
  const { make } = recordingFactory(owner);
  const drawer = createDrawer(make);
  const poses: Pose[] = ["work0", "wave0", "still", "sleep", "done1", "freeze", "walk0", "walk1"];
  for (const look of [...Object.values(showPack.looks), showPack.youLook])
    for (const pose of poses) {
      const model = drawer.figure("p", look, pose);
      for (let heading = 0.07; heading < TAU; heading += 0.9) {
        const foot = headingFoot(0, 0, heading);
        const c = Math.cos(heading);
        const s = Math.sin(heading);
        model.vox.forEach((layer) =>
          layer.forEach((row, j) =>
            row.forEach((colour, i) => {
              if (colour === null) return;
              for (const [du, dv] of [[0, 0], [1, 0], [0, 1], [1, 1]]) {
                const u = (i + du - model.wd / 2) / 8;
                const v = (j + dv - model.dd / 2) / 8;
                const x = u * c - v * s;
                const y = u * s + v * c;
                assert.ok(x >= foot.x0 - 1e-9 && x <= foot.x1 + 1e-9 && y >= foot.y0 - 1e-9 && y <= foot.y1 + 1e-9, `heading ${heading}: corner of voxel ${i},${j} at ${x},${y}`);
              }
            }),
          ),
        );
      }
    }
});

const walking = (x: number, y: number, heading: number | undefined, facing: 0 | 1 | 2 | 3 = 0): Walking => ({ pos: [x, y], facing, heading, pose: "walk0", from: [x, y], progress: 1 });
const figureIn = (scene: Scene, id: string) => scene.objects.find((object) => object.kind === "figure" && object.personaId === id) as Extract<SceneObject, { kind: "figure" }>;

test("a walker with a heading carries it and its heading footprint into the scene; a walker without one carries neither, and is exactly the old object", () => {
  const withHeading = figureIn(withWalkers(base, new Map([["dinesh", walking(20, 11, 0.8, 0)]])), "dinesh");
  assert.equal(withHeading.heading, 0.8);
  assert.deepEqual(withHeading.foot, headingFoot(20, 11, 0.8));
  const without = figureIn(withWalkers(base, new Map([["dinesh", walking(20, 11, undefined, 1)]])), "dinesh");
  assert.equal("heading" in without, false);
  assert.deepEqual(without.foot, figureFoot(20, 11, 1));
  assert.equal(without.facing, 1);
});

test("a person walking out of the roster is drawn from the ghost registry with the heading they walk at, and a person who walks in starts on the quarter of the way in", () => {
  const ghost = figureIn(withWalkers(base, new Map([["gone", walking(12, 9, 0.8, 0)]]), new Map([["gone", plain]])), "gone");
  assert.equal(ghost.heading, 0.8);
  assert.deepEqual(ghost.foot, headingFoot(12, 9, 0.8));
  const entrance = entranceOf(showPack);
  const entered = figureOf(enter(emptyWalk, "p", entrance));
  assert.equal(entered.heading, quarterHeading(entrance.inward));
  assert.equal(entered.facing, entrance.inward);
});

test("a person in the hand is out of the scene, one put down while their move is saved stands with no heading whatever the hidden walk under them is doing, and a person put down at a spot starts the walk home from the quarter", () => {
  const hidden = withWalkers(base, new Map([["dinesh", walking(20, 11, 0.8, 0)]]));
  assert.equal(figureIn(hidden, "dinesh").heading, 0.8);
  const inHand = withCarried(hidden, [{ personaId: "dinesh", look: plain, pos: [21, 12], hidden: true }]);
  assert.equal(inHand.objects.some((object) => object.kind === "figure" && object.personaId === "dinesh"), false);
  const held = figureIn(withCarried(hidden, [{ personaId: "dinesh", look: plain, pos: [21, 12], hidden: false }]), "dinesh");
  assert.equal(held.heading, undefined);
  assert.deepEqual(held.foot, figureFoot(21, 12));
  const added = figureIn(withCarried(base, [{ personaId: "nobody", look: plain, pos: [21, 12], hidden: false }]), "nobody");
  assert.equal(added.heading, undefined);
  assert.equal(placed({ place: [21, 12], facing: 0, seated: false }).heading, 0);
});

const bodyOf = (object: Extract<SceneObject, { kind: "figure" }>): [number, number][] => bodyCorners(object.x, object.y, object.heading ?? quarterHeading((object.facing ?? 0) as 0));

function random(seed: number) {
  let state = seed;
  return () => ((state = (state * 1664525 + 1013904223) >>> 0) / 2 ** 32);
}

function sortedRight(scene: Scene, layout: Layout, ids: string[], label: string): number {
  const got = depthOrder(layout, scene.objects);
  assert.equal(got.cycles, 0, `${label}: a cycle`);
  const index = new Map(got.order.map((object, i) => [object, i]));
  const depth = ([x, y]: readonly [number, number]) => x * layout.s + y * layout.c;
  const across = ([x, y]: readonly [number, number]) => x * layout.c - y * layout.s;
  let checked = 0;
  for (const id of ids) {
    const walker = figureIn(scene, id);
    const body = bodyOf(walker);
    const mine = body.map(depth);
    const mineAcross = body.map(across);
    for (const other of scene.objects) {
      if (other === walker || other.low >= walker.high || walker.low >= other.high || index.get(other) === undefined) continue;
      const box = [[other.foot.x0, other.foot.y0], [other.foot.x1, other.foot.y0], [other.foot.x1, other.foot.y1], [other.foot.x0, other.foot.y1]] as const;
      const theirs = box.map(depth);
      const theirAcross = box.map(across);
      if (!(Math.min(...mineAcross) < Math.max(...theirAcross) && Math.min(...theirAcross) < Math.max(...mineAcross))) continue;
      checked++;
      const name = other.kind === "model" ? other.model : other.kind;
      if (Math.min(...mine) >= Math.max(...theirs) + 1e-6) assert.ok(index.get(walker)! > index.get(other)!, `${label}: ${id} is clear in front of ${name} at ${other.x},${other.y} and must be drawn after it`);
      if (Math.max(...mine) <= Math.min(...theirs) - 1e-6) assert.ok(index.get(walker)! < index.get(other)!, `${label}: ${id} is clear behind ${name} at ${other.x},${other.y} and must be drawn before it`);
    }
  }
  return checked;
}

test("a figure at any heading near props, walls and another walker, at all four camera turns, is drawn after what the true rotated body stands clear in front of and before what it stands clear behind, and no cycle appears", () => {
  const next = random(23);
  const near = base.objects.filter((object) => object.kind === "model" || object.kind === "table" || object.kind === "wall");
  let checked = 0;
  for (const r of [0, 1, 2, 3]) {
    const layout = layoutAt(r);
    for (let k = 0; k < 60; k++) {
      const anchor = near[Math.floor(next() * near.length)];
      const x = anchor.kx + (next() - 0.5) * 3.5;
      const y = anchor.ky + (next() - 0.5) * 3.5;
      const second: [number, number] = next() < 0.5 ? [x + (next() - 0.5) * 1.4, y + (next() - 0.5) * 1.4] : [next() * plan.w, next() * plan.h];
      const scene = withWalkers(base, new Map([["dinesh", walking(x, y, next() * TAU)], ["jared", walking(second[0], second[1], next() * TAU)]]));
      checked += sortedRight(scene, layout, ["dinesh", "jared"], `camera ${r} at ${x.toFixed(2)},${y.toFixed(2)}`);
    }
  }
  assert.ok(checked > 600, `${checked} pairs`);
});

test("walking the real office, sampled along the way, past desks, couches, stools, walls and a second walker, at all four camera turns, no figure is drawn on the wrong side of what its true body clears", () => {
  const finder = pathFinder(officeOf(showPack));
  const hub = spotTarget(showPack.leisure.find((spot) => spot.activity === "stand")!);
  const others = [seatTarget(showPack.desks[0].at), seatTarget(showPack.desks[9].at), ...showPack.leisure.filter((spot) => spot.activity === "sit").slice(0, 3).map(spotTarget)];
  const layouts = [0, 1, 2, 3].map((r) => layoutAt(r));
  let checked = 0;
  for (const there of others)
    for (const [from, to] of [[hub, there], [there, hub]] as const) {
      let state = advance(settle(new Map([["dinesh", from], ["jared", hub]])), 0, new Map([["dinesh", to], ["jared", others[others.length - 1]]]), finder);
      for (let k = 0; k < 3000 && isWalking(state); k++) {
        state = advance(state, 0.25, new Map([["dinesh", to], ["jared", others[others.length - 1]]]), finder);
        const walkers = walkingOf(state);
        if (!walkers.has("dinesh")) continue;
        const scene = withWalkers(base, walkers);
        for (const layout of layouts) checked += sortedRight(scene, layout, ["dinesh", "jared"].filter((id) => walkers.has(id) && walkers.get(id)!.seat === undefined), `to ${to.place.join(",")} from ${from.place.join(",")}`);
      }
    }
  assert.ok(checked > 800, `${checked} pairs`);
});

const slicesOf = (calls: ReturnType<typeof recordingCanvas>["calls"], atlases: Set<HTMLCanvasElement>) => calls.filter((call) => call.name === "drawImage" && atlases.has(call.args[0] as HTMLCanvasElement));

const quarterAtlases = (drawer: ReturnType<typeof createDrawer>, pose: Pose = "walk1"): Set<HTMLCanvasElement> => new Set([0, 1, 2, 3].map((quarter) => drawer.atlasOf(drawer.figure("someone", plain, pose, quarter)).canvas));

function draw(heading: number | undefined, facing: number | undefined, r = 0, zoom = 1, theme: "night" | "day" = "night", drawer = createDrawer(recordingFactory(owner).make), x = 20, y = 10) {
  const main = recordingCanvas(owner);
  const layout = layoutAt(r, zoom);
  const object: SceneObject = { kind: "figure", personaId: "someone", state: null, phase: 0, look: plain, pose: "walk1", facing, heading, x, y, zb: 0, kx: x, ky: y, bias: 0.5, foot: figureFoot(x, y, facing), low: 0, high: 19 };
  const scene: Scene = { ...base, objects: [object] };
  drawer.draw(asContext(main), { pack: showPack, scene, layout, theme, dpr: 1, tick: 0, motion: false });
  return { drawer, main, layout };
}

test("a figure at any heading draws as many slices as the figure at its nearest quarter did, with the nearest quarter's atlas, and the atlases are the four quarters' and no more: none is made for a heading", () => {
  const factory = recordingFactory(owner);
  const drawer = createDrawer(factory.make);
  const before = factory.made.length;
  const atlases = quarterAtlases(drawer);
  assert.equal(atlases.size, 4);
  assert.equal(factory.made.length - before, 4, "one atlas per quarter");
  draw(0.3, undefined, 0, 1, "night", drawer);
  const afterQuarters = factory.made.length;
  let headings = 0;
  for (let heading = -0.3; heading < TAU + 0.3; heading += 0.0931) {
    const { main } = draw(heading, undefined, 0, 1, "night", drawer);
    const quarter = Math.round(heading / (Math.PI / 2));
    const own = drawer.atlasOf(drawer.figure("someone", plain, "walk1", quarter));
    assert.equal(slicesOf(main.calls, atlases).length, own.has.filter(Boolean).length, `heading ${heading}`);
    assert.equal(slicesOf(main.calls, new Set([own.canvas])).length, own.has.filter(Boolean).length, `heading ${heading} is not drawn from its nearest quarter's atlas`);
    headings++;
  }
  assert.ok(headings > 60);
  assert.equal(factory.made.length - afterQuarters, 0, "a canvas was made for a heading");
});

test("a heading is not part of any cache key: the models and atlases of the quarters are the same objects again after any number of headings", () => {
  const drawer = createDrawer(recordingFactory(owner).make);
  const models = [0, 1, 2, 3].map((quarter) => drawer.figure("someone", plain, "walk1", quarter));
  for (let heading = 0.01; heading < TAU; heading += 0.37) draw(heading, undefined, 0, 1, "night", drawer);
  [0, 1, 2, 3].forEach((quarter) => assert.equal(drawer.figure("someone", plain, "walk1", quarter), models[quarter]));
});

test("a heading exactly on a quarter, or within a millionth of a radian of one, is drawn call for call as the figure with that facing was: the same atlas, the same matrix, with no float noise left to rotate", () => {
  for (const r of [0, 1, 2, 3, 0.37])
    for (const quarter of [0, 1, 2, 3] as const)
      for (const noise of [0, 6e-17, -6e-17, 4e-7, -4e-7, 2 * Math.PI]) {
        const drawer = createDrawer(recordingFactory(owner).make);
        const a = draw(quarterHeading(quarter) + noise, quarter, r, 1, "night", drawer).main.calls.filter((call) => call.name === "drawImage");
        const b = draw(undefined, quarter, r, 1, "night", drawer).main.calls.filter((call) => call.name === "drawImage");
        assert.equal(a.length, b.length);
        a.forEach((call, k) => assert.deepEqual([call.transform, call.args], [b[k].transform, b[k].args], `camera ${r} quarter ${quarter} noise ${noise}`));
      }
});

test("at the default camera a figure on a quarter heading is drawn with an exactly axis-aligned matrix, the cheap path: only the scale and the squash are not zero", () => {
  for (const quarter of [0, 1, 2, 3] as const)
    for (const noise of [0, 6.1e-17, -3e-7]) {
      const { main, layout, drawer } = draw(quarterHeading(quarter) + noise, quarter, 0);
      const k = layout.voxel / ATLAS_SCALE;
      const calls = slicesOf(main.calls, quarterAtlases(drawer));
      assert.ok(calls.length > 10);
      calls.forEach((call) => {
        const [a, b, c, d] = call.transform;
        assert.ok(a === k && b === 0 && c === 0 && d === k * SQUASH, `${[a, b, c, d]} for quarter ${quarter}`);
      });
    }
});

test("at every angle every voxel of the figure lands where a body turned that far in the world puts it, in several camera turns: the two eyes of the walking model, found through the draw calls, are where the rotation of the base model's eyes says", () => {
  const eye = "#1c2030";
  for (const r of [0, 1, 2, 3, 0.6])
    for (let heading = 0.04; heading < TAU; heading += 0.43) {
      const { main, layout, drawer } = draw(heading, undefined, r);
      const quarter = Math.round(heading / (Math.PI / 2));
      const base0 = drawer.figure("someone", plain, "walk1");
      const model = drawer.figure("someone", plain, "walk1", quarter);
      const atlas = drawer.atlasOf(model);
      const layer = 12;
      const slice = layer * (model.wd * ATLAS_SCALE + 2 * ATLAS_PAD) + ATLAS_PAD;
      const [call] = main.calls.filter((c) => c.name === "drawImage" && c.args[0] === atlas.canvas && c.args[1] === slice);
      const [a, b, c, d, e, f] = call.transform;
      const seen = model.vox[layer]
        .flatMap((row, j) => row.flatMap((colour, i) => (colour === eye ? [[(i + 0.5) * ATLAS_SCALE - (model.wd * ATLAS_SCALE) / 2, (j + 0.5) * ATLAS_SCALE - (model.dd * ATLAS_SCALE) / 2]] : [])))
        .map(([u, v]) => [a * u + c * v + e, b * u + d * v + f])
        .sort((p, q) => p[0] - q[0] || p[1] - q[1]);
      const wanted = base0.vox[layer]
        .flatMap((row, j) => row.flatMap((colour, i) => (colour === eye ? [[(i + 0.5 - base0.wd / 2) / 8, (j + 0.5 - base0.dd / 2) / 8]] : [])))
        .map(([u, v]) => project(layout, 20 + u * Math.cos(heading) - v * Math.sin(heading), 10 + u * Math.sin(heading) + v * Math.cos(heading), layer))
        .sort((p, q) => p[0] - q[0] || p[1] - q[1]);
      assert.equal(seen.length, 2);
      assert.equal(wanted.length, 2);
      seen.forEach((point, k) => assert.ok(Math.abs(point[0] - wanted[k][0]) < 1e-6 && Math.abs(point[1] - wanted[k][1]) < 1e-6, `camera ${r} heading ${heading}: ${point} vs ${wanted[k]}`));
    }
});

test("only the part of the heading past the nearest quarter turns the slices: the matrix is the camera's rotation plus that remainder, which is never over 45 degrees, also while the camera glides", () => {
  for (const r of [0, 0.4, 1, 1.77, 2.5, 3.3])
    for (const heading of [0, 0.5, 1.3, 2.9, 4.4, 6]) {
      const { main, layout, drawer } = draw(heading, undefined, r);
      const quarter = Math.round(heading / (Math.PI / 2));
      const rest = heading - quarter * (Math.PI / 2);
      assert.ok(Math.abs(rest) <= Math.PI / 4 + 1e-12);
      const [call] = slicesOf(main.calls, quarterAtlases(drawer));
      const [a, b, c, d] = call.transform;
      const angle = Math.atan2(layout.s, layout.c) + (Math.abs(rest) < 1e-6 ? 0 : rest);
      const k = layout.voxel / ATLAS_SCALE;
      const wanted = [k * Math.cos(angle), k * Math.sin(angle) * SQUASH, -k * Math.sin(angle), k * Math.cos(angle) * SQUASH];
      [a, b, c, d].forEach((value, n) => assert.ok(Math.abs(value - wanted[n]) < 1e-9, `camera ${r} heading ${heading}: ${[a, b, c, d]} vs ${wanted}`));
    }
});

test("zoomed in a rotated figure is drawn with smoothing off and zoomed out with it on, as a turned figure always was, and the flag is put back after the figure", () => {
  for (const heading of [0.4, 2.2]) {
    const near = draw(heading, undefined, 0, 6);
    const far = draw(heading, undefined, 0, 1);
    assert.ok(slicesOf(near.main.calls, quarterAtlases(near.drawer)).every((call) => call.smooth === false), "crisp at card zoom");
    assert.ok(slicesOf(far.main.calls, quarterAtlases(far.drawer)).every((call) => call.smooth === true), "smoothed at the fit zoom");
    assert.equal(near.main.props.imageSmoothingEnabled, true);
  }
});
