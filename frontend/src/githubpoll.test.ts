import assert from "node:assert/strict";
import { test } from "node:test";

import { startGithubPoll } from "./githubpoll.ts";

function open() {
  const world = { reads: 0, visibility: "visible" as DocumentVisibilityState, connection: "live" as "live" | "reconnecting", tick: () => {}, returned: () => {} };
  const store = {
    get connection() {
      return world.connection;
    },
    refreshGithub: async () => void world.reads++,
  };
  const page = {
    get visibilityState() {
      return world.visibility;
    },
    addEventListener: (_: string, listener: unknown) => void (world.returned = listener as () => void),
  };
  startGithubPoll(store, page, (run) => void (world.tick = run));
  return world;
}

test("the pull requests are read on each tick while the page is seen and live", () => {
  const world = open();

  world.tick();
  world.tick();

  assert.equal(world.reads, 2);
});

test("a hidden or disconnected page reads nothing, and reads once on return", () => {
  const world = open();
  world.visibility = "hidden";
  world.tick();
  world.returned();
  world.visibility = "visible";
  world.connection = "reconnecting";
  world.tick();
  assert.equal(world.reads, 0);

  world.connection = "live";
  world.returned();
  assert.equal(world.reads, 1);
});
