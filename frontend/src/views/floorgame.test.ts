import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, beforeEach, test } from "node:test";

import type { Persona } from "../api.ts";
import { BALL_GOLD } from "../floorball.ts";
import { chantText, MAX_SECONDS, throwText } from "../flooralwaysblue.ts";
import { IDLE_MIN, STAY_MIN } from "../flooridle.ts";
import { showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, run, team } from "../testing/floorkit.ts";
import { testStage } from "../testing/stageenv.ts";
import { installDocument, TestElement } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";

const fake = installDocument();
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const realWindow = (globalThis as { window?: unknown }).window;
const realFetch = globalThis.fetch;
const realWarn = console.warn;

type Call = { url: string; method: string; key: string; body: { type: string; payload: { game_id: string; players: string[]; catches: { persona: string; colour: string }[] } } | null };
type Net = { calls: Call[]; posts: () => Call[]; reads: () => Call[]; status: number; board: unknown };

let net: Net;
let warned: unknown[][];

beforeEach(() => {
  (globalThis as { window?: unknown }).window = { setTimeout: () => 0, clearTimeout: () => undefined };
  warned = [];
  console.warn = (...args: unknown[]) => void warned.push(args);
  net = { calls: [], posts: () => net.calls.filter((call) => call.method === "POST"), reads: () => net.calls.filter((call) => call.method === "GET"), status: 200, board: { version: 1, office: { games: 0, blue: 0, yellow: 0, longest: null }, ranking: [] } };
  globalThis.fetch = (async (input: string | URL | Request, init?: RequestInit) => {
    if (String(input).startsWith("/api/v1/snapshot/usage")) return new Response(JSON.stringify({ windows: [] }), { status: 200, headers: { "Content-Type": "application/json" } });
    if (String(input).startsWith("/api/v1/snapshot/runs")) return new Response(JSON.stringify({ runs: [], next: 0 }), { status: 200, headers: { "Content-Type": "application/json" } });
    const headers = (init?.headers ?? {}) as Record<string, string>;
    const method = init?.method ?? "GET";
    net.calls.push({ url: String(input), method, key: headers["Idempotency-Key"] ?? "", body: typeof init?.body === "string" ? JSON.parse(init.body) : null });
    const result = method === "POST" ? { result: { recorded: true } } : net.board;
    return new Response(JSON.stringify(net.status === 200 ? result : { error: { code: "internal", message: "no" } }), { status: net.status, headers: { "Content-Type": "application/json" } });
  }) as typeof fetch;
});

afterEach(async () => {
  for (let i = 0; i < 8; i++) await new Promise((resolve) => setImmediate(resolve));
  (globalThis as { window?: unknown }).window = realWindow;
  globalThis.fetch = realFetch;
  console.warn = realWarn;
});

const person = (id: string): Persona => roster.find((candidate) => candidate.id === id)!;
const spots = showPack.leisure;
const drawFor = (id: string, taken: string[] = []): number => {
  const alone = spots.filter((spot) => spot.circle !== undefined && taken.includes(spot.id)).length === 1;
  const pool = spots.filter((spot) => !taken.includes(spot.id)).flatMap((spot) => (alone && spot.circle !== undefined ? [spot, spot, spot] : [spot]));
  return (pool.findIndex((spot) => spot.id === id) + 0.5) / pool.length;
};
const queue = (values: number[], tail = 0.5) => {
  let at = 0;
  return () => (at < values.length ? values[at++] : tail);
};

const CIRCLE = ["always-blue-nw", "always-blue-ne", "always-blue-sw", "always-blue-se"];
const picks = (n: number): number[] => Array.from({ length: n }, (_, i) => [drawFor(CIRCLE[i], CIRCLE.slice(0, i)), 0]).flat();

type Options = { people: string[]; draws: number[]; capable?: boolean; reduced?: boolean; tail?: number };

function open({ people, draws, capable = true, reduced = false, tail }: Options) {
  fake.activeElement = null;
  const t = testStage(fake, { reduced, narrow: false, visible: true, width: 1000, height: 760, time: 1000, wander: queue([...people.map(() => 0), ...draws], tail), gameId: () => "game-1" }, { floorView: "automatic", motion: "system" });
  const store = new Store();
  const world = { people: people.map(person), runs: [] as ReturnType<typeof run>[] };
  store.setCapabilities(capable ? ["persona.set_desk", "always_blue.record", "snapshot.always_blue"] : ["persona.set_desk"]);
  store.setConnection("live");
  const load = () => {
    store.setPersonas(world.people);
    store.load({ ...deskOf(world.runs), as_of_seq: 1 }, null, { board: boardOf([]), usage: {} as never, goals: [], rooms: { as_of_seq: 1, rooms: [] } });
  };
  load();
  const host = new TestElement("section", fake);
  mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return {
    t,
    host,
    store,
    set(next: Partial<typeof world>) {
      Object.assign(world, next);
      load();
      t.flush();
    },
    elapse(seconds: number, slice = 100, keep = false) {
      for (let spent = 0; spent < seconds * 1000 - 1e-6; spent += slice) {
        t.state.time = (t.state.time ?? 0) + slice;
        t.advance(slice);
        if (!keep) for (const canvas of t.made) canvas.calls.length = 0;
        t.flush();
      }
    },
  };
}

type Harness = ReturnType<typeof open>;

const byClass = (host: TestElement, tag: string, className: string) => host.find(tag).filter((node) => node.className.split(" ").includes(className));
const stageOf = (host: TestElement) => byClass(host, "div", "floor-stage")[0];
const tagOf = (host: TestElement, id: string) => stageOf(host).find("button").find((node) => node.id === `tag-${id}`);
const details = (host: TestElement) => host.find("section").find((node) => node.className.split(" ").includes("floor-details"))!;
const line = (host: TestElement) => {
  const node = details(host).find("p").find((candidate) => candidate.className.includes("floor-details-walk"));
  return node === undefined || node.hidden ? null : node.textContent;
};
const select = (h: Harness, id: string) => {
  const tag = tagOf(h.host, id)!;
  if (tag.getAttribute("aria-pressed") === "true") return;
  tag.focus();
  tag.fire("click");
};
const until = (h: Harness, done: () => boolean, limit: number, keep = false): number => {
  let spent = 0;
  while (!done() && spent < limit) {
    h.elapse(0.1, 100, keep);
    spent += 0.1;
  }
  assert.ok(done(), `not within ${limit} seconds`);
  return spent;
};
const playing = (h: Harness, id = "dinesh") => {
  select(h, id);
  return /^Playing Always Blue/.test(line(h.host) ?? "");
};
const settle = () => new Promise((resolve) => setImmediate(resolve));
const scheduled = (h: Harness): boolean => {
  h.t.flush();
  return h.t.frames.length > 0 || h.t.timers.length > 0;
};

const PAIR = ["dinesh", "erlich"];
const twoBlueThenYellow = [0.99, 0.1, 0.1, 0.95];

test("two people at the circle start a game, Details says who they play with, and the finished game is posted once with its id as the key and the catches in order", async () => {
  const h = open({ people: PAIR, draws: [...picks(2), ...twoBlueThenYellow] });
  select(h, "dinesh");
  until(h, () => /^Playing Always Blue/.test(line(h.host) ?? ""), 60);
  assert.equal(line(h.host), chantText("Erlich", ["Erlich"]), "the draw made Erlich the thrower, Dinesh chants for them");
  select(h, "erlich");
  assert.equal(line(h.host), throwText(["Dinesh"]));
  until(h, () => net.posts().length > 0, 150);
  await settle();
  const [post] = net.posts();
  assert.equal(post.url, "/api/v1/commands");
  assert.equal(post.key, "game-1");
  assert.equal(post.body!.type, "always_blue.record");
  assert.equal(post.body!.payload.game_id, "game-1");
  assert.deepEqual([...post.body!.payload.players].sort(), PAIR);
  assert.deepEqual(post.body!.payload.catches.map((entry) => entry.colour), ["blue", "blue", "yellow"]);
  assert.deepEqual(post.body!.payload.catches.map((entry) => entry.persona), ["erlich", "erlich", "erlich"], "one player throws and catches until the yellow, the other only chants");
  h.elapse(120);
  assert.equal(net.posts().length, 1, "once, however long the page stays open");
  assert.equal(h.t.spoken.length, 0, "nothing is announced");
});

test("after its own game the page reads the board again, and the panel shows it", async () => {
  net.board = { version: 1, office: { games: 1, blue: 2, yellow: 1, longest: { streak: 2, players: ["dinesh", "erlich"], at: "2026-12-03T10:00:00Z" } }, ranking: [{ persona: "dinesh", best: 2, games: 1, blue: 1, yellow: 0 }, { persona: "erlich", best: 2, games: 1, blue: 1, yellow: 1 }] };
  const h = open({ people: PAIR, draws: [...picks(2), ...twoBlueThenYellow] });
  await settle();
  const before = net.reads().length;
  assert.ok(before >= 1, "the Floor reads the board when it opens");
  until(h, () => net.posts().length > 0, 150);
  await settle();
  await settle();
  assert.ok(net.reads().length > before, "and again after a game");
  const panel = byClass(h.host, "section", "floor-board")[0];
  assert.match(panel.textContent, /Dinesh/);
});

test("the stay is not what ends a game: a long game outlasts the 30 second stay, then everyone goes home", () => {
  const h = open({ people: PAIR, draws: [...picks(2), 0.99, ...Array.from({ length: 10 }, () => 0.1), 0.95] });
  select(h, "dinesh");
  until(h, () => playing(h), 90);
  h.elapse(STAY_MIN + 8);
  assert.equal(line(h.host), chantText("Erlich", ["Erlich"]), "still playing past the stay they drew");
  until(h, () => net.posts().length > 0, MAX_SECONDS);
  until(h, () => line(h.host) === "Walking to their desk", 10);
  until(h, () => line(h.host) === null, 20);
});

test("the moment a game ends the players are already walking home: nobody is drawn at a desk first", () => {
  const h = open({ people: PAIR, draws: [...picks(2), 0.99, 0.1, 0.1, 0.95] });
  select(h, "dinesh");
  until(h, () => playing(h), 90);
  until(h, () => net.posts().length > 0, MAX_SECONDS);
  const seen: (string | null)[] = [];
  for (let spent = 0; spent < 10; spent += 0.1) {
    h.t.state.time = (h.t.state.time ?? 0) + 100;
    h.t.advance(100);
    const now = line(h.host);
    if (now === "Walking to their desk") break;
    seen.push(now);
    h.t.flush();
  }
  assert.ok(!seen.includes(null), "between the game and the walk home the line went blank, which is the frames at the desk");
});

test("a person who stops being idle leaves at once; with one left the game is abandoned and nothing is posted", async () => {
  const h = open({ people: PAIR, draws: [...picks(2), 0.99, 0.1, 0.1, 0.1, 0.1, 0.1, 0.1, 0.1, 0.1] });
  until(h, () => playing(h), 90);
  h.elapse(6);
  h.set({ runs: [run("r1", "erlich", { turn_running: true })] });
  select(h, "dinesh");
  assert.equal(line(h.host), "Walking to their desk");
  h.elapse(MAX_SECONDS + 60);
  await settle();
  assert.equal(net.posts().length, 0, "an abandoned game is not recorded");
});

test("with three playing, one called away: the two carry on and the record names all three", async () => {
  const h = open({ people: ["dinesh", "erlich", "jared"], draws: [...picks(3), 0.99, 0.1, 0.1, 0.9, 0.1, 0.1, 0.1, 0.95] });
  until(h, () => playing(h), 90);
  h.elapse(5);
  select(h, "dinesh");
  assert.equal(line(h.host), chantText("Jared", ["Erlich", "Jared"]), "the draw made Jared the thrower");
  h.set({ runs: [run("r1", "jared", { turn_running: true })] });
  select(h, "dinesh");
  assert.equal(line(h.host), chantText("Erlich", ["Erlich"]), "the thrower was called away, the stage's own generator made Erlich the thrower");
  until(h, () => net.posts().length > 0, MAX_SECONDS);
  await settle();
  const { players, catches } = net.posts()[0].body!.payload;
  assert.deepEqual([...players].sort(), ["dinesh", "erlich", "jared"]);
  assert.equal(catches.at(-1)!.colour, "yellow");
  assert.deepEqual(
    catches.map((entry) => `${entry.persona}:${entry.colour}`),
    ["jared:blue", "erlich:blue", "erlich:blue", "erlich:blue", "erlich:yellow"],
    "the catches so far stay on record and the rest are the new thrower's",
  );
});

test("a lone person at the circle waits and no game starts: nothing is posted", async () => {
  const h = open({ people: ["dinesh"], draws: picks(1) });
  select(h, "dinesh");
  until(h, () => /^Waiting for someone/.test(line(h.host) ?? ""), 60);
  h.elapse(1);
  const timers = h.t.timers.length;
  const quiet = h.t.draws.length;
  h.elapse(5);
  assert.equal(h.t.draws.length, quiet, "no tick and no repaint for someone who waits alone");
  assert.equal(h.t.timers.length, timers, "and no tick timer");
  assert.equal(timers, 1, "only the wake timer for the end of the wait");
  h.elapse(14);
  assert.equal(line(h.host), "Waiting for someone to play Always Blue");
  await settle();
  assert.equal(net.posts().length, 0);
});

test("someone who arrives at an empty circle waits 45 seconds at most, however long they drew, and then goes home", () => {
  const h = open({ people: ["dinesh"], draws: [drawFor("always-blue-nw"), 0.99] });
  select(h, "dinesh");
  until(h, () => /^Waiting for someone/.test(line(h.host) ?? ""), 90);
  h.elapse(43);
  assert.equal(line(h.host), "Waiting for someone to play Always Blue");
  h.elapse(4);
  assert.equal(line(h.host), "Walking to their desk");
});

test("a failed record is quiet: a log in the console, no announcement, no second try", async () => {
  const h = open({ people: PAIR, draws: [...picks(2), ...twoBlueThenYellow] });
  net.status = 500;
  until(h, () => net.posts().length > 0, 150);
  await settle();
  await settle();
  h.elapse(60);
  await settle();
  assert.equal(net.posts().length, 1);
  assert.equal(h.t.spoken.length, 0);
  assert.equal(warned.length, 1);
  assert.match(String(warned[0][0]), /Always Blue/);
  assert.ok(!h.host.textContent.includes("Something went wrong"), "no error on the page");
});

test("an engine that does not know the board records nothing, and the game is still played", async () => {
  const h = open({ people: PAIR, draws: [...picks(2), ...twoBlueThenYellow], capable: false });
  until(h, () => playing(h), 90);
  h.elapse(MAX_SECONDS);
  await settle();
  assert.equal(net.posts().length, 0);
  assert.equal(net.reads().length, 0);
});

test("with Motion off or under reduced motion nobody plays, and nothing is scheduled", async () => {
  const calm = open({ people: PAIR, draws: [...picks(2), ...twoBlueThenYellow], reduced: true });
  calm.elapse(IDLE_MIN + 120);
  assert.equal(line(calm.host), null);
  assert.equal(scheduled(calm), false);
  await settle();
  assert.equal(net.posts().length, 0);
});

test("Motion turned off in the middle of a game ends it at once, unrecorded", async () => {
  const h = open({ people: PAIR, draws: [...picks(2), 0.99, ...Array.from({ length: 9 }, () => 0.1), 0.95] });
  until(h, () => playing(h), 90);
  h.elapse(4);
  const motion = h.host.find("button").find((button) => button.className.split(" ").includes("floor-motion"))!;
  motion.fire("click");
  h.t.flush();
  select(h, "dinesh");
  assert.equal(line(h.host), null, "they are at their desk");
  h.elapse(MAX_SECONDS);
  await settle();
  assert.equal(net.posts().length, 0);
});

test("a hidden page schedules nothing; one hidden for over a second comes back with no game and nothing recorded", async () => {
  const h = open({ people: PAIR, draws: [...picks(2), 0.99, ...Array.from({ length: 9 }, () => 0.1), 0.95] });
  until(h, () => playing(h), 90);
  h.t.state.visible = false;
  h.t.changed();
  h.t.flush();
  assert.equal(scheduled(h), false, "no tick, no wake while hidden");
  h.t.state.time = (h.t.state.time ?? 0) + (MAX_SECONDS + 5) * 1000;
  h.t.state.visible = true;
  h.t.changed();
  h.t.flush();
  select(h, "dinesh");
  assert.equal(line(h.host), null);
  await settle();
  assert.equal(net.posts().length, 0);
});

test("while a game is on the picture is redrawn on the tick, and a finished game leaves no tick behind", () => {
  const h = open({ people: PAIR, draws: [...picks(2), ...twoBlueThenYellow] });
  until(h, () => playing(h), 90);
  h.elapse(1);
  const before = h.t.draws.length;
  h.elapse(2);
  assert.ok(h.t.draws.length - before >= 12, `${h.t.draws.length - before} draws in 2 seconds`);
  until(h, () => net.posts().length > 0, 150);
  until(h, () => line(h.host) === null, 60);
  h.elapse(15);
  const after = h.t.draws.length;
  h.elapse(5);
  assert.ok(h.t.draws.length - after <= 2, "back to a quiet floor");
});

test("a page hidden for less than a second still ends the game unrecorded, and the two who are still at the circle play a new one with a new id", async () => {
  const draws = [...picks(2), 0.99, ...Array.from({ length: 6 }, () => 0.1), 0.99, 0.1, 0.95];
  const h = open({ people: PAIR, draws });
  let ids = 0;
  h.t.state.gameId = () => `game-${(ids += 1)}`;
  until(h, () => playing(h), 90);
  h.elapse(4);
  h.t.state.visible = false;
  h.t.changed();
  h.t.flush();
  h.t.state.time = (h.t.state.time ?? 0) + 400;
  h.t.state.visible = true;
  h.t.changed();
  h.t.flush();
  until(h, () => net.posts().length > 0, 150);
  await settle();
  assert.equal(net.posts().length, 1);
  assert.equal(net.posts()[0].body!.payload.game_id, "game-2", "the first game was dropped, the second one is on record");
});

test("the ball is baked and drawn only while a game is on: its gold belt is in no picture before the game and in one during it", () => {
  const h = open({ people: PAIR, draws: [...picks(2), ...twoBlueThenYellow] });
  const gold = () => h.t.made.some((canvas) => canvas.calls.some((call) => call.name === "fillRect" && call.fill === BALL_GOLD));
  assert.equal(gold(), false);
  until(h, () => playing(h), 90, true);
  h.elapse(1, 100, true);
  assert.equal(gold(), true);
});
