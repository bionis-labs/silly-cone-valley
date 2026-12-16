import assert from "node:assert/strict";
import { test } from "node:test";

import type { AnyEvent } from "./events.ts";
import { Store } from "./store.ts";
import { boardOf, deskOf, run, team } from "./testing/floorkit.ts";
import { installPage } from "./testing/pageenv.ts";

const page = installPage();

const call = (seq: number, tool: string, runId = "r1"): AnyEvent =>
  ({ seq, type: "tool.requested", v: 1, at: "2026-12-15T10:00:00Z", data: { run_id: runId, tool_use_id: `t${seq}`, tool, input: "{}", input_hash: `h${seq}`, verdict: "allow", tier: "T0" } }) as AnyEvent;

function storeWith(): Store {
  const store = new Store();
  store.setPersonas(team("dinesh\tDinesh\tbuilder"));
  store.load(deskOf([run("r1", "dinesh")]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  return store;
}

test("the barcode of a run is read in pages only when asked for, and a live call grows it with no second read", async () => {
  const store = storeWith();
  const pages = [
    { events: [call(1, "Read"), call(2, "Edit")], next_after: 2, more: true },
    { events: [call(3, "Bash")], next_after: 3, more: false },
  ];
  page.reset({ "/api/v1/snapshot/run/r1": () => ({ status: 200, body: { run: run("r1", "dinesh"), ...pages.shift() } }) });

  assert.equal(page.calls.length, 0);
  const barcode = store.barcodeFor("r1");
  assert.equal(store.barcodeFor("r1"), barcode);
  await page.settle();

  assert.equal(page.calls.length, 2);
  assert.ok(barcode.isLoaded);
  assert.deepEqual(barcode.columns.map((column) => column.kind), ["read", "edit", "shell"]);

  store.ingest(call(4, "Grep"));
  store.ingest(call(4, "Grep"));
  store.ingest(call(5, "Read", "someone-else"));

  assert.deepEqual(barcode.columns.map((column) => column.kind), ["read", "edit", "shell", "read"]);
  assert.equal(page.calls.length, 2);
});

test("a run whose history cannot be read is asked for again on the next look", async () => {
  const store = storeWith();
  page.reset({ "/api/v1/snapshot/run/r1": () => ({ status: 500, body: { error: "no" } }) });
  const first = store.barcodeFor("r1");
  await page.settle();

  assert.notEqual(store.barcodeFor("r1"), first);
});
