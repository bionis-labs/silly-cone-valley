import assert from "node:assert/strict";
import { test } from "node:test";

import { startOwnerColours } from "./ownercolours.ts";
import { createPrefs } from "./prefs.ts";

function rig(stored: Record<string, string> = {}) {
  const listeners: (() => void)[] = [];
  const engine = {
    connection: "connecting",
    can: () => true,
    subscribe: (listener: () => void) => (listeners.push(listener), () => {}),
  };
  const kept = new Map(Object.entries(stored));
  const prefs = createPrefs(() => ({ getItem: (key) => kept.get(key) ?? null, setItem: (key, value) => void kept.set(key, value) }));
  const sent: string[] = [];
  const answers: Promise<unknown>[] = [];
  const go = () => {
    engine.connection = "live";
    for (const listener of listeners) listener();
  };
  startOwnerColours(engine, prefs, (primary, accent, theme) => {
    sent.push(`${primary} ${accent} ${theme}`);
    return answers.shift() ?? Promise.resolve();
  });
  return { prefs, sent, go, answers };
}

test("the picked pair is sent once the engine is live, and again only when it changes", () => {
  const { prefs, sent, go } = rig({ "scv.preferences": JSON.stringify({ primary: "#e8590c", accent: "#3be3ff" }) });
  assert.deepEqual(sent, []);

  go();
  go();
  prefs.set({ theme: "night" });
  prefs.set({ primary: "#0b7285" });

  assert.deepEqual(sent, ["#e8590c #3be3ff system", "#e8590c #3be3ff night", "#0b7285 #3be3ff night"]);
});

test("a browser nobody set colours in never overwrites them, but going back to the default is sent", () => {
  const { prefs, sent, go } = rig();

  go();
  assert.deepEqual(sent, []);

  prefs.set({ primary: "#e8590c" });
  prefs.set({ primary: "#1f6fc9" });

  assert.deepEqual(sent, ["#e8590c #3be3ff system", "#1f6fc9 #3be3ff system"]);
});

test("a pair the engine did not take is sent again at the next change on the page", async (t) => {
  t.mock.method(console, "error", () => {});
  const { sent, go, answers } = rig({ "scv.preferences": JSON.stringify({ primary: "#e8590c" }) });
  answers.push(Promise.reject(new Error("no")));

  go();
  await new Promise((resolve) => setImmediate(resolve));
  go();

  assert.deepEqual(sent, ["#e8590c #3be3ff system", "#e8590c #3be3ff system"]);
});
