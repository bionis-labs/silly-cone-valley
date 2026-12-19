import assert from "node:assert/strict";
import { test } from "node:test";

import type { Appearance } from "./api.ts";
import { lookOf, startRemoteLook } from "./mobilelook.ts";
import { createPrefs } from "./prefs.ts";

const orangeNight: Appearance = { set: true, primary: "#E8590C", accent: "#12b886", theme: "night" };

function rig(answer: () => Promise<Appearance>) {
  const listeners: (() => void)[] = [];
  const engine = { connection: "connecting", subscribe: (listener: () => void) => (listeners.push(listener), () => {}) };
  const kept = new Map<string, string>();
  const prefs = createPrefs(() => ({ getItem: (key) => kept.get(key) ?? null, setItem: (key, value) => void kept.set(key, value) }));
  let asked = 0;
  startRemoteLook(engine, prefs, () => (asked += 1, answer()));
  const to = (state: string) => {
    engine.connection = state;
    for (const listener of listeners) listener();
  };
  return { prefs, to, asked: () => asked };
}

const settle = () => new Promise((resolve) => setImmediate(resolve));

test("a look the Remote has set is taken as colours and theme, with the hex in lower case", () => {
  assert.deepEqual(lookOf(orangeNight), { primary: "#e8590c", accent: "#12b886", theme: "night" });
});

test("a Remote with no look, or one this page cannot read, changes nothing", () => {
  assert.equal(lookOf({ set: false, primary: "", accent: "", theme: "system" }), null);
  assert.equal(lookOf({ ...orangeNight, primary: "orange" }), null);
  assert.equal(lookOf({ ...orangeNight, theme: "dark" }), null);
});

test("the look is fetched when the page goes live, once per connection, and applied to the preferences", async () => {
  const { prefs, to, asked } = rig(() => Promise.resolve(orangeNight));

  to("connecting");
  to("live");
  to("live");
  await settle();

  assert.equal(asked(), 1);
  assert.equal(prefs.get().primary, "#e8590c");
  assert.equal(prefs.get().theme, "night");

  to("reconnecting");
  to("live");
  assert.equal(asked(), 2);
});

test("a Remote that cannot be read leaves the colours as they were", async (t) => {
  t.mock.method(console, "error", () => {});
  const { prefs, to } = rig(() => Promise.reject(new Error("down")));
  const before = prefs.get();

  to("live");
  await settle();

  assert.deepEqual(prefs.get(), before);
});
