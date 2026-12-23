import assert from "node:assert/strict";
import { test } from "node:test";

import { Store } from "./store.ts";
import { boardOf, deskOf, run } from "./testing/floorkit.ts";
import { installPage } from "./testing/pageenv.ts";
import { watchLive } from "./views/shared.ts";

installPage();
const desk = () => deskOf([run("r1", "erlich")]);
const work = { board: boardOf([]), usage: {} as never, goals: [] };

test("a reload drops the streamed preview, because the event that would have ended it is not replayed", () => {
  const store = new Store();
  store.load(desk(), null, work);
  store.appendLive("r1", "half a reply", "2026-12-23T00:03:45.301Z");

  store.load(desk(), null, work);

  assert.equal(store.liveTextOf("r1"), "");
});

const said = { seq: 2, type: "run.message" as const, v: 1, at: "2026-12-23T00:03:45.358619Z", data: { run_id: "r1", role: "assistant", text: "a whole reply" } };

test("a piece of preview that arrives after its finished message is dropped, and the next message's pieces still show", () => {
  const store = new Store();
  store.load(desk(), null, work);

  store.ingest(said);
  store.appendLive("r1", "a whole reply", "2026-12-23T00:03:45.301Z");
  assert.equal(store.liveTextOf("r1"), "");

  store.appendLive("r1", "the next", "2026-12-23T00:03:47.5Z");
  assert.equal(store.liveTextOf("r1"), "the next");
});

test("a reload reopens the preview stream, so pieces still queued on the old one are thrown away", () => {
  const opened: FakeSource[] = [];
  class FakeSource {
    static readonly CLOSED = 2;
    readyState = 1;
    constructor() {
      opened.push(this);
    }
    addEventListener() {}
    close() {
      this.readyState = FakeSource.CLOSED;
    }
  }
  (globalThis as { EventSource?: unknown }).EventSource = FakeSource;
  const store = new Store();
  store.load(desk(), null, work);
  const watch = watchLive(store);

  watch.watch("r1");
  watch.watch("r1");
  assert.equal(opened.length, 1);

  store.load(desk(), null, work);
  watch.watch("r1");

  assert.deepEqual(opened.map((source) => source.readyState), [FakeSource.CLOSED, 1]);
});
