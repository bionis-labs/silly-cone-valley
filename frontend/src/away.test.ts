import assert from "node:assert/strict";
import { test } from "node:test";

import { HEARTBEAT_MS, startAway, type AwayEnv } from "./away.ts";
import { AWAY_GAP_MS, type AwayInput } from "./awaymodel.ts";
import { memoryPrefs } from "./testing/prefskit.ts";
import { task } from "./testing/floorkit.ts";

const start = Date.parse("2026-12-15T12:00:00Z");
const hour = 60 * 60 * 1000;

function world(options: { lastSeen?: number; visible?: boolean; ready?: boolean } = {}) {
  const { prefs } = memoryPrefs(options.lastSeen === undefined ? {} : { lastSeen: options.lastSeen });
  const state = { now: start, visible: options.visible ?? true, ready: options.ready ?? true };
  const listeners = new Map<string, () => void>();
  const timers = new Set<{ ms: number; run: () => void }>();
  const facts: Omit<AwayInput, "since" | "until"> = {
    tasks: [task("t1", { state: "done", persona_id: "dinesh", state_since: new Date(start - hour).toISOString() })],
    asks: [], rooms: [], goals: [], nameOf: () => "Dinesh",
  };
  const env: AwayEnv = {
    now: () => state.now,
    visible: () => state.visible,
    listen: (type, listener) => void listeners.set(type, listener),
    every: (ms, run) => {
      const timer = { ms, run };
      timers.add(timer);
      return () => void timers.delete(timer);
    },
    read: () => (state.ready ? facts : null),
  };
  return {
    prefs, state, timers, facts,
    watch: startAway(prefs, env),
    fire: (type: "visibilitychange" | "pagehide") => listeners.get(type)!(),
  };
}

test("the first launch shows nothing and stamps the time", () => {
  const w = world();
  assert.equal(w.watch.current(), null);
  assert.equal(w.prefs.get().lastSeen, start);
});

test("a return after the gap says what happened once, a shorter gap says nothing", () => {
  const away = world({ lastSeen: start - 3 * hour });
  assert.equal(away.watch.current()?.text, "Dinesh finished a task.");
  assert.equal(away.prefs.get().lastSeen, start);
  assert.equal(world({ lastSeen: start - AWAY_GAP_MS + 1 }).watch.current(), null);
});

test("the facts wait for the store, then are fixed at that moment", () => {
  const w = world({ lastSeen: start - 3 * hour, ready: false });
  assert.equal(w.watch.current(), null);
  w.state.ready = true;
  w.watch.refresh();
  assert.equal(w.watch.current()?.lines.length, 1);
  w.facts.tasks = [...w.facts.tasks, task("t2", { state: "done", persona_id: "dinesh", state_since: new Date(start + 1000).toISOString() })];
  w.watch.refresh();
  assert.equal(w.watch.current()?.text, "Dinesh finished a task.");
});

test("a return with nothing to say shows nothing", () => {
  const quiet = world({ lastSeen: start - 30 * hour, ready: false });
  quiet.facts.tasks.length = 0;
  quiet.state.ready = true;
  quiet.watch.refresh();
  assert.equal(quiet.watch.current(), null);
});

test("dismissing closes it for the toast and the strip, and a toast or announcement is claimed once", () => {
  const w = world({ lastSeen: start - 3 * hour });
  let told = 0;
  w.watch.subscribe(() => void (told += 1));
  assert.ok(w.watch.claimToast());
  assert.equal(w.watch.claimToast(), null);
  assert.equal(w.watch.claimAnnouncement(), "While you were away. Dinesh finished a task.");
  assert.equal(w.watch.claimAnnouncement(), null);
  assert.ok(w.watch.current());
  w.watch.dismiss();
  w.watch.dismiss();
  assert.equal(w.watch.current(), null);
  assert.equal(told, 1);
});

test("hiding the window stamps the time, and showing it after the gap is a new return", () => {
  const w = world();
  w.state.now = start + 1000;
  w.state.visible = false;
  w.fire("visibilitychange");
  assert.equal(w.prefs.get().lastSeen, start + 1000);
  assert.equal(w.timers.size, 0);
  w.state.now = start + 1000 + 4 * hour;
  w.facts.tasks = [task("t9", { state: "done", persona_id: "dinesh", state_since: new Date(start + 2 * hour).toISOString() })];
  w.state.visible = true;
  w.fire("visibilitychange");
  assert.equal(w.watch.current()?.text, "Dinesh finished a task.");
  assert.equal(w.prefs.get().lastSeen, w.state.now);
});

test("the heartbeat runs only while visible and keeps the stamp fresh", () => {
  const w = world();
  assert.deepEqual([...w.timers].map((timer) => timer.ms), [HEARTBEAT_MS]);
  w.state.now += HEARTBEAT_MS;
  [...w.timers][0]!.run();
  assert.equal(w.prefs.get().lastSeen, start + HEARTBEAT_MS);
  w.state.visible = false;
  w.fire("visibilitychange");
  assert.equal(w.timers.size, 0);
  w.state.visible = true;
  w.fire("visibilitychange");
  assert.equal(w.timers.size, 1);
});

test("a sleep that never hid the window is still a return at the next beat", () => {
  const w = world();
  w.state.now += 5 * hour;
  w.facts.tasks = [task("t9", { state: "done", persona_id: "dinesh", state_since: new Date(start + hour).toISOString() })];
  [...w.timers][0]!.run();
  assert.equal(w.watch.current()?.text, "Dinesh finished a task.");
});

test("closing the page stamps the time, and a window that starts hidden still checks the gap", () => {
  const w = world({ lastSeen: start - 3 * hour, visible: false });
  assert.ok(w.watch.current());
  assert.equal(w.timers.size, 0);
  w.state.now += 10;
  w.fire("pagehide");
  assert.equal(w.prefs.get().lastSeen, start + 10);
});
