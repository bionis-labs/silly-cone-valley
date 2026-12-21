import assert from "node:assert/strict";
import { test } from "node:test";

import { ApiError, fetchSnoozes, snoozeNeed, wakeNeed } from "./api.ts";
import { installPage } from "./testing/pageenv.ts";

const page = installPage();

test("snoozing sends need.snooze with the key and the choice, under the key it was given", async () => {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }) });

  await snoozeNeed("approval:a1", "four_hours", "snooze-key");

  assert.deepEqual(page.commands().map((call) => ({ body: JSON.parse(call.body), key: call.key })), [{ body: { type: "need.snooze", payload: { key: "approval:a1", for: "four_hours" } }, key: "snooze-key" }]);
});

test("waking sends need.wake with the key", async () => {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }) });

  await wakeNeed("ask:q1", "wake-key");

  assert.deepEqual(page.commands().map((call) => JSON.parse(call.body)), [{ type: "need.wake", payload: { key: "ask:q1" } }]);
});

test("a refusal keeps the engine's sentence", async () => {
  page.reset({ "/api/v1/commands": () => ({ status: 409, body: { error: { code: "conflict", message: "that is not waiting for you now" } } }) });

  await assert.rejects(snoozeNeed("task:t1", "hour"), (error) => error instanceof ApiError && error.status === 409 && error.message === "that is not waiting for you now");
});

test("the snapshot of snoozes comes back as the engine sent it", async () => {
  const wire = { as_of_seq: 7, snoozes: [{ key: "hire:qa", until: "2026-12-21T16:00:00Z" }] };
  page.reset({ "/api/v1/snapshot/snoozes": () => ({ status: 200, body: wire }) });

  assert.deepEqual(await fetchSnoozes(), wire);
});
