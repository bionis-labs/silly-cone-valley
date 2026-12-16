import assert from "node:assert/strict";
import { test } from "node:test";

import {
  ballAt,
  BLUE_CHANCE,
  CATCH_ARM,
  CATCH_CAP,
  CHANT_BEAT,
  chantText,
  chantWords,
  CHEER,
  FLIGHT,
  finished,
  FIRST_WINDUP,
  handOf,
  HAND_Z,
  HOLD,
  leaveGame,
  MAX_SECONDS,
  namesText,
  posted,
  recordOf,
  stancesOf,
  startGame,
  stepGame,
  THROW_ARM,
  throwText,
  TOSS,
  WINDUP,
  type Game,
  type GameRecord,
} from "./flooralwaysblue.ts";
import { seeded, type Rng } from "./flooridle.ts";
import { showPack } from "./pack.ts";

const circle = showPack.leisure.filter((spot) => spot.circle !== undefined);
const placesOf = (...ids: string[]): Map<string, readonly [number, number]> => new Map(ids.map((id, i) => [id, circle[i].at]));
const script = (values: number[], tail = 0.1): Rng => {
  let at = 0;
  return () => (at < values.length ? values[at++] : tail);
};
const queued = (queue: number[], fallback = 0.1): Rng => () => (queue.length > 0 ? queue.shift()! : fallback);

const refusal = (record: GameRecord): string | null => {
  if (record.players.length < 2 || record.players.length > 4 || new Set(record.players).size !== record.players.length) return "players";
  if (record.catches.length === 0 || record.catches.length > 200) return "catches";
  for (const [i, entry] of record.catches.entries()) {
    if (!record.players.includes(entry.persona)) return "a catch by a stranger";
    if (entry.colour === "yellow" && i !== record.catches.length - 1) return "yellow before the last";
  }
  return null;
};

function playOut(game: Game, rng: Rng, from = 0, slice = 0.1): { game: Game; at: number } {
  let at = from;
  while (!finished(game) && at < from + MAX_SECONDS + 5) {
    at += slice;
    game = stepGame(game, at, rng);
  }
  return { game, at };
}

const begin = (ids: string[], rng: Rng, now = 100): Game => startGame("g1", placesOf(...ids), now, rng)!;

test("the pack has one circle of four spots in the Conjoined triangles lounge, each facing the middle", () => {
  assert.equal(circle.length, 4);
  assert.ok(circle.every((spot) => spot.room === "conjoined-triangles" && spot.activity === "ball" && spot.circle === "always-blue" && spot.where === "the Always Blue circle"));
  const middle = [circle.reduce((sum, spot) => sum + spot.at[0], 0) / 4, circle.reduce((sum, spot) => sum + spot.at[1], 0) / 4];
  for (const spot of circle) {
    const dx = middle[0] - spot.at[0];
    const dy = middle[1] - spot.at[1];
    const wanted = Math.abs(dy) >= Math.abs(dx) ? (dy >= 0 ? 0 : 2) : dx < 0 ? 1 : 3;
    assert.equal(spot.facing, wanted, spot.id);
  }
});

test("a game needs two to four players: one is no game, five are cut to the first four by name", () => {
  assert.equal(startGame("g", placesOf("a"), 0, seeded(1)), null);
  assert.equal(startGame("g", new Map(), 0, seeded(1)), null);
  for (const n of [2, 3, 4]) assert.equal(begin(["a", "b", "c", "d"].slice(0, n), seeded(n)).ring.length, n);
  const five = new Map(["e", "d", "c", "b", "a"].map((id, i) => [id, [i, i] as const]));
  assert.deepEqual([...startGame("g", five, 0, seeded(1))!.ring].sort(), ["a", "b", "c", "d"]);
});

test("one thrower is picked from the players at the start and throws every turn until the cap: the ball never changes hands", () => {
  for (const n of [2, 3, 4]) {
    const ids = ["a", "b", "c", "d"].slice(0, n);
    const rng = () => 0.1;
    const first = begin(ids, rng);
    assert.ok(first.players.includes(first.thrower));
    const done = playOut(first, rng, 100, 0.5).game;
    assert.equal(done.catches.length, CATCH_CAP, "all blue ends at the cap");
    assert.ok(done.catches.every((entry) => entry.persona === first.thrower), `${n} players`);
    assert.equal(done.thrower, first.thrower);
  }
});

test("the thrower comes from the ring and the seed decides: over 200 seeds each of two, three and four players is picked at least once", () => {
  for (const n of [2, 3, 4]) {
    const ids = ["a", "b", "c", "d"].slice(0, n);
    const seen = new Set(Array.from({ length: 200 }, (_, seed) => begin(ids, seeded(seed + 1), 0).thrower));
    assert.deepEqual([...seen].sort(), ids, `${n} players`);
  }
  assert.equal(begin(["a", "b", "c"], seeded(9), 0).thrower, begin(["a", "b", "c"], seeded(9), 0).thrower, "the same seed picks the same thrower");
});

test("each catch is blue with the one chance, 80 per cent: over thousands of throws the count lands close to it", () => {
  const rng = seeded(2026);
  let blue = 0;
  let all = 0;
  for (let g = 0; g < 3000; g++) {
    const done = playOut(begin(["a", "b", "c"], rng, 0), rng, 0, 1).game;
    blue += done.catches.filter((entry) => entry.colour === "blue").length;
    all += done.catches.length;
  }
  assert.equal(BLUE_CHANCE, 0.8);
  assert.ok(all > 10000, `${all} throws`);
  assert.ok(Math.abs(blue / all - 0.8) < 0.015, `blue share ${blue / all}`);
  assert.ok(Math.abs(all / 3000 - 5) < 0.25, `mean catches a game ${all / 3000}`);
});

test("the game ends the first time the ball closes yellow: the last catch is the only yellow one, and the thrower is on record with it", () => {
  for (const seed of [1, 2, 3, 4, 5, 6, 7, 8]) {
    const rng = seeded(seed);
    const done = playOut(begin(["a", "b", "c"], rng, 0), rng).game;
    const colours = done.catches.map((entry) => entry.colour);
    assert.equal(done.end, "yellow", `seed ${seed}`);
    assert.equal(colours.at(-1), "yellow");
    assert.equal(colours.filter((colour) => colour === "yellow").length, 1);
    const record = recordOf(done)!;
    assert.equal(record.catches.at(-1)!.colour, "yellow");
    assert.equal(record.catches.at(-1)!.persona, done.thrower, "the yellow is the thrower's too");
    assert.equal(refusal(record), null, `seed ${seed}`);
  }
});

test("a scripted game: blue, blue, yellow is three catches by the one thrower, then the cheer, then done", () => {
  const rng = script([0.99, 0.1, 0.1, 0.95]);
  const game = begin(["a", "b"], rng, 0);
  assert.deepEqual(game.ring, ["a", "b"]);
  assert.equal(game.thrower, "b");
  const done = playOut(game, rng, 0, 0.05);
  assert.deepEqual(done.game.catches, [
    { persona: "b", colour: "blue" },
    { persona: "b", colour: "blue" },
    { persona: "b", colour: "yellow" },
  ]);
  assert.equal(done.game.end, "yellow");
});

test("each throw takes the same time however long the streak: a windup, the flight and the hold, 3.6 seconds", () => {
  const rng = () => 0.1;
  let game = begin(["a", "b", "c"], rng, 0);
  const starts: number[] = [];
  for (let at = 0; at < FIRST_WINDUP + 12 * 3.6 + 1; at += 0.05) {
    game = stepGame(game, at, rng);
    if (game.phase.kind === "flight" && !starts.includes(game.phase.start)) starts.push(game.phase.start);
  }
  assert.equal(starts.length, 13);
  starts.slice(1).forEach((start, i) => assert.ok(Math.abs(start - starts[i] - (WINDUP + FLIGHT + HOLD)) < 1e-9, `throw ${i + 2}`));
  assert.ok(Math.abs(WINDUP + FLIGHT + HOLD - 3.6) < 1e-9);
});

test("a finished game's record is the id, everyone who played and the catches in order, once, and every catch is the thrower's", () => {
  const rng = script([0.5, 0.1, 0.95]);
  const done = playOut(begin(["b", "a", "c"], rng, 0), rng, 0, 0.05).game;
  const record = recordOf(done)!;
  assert.equal(record.game_id, "g1");
  assert.deepEqual([...record.players].sort(), ["a", "b", "c"]);
  assert.deepEqual(record.catches, [
    { persona: "b", colour: "blue" },
    { persona: "b", colour: "yellow" },
  ]);
  assert.equal(refusal(record), null, "the engine takes it");
  assert.equal(recordOf(posted(done)), null, "a posted game is never offered again");
  assert.equal(recordOf(begin(["a", "b"], seeded(1))), null, "a game that is still going is not offered");
});

test("a game of all blue is cut at the cap and recorded as it is, with no yellow", () => {
  const rng = () => 0.1;
  const done = playOut(begin(["a", "b"], rng, 0), rng, 0, 0.5).game;
  assert.equal(done.end, "capped");
  assert.equal(done.catches.length, CATCH_CAP);
  const record = recordOf(done)!;
  assert.equal(record.catches.length, CATCH_CAP);
  assert.ok(record.catches.every((entry) => entry.colour === "blue" && entry.persona === done.thrower));
  assert.equal(refusal(record), null);
});

test("how long a game lasts: the mean is in the 20 second range and none runs past the bound the page extends the stay to", () => {
  const rng = seeded(11);
  const lengths: number[] = [];
  for (let g = 0; g < 600; g++) {
    const players = ["a", "b", "c", "d"].slice(0, 2 + (g % 3));
    const { at } = playOut(begin(players, rng, 0), rng, 0, 0.05);
    lengths.push(at);
  }
  const mean = lengths.reduce((sum, value) => sum + value, 0) / lengths.length;
  assert.ok(mean > 15 && mean < 30, `mean ${mean}`);
  assert.ok(Math.max(...lengths) <= MAX_SECONDS + 0.1, `longest ${Math.max(...lengths)}`);
  assert.ok(lengths.filter((value) => value >= 20 && value <= 60).length > 150);
});

test("the same seed and the same times make the same game, however finely the clock is sliced", () => {
  const run = (slice: number) => {
    const rng = seeded(77);
    return playOut(begin(["a", "b", "c"], rng, 5), rng, 5, slice).game;
  };
  const fine = run(0.01);
  const coarse = run(0.7);
  assert.deepEqual(fine.catches, coarse.catches);
  assert.deepEqual(fine.ring, coarse.ring);
  assert.equal(fine.thrower, coarse.thrower);
  const rngA = seeded(77);
  const first = stepGame(begin(["a", "b", "c"], rngA, 5), 400, rngA);
  assert.deepEqual(first.catches, fine.catches, "one big step catches up through every throw");
});

const until = (game: Game): number => (game.phase.kind === "done" ? Infinity : game.phase.until);

test("the ball is closed blue in the thrower's hand, opens in the air, closes on the catch showing its colour, and is held there", () => {
  const rng = script([0.99, 0.1, 0.95]);
  const game = begin(["a", "b"], rng, 0);
  assert.equal(ballAt(game, 0.2)!.state, "blue");
  assert.equal(ballAt(game, 0.2)!.z, HAND_Z);
  const flying = stepGame(game, FIRST_WINDUP + 0.01, rng);
  if (flying.phase.kind !== "flight") throw new Error("not flying");
  const { start, until: end } = flying.phase;
  assert.equal(ballAt(flying, start + 0.01)!.state, "blue", "it leaves the hand closed");
  const middle = ballAt(flying, (start + end) / 2)!;
  assert.equal(middle.state, "open");
  assert.ok(middle.z > HAND_Z + 8, "the arc rises well above the hands");
  assert.equal(ballAt(flying, end - 0.01)!.state, "blue", "this throw closes blue");
  const caught = stepGame(flying, end + 0.01, rng);
  assert.equal(caught.phase.kind, "hold");
  assert.deepEqual([ballAt(caught, end + 0.5)!.state, ballAt(caught, end + 0.5)!.z], ["blue", HAND_Z]);
  let next = caught;
  while (next.phase.kind !== "flight") next = stepGame(next, until(next) + 0.001, rng);
  assert.equal(ballAt(next, until(next) - 0.01)!.state, "yellow", "the second throw closes yellow");
});

test("a yellow catch is held up closed yellow through the cheer, and the ball leaves the page when the game is done", () => {
  const rng = script([0.99, 0.95]);
  let game = begin(["a", "b"], rng, 0);
  game = stepGame(game, 0, rng);
  let at = 0;
  while (game.end === null) game = stepGame(game, (at += 0.05), rng);
  assert.equal(game.end, "yellow");
  assert.equal(game.phase.kind, "hold");
  assert.equal(ballAt(game, at)!.state, "yellow");
  assert.equal(ballAt(game, at)!.z, HAND_Z);
  const after = stepGame(game, at + CHEER + 0.2, rng);
  assert.equal(finished(after), true);
  assert.equal(ballAt(after, at + CHEER + 0.2), null);
});

const middleOf = (game: Game): readonly [number, number] => [[...game.players].reduce((sum, id) => sum + game.places.get(id)![0], 0) / game.players.length, [...game.players].reduce((sum, id) => sum + game.places.get(id)![1], 0) / game.players.length];
const faceOf = (game: Game, id: string): 0 | 1 | 2 | 3 => {
  const [x, y] = game.places.get(id)!;
  const [mx, my] = middleOf(game);
  return Math.abs(my - y) >= Math.abs(mx - x) ? (my >= y ? 0 : 2) : mx < x ? 1 : 3;
};

test("the thrower throws the ball straight up from their own hand and catches it in the same hand: it never moves sideways in the air", () => {
  const rng = script([0.99, 0.1, 0.95]);
  const flying = stepGame(begin(["a", "b"], rng, 0), FIRST_WINDUP + 0.01, rng);
  if (flying.phase.kind !== "flight") throw new Error("not flying");
  const { start, until: end } = flying.phase;
  const { thrower } = flying;
  const hand = handOf(flying.places.get(thrower)!, faceOf(flying, thrower));
  for (let t = start; t <= end; t += 0.05) {
    const ball = ballAt(flying, t)!;
    assert.deepEqual(ball.pos, hand, `at ${t}`);
    assert.ok(ball.z >= HAND_Z - 1e-9 && ball.z <= HAND_Z + TOSS + 1e-9);
  }
  assert.equal(ballAt(flying, start)!.z, HAND_Z);
  assert.equal(ballAt(flying, end)!.z, HAND_Z);
  assert.ok(Math.abs(ballAt(flying, (start + end) / 2)!.z - (HAND_Z + TOSS)) < 1e-9, "the top of the toss");
  assert.ok(Math.abs(end - start - FLIGHT) < 1e-9);
  const held = stepGame(flying, end + 0.01, rng);
  assert.deepEqual(ballAt(held, end + 0.01)!.pos, hand, "no jump at the catch");
  assert.deepEqual(ballAt(held, end + 1)!.pos, hand);
  assert.equal(held.catches.at(-1)!.persona, thrower, "the catch is the thrower's");
});

test("the ball is only ever in the thrower's hand, through every throw, catch and hold: it never appears in anyone else's", () => {
  const rng = script([0.99, 0.1, 0.1, 0.1]);
  let game = begin(["a", "b", "c"], rng, 0);
  const thrower = game.thrower;
  assert.equal(thrower, "c");
  const hand = handOf(game.places.get(thrower)!, faceOf(game, thrower));
  let seen = 0;
  for (let at = 0; at < 14; at += 0.05) {
    game = stepGame(game, at, rng);
    const ball = ballAt(game, at);
    if (ball === null) continue;
    seen++;
    assert.equal(game.thrower, thrower, `at ${at.toFixed(2)}`);
    assert.deepEqual(ball.pos, hand, `at ${at.toFixed(2)} the ball is in ${thrower}'s hand and nowhere else`);
  }
  assert.ok(seen > 200);
  assert.ok(game.catches.length >= 3 && game.catches.every((entry) => entry.persona === thrower));
});

test("the thrower's hand goes up for the throw, down while the ball is in the air and up again for the catch; everyone else chants and never stands idle", () => {
  const rng = script([0.1, 0.1, 0.95]);
  const game = begin(["a", "b", "c"], rng, 0);
  const thrower = game.thrower;
  const others = game.ring.filter((id) => id !== thrower);
  const windup = stancesOf(game, 0.2);
  assert.equal(windup.get(thrower)!.pose, "wave1");
  const flying = stepGame(game, FIRST_WINDUP + 0.01, rng);
  if (flying.phase.kind !== "flight") throw new Error("not flying");
  const { start, until: end } = flying.phase;
  assert.equal(stancesOf(flying, start + THROW_ARM - 0.05).get(thrower)!.pose, "wave1");
  assert.equal(stancesOf(flying, start + THROW_ARM + 0.05).get(thrower)!.pose, "still");
  assert.equal(stancesOf(flying, end - CATCH_ARM - 0.05).get(thrower)!.pose, "still");
  assert.equal(stancesOf(flying, end - 0.05).get(thrower)!.pose, "wave0");
  const caught = stepGame(flying, end + 0.01, rng);
  assert.equal(stancesOf(caught, end + 0.5).get(thrower)!.pose, "wave0", "the ball is held up");
  for (const [at, state] of [[0.2, game], [start + 0.5, flying], [end + 0.5, caught]] as const)
    for (const id of others) assert.ok(["wave0", "wave1"].includes(stancesOf(state, at).get(id)!.pose), `${id} at ${at}`);
});

test("the chanters flip between the two waves on the beat, a step apart, and every player faces the middle of the circle", () => {
  const rng = script([0.99, 0.1, 0.1, 0.1]);
  const game = begin(["a", "b", "c", "d"], rng, 0);
  const [one, two] = game.ring.filter((id) => id !== game.thrower);
  const seen = new Set<string>();
  for (let t = 0; t < 2; t += 0.05) seen.add(stancesOf(game, t).get(one)!.pose);
  assert.deepEqual([...seen].sort(), ["wave0", "wave1"]);
  for (let step = 0; step < 6; step++) {
    const at = (step + 0.5) / CHANT_BEAT;
    assert.notEqual(stancesOf(game, at).get(one)!.pose, stancesOf(game, at).get(two)!.pose, "neighbours chant in turn");
  }
  for (const id of game.ring) assert.equal(stancesOf(game, 0.2).get(id)!.facing, faceOf(game, id), id);
});

test("with three players and the middle one throwing, the two chanters still flip a step apart", () => {
  const game = begin(["a", "b", "c"], script([0.5]), 0);
  assert.equal(game.thrower, "b");
  let apart = 0;
  for (let step = 0; step < 6; step++) {
    const at = (step + 0.5) / CHANT_BEAT;
    const stances = stancesOf(game, at);
    if (stances.get("a")!.pose !== stances.get("c")!.pose) apart++;
  }
  assert.equal(apart, 6);
});

test("after a yellow catch the others keep chanting, flipping between the two waves, and the thrower holds the ball up", () => {
  const rng = script([0.99, 0.1, 0.95]);
  let game = begin(["a", "b", "c"], rng, 0);
  let at = 0;
  while (game.end === null) game = stepGame(game, (at += 0.05), rng);
  const holder = game.thrower;
  const seen = new Set<string>();
  for (let t = 0; t < 1; t += 0.05) for (const [id, stance] of stancesOf(game, at + t)) if (id !== holder) seen.add(stance.pose);
  assert.deepEqual([...seen].sort(), ["wave0", "wave1"]);
  assert.equal(stancesOf(game, at + 0.5).get(holder)!.pose, "wave0");
  assert.equal(chantWords, "Always Blue!");
});

test("in every game of a thousand, the same player throws and catches from the first throw to the first yellow, everyone else always chants, and the record is one the engine takes", () => {
  const rng = seeded(404);
  for (let g = 0; g < 1000; g++) {
    const ids = ["a", "b", "c", "d"].slice(0, 2 + (g % 3));
    let game = begin(ids, rng, 0);
    const thrower = game.thrower;
    let at = 0;
    while (!finished(game) && at < MAX_SECONDS + 5) {
      at += 0.25;
      game = stepGame(game, at, rng);
      assert.equal(game.thrower, thrower, `game ${g}`);
      if (game.phase.kind !== "done") {
        const stances = [...stancesOf(game, at)];
        const quiet = stances.filter(([, stance]) => stance.pose === "still").map(([id]) => id);
        assert.ok(quiet.length <= 1 && quiet.every((id) => id === thrower), `game ${g}: ${quiet.join()} stand still`);
        assert.ok(
          stances.filter(([id]) => id !== thrower).every(([, stance]) => stance.pose === "wave0" || stance.pose === "wave1"),
          `game ${g}: a chanter is not chanting`,
        );
      }
    }
    assert.ok(game.catches.every((entry) => entry.persona === thrower));
    assert.equal(game.catches.filter((entry) => entry.colour === "yellow").length, game.end === "yellow" ? 1 : 0);
    assert.equal(refusal(recordOf(game)!), null, `game ${g}`);
  }
});

const underway = (ids: string[], queue: number[], catches: number): { game: Game; rng: Rng; at: number } => {
  const rng = queued(queue);
  let game = begin(ids, rng, 0);
  let at = 0;
  while (game.catches.length < catches || game.phase.kind !== "flight") game = stepGame(game, (at += 0.05), rng);
  return { game, rng, at };
};

test("a chanter leaving changes nothing for the thrower: the same player goes on throwing and the leaver is off the ring", () => {
  const { game, rng, at } = underway(["a", "b", "c"], [0.1], 2);
  const chanter = game.ring.find((id) => id !== game.thrower)!;
  const left = leaveGame(game, chanter, at, rng);
  assert.equal(left.thrower, game.thrower);
  assert.deepEqual(left.phase, game.phase, "the throw in the air goes on");
  assert.deepEqual(left.catches, game.catches);
  assert.equal(left.end, null);
  assert.ok(!left.ring.includes(chanter) && left.ring.length === 2);
  const done = playOut(left, queued([0.1, 0.95]), at, 0.05).game;
  assert.equal(done.end, "yellow");
  assert.ok(done.catches.every((entry) => entry.persona === game.thrower));
  assert.equal(done.catches.length, game.catches.length + 3, "the throw in the air, one more blue, the yellow");
  assert.deepEqual([...recordOf(done)!.players].sort(), ["a", "b", "c"], "the record keeps everyone who played");
});

test("the thrower leaving with two left: one of the two is picked by the seed, the catches so far stay, and the record is still one the engine takes", () => {
  const { game, at } = underway(["a", "b", "c"], [0.1], 2);
  assert.equal(game.thrower, "a");
  const before = game.catches;
  const left = leaveGame(game, "a", at, queued([0.99]));
  assert.equal(left.thrower, "c", "the pick is from b and c");
  assert.equal(left.phase.kind, "windup");
  assert.equal(left.phase.kind === "windup" && left.phase.start, at, "a fresh windup");
  assert.deepEqual(left.catches, before, "the unfinished throw is no catch, the earlier ones stay");
  assert.deepEqual(left.ring, ["b", "c"]);
  const done = playOut(left, queued([0.1, 0.95]), at, 0.05).game;
  const record = recordOf(done)!;
  assert.deepEqual(
    record.catches.map((entry) => `${entry.persona}:${entry.colour}`),
    ["a:blue", "a:blue", "c:blue", "c:yellow"],
  );
  assert.deepEqual([...record.players].sort(), ["a", "b", "c"]);
  assert.equal(refusal(record), null);
});

test("the replacement thrower is always one of those who remain, never the leaver, and the seed reaches every one of them", () => {
  const seen = new Set<string>();
  for (let seed = 1; seed <= 400; seed++) {
    const rng = seeded(seed);
    const game = begin(["a", "b", "c", "d"], rng, 0);
    const left = leaveGame(game, game.thrower, 1, rng);
    assert.ok(left.ring.includes(left.thrower) && left.thrower !== game.thrower, `seed ${seed}`);
    seen.add(`${game.thrower}>${left.thrower}`);
  }
  assert.equal(seen.size, 12, "every ordered pair of two different players happens");
});

test("the thrower leaving mid-throw: the ball is in the new thrower's hand at once, with no flight from one to the other, and the unfinished throw is no catch", () => {
  const rng = script([0.1, 0.1, 0.1]);
  let game = begin(["a", "b", "c", "d"], rng, 0);
  const at = FIRST_WINDUP + FLIGHT / 2 - 0.2;
  game = stepGame(game, at, rng);
  if (game.phase.kind !== "flight") throw new Error("not flying");
  assert.ok(ballAt(game, at)!.z > HAND_Z + 8, "it was high in the air");
  const left = leaveGame(game, game.thrower, at, queued([0.5]));
  assert.equal(left.phase.kind, "windup");
  assert.notEqual(left.thrower, game.thrower);
  assert.ok(left.ring.includes(left.thrower));
  const hand = handOf(left.places.get(left.thrower)!, faceOf(left, left.thrower));
  for (let step = 0; step <= 14; step++) {
    const ball = ballAt(left, at + step * 0.05)!;
    assert.deepEqual(ball.pos, hand, `step ${step}`);
    assert.equal(ball.z, HAND_Z, `step ${step}`);
  }
  assert.equal(left.catches.length, 0);
});

test("the thrower leaving with one other left: the game is abandoned, no yellow, no record, finished at once", () => {
  const rng = script([0.99, 0.1, 0.1]);
  let game = begin(["a", "b"], rng, 0);
  game = stepGame(game, 8, rng);
  game = leaveGame(game, game.thrower, 8, rng);
  assert.equal(game.end, "abandoned");
  assert.equal(finished(game), true);
  assert.equal(recordOf(game), null);
  assert.equal(leaveGame(game, "zed", 9, rng), game, "someone who is not in the game changes nothing");
});

test("a chanter leaving with one other left abandons the game too: two is the least a game has", () => {
  const rng = script([0.99, 0.1, 0.1]);
  let game = begin(["a", "b"], rng, 0);
  game = stepGame(game, 8, rng);
  game = leaveGame(game, game.ring.find((id) => id !== game.thrower)!, 8, rng);
  assert.equal(game.end, "abandoned");
  assert.equal(recordOf(game), null);
});

test("a game that is over (the cheer) is not abandoned when someone leaves, and still counts: even the thrower, who is on record with the yellow", () => {
  const rng = script([0.99, 0.1, 0.95]);
  let game = begin(["a", "b", "c"], rng, 0);
  let at = 0;
  while (game.end === null) game = stepGame(game, (at += 0.05), rng);
  const bystander = game.ring.find((id) => id !== game.thrower)!;
  const left = leaveGame(game, bystander, at, rng);
  assert.equal(left.end, "yellow");
  assert.equal(left.thrower, game.thrower);
  assert.notEqual(recordOf(left), null);
  const gone = leaveGame(game, game.thrower, at, rng);
  assert.equal(gone.end, "yellow");
  assert.equal(finished(gone), true, "nobody is left to hold the ball up");
  const record = recordOf(gone)!;
  assert.equal(record.catches.at(-1)!.persona, game.thrower);
  assert.equal(refusal(record), null);
});

test("the words: names are joined plainly, the thrower is told the others chant and a chanter is told who they chant for", () => {
  assert.equal(namesText(["Erlich"]), "Erlich");
  assert.equal(namesText(["Erlich", "Dinesh"]), "Erlich and Dinesh");
  assert.equal(namesText(["Erlich", "Dinesh", "Jared"]), "Erlich, Dinesh and Jared");
  assert.equal(throwText(["Dinesh"]), 'Playing Always Blue with Dinesh: throwing until the first yellow, the other chants "Always Blue!"');
  assert.equal(throwText(["Dinesh", "Jared"]), 'Playing Always Blue with Dinesh and Jared: throwing until the first yellow, the others chant "Always Blue!"');
  assert.equal(chantText("Dinesh", ["Dinesh"]), 'Playing Always Blue: chanting "Always Blue!" for Dinesh', "the thrower is named once when only they remain");
  assert.equal(chantText("Dinesh", ["Jared", "Dinesh"]), 'Playing Always Blue with Jared and Dinesh: chanting "Always Blue!" for Dinesh');
  assert.equal(CHANT_BEAT, 2, "one rhythm with the cheer of a finished task");
});
