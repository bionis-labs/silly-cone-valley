import assert from "node:assert/strict";
import { test } from "node:test";

import { arrive, awayOf, breakText, calm, capLone, circleOf, deadlineOf, dispatch, goingText, IDLE_MAX, IDLE_MIN, isFriday, LONE_WAIT, playing, poseAt, release, restsOf, seeded, sendBack, spotTarget, STAY_MAX, STAY_MIN, stayUntil, stepLife, wanderers, type Away, type Life, type Person, type Rng } from "./flooridle.ts";
import { officeOf } from "./flooroffice.ts";
import { pathFinder } from "./floorpath.ts";
import { advance, seatTarget, settle, type Target } from "./floorwalker.ts";
import { rectOf, type Foot } from "./floorscene.ts";
import { showPack } from "./pack.ts";

const spots = showPack.leisure;
const idle = (...ids: string[]): Person[] => ids.map((id) => ({ id, idle: true }));
const script = (values: number[]): Rng => {
  let at = 0;
  return () => values[Math.min(at++, values.length - 1)];
};

test("the generator is a function of its seed: same seed, same numbers; another seed, other numbers; always in [0, 1)", () => {
  const a = seeded(7);
  const b = seeded(7);
  const run = Array.from({ length: 50 }, () => a());
  assert.deepEqual(run, Array.from({ length: 50 }, () => b()));
  assert.notDeepEqual(run, Array.from({ length: 50 }, ((c) => () => c())(seeded(8))));
  assert.ok(run.every((value) => value >= 0 && value < 1));
  assert.ok(new Set(run).size > 45);
});

test("a person seen idle waits a random wait, the generator deciding where in that range", () => {
  for (const [draw, wait] of [[0, IDLE_MIN], [0.5, (IDLE_MIN + IDLE_MAX) / 2], [0.999999, IDLE_MAX]] as const) {
    const life = stepLife(calm, 100, idle("dinesh"), spots, script([draw]));
    assert.ok(Math.abs(deadlineOf(life)! - (100 + wait)) < 1e-3, `draw ${draw}`);
    assert.deepEqual(awayOf(life, spots).size, 0, "waiting is not leaving");
  }
});

test("they go at the moment the wait ends, not before, to the spot the generator picks, and stay as long as it says", () => {
  const rng = script([0.5, 0.5, 0.5]);
  const waiting = stepLife(calm, 0, idle("dinesh"), spots, rng);
  assert.equal(stepLife(waiting, (IDLE_MIN + IDLE_MAX) / 2 - 0.01, idle("dinesh"), spots, rng), waiting, "one tick early, nothing changes");
  const going = stepLife(waiting, (IDLE_MIN + IDLE_MAX) / 2, idle("dinesh"), spots, rng);
  const trip = awayOf(going, spots).get("dinesh")!;
  assert.equal(trip.spot.id, spots[Math.floor(0.5 * spots.length)].id, "index floor(0.5 * the number of spots)");
  assert.equal(trip.there, false);
  assert.equal(deadlineOf(going), null, "no timer while walking there: the walk is the clock");
  const there = arrive(going, new Set(["dinesh"]), 162);
  assert.equal(awayOf(there, spots).get("dinesh")!.there, true);
  assert.equal(deadlineOf(there), 162 + STAY_MIN + 0.5 * (STAY_MAX - STAY_MIN));
  assert.equal(stepLife(there, 162 + 74.9, idle("dinesh"), spots, rng), there);
  const back = stepLife(there, 162 + 75, idle("dinesh"), spots, rng);
  assert.equal(awayOf(back, spots).size, 0, "the spot is given up");
  assert.ok(Math.abs(deadlineOf(back)! - (162 + 75 + (IDLE_MIN + IDLE_MAX) / 2)) < 1e-6, "and a fresh wait starts, so they may do it again");
});

test("arrive only seats those who got there", () => {
  const going = stepLife(stepLife(calm, 0, idle("a", "b"), spots, script([0])), IDLE_MIN, idle("a", "b"), spots, script([0]));
  assert.equal(awayOf(arrive(going, new Set(), 21), spots).get("a")!.there, false);
  const some = arrive(going, new Set(["b"]), 21);
  assert.deepEqual([...awayOf(some, spots)].map(([id, trip]) => [id, trip.there]), [["a", false], ["b", true]]);
  assert.equal(arrive(some, new Set(["b"]), 99), some, "already there, same life");
  assert.equal(arrive(going, new Set(["zed"]), 21), going, "nobody who is going arrived, the same life and no copy");
});

test("two people never take the same spot, even when they leave in the same instant, and nobody beyond the spots goes", () => {
  const everyone = idle(...Array.from({ length: spots.length + 4 }, (_, i) => `p${String(i).padStart(2, "0")}`));
  const waiting = stepLife(calm, 0, everyone, spots, script([0]));
  const gone = stepLife(waiting, IDLE_MIN, everyone, spots, script([0.3]));
  const taken = [...awayOf(gone, spots).values()].map((trip) => trip.spot.id);
  assert.equal(taken.length, spots.length, "one person for each spot");
  assert.equal(new Set(taken).size, taken.length);
  assert.equal(awayOf(gone, spots).has(`p${spots.length}`), false, "the last four wait for a free spot");
  assert.ok(deadlineOf(gone)! > IDLE_MIN, "and look again later");
});

test("over hours with the real generator no spot ever has two people and every spot gets used", () => {
  const rng = seeded(2026);
  const everyone = idle(...Array.from({ length: 16 }, (_, i) => `p${i}`));
  let life: Life = calm;
  const used = new Set<string>();
  let busiest = 0;
  for (let now = 0; now < 4 * 3600; now += 1) {
    life = stepLife(life, now, everyone, spots, rng);
    const going = [...life].flatMap(([id, entry]) => (entry.phase === "going" && now % 7 === 3 ? [id] : []));
    life = arrive(life, new Set(going), now);
    const taken = [...awayOf(life, spots).values()].map((trip) => trip.spot.id);
    assert.equal(new Set(taken).size, taken.length, `at ${now}`);
    taken.forEach((id) => used.add(id));
    busiest = Math.max(busiest, taken.length);
  }
  assert.equal(used.size, spots.length);
  assert.ok(busiest >= 8, `busiest ${busiest}`);
});

test("the moment someone is anything but idle they are no longer a wanderer, and their spot is free for the next", () => {
  const rng = script([0]);
  const both = idle("a", "b");
  const going = stepLife(stepLife(calm, 0, both, spots, rng), IDLE_MIN, both, spots, rng);
  assert.equal(awayOf(going, spots).get("a")!.spot.id, spots[0].id);
  assert.equal(awayOf(going, spots).get("b")!.spot.id, spots[1].id);
  const busy: Person[] = [{ id: "a", idle: false }, { id: "b", idle: true }];
  const after = stepLife(going, IDLE_MIN + 1, [...busy, ...idle("c")], spots, rng);
  assert.equal(awayOf(after, spots).has("a"), false);
  assert.equal(awayOf(after, spots).get("b")!.spot.id, spots[1].id, "b is undisturbed");
  const later = stepLife(after, 2 * IDLE_MIN + 2, [...busy, ...idle("c")], spots, rng);
  assert.equal(awayOf(later, spots).get("c")!.spot.id, spots[0].id, "c takes the spot a gave up, the first free one");
  const gone = stepLife(going, IDLE_MIN + 2, idle("b"), spots, rng);
  assert.equal(awayOf(gone, spots).has("a"), false, "someone who left the floor, or is carried, is not a wanderer");
  assert.equal(stepLife(going, IDLE_MIN + 2, [], spots, rng).size, 0);
});

test("release drops the named people and nobody else, and is the same life when none of them has an entry", () => {
  const life = stepLife(calm, 0, idle("a", "b"), spots, script([0]));
  assert.equal(release(life, ["x"]), life);
  assert.equal(release(life, []), life);
  const less = release(life, ["a", "x"]);
  assert.deepEqual([...less.keys()], ["b"]);
  assert.equal(life.size, 2, "the old life is untouched");
});

test("wanderers are those on their way to a spot and those on their way back, not those waiting at the desk or on their break", () => {
  const rng = script([0]);
  const both = idle("a", "b");
  const waiting = stepLife(calm, 0, both, spots, rng);
  assert.deepEqual([...wanderers(waiting)], []);
  const going = stepLife(waiting, IDLE_MIN, both, spots, rng);
  assert.deepEqual([...wanderers(going)].sort(), ["a", "b"]);
  const there = arrive(going, new Set(["a", "b"]), 25);
  assert.deepEqual([...wanderers(there)], []);
  const back = stepLife(there, 25 + STAY_MIN, both, spots, rng);
  assert.deepEqual([...wanderers(back)].sort(), ["a", "b"], "waiting again, on the way back");
  const next = stepLife(back, 25 + STAY_MIN + IDLE_MIN, both, spots, rng);
  assert.deepEqual([...wanderers(next)].sort(), ["a", "b"], "off again");
});

test("nothing changes means the very same life, so the page does no work", () => {
  const life = stepLife(calm, 5, idle("a"), spots, script([0]));
  assert.equal(stepLife(life, 6, idle("a"), spots, script([0])), life);
  assert.equal(stepLife(calm, 5, [], spots, script([0])), calm);
  assert.equal(stepLife(calm, 5, [{ id: "a", idle: false }], spots, script([0])), calm);
});

const placed = (...ids: string[]): Map<string, Away> => new Map(ids.map((id) => [`who-${id}`, { spot: spots.find((spot) => spot.id === id)!, there: true }]));

test("what a person on a break looks like: the spot's place and facing, nap sleeps, stand and sit are still, ping-pong players wave in opposite phase", () => {
  for (const spot of spots) {
    const rest = restsOf(placed(spot.id), 0).get(`who-${spot.id}`)!;
    assert.deepEqual(rest.pos, spot.at, spot.id);
    assert.equal(rest.facing, spot.facing, spot.id);
    if (spot.activity === "nap") assert.equal(rest.pose, "sleep");
    if (spot.activity === "sit" || spot.activity === "stand") assert.equal(rest.pose, "still");
  }
  const table = placed("ping-pong-north", "ping-pong-south");
  const wave = (tick: number) => [...restsOf(table, tick).values()].map((rest) => rest.pose);
  assert.deepEqual([0, 4, 8, 12].map(wave), [["wave0", "wave1"], ["wave1", "wave0"], ["wave0", "wave1"], ["wave1", "wave0"]]);
  assert.deepEqual(wave(3), wave(0), "a pose holds for four ticks");
});

test("a lone ping-pong player stands still at the table, and so does one whose partner is still on the way", () => {
  assert.equal(restsOf(placed("ping-pong-north"), 4).get("who-ping-pong-north")!.pose, "still");
  assert.equal(restsOf(placed("ping-pong-south"), 4).get("who-ping-pong-south")!.pose, "still");
  const walking = new Map([...placed("ping-pong-north"), ["other", { spot: spots.find((spot) => spot.id === "ping-pong-south")!, there: false }]]);
  assert.equal(restsOf(walking, 4).get("who-ping-pong-north")!.pose, "still");
  assert.equal(restsOf(walking, 4).has("other"), false, "someone still walking is not at rest");
  assert.equal(poseAt(spots.find((spot) => spot.id === "ping-pong-north")!, 4), "wave1", "with a partner the default is the wave");
});

test("the tick is wanted only while both ends of the table are played, and Details has its words", () => {
  assert.equal(playing(placed("ping-pong-north", "ping-pong-south")), true);
  assert.equal(playing(placed("ping-pong-north")), false, "a lone player needs no tick");
  assert.equal(playing(new Map([...placed("ping-pong-north"), ["other", { spot: spots.find((spot) => spot.id === "ping-pong-south")!, there: false }]])), false);
  assert.equal(playing(placed("soft-serve-machine", "fridge")), false);
  assert.equal(playing(new Map()), false);
  const machine = spots.find((spot) => spot.id === "soft-serve-machine")!;
  assert.equal(breakText(machine), "Taking a break at the Soft-serve machine");
  assert.equal(goingText(machine), "Walking to the Soft-serve machine");
});

test("the pack's spots: unique ids, each inside its room, each a place the walk model can use, none on top of another", () => {
  assert.equal(new Set(spots.map((spot) => spot.id)).size, spots.length);
  const office = officeOf(showPack);
  const finder = pathFinder(office);
  for (const spot of spots) {
    const room = rectOf(showPack, spot.room);
    assert.ok(spot.at[0] > room.x && spot.at[0] < room.x + room.w && spot.at[1] > room.y && spot.at[1] < room.y + room.h, `${spot.id} is in ${spot.room}`);
    const target = spotTarget(spot);
    if (target.seated) assert.ok(finder.approachesOf(spot.at, spot.facing).length > 0, `${spot.id} has a way in`);
    else assert.deepEqual(finder.snap(spot.at, 0), spot.at, `${spot.id} is a free cell`);
  }
  for (const a of spots) for (const b of spots) if (a !== b) assert.ok(Math.hypot(a.at[0] - b.at[0], a.at[1] - b.at[1]) > 0.9, `${a.id} and ${b.id} are apart`);
  assert.deepEqual([...new Set(spots.map((spot) => spot.activity))].sort(), ["ball", "nap", "play", "sit", "stand"]);
  assert.deepEqual([...new Set(spots.map((spot) => spot.room))].sort(), ["conjoined-triangles", "nap-pod", "soft-serve"]);
});

const inside = (foot: Foot, x: number, y: number) => x > foot.x0 + 1e-6 && x < foot.x1 - 1e-6 && y > foot.y0 + 1e-6 && y < foot.y1 - 1e-6;

function trip(from: Target, to: Target) {
  const office = officeOf(showPack);
  const finder = pathFinder(office);
  const boxes = [...office.walls, ...office.props];
  let state = settle(new Map([["x", from]]));
  const targets = new Map([["x", to]]);
  const samples: { pos: readonly [number, number]; facing: number; intoSeat: boolean }[] = [];
  state = advance(state, 0, targets, finder);
  for (let k = 0; k < 3000 && state.figures.get("x")!.walk !== null; k++) {
    const figure = state.figures.get("x")!;
    const last = figure.walk!.points.length;
    samples.push({ pos: figure.pos, facing: figure.facing, intoSeat: (figure.walk!.into && figure.walk!.index >= last - 2) || (figure.walk!.out && figure.walk!.index === 0) });
    state = advance(state, 0.05, targets, finder);
  }
  const end = state.figures.get("x")!;
  return { end, samples, blocked: samples.filter((sample) => !sample.intoSeat && boxes.some((box) => inside(box, sample.pos[0], sample.pos[1]))) };
}

test("a person walks from a desk to every spot and back through the free floor, and arrives at the spot's place facing the spot's way", () => {
  const desk = showPack.desks.find((candidate) => candidate.own === "dinesh")!;
  const home = seatTarget(desk.at);
  for (const spot of spots) {
    const there = trip(home, spotTarget(spot));
    assert.deepEqual(there.end.pos, spot.at, `${spot.id}: arrives exactly at the place`);
    assert.equal(there.end.facing, spot.facing, `${spot.id}: faces the spot's way`);
    assert.equal(there.end.walk, null);
    assert.deepEqual(there.blocked, [], `${spot.id}: never inside a wall or a prop on the way`);
    const lastStep = there.samples.slice(-3);
    if (spotTarget(spot).seated) assert.ok(lastStep.every((sample) => sample.facing === spot.facing), `${spot.id}: the last step into the seat already faces its way`);
    const back = trip(spotTarget(spot), home);
    assert.deepEqual(back.end.pos, home.place, `${spot.id}: and back to the desk`);
    assert.equal(back.end.facing, 0);
    assert.deepEqual(back.blocked, []);
  }
});

const seatedAt = (...ids: string[]): Life => new Map(ids.map((spot, i) => [`p${i}`, { phase: "there" as const, spot, until: 100 + i }]));

test("stayUntil moves the end of the stay of those who are there, and only them", () => {
  const life = seatedAt("always-blue-nw", "always-blue-sw");
  const longer = stayUntil(life, ["p0", "zed"], 999);
  assert.equal(deadlineOf(longer), 101, "the soonest end is now the other person's");
  assert.ok([...longer.values()].some((entry) => entry.phase === "there" && entry.until === 999));
  assert.ok([...longer.values()].some((entry) => entry.phase === "there" && entry.until !== 999), "the other keeps their own stay");
  const walking = stepLife(stepLife(calm, 0, idle("w"), spots, script([0])), IDLE_MIN, idle("w"), spots, script([0]));
  assert.equal(stayUntil(walking, ["w"], 999), walking, "someone still walking has no stay to move");
  assert.equal(stayUntil(life, [], 999), life);
});

test("sendBack puts those who are there on their way home with a fresh wait, and frees their spot", () => {
  const life = seatedAt("always-blue-nw", "always-blue-sw");
  const home = sendBack(life, ["p0", "p1", "zed"], 200, script([0.5]));
  assert.equal(awayOf(home, spots).size, 0);
  assert.deepEqual([...wanderers(home)].sort(), ["p0", "p1"]);
  assert.ok(Math.abs(deadlineOf(home)! - (200 + (IDLE_MIN + IDLE_MAX) / 2)) < 1e-6);
  assert.deepEqual([...home.values()].map((entry) => entry.phase === "waiting" && entry.back), [true, true]);
  assert.equal(sendBack(life, ["zed"], 200, script([0])), life);
});

test("circleOf names who is at the Always Blue circle, with the place each stands at, and nobody who is walking there or at another spot", () => {
  const life = seatedAt("always-blue-nw", "ping-pong-south", "always-blue-se");
  const here = circleOf(awayOf(life, spots));
  assert.deepEqual([...here.keys()].sort(), ["p0", "p2"]);
  assert.deepEqual(here.get("p0"), spots.find((spot) => spot.id === "always-blue-nw")!.at);
  const walking = new Map([["w", { spot: spots.find((spot) => spot.id === "always-blue-ne")!, there: false }]]);
  assert.equal(circleOf(walking).size, 0);
});

test("the circle is lounge floor the walk model can use: four free cells, each reached from a desk, the ball spots stand still until a game starts", () => {
  const ball = spots.filter((spot) => spot.activity === "ball");
  assert.equal(ball.length, 4);
  const finder = pathFinder(officeOf(showPack));
  for (const spot of ball) {
    assert.deepEqual(finder.snap(spot.at, 0), spot.at, `${spot.id} is a free cell`);
    assert.equal(spotTarget(spot).seated, false);
    assert.equal(poseAt(spot, 4), "still");
    assert.equal(breakText(spot), "Taking a break at the Always Blue circle");
  }
  assert.equal(playing(placed("always-blue-nw", "always-blue-sw")), false, "the game's own tick is the game's, not the table's");
});

const due = (): Life => new Map([["p9", { phase: "waiting" as const, at: 0, back: false }]]);
const withThere = (...ids: string[]): Life => new Map([...due(), ...ids.map((spot, i): [string, { phase: "there"; spot: string; until: number }] => [`p${i}`, { phase: "there", spot, until: 1000 }])]);
const share = (life: Life, closed = false): number => {
  const picks = 4000;
  let onCircle = 0;
  for (let k = 0; k < picks; k++) {
    const draw = (k + 0.5) / picks;
    const next = stepLife(life, 1, [...life.keys()].map((id) => ({ id, idle: true })), spots, () => draw, closed);
    const entry = next.get("p9");
    if (entry?.phase === "going" && spots.find((spot) => spot.id === entry.spot)!.circle !== undefined) onCircle += 1;
  }
  return onCircle / picks;
};

test("someone alone at the circle pulls: each free circle spot counts three times, from one draw; with nobody or with two there the pick is uniform", () => {
  assert.ok(Math.abs(share(withThere()) - 4 / 16) < 0.01, "nobody there: four of sixteen");
  assert.ok(Math.abs(share(withThere("always-blue-nw")) - 9 / 21) < 0.01, "one there: three free circle spots count nine, twelve others count one each");
  assert.ok(Math.abs(share(withThere("always-blue-nw", "always-blue-se")) - 2 / 14) < 0.01, "two there: a game is forming, no pull");
  assert.ok(Math.abs(share(withThere("ping-pong-north")) - 4 / 15) < 0.01, "someone at another spot pulls nothing");
});

test("someone walking to the circle counts as waiting there, and the pick is the same for the same draw", () => {
  const life: Life = new Map([...due(), ["p0", { phase: "going" as const, spot: "always-blue-nw", stay: 50 }]]);
  assert.ok(Math.abs(share(life) - 9 / 21) < 0.01);
  const again = stepLife(life, 1, [...life.keys()].map((id) => ({ id, idle: true })), spots, () => 0.77);
  assert.deepEqual(again.get("p9"), stepLife(life, 1, [...life.keys()].map((id) => ({ id, idle: true })), spots, () => 0.77).get("p9"));
});

test("while a game is on nobody is sent to the circle, whoever is there", () => {
  assert.equal(share(withThere(), true), 0);
  assert.equal(share(withThere("always-blue-nw"), true), 0);
  assert.ok(share(withThere("always-blue-nw", "always-blue-se"), true) === 0);
});

test("a person who arrives alone at an empty circle waits at most 45 seconds; a shorter stay stays, a second person or a later look changes nothing", () => {
  const at = (...ids: string[]): Life => new Map(ids.map((spot, i) => [`p${i}`, { phase: "there" as const, spot, until: 100 + 100 * i }]));
  const alone = capLone(at("always-blue-nw"), new Set(["p0"]), spots, 10);
  assert.equal(deadlineOf(alone), 10 + LONE_WAIT);
  const short = capLone(new Map([["p0", { phase: "there" as const, spot: "always-blue-nw", until: 30 }]]), new Set(["p0"]), spots, 10);
  assert.equal(deadlineOf(short), 30);
  const pair = at("always-blue-nw", "always-blue-se");
  assert.equal(capLone(pair, new Set(["p0", "p1"]), spots, 10), pair, "two at the circle: a game is coming");
  const old = at("always-blue-nw");
  assert.equal(capLone(old, new Set(), spots, 10), old, "only at arrival");
  const elsewhere = at("ping-pong-north");
  assert.equal(capLone(elsewhere, new Set(["p0"]), spots, 10), elsewhere);
});

test("on a Friday the ping-pong ends are picked more often, no spot is added and none is dropped", () => {
  const tally = (friday: boolean): Map<string, number> => {
    const counts = new Map<string, number>();
    for (let k = 0; k < 400; k++) {
      const life = stepLife(stepLife(calm, 0, idle("a"), spots, script([0])), 1000, idle("a"), spots, script([k / 400]), false, friday);
      const entry = life.get("a")!;
      if (entry.phase === "going") counts.set(entry.spot, (counts.get(entry.spot) ?? 0) + 1);
    }
    return counts;
  };
  const plain = tally(false);
  const friday = tally(true);
  const play = (counts: Map<string, number>) => [...counts].filter(([id]) => spots.find((spot) => spot.id === id)!.activity === "play").reduce((sum, [, n]) => sum + n, 0);
  assert.ok(play(friday) > play(plain) * 1.8, `${play(friday)} vs ${play(plain)}`);
  assert.deepEqual([...friday.keys()].sort(), [...plain.keys()].sort());
});

test("isFriday reads the local day of the week", () => {
  assert.equal(isFriday(new Date(2026, 11, 11, 15).getTime()), true);
  assert.equal(isFriday(new Date(2026, 11, 12, 15).getTime()), false);
});

test("dispatch sends one person to a spot for a stay of their own, and keeps everyone else's trip", () => {
  const rng = seeded(3);
  const before: Life = new Map([["jared", { phase: "there", spot: "fridge", until: 99 }]]);
  const after = dispatch(before, "dinesh", "bar-1", rng);
  const sent = after.get("dinesh");
  assert.ok(sent !== undefined && sent.phase === "going" && sent.spot === "bar-1" && sent.stay >= STAY_MIN && sent.stay <= STAY_MAX);
  assert.deepEqual(after.get("jared"), before.get("jared"));
  assert.equal(before.has("dinesh"), false, "the old life is not touched");
});
