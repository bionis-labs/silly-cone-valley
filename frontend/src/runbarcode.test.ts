import assert from "node:assert/strict";
import { test } from "node:test";

import type { AnyEvent } from "./events.ts";
import { atEnd, Barcode, clampOffset, COLUMN_GAP, COLUMN_PITCH, COLUMN_WIDTH, dragOffset, followOffset, GAP_MS, KEY_COLUMNS, keyOffset, MAX_COLUMNS, maxOffset, partsOf, shownColumns, summaryOf, TRACK_PAD, trackWidth, trimmedOffset, verbOf } from "./runbarcode.ts";

const start = Date.parse("2026-12-15T10:00:00Z");
const stamp = (offsetMs: number) => new Date(start + offsetMs).toISOString();

const call = (seq: number, tool: string, extra: { input?: string; hash?: string; verdict?: string; after?: number } = {}): AnyEvent => ({
  seq,
  type: "tool.requested",
  v: 1,
  at: stamp(extra.after ?? seq * 1000),
  data: { run_id: "r1", tool_use_id: `t${seq}`, tool, input: extra.input ?? "{}", input_hash: extra.hash ?? `h${seq}`, verdict: extra.verdict ?? "allow", tier: "T0" },
});

const bash = (seq: number, command: string, hash = `h${seq}`) => call(seq, "Bash", { input: JSON.stringify({ command }), hash });

test("tools fall into the verbs, and a shell command that runs tests is its own verb", () => {
  assert.equal(verbOf("Read", "{}"), "read");
  assert.equal(verbOf("Grep", "{}"), "read");
  assert.equal(verbOf("Edit", "{}"), "edit");
  assert.equal(verbOf("Write", "{}"), "edit");
  assert.equal(verbOf("WebSearch", "{}"), "web");
  assert.equal(verbOf("mcp__scv__work_submit", "{}"), "other");
  assert.equal(verbOf("Bash", JSON.stringify({ command: "go test ./..." })), "tests");
  assert.equal(verbOf("Bash", JSON.stringify({ command: "cd app && npm run check" })), "tests");
  assert.equal(verbOf("Bash", JSON.stringify({ command: "go build ./..." })), "shell");
  assert.equal(verbOf("Bash", JSON.stringify({ command: "go test ./... | tail" })), "shell");
  assert.equal(verbOf("Bash", "not json"), "shell");
});

test("a column keeps its verb and a plain label, never the call's input", () => {
  const barcode = new Barcode();
  barcode.load([bash(1, "cat secrets.txt")]);

  assert.deepEqual(Object.keys(barcode.columns[0]).sort(), ["at", "kind", "label", "outcome", "repeat", "seq"]);
  assert.ok(!JSON.stringify(barcode.columns).includes("secrets"));
});

test("a denied call is its own column and a call waiting for the owner is none", () => {
  const barcode = new Barcode();
  barcode.load([call(1, "Read"), call(2, "Bash", { verdict: "deny" }), call(3, "Bash", { verdict: "ask" }), call(4, "Read", { verdict: "left_to_runtime" })]);

  assert.deepEqual(barcode.columns.map((column) => column.kind), ["read", "denied", "read"]);
});

test("the same tool with the same input hash in a row counts up, anything else starts again", () => {
  const barcode = new Barcode();
  barcode.load([call(1, "Read", { hash: "a" }), call(2, "Read", { hash: "a" }), call(3, "Read", { hash: "a" }), call(4, "Read", { hash: "b" }), call(5, "Edit", { hash: "b" }), call(6, "Read", { hash: "b" })]);

  assert.deepEqual(barcode.columns.map((column) => column.repeat), [1, 2, 3, 1, 1, 1]);
});

test("a repeat carries across a quiet gap", () => {
  const barcode = new Barcode();
  barcode.load([call(1, "Read", { hash: "a", after: 0 }), call(2, "Read", { hash: "a", after: GAP_MS + 5 })]);

  assert.deepEqual(barcode.columns.map((column) => [column.kind, column.repeat]), [["read", 1], ["gap", 1], ["read", 2]]);
});

test("a gap column is drawn once when a call comes after a minute of quiet, and not before", () => {
  const barcode = new Barcode();
  barcode.load([call(1, "Read", { after: 0 }), call(2, "Read", { after: GAP_MS - 1 }), call(3, "Read", { after: GAP_MS - 1 + GAP_MS })]);

  assert.deepEqual(barcode.columns.map((column) => column.kind), ["read", "read", "gap", "read"]);
});

test("events that arrive while the history loads are kept and the ones already read are not counted twice", () => {
  const barcode = new Barcode();
  assert.equal(barcode.add(call(3, "Edit")), false);
  assert.equal(barcode.add({ seq: 4, type: "run.ended", v: 1, at: stamp(0), data: { run_id: "r1", outcome: "done" } } as AnyEvent), false);
  barcode.load([call(1, "Read"), call(2, "Read")]);

  assert.deepEqual(barcode.columns.map((column) => column.seq), [1, 2, 3]);
  assert.equal(barcode.add(call(3, "Edit")), false);
  assert.equal(barcode.add(call(4, "Bash")), true);
  assert.equal(barcode.columns.length, 4);
});

test("a live event grows the strip by one column and moves nothing before it", () => {
  const barcode = new Barcode();
  barcode.load([call(1, "Read"), call(2, "Edit")]);
  const before = [...barcode.columns];
  barcode.add(call(3, "Bash"));

  assert.deepEqual(barcode.columns.slice(0, 2), before);
  assert.equal(barcode.columns.length, 3);
});

test("the spoken line counts every verb that was used and names the longest repeat", () => {
  const events: AnyEvent[] = [];
  let seq = 0;
  for (let i = 0; i < 20; i++) events.push(call(++seq, "Read"));
  for (let i = 0; i < 12; i++) events.push(call(++seq, "Edit"));
  for (let i = 0; i < 8; i++) events.push(bash(++seq, "ls"));
  for (let i = 0; i < 3; i++) events.push(bash(++seq, "go test ./..."));
  for (let i = 0; i < 2; i++) events.push(call(++seq, "Bash", { verdict: "deny" }));
  const barcode = new Barcode();
  barcode.load(events);

  assert.equal(summaryOf(barcode.columns), "45 calls, 20 reads, 12 edits, 8 shell, 3 tests, 2 denied");

  const thrash = new Barcode();
  thrash.load([call(1, "Read", { hash: "x" }), call(2, "Read", { hash: "x" }), call(3, "Read", { hash: "x" })]);
  assert.equal(summaryOf(thrash.columns), "3 calls, 3 reads, longest repeat 3");
});

test("the line says one call in the singular and says so when there is none", () => {
  const barcode = new Barcode();
  barcode.load([call(1, "Edit")]);
  assert.equal(summaryOf(barcode.columns), "1 call, 1 edit");
  assert.equal(summaryOf([]), "No tool calls yet");
  assert.deepEqual(partsOf([]), [{ verb: null, text: "No tool calls yet" }]);
});

test("a gap is not a call in the count", () => {
  const barcode = new Barcode();
  barcode.load([call(1, "Read", { after: 0 }), call(2, "Read", { after: GAP_MS * 3 })]);

  assert.equal(summaryOf(barcode.columns), "2 calls, 2 reads");
});

test("only the latest columns are drawn once a run is very long", () => {
  const barcode = new Barcode();
  barcode.load(Array.from({ length: MAX_COLUMNS + 50 }, (_, i) => call(i + 1, "Read")));

  const shown = shownColumns(barcode.columns);
  assert.equal(shown.length, MAX_COLUMNS);
  assert.equal(shown.at(-1)?.seq, MAX_COLUMNS + 50);
});

test("the track is as wide as its columns, padded at both ends, and an empty one has no width", () => {
  assert.equal(trackWidth(0), 0);
  assert.equal(trackWidth(1), TRACK_PAD * 2 + COLUMN_WIDTH);
  assert.equal(trackWidth(10), TRACK_PAD * 2 + 10 * COLUMN_PITCH - COLUMN_GAP);
});

test("a track that fits its viewport never pans, and one that does not pans by exactly the overflow", () => {
  assert.equal(maxOffset(10, 1000), 0);
  assert.equal(clampOffset(50, 10, 1000), 0);
  assert.equal(maxOffset(100, 500), trackWidth(100) - 500);
  assert.equal(clampOffset(-20, 100, 500), 0);
  assert.equal(clampOffset(9999, 100, 500), maxOffset(100, 500));
  assert.equal(atEnd(maxOffset(100, 500), 100, 500), true);
  assert.equal(atEnd(maxOffset(100, 500) - 20, 100, 500), false);
  assert.equal(atEnd(0, 10, 1000), true);
});

test("dragging right shows earlier columns, dragging left later ones, and both stop at the ends", () => {
  const start = { offset: 200, x: 400 };
  assert.equal(dragOffset(start, 450, 100, 500), 150);
  assert.equal(dragOffset(start, 350, 100, 500), 250);
  assert.equal(dragOffset(start, 9999, 100, 500), 0);
  assert.equal(dragOffset(start, -9999, 100, 500), maxOffset(100, 500));
});

test("following sticks to the newest column and pans to wherever the owner left it otherwise", () => {
  assert.equal(followOffset(true, 10, 100, 500), maxOffset(100, 500));
  assert.equal(followOffset(true, 10, 120, 500), maxOffset(120, 500));
  assert.equal(followOffset(false, 10, 120, 500), 10);
  assert.equal(followOffset(false, 99999, 120, 500), maxOffset(120, 500));
});

test("columns trimmed from the front move the offset by their width", () => {
  assert.equal(trimmedOffset(100, 2), 100 - 2 * COLUMN_PITCH);
});

test("arrows pan by a few columns, Home and End jump, and any other key is not ours", () => {
  const count = 200;
  const viewport = 500;
  assert.equal(keyOffset("ArrowRight", 0, count, viewport), KEY_COLUMNS * COLUMN_PITCH);
  assert.equal(keyOffset("ArrowLeft", 10, count, viewport), 0);
  assert.equal(keyOffset("End", 0, count, viewport), maxOffset(count, viewport));
  assert.equal(keyOffset("ArrowRight", maxOffset(count, viewport), count, viewport), maxOffset(count, viewport));
  assert.equal(keyOffset("Home", 300, count, viewport), 0);
  assert.equal(keyOffset("a", 0, count, viewport), null);
  assert.equal(keyOffset("Tab", 0, count, viewport), null);
});

test("a call keeps its tool and input apart from the column, and its output arrives when it completes", () => {
  const barcode = new Barcode();
  barcode.load([bash(1, "go test ./...")]);
  const [column] = barcode.columns;
  assert.deepEqual(barcode.detailOf(column!), { tool: "Bash", input: JSON.stringify({ command: "go test ./..." }), output: "" });
  const done = { seq: 2, type: "tool.completed", v: 1, at: stamp(2000), data: { run_id: "r1", tool_use_id: "t1", is_error: false, size: 7, preview: "ok  main" } } as AnyEvent;
  barcode.add(done);
  assert.equal(barcode.detailOf(column!)!.output, "ok  main");
  assert.equal("input" in column!, false);
});
