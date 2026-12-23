import assert from "node:assert/strict";
import { test } from "node:test";

import type { CityWork, Site } from "./citysites.ts";
import { ASK_EVERY_MS, followCityWork, IDLE_ASK_MS, needsRescan } from "./citywork.ts";

const site = (path: string, over: Partial<Site> = {}): Site => ({ root: "repo", path, change: "changed", phase: "building", size: 1, taskId: "t", goalId: "", personaId: "", ...over });
const work = (commit: string, ...sites: Site[]): CityWork => ({ roots: [{ id: "repo", commit, truncated: false, sites }] });

test("a rescan is needed when a commit moves or a folder loses a site, and not otherwise", () => {
  assert.equal(needsRescan(null, work("a")), false);
  assert.equal(needsRescan(work("a"), work("b")), true);
  assert.equal(needsRescan(work("", site("x")), work("")), true);
  assert.equal(needsRescan(work("a", site("x")), work("a")), false);
  assert.equal(needsRescan(work("a"), work("")), false);
  assert.equal(needsRescan(work(""), work("b")), false);
  assert.equal(needsRescan(work(""), work("", site("x"))), false);
});

function follower(answers: (CityWork | null | Error)[]) {
  let clock = 0;
  let open = true;
  const timers: { due: number; run: () => void }[] = [];
  const asked: number[] = [];
  const got: CityWork[] = [];
  let release: (() => void) | null = null;
  let held = false;
  const handle = followCityWork({
    ask: async () => {
      asked.push(clock);
      const next = answers.length > 1 ? answers.shift()! : answers[0];
      if (held) await new Promise<void>((resolve) => (release = resolve));
      if (next instanceof Error) throw next;
      return next;
    },
    now: () => clock,
    later: (run, ms) => {
      const timer = { due: clock + ms, run };
      timers.push(timer);
      return () => void (timers.includes(timer) && timers.splice(timers.indexOf(timer), 1));
    },
    open: () => open,
    got: (answer) => got.push(answer),
  });
  const flush = () => new Promise((resolve) => setTimeout(resolve, 0));
  const pass = async (ms: number) => {
    const end = clock + ms;
    await flush();
    for (;;) {
      const next = timers.filter((timer) => timer.due <= end).sort((a, b) => a.due - b.due)[0];
      if (next === undefined) break;
      timers.splice(timers.indexOf(next), 1);
      clock = next.due;
      next.run();
      await flush();
    }
    clock = end;
  };
  return { handle, asked, got, timers, pass, setOpen: (value: boolean) => (open = value), hold: () => (held = true), release: async () => (release?.(), flush()) };
}

test("it asks at the start, and five pokes in a second make one more ask three seconds later", async () => {
  const f = follower([work("a")]);
  await f.pass(0);
  assert.deepEqual(f.asked, [0]);
  for (let i = 0; i < 5; i++) {
    await f.pass(200);
    f.handle.poke();
  }
  await f.pass(10_000);
  assert.deepEqual(f.asked, [0, ASK_EVERY_MS]);
});

test("with a site it asks again each minute, with none it does not", async () => {
  const busy = follower([work("a", site("x"))]);
  await busy.pass(IDLE_ASK_MS * 2);
  assert.deepEqual(busy.asked, [0, IDLE_ASK_MS, IDLE_ASK_MS * 2]);
  const idle = follower([work("a")]);
  await idle.pass(IDLE_ASK_MS * 3);
  assert.deepEqual(idle.asked, [0]);
});

test("nothing is asked while closed, and one ask when it is open again", async () => {
  const f = follower([work("a", site("x"))]);
  await f.pass(0);
  f.setOpen(false);
  f.handle.poke();
  await f.pass(IDLE_ASK_MS * 3);
  assert.deepEqual(f.asked, [0]);
  f.setOpen(true);
  f.handle.poke();
  await f.pass(1000);
  assert.equal(f.asked.length, 2);
});

test("a failed ask hands on nothing and the minute ask tries again", async () => {
  const f = follower([new Error("500"), null, work("a")]);
  await f.pass(IDLE_ASK_MS * 2);
  assert.deepEqual(f.asked, [0, IDLE_ASK_MS, IDLE_ASK_MS * 2]);
  assert.deepEqual(f.got, [work("a")]);
});

test("a poke during an ask is asked after it, never alongside", async () => {
  const f = follower([work("a")]);
  await f.pass(0);
  f.hold();
  await f.pass(ASK_EVERY_MS);
  f.handle.poke();
  await f.pass(0);
  f.handle.poke();
  await f.pass(ASK_EVERY_MS * 3);
  assert.equal(f.asked.length, 2);
  await f.release();
  await f.pass(0);
  assert.equal(f.asked.length, 3);
});

test("an answer that arrives after stop is dropped", async () => {
  const f = follower([work("a", site("x"))]);
  await f.pass(0);
  f.hold();
  f.handle.poke();
  await f.pass(ASK_EVERY_MS);
  assert.equal(f.asked.length, 2);
  f.handle.stop();
  await f.release();
  assert.equal(f.got.length, 1);
  assert.equal(f.timers.length, 0);
});

test("an unreadable checkout keeps the finished files and the commit of the last answer", async () => {
  const done = site("done", { phase: "done" });
  const over = site("over", { phase: "done" });
  const f = follower([work("a", done, over), work("", site("over"))]);
  await f.pass(IDLE_ASK_MS);
  assert.deepEqual(f.got[1], work("a", site("over"), done));
});

test("the two events of coming back are one ask, at once or after the three seconds", async () => {
  for (const since of [ASK_EVERY_MS * 2, 1000]) {
    const f = follower([work("a")]);
    await f.pass(0);
    f.setOpen(false);
    f.handle.pause();
    await f.pass(since);
    f.setOpen(true);
    f.handle.resume();
    f.handle.resume();
    await f.pass(IDLE_ASK_MS);
    assert.equal(f.asked.length, 2, `${since}`);
  }
});

test("hiding leaves no timer and a poke while hidden makes none", async () => {
  const f = follower([work("a", site("x"))]);
  await f.pass(0);
  f.setOpen(false);
  f.handle.pause();
  assert.equal(f.timers.length, 0);
  f.handle.poke();
  assert.equal(f.timers.length, 0);
});

test("an ask that ends while hidden waits for nothing", async () => {
  const f = follower([work("a", site("x"))]);
  f.hold();
  await f.pass(0);
  await f.release();
  f.hold();
  await f.pass(IDLE_ASK_MS);
  f.setOpen(false);
  f.handle.pause();
  await f.release();
  assert.equal(f.timers.length, 0);
});

test("asking now does not wait for the three seconds, and is over when the answer is in", async () => {
  const f = follower([work("a"), work("b")]);
  await f.pass(100);
  await f.handle.now();
  assert.deepEqual(f.asked, [0, 100]);
  assert.equal(f.got.length, 2);
});
