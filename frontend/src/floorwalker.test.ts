import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Persona } from "./api.ts";
import { floorOf, type FloorView } from "./floormodel.ts";
import { officeOf } from "./flooroffice.ts";
import { clear, facingOf, pathFinder, type Path, type Waypoint } from "./floorpath.ts";
import { advance, emptyWalk, HIDDEN_SNAP, isWalking, MAX_FRAME, poseOf, seatTarget, settle, STRIDE, WALK_LIMIT, WALK_SPEED, walkingOf, type Figure, type Finder, type Target, type WalkState } from "./floorwalker.ts";
import { gridOf, turned } from "./floorwalk.ts";
import { showPack } from "./pack.ts";
import { everySeat, hostSeat, inputOf, room, spareSeats, team } from "./testing/floorkit.ts";

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const office = officeOf(showPack);
const finder = pathFinder(office);
const FRAME = 1 / 60;

const seatOf = (id: string) => everySeat[id].at;
const at = (id: string): Target => seatTarget(seatOf(id));
const only = (id: string, target: Target): ReadonlyMap<string, Target> => new Map([[id, target]]);
const figureOf = (state: WalkState, id = "p"): Figure => state.figures.get(id)!;

function run(state: WalkState, targets: ReadonlyMap<string, Target>, using: Finder = finder, limit = 20): { state: WalkState; frames: WalkState[]; seconds: number } {
  const frames: WalkState[] = [];
  let seconds = 0;
  while (isWalking(state) && seconds < limit) {
    state = advance(state, FRAME, targets, using);
    frames.push(state);
    seconds += FRAME;
  }
  return { state, frames, seconds };
}

const lengthOf = (points: readonly Waypoint[]): number => points.reduce((sum, point, i) => (i === 0 ? 0 : sum + Math.hypot(point[0] - points[i - 1][0], point[1] - points[i - 1][1])), 0);

const walkFrom = (from: string, to: string): { first: WalkState; targets: ReadonlyMap<string, Target> } => {
  const first = advance(settle(only("p", at(from))), 0, only("p", at(to)), finder);
  return { first, targets: only("p", at(to)) };
};

function straight(points: Waypoint[]): { finder: Finder } {
  return {
    finder: {
      approachesOf: (seat) => [Math.hypot(seat[0] - points[0][0], seat[1] - points[0][1]) < 1e-6 ? points[1] : points[points.length - 2]],
      pathOf: () => points.slice(1, -1),
      lengthOf: (path: Path) => lengthOf(path),
    },
  };
}

const target = (place: Waypoint, facing: 0 | 1 | 2 | 3 = 0): Target => ({ place, facing, seated: true });

test("a persona seen for the first time sits at their place with no walk", () => {
  const state = advance(emptyWalk, 0.5, only("p", at("dinesh")), finder);
  assert.equal(isWalking(state), false);
  assert.deepEqual(figureOf(state).pos, at("dinesh").place);
  assert.equal(figureOf(state).facing, 0);
  assert.equal(walkingOf(state).size, 0);
});

test("a figure covers speed times dt in every frame (a leg change every STRIDE tiles at the base pace, scaled with the speed), and a walk of any length ends within the cap", () => {
  for (const [from, to] of [["bighead", "richard"], ["dinesh", "jared"], ["erlich", "laflamme"], ["gilfoyle", "gwart"], ["richard", "russ"]]) {
    const { first, targets } = walkFrom(from, to);
    const walk = figureOf(first).walk!;
    const length = lengthOf(walk.points);
    assert.equal(walk.speed, Math.max(WALK_SPEED, length / WALK_LIMIT), `${from} to ${to}`);
    const { frames, seconds } = run(first, targets);
    const strides = [figureOf(first).stride, ...frames.map((frame) => figureOf(frame).stride)];
    for (let k = 1; k < frames.length; k++) if (figureOf(frames[k]).walk !== null) assert.ok(Math.abs(strides[k + 1] - strides[k] - (walk.speed * FRAME) / (STRIDE * (walk.speed / WALK_SPEED))) < 1e-9, `${from} to ${to}: frame ${k}`);
    assert.ok(seconds <= WALK_LIMIT + 2 * FRAME, `${from} to ${to} took ${seconds}`);
    assert.ok(seconds >= length / walk.speed - 2 * FRAME, `${from} to ${to} took ${seconds} for ${length}`);
    assert.deepEqual(figureOf(frames[frames.length - 1]).pos, at(to).place);
  }
});

test("a short walk takes proportionally less than a long one, and a long one takes the cap", () => {
  const time = (from: string, to: string) => run(walkFrom(from, to).first, only("p", at(to))).seconds;
  const short = time("bighead", "richard");
  const far = time("erlich", "laflamme");
  assert.ok(short < 3, `${short}`);
  assert.ok(far > WALK_LIMIT - 1 && far <= WALK_LIMIT + 2 * FRAME, `${far}`);
  const lengths = [walkFrom("bighead", "richard"), walkFrom("erlich", "laflamme")].map(({ first }) => lengthOf(figureOf(first).walk!.points));
  assert.ok(lengths[1] / WALK_SPEED > WALK_LIMIT, "the long walk would take longer than the cap at the base speed");
  assert.ok(Math.abs(short - lengths[0] / WALK_SPEED) < 0.1);
});

test("the figure walks the planned waypoints in order and never leaves the polyline", () => {
  const { first, targets } = walkFrom("erlich", "gilfoyle");
  const points = figureOf(first).walk!.points;
  const distanceToLine = (p: Waypoint) => Math.min(...points.slice(1).map((end, i) => {
    const start = points[i];
    const [dx, dy] = [end[0] - start[0], end[1] - start[1]];
    const k = Math.max(0, Math.min(1, ((p[0] - start[0]) * dx + (p[1] - start[1]) * dy) / (dx * dx + dy * dy)));
    return Math.hypot(p[0] - start[0] - k * dx, p[1] - start[1] - k * dy);
  }));
  const { frames } = run(first, targets);
  const passed: number[] = [];
  for (const frame of frames) {
    const { pos, walk } = figureOf(frame);
    assert.ok(distanceToLine(pos) < 1e-9);
    if (walk !== null) passed.push(walk.index);
  }
  assert.deepEqual(passed, [...passed].sort((a, b) => a - b));
  assert.equal(passed[passed.length - 1], points.length - 2);
});

const SEATS = [...Object.keys(everySeat).filter((id) => id !== "erlich"), "erlich"];

function random(seed: number) {
  let state = seed;
  return () => ((state = (state * 1664525 + 1013904223) >>> 0) / 2 ** 32);
}

test("random walks on the app's office in all four rotations keep every middle step on a free cell of the finder's own grid, and the first and last steps are the straight seat steps", () => {
  const next = random(7);
  for (const turns of [0, 1, 2, 3]) {
    const spun = turned(office, turns);
    const using = pathFinder(spun);
    const grid = gridOf(spun);
    const spin = (point: Waypoint): Waypoint => {
      let [x, y] = point;
      let height = office.h;
      for (let t = 0; t < turns; t++) {
        [x, y] = [height - y, x];
        height = turned(office, t + 1).h;
      }
      return [x, y];
    };
    const place = (id: string): Target => ({ place: spin(at(id).place), facing: (turns % 4) as 0 | 1 | 2 | 3, seated: true });
    for (let k = 0; k < 12; k++) {
      const from = SEATS[Math.floor(next() * SEATS.length)];
      const to = SEATS[Math.floor(next() * SEATS.length)];
      if (from === to) continue;
      const first = advance(settle(only("p", place(from))), 0, only("p", place(to)), using);
      const { frames, seconds } = run(first, only("p", place(to)), using);
      assert.ok(seconds <= WALK_LIMIT + 2 * FRAME, `${from} to ${to} turned ${turns}: ${seconds}`);
      const points = figureOf(first).walk!.points;
      for (const frame of [first, ...frames]) {
        const { pos, walk } = figureOf(frame);
        if (walk === null || walk.index < 1 || walk.index > points.length - 3) continue;
        const cell = Math.floor(pos[1] / 0.1) * grid.nx + Math.floor(pos[0] / 0.1);
        assert.equal(grid.free[cell], 1, `${from} to ${to} turned ${turns}: ${pos} is on a blocked cell`);
      }
      assert.deepEqual(points[0], place(from).place);
      assert.deepEqual(points[points.length - 1], place(to).place);
      assert.ok(using.approachesOf(place(from).place, (turns % 4) as 0 | 1 | 2 | 3).some((cell) => cell[0] === points[1][0] && cell[1] === points[1][1]));
      assert.ok(using.approachesOf(place(to).place, (turns % 4) as 0 | 1 | 2 | 3).some((cell) => cell[0] === points[points.length - 2][0] && cell[1] === points[points.length - 2][1]));
    }
  }
});

test("the figure faces its direction of travel on every segment and turns at the corners, and the last step into the seat is a side step that already has the seat's facing", () => {
  const route: Waypoint[] = [[10, 10], [10, 9], [14, 9], [14, 12], [11, 12], [11, 11]];
  const using = straight(route);
  const into = target(route[route.length - 1], 3);
  const first = advance(settle(only("p", target(route[0]))), 0, only("p", into), using.finder);
  const walk = figureOf(first).walk!;
  assert.deepEqual(walk.points, route);
  const { frames } = run(first, only("p", into), using.finder);
  const seen: number[] = [];
  for (const frame of [first, ...frames]) {
    const { facing, walk: now } = figureOf(frame);
    if (now === null) continue;
    assert.equal(facing, now.index === route.length - 2 ? 3 : facingOf(route[now.index], route[now.index + 1]), `segment ${now.index}`);
    if (seen[seen.length - 1] !== facing) seen.push(facing);
  }
  assert.deepEqual(seen, [2, 3, 0, 1, 3], "up, right, down, left, then the seat's facing for the last step");
  assert.equal(figureOf(frames[frames.length - 1]).facing, 3, "no turn at arrival");
});

test("the walk poses alternate by distance, one change per STRIDE tiles at the base pace and as often per second at any pace, starting with walk0", () => {
  const route: Waypoint[] = [[10, 10], [10, 9], [16, 9]];
  const using = straight(route);
  const first = advance(settle(only("p", target(route[0]))), 0, only("p", target(route[2])), using.finder);
  assert.equal(poseOf(figureOf(first)), "walk0");
  const { frames } = run(first, only("p", target(route[2])), using.finder);
  const changes: number[] = [];
  let last = poseOf(figureOf(first));
  for (const frame of frames) {
    const figure = figureOf(frame);
    if (figure.walk === null) break;
    const pose = poseOf(figure);
    if (pose !== last) {
      changes.push(Math.round(figure.stride * 1000) / 1000);
      assert.notEqual(pose, last);
      last = pose;
    }
    assert.equal(pose, Math.floor(figure.stride) % 2 === 0 ? "walk0" : "walk1");
  }
  changes.forEach((value, i) => assert.ok(Math.abs(value - (i + 1)) < (FRAME * figureOf(first).walk!.speed) / (STRIDE * (figureOf(first).walk!.speed / WALK_SPEED)) + 1e-9, `change ${i} at ${value} leg changes`));
  assert.ok(changes.length >= 8);
});

test("on arrival the figure sits at the seat's place facing the seat's way with no walk, so the scene draws the state's pose again", () => {
  const { first, targets } = walkFrom("dinesh", "gwart");
  const { state } = run(first, targets);
  const figure = figureOf(state);
  assert.equal(figure.walk, null);
  assert.deepEqual(figure.pos, at("gwart").place);
  assert.equal(figure.facing, 0);
  assert.equal(figure.stride, 0);
  assert.equal(walkingOf(state).size, 0);
});

test("a new target while walking re-plans from where the figure is: no jump, the same stride, a new walk", () => {
  const { first } = walkFrom("erlich", "laflamme");
  let state = first;
  for (let k = 0; k < 40; k++) state = advance(state, FRAME, only("p", at("laflamme")), finder);
  const before = figureOf(state);
  assert.ok(before.walk !== null && before.walk.index >= 1);
  const replanned = advance(state, 0, only("p", at("jared")), finder);
  const after = figureOf(replanned);
  assert.deepEqual(after.pos, before.pos);
  assert.equal(after.stride, before.stride);
  assert.deepEqual(after.walk!.points[0], before.pos);
  assert.deepEqual(after.walk!.points[after.walk!.points.length - 1], at("jared").place);
  const frame = advance(state, FRAME, only("p", at("jared")), finder);
  assert.ok(Math.hypot(figureOf(frame).pos[0] - before.pos[0], figureOf(frame).pos[1] - before.pos[1]) <= after.walk!.speed * FRAME + 1e-9);
  const { state: done } = run(replanned, only("p", at("jared")));
  assert.deepEqual(figureOf(done).pos, at("jared").place);
});

test("sending a walker back to the seat it just left walks back and sits down", () => {
  const { first } = walkFrom("dinesh", "gwart");
  let state = first;
  for (let k = 0; k < 20; k++) state = advance(state, FRAME, only("p", at("gwart")), finder);
  const { state: done } = run(advance(state, 0, only("p", at("dinesh")), finder), only("p", at("dinesh")));
  assert.deepEqual(figureOf(done).pos, at("dinesh").place);
  assert.equal(figureOf(done).walk, null);
});

test("a place nobody can reach is not walked to: the figure sits there at once, the result names the persona, and the finder is asked once", () => {
  let asked = 0;
  const counting: Finder = { approachesOf: (seat) => [[seat[0], seat[1] - 1]], pathOf: () => (asked++, null), lengthOf: () => 0 };
  let state = settle(only("p", target([10, 10])));
  state = advance(state, FRAME, only("p", target([14, 10])), counting);
  assert.deepEqual(state.unreachable, ["p"]);
  assert.deepEqual(figureOf(state).pos, [14, 10]);
  assert.equal(isWalking(state), false);
  for (let k = 0; k < 120; k++) state = advance(state, FRAME, only("p", target([14, 10])), counting);
  assert.equal(asked, 1);
  assert.deepEqual(state.unreachable, []);
});

test("a seat with no approach is treated as unreachable too", () => {
  const blind: Finder = { approachesOf: () => [], pathOf: () => null, lengthOf: () => 0 };
  const state = advance(settle(only("p", target([10, 10]))), 0, only("p", target([14, 10])), blind);
  assert.deepEqual(state.unreachable, ["p"]);
  assert.deepEqual(figureOf(state).pos, [14, 10]);
});

test("a persona who leaves the roster mid-walk disappears at once, and the others walk on", () => {
  const targets = new Map([["a", at("dinesh")], ["b", at("jared")]]);
  let state = settle(targets);
  const moved = new Map([["a", at("gwart")], ["b", at("russ")]]);
  state = advance(state, FRAME, moved, finder);
  assert.equal(walkingOf(state).size, 2);
  state = advance(state, FRAME, new Map([["b", at("russ")]]), finder);
  assert.deepEqual([...state.figures.keys()], ["b"]);
  assert.equal(walkingOf(state).size, 1);
});

test("settle puts everyone at their place with nothing walking", () => {
  const { first, targets } = walkFrom("dinesh", "gwart");
  assert.equal(isWalking(first), true);
  const state = settle(targets);
  assert.equal(isWalking(state), false);
  assert.deepEqual(figureOf(state).pos, at("gwart").place);
});

test("a long step through several corners in one frame lands where the sum of the distances says", () => {
  const route: Waypoint[] = [[10, 10], [10, 9], [14, 9], [14, 12]];
  const using = straight(route);
  const first = advance(settle(only("p", target(route[0]))), 0, only("p", target(route[3])), using.finder);
  const speed = figureOf(first).walk!.speed;
  const moved = advance(first, 2.5 / speed, only("p", target(route[3])), using.finder);
  const figure = figureOf(moved);
  assert.ok(Math.abs(figure.pos[0] - 11.5) < 1e-9 && Math.abs(figure.pos[1] - 9) < 1e-9, `${figure.pos}`);
  assert.equal(figure.facing, 3);
});

test("the two caps are what the brief says", () => {
  assert.equal(WALK_SPEED, 2.4);
  assert.equal(WALK_LIMIT, 10);
  assert.equal(MAX_FRAME, 0.1);
  assert.equal(HIDDEN_SNAP, 1);
});

const hostOf = (people: Persona[], id: string): Persona[] => people.map((person) => (person.id === id ? { ...person, role: "host" } : person.role === "host" ? { ...person, role: "pm" } : person));

const targetsOf = (view: FloorView): ReadonlyMap<string, Target> => new Map(view.desks.flatMap((desk) => (desk.at === null ? [] : [[desk.personaId, seatTarget(desk.at)] as const])));

test("a war room opens: the three walk from their desks to the Fishbowl chairs while their logical room is already the meeting room; it ends and they walk back", () => {
  const calm = floorOf(inputOf({ roster }));
  const opened = floorOf(inputOf({ roster, rooms: [room("r1")] }));
  const parties = opened.desks.filter((desk) => desk.atWarRoom);
  assert.equal(parties.length, 3);
  for (const desk of parties) assert.equal(desk.room, "fishbowl");

  let state = settle(targetsOf(calm));
  state = advance(state, 0, targetsOf(opened), finder);
  assert.equal(walkingOf(state).size, 3);
  for (const desk of parties) assert.equal(desk.room, "fishbowl", "the logical room never waits for the walk");
  const others = calm.desks.filter((desk) => !desk.atWarRoom && !parties.some((party) => party.personaId === desk.personaId));
  for (const desk of others) assert.equal(state.figures.get(desk.personaId)!.walk, null);

  const there = run(state, targetsOf(opened));
  assert.ok(there.seconds <= WALK_LIMIT + 2 * FRAME);
  for (const desk of parties) assert.deepEqual(there.state.figures.get(desk.personaId)!.pos, seatTarget(desk.at!).place);

  let back = advance(there.state, 0, targetsOf(calm), finder);
  assert.equal(walkingOf(back).size, 3);
  back = run(back, targetsOf(calm)).state;
  for (const desk of calm.desks) assert.deepEqual(back.figures.get(desk.personaId)!.pos, seatTarget(desk.at!).place, desk.personaId);
});

test("making another persona host walks the demoted host to a free desk", () => {
  const celeste: Persona = { id: "celeste", name: "Celeste", role: "pm", custom: true };
  const before = floorOf(inputOf({ roster: [...roster, celeste] }));
  const after = floorOf(inputOf({ roster: hostOf([...roster, celeste], "celeste") }));
  const erlich = after.desks.find((desk) => desk.personaId === "erlich")!;
  assert.deepEqual(erlich.at, spareSeats[0].at);
  let state = advance(settle(targetsOf(before)), 0, targetsOf(after), finder);
  assert.ok(figureOf(state, "erlich").walk !== null);
  assert.ok(figureOf(state, "celeste").walk !== null);
  state = run(state, targetsOf(after)).state;
  assert.deepEqual(figureOf(state, "erlich").pos, seatTarget(spareSeats[0].at).place);
  assert.deepEqual(figureOf(state, "celeste").pos, seatTarget(hostSeat.at).place);
});

const grid = gridOf(office);
const freeCell = (point: Waypoint): boolean => grid.free[Math.floor(point[1] / 0.1) * grid.nx + Math.floor(point[0] / 0.1)] === 1;
const EVERY_SEAT: [string, [number, number]][] = [
  ...Object.entries(everySeat).filter(([id]) => id !== "erlich").map(([id, seat]): [string, [number, number]] => [id, seat.at]),
  ["host seat", hostSeat.at],
  ["spare desk", spareSeats[0].at],
  ["party A", showPack.warRoomSeats.partyA.at],
  ["war room host", showPack.warRoomSeats.host.at],
  ["party B", showPack.warRoomSeats.partyB.at],
];
const lengthBetween = (using: Finder, from: [number, number], to: [number, number]): number => figureOf(advance(settle(only("p", seatTarget(from))), 0, only("p", seatTarget(to)), using)).walk!.length;
const firstCandidateOnly: Finder = { ...finder, approachesOf: (seat, facing) => finder.approachesOf(seat, facing).slice(0, 1) };

test("there are 19 seats on the app's office", () => {
  assert.equal(EVERY_SEAT.length, 19);
});

test("re-planning at every frame of a seat step, and every few frames elsewhere, for all 19 seats: nothing is marked unreachable, nothing jumps more than speed times dt, and the first new segment ends on a free cell", () => {
  let replans = 0;
  EVERY_SEAT.forEach(([, from], i) => {
    const to = EVERY_SEAT[(i + 5) % EVERY_SEAT.length][1];
    const again = EVERY_SEAT[(i + 11) % EVERY_SEAT.length][1];
    let state = advance(settle(only("p", seatTarget(from))), 0, only("p", seatTarget(to)), finder);
    for (let k = 0; isWalking(state) && k < 900; k++) {
      const walk = figureOf(state).walk!;
      const onSeatStep = walk.index === 0 || walk.index >= walk.points.length - 2;
      if (onSeatStep || k % 17 === 0) {
        const planned = advance(state, 0, only("p", seatTarget(again)), finder);
        replans++;
        assert.deepEqual(planned.unreachable, [], `seat ${i} frame ${k}: unreachable at ${figureOf(state).pos}`);
        const route = figureOf(planned).walk!;
        route.points.slice(0, -1).forEach((point, leg) => {
          const seatStep = (leg === 0 && onSeatStep && !freeCell(point)) || (leg === route.points.length - 2 && route.into);
          if (!seatStep && !clear(grid, point, route.points[leg + 1])) assert.fail(`seat ${i} frame ${k}: leg ${leg} of the new route crosses a blocked cell`);
        });
        const next = route.points[1];
        assert.ok(freeCell(next) || next === route.points[route.points.length - 1] || (next[0] === seatTarget(again).place[0] && next[1] === seatTarget(again).place[1]), `seat ${i} frame ${k}: the new route heads for ${next}, which is not a free cell`);
        const after = advance(planned, FRAME, only("p", seatTarget(again)), finder);
        const here = figureOf(planned).pos;
        const moved = figureOf(after).pos;
        assert.ok(Math.hypot(moved[0] - here[0], moved[1] - here[1]) <= route.speed * FRAME + 1e-9, `seat ${i} frame ${k}: jumped ${Math.hypot(moved[0] - here[0], moved[1] - here[1])}`);
        assert.deepEqual(figureOf(planned).pos, figureOf(state).pos, "planning moves nobody");
      }
      state = advance(state, FRAME, only("p", seatTarget(to)), finder);
    }
  });
  assert.ok(replans > 400, `${replans} re-plans tried`);
});

test("trying both sides of a seat never gives a longer trip than the nearest cell alone, and shortens most trips between desks of the bullpen", () => {
  let shorter = 0;
  let pairs = 0;
  for (const [, a] of EVERY_SEAT)
    for (const [, b] of EVERY_SEAT) {
      if (a === b) continue;
      pairs++;
      const both = lengthBetween(finder, a, b);
      const one = lengthBetween(firstCandidateOnly, a, b);
      assert.ok(both <= one + 1e-9, `${a} to ${b}: ${both} against ${one}`);
      if (both < one - 0.01) shorter++;
    }
  assert.equal(pairs, 342);
  assert.ok(shorter > 200, `${shorter} trips are shorter`);
});

test("the pairs the review measured: neighbouring bullpen desks go no longer round the whole bullpen, and with the west walk open even the nearest cell alone is a short walk", () => {
  const at = (id: string): [number, number] => EVERY_SEAT.find(([name]) => name === id)![1];
  const gain = (a: string, b: string) => lengthBetween(firstCandidateOnly, at(a), at(b)) - lengthBetween(finder, at(a), at(b));
  assert.ok(lengthBetween(finder, at("dinesh"), at("jared")) < 4, "dinesh to jared is 3 tiles of aisle and two steps");
  assert.ok(lengthBetween(firstCandidateOnly, at("dinesh"), at("jared")) < 8, "the nearest cell alone no longer goes round the bench");
  assert.ok(gain("dinesh", "jared") > 3);
  assert.ok(gain("dinesh", "jianyang") > 2);
  assert.ok(gain("bighead", "jared") >= 0);
  assert.ok(gain("jared", "party B") > 2);
});

test("a route is chosen the same way every time", () => {
  const a = advance(settle(only("p", at("dinesh"))), 0, only("p", at("jianyang")), finder);
  const b = advance(settle(only("p", at("dinesh"))), 0, only("p", at("jianyang")), pathFinder(officeOf(showPack)));
  assert.deepEqual(figureOf(a).walk!.points, figureOf(b).walk!.points);
});

test("a target that is not a seat is walked to straight from the last waypoint, with no seat step, and faces its own way on arrival", () => {
  const spot: Target = { place: [20, 6], facing: 2, seated: false };
  const first = advance(settle(only("p", at("richard"))), 0, only("p", spot), finder);
  const points = figureOf(first).walk!.points;
  assert.deepEqual(points[points.length - 1], [20, 6]);
  const { state } = run(first, only("p", spot));
  assert.deepEqual(figureOf(state).pos, [20, 6]);
  assert.equal(figureOf(state).facing, 2);
  const back = advance(state, 0, only("p", at("richard")), finder);
  assert.deepEqual(figureOf(back).walk!.points[0], [20, 6]);
  assert.deepEqual(figureOf(run(back, only("p", at("richard"))).state).pos, at("richard").place);
});

test("the tag's lift blends with progress: a walk starts at zero, ends at one and rises through the route", () => {
  const { first, targets } = walkFrom("bighead", "richard");
  const progress: number[] = [walkingOf(first).get("p")!.progress];
  let state = first;
  while (isWalking(state)) {
    state = advance(state, FRAME, targets, finder);
    const now = walkingOf(state).get("p");
    if (now) progress.push(now.progress);
  }
  assert.equal(progress[0], 0);
  assert.ok(progress[progress.length - 1] > 0.95);
  progress.forEach((value, i) => i > 0 && assert.ok(value >= progress[i - 1] - 1e-9));
  assert.deepEqual(walkingOf(first).get("p")!.from, at("bighead").place);
});
