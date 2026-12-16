import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Board, HireNeed } from "./api.ts";
import { decodeEvent } from "./events.ts";
import { deskLine, floorOf, type FloorView } from "./floormodel.ts";
import { Store } from "./store.ts";
import { boardOf, deskOf, inputOf, task, team } from "./testing/floorkit.ts";

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const builderNeed: HireNeed = { role: "builder", reason: "2 tasks are waiting for a builder.", tasks: [{ id: "t1", title: "A" }, { id: "t2", title: "B" }], candidates: ["dinesh", "bighead"] };
const reviewerNeed: HireNeed = { role: "reviewer", reason: "1 task is waiting for a reviewer.", tasks: [{ id: "t3", title: "C" }], candidates: ["gilfoyle"] };

const placedCount = (view: FloorView) => view.desks.reduce((total, desk) => total + desk.needs.length, 0) + view.you.length;

function storeWith(hires: HireNeed[] | undefined): Store {
  const store = new Store();
  store.setPersonas(roster);
  const board: Board = { ...boardOf([task("t1", { state: "ready" })]), hires };
  store.load(deskOf([]), null, { board, usage: {} as never, goals: [] });
  return store;
}

function viewOf(store: Store): FloorView {
  return floorOf(inputOf({ roster: store.roster, runs: store.runs, tasks: store.tasks, goals: store.goals ?? [], hires: store.hiresWaiting }));
}

test("a Hire need is one waiting item per role in the Inbox count and the nav badge", () => {
  assert.equal(storeWith(undefined).waitingCount, 0, "a board without hires is as before");
  assert.equal(storeWith([]).waitingCount, 0);
  assert.equal(storeWith([builderNeed]).waitingCount, 1, "two tasks, one role, one item");
  assert.equal(storeWith([builderNeed, reviewerNeed]).waitingCount, 2);
  assert.equal(storeWith([builderNeed, reviewerNeed]).attentionCount, 2);
});

test("the Floor places every Hire need on the host and agrees with the Inbox count", () => {
  for (const hires of [[], [builderNeed], [builderNeed, reviewerNeed]]) {
    const store = storeWith(hires);
    const view = viewOf(store);

    assert.equal(view.waiting, store.waitingCount, `${hires.length} needs: the Floor's waiting`);
    assert.equal(placedCount(view), store.waitingCount, `${hires.length} needs: every item sits on a desk or on You`);
  }
  const view = viewOf(storeWith([builderNeed, reviewerNeed]));
  const erlich = view.desks.find((desk) => desk.personaId === "erlich")!;
  assert.equal(erlich.state.kind, "needs_you");
  assert.deepEqual(erlich.needs.map((need) => need.key), ["hire:builder", "hire:reviewer"]);
  assert.equal(deskLine(erlich), "2 tasks are waiting for a builder, and 1 more");
});

test("persona.dismissed takes someone off the roster and persona.rehired puts them back, and each reads the board again for the Hire needs", async () => {
  const realWindow = (globalThis as { window?: unknown }).window;
  const realFetch = globalThis.fetch;
  const fetched: string[] = [];
  (globalThis as { window?: unknown }).window = globalThis;
  globalThis.fetch = (async (input: string | URL | Request) => {
    fetched.push(String(input));
    return new Response(JSON.stringify({ ...boardOf([]), as_of_seq: 500, hires: [reviewerNeed] }), { status: 200, headers: { "Content-Type": "application/json" } });
  }) as typeof fetch;
  try {
    const store = storeWith([builderNeed]);
    const at = "2026-12-02T12:00:00Z";

    store.ingest(decodeEvent({ seq: 100, type: "persona.dismissed", v: 1, at, data: { persona_id: "dinesh" } })!);
    assert.equal(store.personaOf("dinesh"), undefined);
    assert.equal(store.roster.length, roster.length - 1);
    store.ingest(decodeEvent({ seq: 101, type: "persona.rehired", v: 1, at, data: { persona_id: "dinesh", name: "Dinesh", role: "builder", custom: false } })!);
    assert.equal(store.personaOf("dinesh")?.name, "Dinesh");
    assert.equal(store.roster.length, roster.length);

    await new Promise((resolve) => setTimeout(resolve, 300));
    assert.ok(fetched.some((url) => url.endsWith("/snapshot/board")), "the board was read again");
    assert.deepEqual(store.hiresWaiting, [reviewerNeed]);
  } finally {
    (globalThis as { window?: unknown }).window = realWindow;
    globalThis.fetch = realFetch;
  }
});

test("task.review_waiting reads the board again so the reviewer Hire need reaches the page", async () => {
  const realWindow = (globalThis as { window?: unknown }).window;
  const realFetch = globalThis.fetch;
  const fetched: string[] = [];
  (globalThis as { window?: unknown }).window = globalThis;
  globalThis.fetch = (async (input: string | URL | Request) => {
    fetched.push(String(input));
    return new Response(JSON.stringify({ ...boardOf([]), as_of_seq: 500, hires: [reviewerNeed] }), { status: 200, headers: { "Content-Type": "application/json" } });
  }) as typeof fetch;
  try {
    const store = storeWith([]);
    const event = decodeEvent({ seq: 100, type: "task.review_waiting", v: 1, at: "2026-12-02T12:00:00Z", data: { task_id: "t1", commit: "abc", role: "reviewer" } });
    assert.ok(event);

    store.ingest(event);
    await new Promise((resolve) => setTimeout(resolve, 300));

    assert.ok(fetched.some((url) => url.endsWith("/snapshot/board")));
    assert.deepEqual(store.hiresWaiting, [reviewerNeed]);
    assert.equal(store.waitingCount, 1);
  } finally {
    (globalThis as { window?: unknown }).window = realWindow;
    globalThis.fetch = realFetch;
  }
});
