import assert from "node:assert/strict";
import { test } from "node:test";

import type { TaskPage } from "./api.ts";
import { createReplayLoader, FETCH_CAP, type Wanted } from "./replayload.ts";

const page = (): TaskPage => ({ task: {} as TaskPage["task"], receipts: [], events: [{ seq: 1, type: "task.ready", v: 1, at: "2026-12-14T14:00:00Z", data: { task_id: "t" } }], next_after: 0, more: false });
const wanted = (count: number, version = "v1"): Wanted[] => Array.from({ length: count }, (_, index) => ({ taskId: `t${index}`, room: `r${index}`, version }));

function harness() {
  const waiting: { taskId: string; resolve: (page: TaskPage) => void; reject: (error: Error) => void }[] = [];
  let open = 0;
  let peak = 0;
  let changes = 0;
  const loader = createReplayLoader({
    fetch: (taskId) =>
      new Promise<TaskPage>((resolve, reject) => {
        open++;
        peak = Math.max(peak, open);
        waiting.push({ taskId, resolve: (value) => (open--, resolve(value)), reject: (error) => (open--, reject(error)) });
      }),
    changed: () => void changes++,
  });
  const settle = () => new Promise((resolve) => setTimeout(resolve, 0));
  return { loader, waiting, peak: () => peak, changes: () => changes, settle };
}

test("never more than four reads at once, and the progress counts the tasks read so far", async () => {
  const { loader, waiting, peak, settle } = harness();
  loader.sync(wanted(12));
  assert.equal(waiting.length, FETCH_CAP);
  assert.deepEqual(loader.progress(), { done: 0, total: 12, failed: 0 });

  for (let round = 0; round < 12; round++) {
    waiting.shift()?.resolve(page());
    await settle();
  }
  assert.equal(peak(), FETCH_CAP);
  assert.deepEqual(loader.progress(), { done: 12, total: 12, failed: 0 });
  assert.equal(loader.facts().length, 12);
  assert.equal(loader.facts()[0].events.length, 1);
});

test("a failed read is counted once and not asked again until the task changes", async () => {
  const { loader, waiting, settle } = harness();
  loader.sync(wanted(1));
  waiting.shift()?.reject(new Error("gone"));
  await settle();
  assert.deepEqual(loader.progress(), { done: 1, total: 1, failed: 1 });
  loader.sync(wanted(1));
  assert.equal(waiting.length, 0);
  loader.sync(wanted(1, "v2"));
  assert.equal(waiting.length, 1);
  waiting.shift()?.resolve(page());
  await settle();
  assert.deepEqual(loader.progress(), { done: 1, total: 1, failed: 0 });
});

test("a refresh reads only the tasks whose version changed, and keeps the old facts while it does", async () => {
  const { loader, waiting, settle } = harness();
  loader.sync(wanted(3));
  for (let round = 0; round < 3; round++) {
    waiting.shift()?.resolve(page());
    await settle();
  }
  const list = wanted(3);
  list[1] = { ...list[1], version: "v2" };
  loader.sync(list);
  assert.deepEqual(waiting.map((item) => item.taskId), ["t1"]);
  assert.equal(loader.facts().length, 3);
  assert.equal(loader.progress().done, 3);
});

test("a version that changes while a read is in flight is read again afterwards", async () => {
  const { loader, waiting, settle } = harness();
  loader.sync(wanted(1));
  loader.sync(wanted(1, "v2"));
  assert.equal(waiting.length, 1);
  waiting.shift()?.resolve(page());
  await settle();
  assert.equal(waiting.length, 1);
});

test("a task that leaves the list is forgotten, and nothing is reported after destroy", async () => {
  const { loader, waiting, changes, settle } = harness();
  loader.sync(wanted(2));
  loader.sync(wanted(1));
  assert.equal(loader.progress().total, 1);
  loader.destroy();
  const before = changes();
  waiting.shift()?.resolve(page());
  await settle();
  assert.equal(changes(), before);
});
