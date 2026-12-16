import assert from "node:assert/strict";
import { test } from "node:test";

import { CHEER_FLIP, pushWaiting, reactionFrame, reactionOf } from "./floorreact.ts";
import type { Desk, Need } from "./floormodel.ts";
import { OWNER_POSES } from "./voxelowner.ts";

const need = (key: string): Need => ({ key, text: "", href: "", source: "app" });
const seat = (...keys: string[]) => ({ desks: [{ needs: keys.map(need) } as Desk], you: [] as Need[] });

test("only a confirmation or a goal's push waits as a push", () => {
  assert.equal(pushWaiting(seat("confirmation:c1")), true);
  assert.equal(pushWaiting(seat("goal:g1:ship")), true);
  assert.equal(pushWaiting({ desks: [], you: [need("confirmation:c2")] }), true);
  assert.equal(pushWaiting(seat("ask:a1", "goal:g1:plan", "card:x", "task:t")), false);
  assert.equal(pushWaiting(seat()), false);
});

test("a shipped goal wins over a waiting push, a waiting push over a high stack, and a low stack does nothing", () => {
  const shipped = { what: "goal" as const };
  assert.equal(reactionOf({ push: true, level: "full", shipped })!.kind, "cheer");
  assert.equal(reactionOf({ push: true, level: "full", shipped: null })!.kind, "lookup");
  assert.equal(reactionOf({ push: false, level: "high", shipped: null })!.kind, "slump");
  assert.equal(reactionOf({ push: false, level: "full", shipped: null })!.kind, "slump");
  assert.equal(reactionOf({ push: false, level: "mid", shipped: null }), null);
  assert.equal(reactionOf({ push: false, level: null, shipped: null }), null);
});

test("each reaction says what the figure is doing in one sentence", () => {
  assert.equal(reactionOf({ push: true, level: null, shipped: null })!.words, "You are looking up: a push is waiting.");
  assert.equal(reactionOf({ push: false, level: "high", shipped: null })!.words, "You are slumped: the usage stack is high.");
  assert.equal(reactionOf({ push: false, level: null, shipped: { what: "goal" } })!.words, "You are cheering: a goal was pushed.");
});

test("a cheer flips its two poses twice a second from the start, the others hold one pose, and every pose exists", () => {
  const cheer = reactionOf({ push: false, level: null, shipped: { what: "goal" } })!;
  assert.deepEqual([0, CHEER_FLIP - 0.01, CHEER_FLIP, CHEER_FLIP * 2].map((s) => reactionFrame(cheer, s).pose), ["cheer0", "cheer0", "cheer1", "cheer0"]);
  const look = reactionOf({ push: true, level: null, shipped: null })!;
  const slump = reactionOf({ push: false, level: "high", shipped: null })!;
  assert.deepEqual([0, 3, 9].map((s) => reactionFrame(look, s)), Array(3).fill({ pose: "lookup", heading: 0 }));
  assert.equal(reactionFrame(slump, 5).pose, "slump");
  for (const frame of [reactionFrame(cheer, 0), reactionFrame(cheer, 1), reactionFrame(look, 0), reactionFrame(slump, 0)]) assert.ok(OWNER_POSES.includes(frame.pose as never));
});
