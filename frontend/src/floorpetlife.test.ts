import assert from "node:assert/strict";
import { test } from "node:test";

import { seeded } from "./flooridle.ts";
import { entranceOf } from "./floorcast.ts";
import { officeOf } from "./flooroffice.ts";
import { pathFinder } from "./floorpath.ts";
import { arrive, begin, deadlineOf, deskPlace, frameOf, groundOf, NAPPING, pat, PETTED_SECONDS, ROAMING, sleepPlace, SLEEP_MAX, SLEEP_MIN, stepPet, VISIT_MAX, VISIT_MIN, wordsOf, type Ground, type PetDesk, type PetState } from "./floorpetlife.ts";
import { advance, emptyWalk, isWalking, walkingOf, type Target } from "./floorwalker.ts";
import { CELL, walkOf } from "./floorwalk.ts";
import { deskSpots, showPack } from "./pack.ts";
import { roomAt } from "./floorscene.ts";

const office = officeOf(showPack);
const finder = pathFinder(office);
const walk = walkOf(office);
const ground = groundOf(showPack, walk, finder);
const seats = deskSpots(showPack);
const desk = (index: number, since: number | null, id = `p${index}`): PetDesk => ({ id, name: id.toUpperCase(), at: seats[index], since });

const freeAt = (point: readonly [number, number]): boolean => walk.grid.free[Math.floor(point[1] / CELL) * walk.grid.nx + Math.floor(point[0] / CELL)] === 1;

test("the pet has free spots in the aisles, the lounge, the kitchen and by the entrance, none inside a wall or on a prop", () => {
  const rooms = new Set(ground.spots.map((spot) => spot.id.split(":")[0]));
  for (const room of [...ROAMING, "entrance"]) assert.ok(rooms.has(room), room);
  for (const spot of ground.spots) {
    assert.ok(freeAt(spot.at), spot.id);
    for (const box of [...office.walls, ...office.props]) assert.ok(!(spot.at[0] > box.x0 && spot.at[0] < box.x1 && spot.at[1] > box.y0 && spot.at[1] < box.y1), `${spot.id} inside a box`);
  }
  assert.equal(roomAt(showPack, ground.nap!.at[0], ground.nap!.at[1]), NAPPING);
});

test("every desk of the office has a floor cell beside it that a pet can reach from the door", () => {
  const door = entranceOf(showPack).place;
  for (const seat of seats) {
    const stand = ground.stand(seat);
    assert.notEqual(stand, null, seat.join());
    assert.notEqual(finder.pathOf(door, stand!), null, seat.join());
  }
});

test("a pet lies on the desk end, clear of the monitor and every prop slot", () => {
  const [tx, ty] = seats[0];
  const place = deskPlace(desk(0, 1), ground)!;
  assert.equal(place.z, 6);
  assert.deepEqual(place.at, [tx + 1.75, ty + 0.5]);
  const monitorEnd = tx + 1.5;
  assert.ok(place.at[0] - 2 / 8 >= monitorEnd - 1e-9);
  assert.ok(place.at[0] + 2 / 8 <= tx + 2 + 1e-9);
});

test("the pet sleeps at the desk whose person has worked longest, ties by desk id, unknown times last", () => {
  const sleeper = (desks: PetDesk[]) => sleepPlace(desks, ground, null)!.id;
  assert.equal(sleeper([desk(0, 500), desk(1, 100), desk(2, 300)]), "desk:p1");
  assert.equal(sleeper([desk(2, 100, "b"), desk(1, 100, "a")]), "desk:a");
  assert.equal(sleeper([desk(0, null), desk(1, 900)]), "desk:p1");
  assert.equal(sleeper([desk(1, null, "z"), desk(0, null, "y")]), "desk:y");
  assert.equal(sleeper([]), "nap");
});

test("a person who starts working later does not take the pet from a desk it already sleeps at", () => {
  const first = sleepPlace([desk(0, 500)], ground, null)!;
  const kept = sleepPlace([desk(0, 500), desk(1, 100)], ground, first)!;
  assert.equal(kept.id, "desk:p0");
  const moved = sleepPlace([desk(1, 100)], ground, first)!;
  assert.equal(moved.id, "desk:p1");
});

test("a sleeping pet walks to the new answer when its desk stops working and when somebody starts after it napped", () => {
  const rng = seeded(1);
  const asleep = begin([desk(0, 10)], ground, 0, rng)!;
  assert.equal(asleep.phase, "rest");
  assert.equal(wordsOf(asleep), "asleep at ⁨P0⁩'s desk");
  const stays = stepPet(asleep, 5, [desk(0, 10), desk(1, 1)], ground, rng);
  assert.equal(stays, asleep);
  const goes = stepPet(asleep, 5, [desk(1, 1)], ground, rng);
  assert.equal(goes.phase, "go");
  assert.equal(goes.phase === "go" && goes.place.id, "desk:p1");
  const napping = begin([], ground, 0, rng)!;
  assert.equal(napping.phase === "rest" && napping.place.id, "nap");
  const wakes = stepPet(napping, 5, [desk(2, 3)], ground, rng);
  assert.equal(wakes.phase === "go" && wakes.place.id, "desk:p2");
  assert.equal(stepPet(napping, 5, [], ground, rng), napping);
});

test("a rested pet visits one or two free spots, sits 20 to 90 seconds, then goes back to sleep", () => {
  const rng = seeded(7);
  const desks = [desk(0, 10)];
  let state: PetState = begin(desks, ground, 0, rng)!;
  let now = 0;
  const visited: string[] = [];
  let slept = 0;
  for (let step = 0; step < 6; step++) {
    const until = deadlineOf(state)!;
    if (step === 0) assert.ok(until >= SLEEP_MIN && until <= SLEEP_MAX);
    now = until;
    state = stepPet(state, now, desks, ground, rng);
    assert.equal(state.phase, "go");
    if (state.phase !== "go") return;
    if (state.sleeping) {
      slept++;
      assert.equal(state.place.id, "desk:p0");
    } else {
      visited.push(state.place.id);
      assert.ok(ground.spots.some((spot) => spot.id === state.place.id));
    }
    state = arrive(state, now, rng);
    const stay = deadlineOf(state)! - now;
    if (state.phase === "rest" && !state.sleeping) assert.ok(stay >= VISIT_MIN && stay <= VISIT_MAX);
    if (state.phase === "rest" && state.sleeping) assert.ok(stay >= SLEEP_MIN && stay <= SLEEP_MAX);
  }
  assert.ok(slept >= 1);
  assert.ok(visited.length >= 2);
});

test("the same seed gives the same life", () => {
  const trace = (seed: number) => {
    const rng = seeded(seed);
    const desks = [desk(3, 5)];
    let state: PetState = begin(desks, ground, 0, rng)!;
    const out: string[] = [];
    for (let i = 0; i < 12; i++) {
      state = stepPet(state, deadlineOf(state) ?? 0, desks, ground, rng);
      out.push(wordsOf(state));
      state = arrive(state, deadlineOf(state) ?? 0, rng);
    }
    return out;
  };
  assert.deepEqual(trace(4), trace(4));
  assert.notDeepEqual(trace(4), trace(5));
});

test("petting stops the pet for two seconds and then it goes on where it was", () => {
  const rng = seeded(3);
  const desks = [desk(0, 10)];
  const asleep = begin(desks, ground, 0, rng)!;
  const petted = pat(asleep, 100);
  assert.equal(petted.phase, "pet");
  assert.equal(deadlineOf(petted), 100 + PETTED_SECONDS);
  assert.equal(wordsOf(petted), "purring");
  assert.equal(frameOf(petted, undefined, [0, 0]).petted, true);
  assert.equal(frameOf(petted, undefined, [0, 0]).pose, "petted");
  assert.equal(pat(petted, 101), petted);
  assert.equal(stepPet(petted, 101.5, desks, ground, rng), petted);
  assert.equal(stepPet(petted, 102, desks, ground, rng), asleep);
  const going = pat({ phase: "go", place: ground.spots[0], sleeping: false, visits: 0 }, 5);
  assert.equal(stepPet(going, 8, desks, ground, rng).phase, "go");
});

test("walking to any spot or desk end never leaves the free cells and always arrives", () => {
  const door = entranceOf(showPack).place;
  const goals = [...ground.spots.filter((_, i) => i % 7 === 0).map((spot) => spot.stand), ...seats.map((seat) => ground.stand(seat)!)];
  for (const goal of goals) {
    const target: Target = { place: goal, facing: 0, seated: false };
    let state = advance(emptyWalk, 0, new Map([["pet", { place: door, facing: 0, seated: false } as Target]]), finder);
    state = advance(state, 0, new Map([["pet", target]]), finder);
    let seconds = 0;
    while (isWalking(state) && seconds < 20) {
      state = advance(state, 1 / 30, new Map([["pet", target]]), finder);
      seconds += 1 / 30;
      const pos = walkingOf(state).get("pet")?.pos;
      if (pos !== undefined) assert.ok(freeAt(pos), `${pos.join()} on the way to ${goal.join()}`);
    }
    assert.equal(isWalking(state), false, `${goal.join()} never reached`);
  }
});
