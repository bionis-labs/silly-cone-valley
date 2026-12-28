import assert from "node:assert/strict";
import { test } from "node:test";

import type { AnyEvent } from "./events.ts";
import { onHostChange } from "./hostchange.ts";

const run_id = "r1";
const at = "2026-12-28T12:00:00Z";
const asked = (seq: number, id: string, tool: string): AnyEvent => ({ seq, type: "tool.requested", v: 1, at, data: { run_id, tool_use_id: id, tool, input: "{}", input_hash: "h", verdict: "allow", tier: "T0" } });
const done = (seq: number, id: string, is_error: boolean): AnyEvent => ({ seq, type: "tool.completed", v: 1, at, data: { run_id, tool_use_id: id, is_error, size: 2, preview: "{}" } });

test("a page reads again once the host's change went through, not for a refusal, another tool or after it closed", () => {
  let ingest: (event: AnyEvent) => void = () => {};
  const store = { onEvent: (listener: (event: AnyEvent) => void) => ((ingest = listener), () => void (ingest = () => {})) };
  let reads = 0;
  const stop = onHostChange(store, () => reads++);

  ingest(asked(1, "a", "mcp__scv__app_change"));
  assert.equal(reads, 0);
  ingest(done(2, "a", false));
  assert.equal(reads, 1);
  ingest(asked(3, "b", "mcp__scv__app_change"));
  ingest(done(4, "b", true));
  ingest(asked(5, "c", "mcp__scv__app_read"));
  ingest(done(6, "c", false));
  assert.equal(reads, 1);

  ingest(asked(7, "d", "mcp__scv__app_change"));
  stop();
  ingest(done(8, "d", false));
  assert.equal(reads, 1);
});
