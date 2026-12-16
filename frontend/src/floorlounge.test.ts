import assert from "node:assert/strict";
import { test } from "node:test";

import { floorOf } from "./floormodel.ts";
import { HUNG, officeOf } from "./flooroffice.ts";
import { spotTarget } from "./flooridle.ts";
import { facingOf, pathFinder, type Waypoint } from "./floorpath.ts";
import { depthOrder, fitCamera, headingFoot, layoutOf, planOf, SEATED_BEHIND, sceneOf, withWalkers, type SceneObject } from "./floorscene.ts";
import { advance, isWalking, seatTarget, settle, walkingOf, type Target, type Walking } from "./floorwalker.ts";
import { showPack, type LeisureSpot } from "./pack.ts";
import { inputOf } from "./testing/floorkit.ts";
import type { Box } from "./floorwalk.ts";

const SEATS = new Set(["womb", "ottoman", "diamond", "stoolW"]);
const EPS = 1e-6;
const office = officeOf(showPack);
const finder = pathFinder(office);
const plan = planOf(showPack);
const roster = Object.keys(showPack.looks).map((id) => ({ id, name: id, role: id === "erlich" ? "host" : "builder" }));
const view = floorOf(inputOf({ roster }));
const sitters = showPack.leisure.filter((spot) => spot.activity === "sit");

const strictlyIn = (box: Box, [x, y]: Waypoint): boolean => x > box.x0 + EPS && x < box.x1 - EPS && y > box.y0 + EPS && y < box.y1 - EPS;

const sampled = (path: readonly Waypoint[]): Waypoint[] =>
  path.slice(1).flatMap((to, i) => {
    const from = path[i];
    const steps = Math.max(1, Math.ceil(Math.hypot(to[0] - from[0], to[1] - from[1]) / 0.05));
    return Array.from({ length: steps + 1 }, (_, k): Waypoint => [from[0] + ((to[0] - from[0]) * k) / steps, from[1] + ((to[1] - from[1]) * k) / steps]);
  });

const restingAt = (spot: LeisureSpot): Walking => ({ pos: spot.at, facing: spot.facing, pose: "still", from: spot.at, progress: 1 });

const sceneWith = (spot: LeisureSpot) => withWalkers(sceneOf(showPack, view), new Map([["richard", restingAt(spot)]]));

test("every standing piece of the scene, tables and seats included, is a blocker of the office with the same footprint", () => {
  const standing = sceneOf(showPack, view).objects.filter((object) => (object.kind === "model" || object.kind === "table") && object.low < HUNG);
  assert.ok(standing.length > 40, `${standing.length} pieces`);
  for (const piece of standing) {
    const name = piece.kind === "model" ? piece.model : "table";
    const blocker = office.props.find((prop) => prop.name === name && Math.abs(prop.x0 - piece.foot.x0) < EPS && Math.abs(prop.y0 - piece.foot.y0) < EPS && Math.abs(prop.x1 - piece.foot.x1) < EPS && Math.abs(prop.y1 - piece.foot.y1) < EPS);
    assert.ok(blocker, `${name} at ${piece.x},${piece.y} is not a blocker`);
  }
});

test("a leisure spot stands inside a prop only when it is a seat: the seats are a sofa, an ottoman and the bar stools, everything else is open floor", () => {
  for (const spot of showPack.leisure) {
    const under = office.props.filter((prop) => strictlyIn(prop, spot.at));
    if (spot.activity === "sit") assert.ok(under.some((prop) => SEATS.has(prop.name)), `${spot.id} sits on nothing`);
    else if (spot.activity === "nap") assert.ok(under.every((prop) => prop.name === "pod"), `${spot.id} is inside ${under.map((prop) => prop.name).join()}`);
    else assert.deepEqual(under.map((prop) => prop.name), [], `${spot.id} stands inside a prop`);
  }
});

test("no approach cell of any desk, war room seat or leisure spot is inside a prop", () => {
  const targets = [...showPack.leisure.map(spotTarget), ...showPack.desks.map((desk) => seatTarget(desk.at)), ...Object.values(showPack.warRoomSeats).map((seat) => seatTarget(seat.at))];
  for (const target of targets)
    for (const cell of finder.approachesOf(target.place, target.facing))
      assert.deepEqual(office.props.filter((prop) => strictlyIn(prop, cell)).map((prop) => prop.name), [], `approach ${cell.join(",")} of ${target.place.join(",")}`);
});

test("no walk between any two desks or leisure spots crosses a prop", () => {
  const targets = [...showPack.leisure.map((spot) => [spot.id, spotTarget(spot)] as const), ...showPack.desks.map((desk) => [desk.id, seatTarget(desk.at)] as const)];
  let walks = 0;
  for (const [fromName, from] of targets)
    for (const [toName, to] of targets) {
      if (fromName === toName) continue;
      const a = finder.approachOf(from.place, from.facing);
      const b = finder.approachOf(to.place, to.facing);
      assert.ok(a && b, `${fromName} to ${toName}: no approach`);
      const path = finder.pathOf(a, b);
      assert.ok(path, `${fromName} to ${toName}: no path`);
      walks++;
      for (const point of sampled(path)) {
        const prop = office.props.find((candidate) => strictlyIn(candidate, point));
        assert.equal(prop, undefined, `${fromName} to ${toName} walks through ${prop?.name} at ${point.map((n) => n.toFixed(2)).join(",")}`);
      }
    }
  assert.ok(walks > 900, `${walks} walks`);
});

test("a sitter is stood the way a desk figure is stood: the seat's centre is SEATED_BEHIND behind the figure, and the straight step into the seat goes along the figure's facing", () => {
  assert.equal(sitters.length, 6);
  for (const spot of sitters) {
    const seat = sceneOf(showPack, view).objects.find((object) => object.kind === "model" && SEATS.has(object.model) && Math.abs(object.x - spot.at[0]) < EPS && Math.abs(object.y - (spot.at[1] - SEATED_BEHIND)) < EPS);
    assert.ok(seat, `${spot.id}: no seat at ${spot.at[0]},${(spot.at[1] - SEATED_BEHIND).toFixed(2)}`);
    const target = spotTarget(spot);
    const behind = finder.approachesOf(target.place, target.facing).map((cell) => facingOf(cell, target.place));
    assert.ok(behind.includes(spot.facing), `${spot.id}: the straight step into the seat does not go along its facing`);
  }
});

test("at every quarter turn a sitter is drawn after every piece whose footprint holds their place, so no seat or table hides the person on it", () => {
  for (const spot of sitters) {
    const scene = sceneWith(spot);
    const figure = scene.objects.find((object) => object.kind === "figure" && object.personaId === "richard")!;
    const under = scene.objects.filter((object) => object.kind !== "figure" && object.kind !== "wall" && strictlyIn(object.foot, spot.at));
    assert.ok(under.length > 0, `${spot.id}: nothing under the sitter`);
    for (let turn = 0; turn < 4; turn++) {
      const { order, cycles } = depthOrder(layoutOf(plan, 1000, 700, fitCamera(plan, turn)), scene.objects);
      assert.equal(cycles, 0, `${spot.id} turn ${turn}: a cycle`);
      const at = (object: SceneObject) => order.indexOf(object);
      for (const piece of under) assert.ok(at(figure) > at(piece), `${spot.id} turn ${turn}: the sitter is drawn behind the ${piece.kind === "model" ? piece.model : piece.kind}`);
    }
  }
});

const FRAME = 0.05;
const NEAR = 1.5;
const base = sceneOf(showPack, view);

function seatSteps(deskId: string, spot: LeisureSpot, entering: boolean): { walker: Walking; near: boolean }[] {
  const desk = seatTarget(showPack.desks.find((candidate) => candidate.id === deskId)!.at);
  const there = spotTarget(spot);
  const [from, to] = entering ? [desk, there] : [there, desk];
  let state = advance(settle(new Map([["richard", from]])), 0, new Map([["richard", to]]), finder);
  const seen: { walker: Walking; near: boolean }[] = [];
  for (let frame = 0; frame < 2000 && isWalking(state); frame++) {
    state = advance(state, FRAME, new Map([["richard", to]]), finder);
    const walker = walkingOf(state).get("richard");
    if (walker === undefined) continue;
    const away = Math.hypot(walker.pos[0] - spot.at[0], walker.pos[1] - spot.at[1]);
    assert.ok(away > 0.6 || walker.seat !== undefined, `${deskId} ${spot.id}: ${away.toFixed(2)} tiles from the seat and not on its step`);
    seen.push({ walker, near: walker.seat !== undefined && away <= NEAR + 0.5 });
  }
  assert.equal(isWalking(state), false, `${deskId} ${spot.id}: never arrived`);
  return seen;
}

test("a person stepping into or out of a seat is drawn in front of that seat at every point of the last or first 1.5 tiles, at every quarter turn, so nobody sinks into a chair", () => {
  let checked = 0;
  for (const spot of sitters)
    for (const deskId of ["stealth-garage-1-1", "stealth-garage-2-4", "stealth-garage-3-3"])
      for (const entering of [true, false])
        for (const { walker, near } of seatSteps(deskId, spot, entering)) {
          if (!near) continue;
          const scene = withWalkers(base, new Map([["richard", walker]]));
          const figure = scene.objects.find((object) => object.kind === "figure" && object.personaId === "richard")!;
          const seat = scene.objects.find((object) => object.kind === "model" && SEATS.has(object.model) && strictlyIn(object.foot, spot.at))!;
          for (let turn = 0; turn < 4; turn++) {
            const { order } = depthOrder(layoutOf(plan, 1000, 700, fitCamera(plan, turn)), scene.objects);
            assert.ok(order.indexOf(figure) > order.indexOf(seat), `${spot.id} ${entering ? "into" : "out of"} from ${deskId} at ${walker.pos.map((n) => n.toFixed(2)).join(",")}, turn ${turn}: the person is behind the seat`);
            checked++;
          }
        }
  assert.ok(checked > 1000, `${checked} frames checked`);
});

function walkFrames(from: Target, to: Target): Walking[] {
  let state = advance(settle(new Map([["richard", from]])), 0, new Map([["richard", to]]), finder);
  const seen: Walking[] = [];
  for (let frame = 0; frame < 3000 && isWalking(state); frame++) {
    state = advance(state, FRAME, new Map([["richard", to]]), finder);
    const walker = walkingOf(state).get("richard");
    if (walker !== undefined) seen.push(walker);
  }
  return seen;
}

test("only the steps of the leisure sit spots are flagged: walks to and from desks, war room chairs and nap pods keep the figure's own place and footprint in the depth sort", () => {
  const hub = spotTarget(showPack.leisure.find((spot) => spot.activity === "stand")!);
  const others: Target[] = [
    ...showPack.desks.map((desk) => seatTarget(desk.at)),
    ...Object.values(showPack.warRoomSeats).map((seat) => seatTarget(seat.at)),
    ...showPack.leisure.filter((spot) => spot.activity === "nap").map(spotTarget),
  ];
  let frames = 0;
  for (const target of others)
    for (const [from, to] of [[hub, target], [target, hub]] as const)
      for (const walker of walkFrames(from, to)) {
        frames++;
        assert.equal(walker.seat, undefined, `a step to ${target.place.join(",")} is flagged at ${walker.pos.join(",")}`);
        const figure = withWalkers(base, new Map([["richard", walker]])).objects.find((object) => object.kind === "figure" && object.personaId === "richard")!;
        assert.deepEqual(figure.foot, headingFoot(walker.pos[0], walker.pos[1], walker.heading!));
        assert.deepEqual([figure.kx, figure.ky], [walker.pos[0], walker.pos[1] - SEATED_BEHIND]);
      }
  assert.ok(frames > 5000, `${frames} frames`);
  const flagged = sitters.flatMap((spot) => [...walkFrames(hub, spotTarget(spot)), ...walkFrames(spotTarget(spot), hub)]).filter((walker) => walker.seat !== undefined);
  assert.ok(flagged.length > 60, `${flagged.length} flagged frames on the sit steps`);
});

test("sent somewhere else in the middle of a seat step, once or twice, a figure is still drawn in front of the seat it is on, and the seat is the seat and not the point of a re-plan", () => {
  const desk = seatTarget(showPack.desks.find((candidate) => candidate.id === "stealth-garage-2-4")!.at);
  const other = seatTarget(showPack.desks.find((candidate) => candidate.id === "stealth-garage-1-1")!.at);
  const third = seatTarget(showPack.desks.find((candidate) => candidate.id === "stealth-garage-3-1")!.at);
  let checked = 0;
  for (const spot of sitters)
    for (const cut of [0.1, 0.25, 0.4])
      for (const into of [true, false])
        for (const times of [1, 2]) {
          const there = spotTarget(spot);
          const targets = into ? [there, other, third] : [desk, other, third];
          let state = advance(settle(new Map([["richard", into ? desk : there]])), 0, new Map([["richard", targets[0]]]), finder);
          let replans = 0;
          let target = targets[0];
          for (let frame = 0; frame < 3000 && isWalking(state); frame++) {
            const before = walkingOf(state).get("richard");
            if (replans < times && before?.seat !== undefined) {
              const away = Math.hypot(before.pos[0] - spot.at[0], before.pos[1] - spot.at[1]);
              if (replans === 0 ? (into ? away < 0.8 - cut : away > cut) : away > cut + 0.1) {
                replans++;
                target = targets[replans];
              }
            }
            state = advance(state, FRAME, new Map([["richard", target]]), finder);
            const walker = walkingOf(state).get("richard");
            if (replans === 0 || walker === undefined) continue;
            const away = Math.hypot(walker.pos[0] - spot.at[0], walker.pos[1] - spot.at[1]);
            if (walker.seat === undefined) {
              assert.ok(away > 0.8, `${spot.id} cut ${cut}: ${away.toFixed(2)} tiles from the seat after a re-plan and not on its step`);
              continue;
            }
            assert.deepEqual(walker.seat, spot.at, `${spot.id}: the seat of the step is the spot`);
            const scene = withWalkers(base, new Map([["richard", walker]]));
            const figure = scene.objects.find((object) => object.kind === "figure" && object.personaId === "richard")!;
            const seat = scene.objects.find((object) => object.kind === "model" && SEATS.has(object.model) && strictlyIn(object.foot, spot.at))!;
            for (let turn = 0; turn < 4; turn++) {
              const { order } = depthOrder(layoutOf(plan, 1000, 700, fitCamera(plan, turn)), scene.objects);
              assert.ok(order.indexOf(figure) > order.indexOf(seat), `${spot.id} cut ${cut} at ${walker.pos.join(",")} turn ${turn}`);
              checked++;
            }
          }
          assert.equal(replans, times, `${spot.id} cut ${cut} ${into ? "into" : "out"}: the figure was re-planned ${replans} times`);
        }
  assert.ok(checked > 300, `${checked} frames checked after a re-plan`);
});
