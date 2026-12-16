import assert from "node:assert/strict";
import { test } from "node:test";

import { Store } from "./store.ts";
import { decodeEvent } from "./events.ts";

const event = (type: string, data: Record<string, unknown>, seq = 1) => decodeEvent({ seq, type, v: 1, at: "2026-12-03T10:00:00Z", data })!;

test("the client knows the editor's events and their fields", () => {
  assert.ok(event("persona.model_set", { persona_id: "celeste", from: null, to: "deep" }));
  assert.ok(event("persona.model_set", { persona_id: "celeste", from: "deep", to: null }));
  assert.ok(event("persona.memory_set", { persona_id: "celeste", notes_enabled: false, proposals: false }));
  assert.equal(decodeEvent({ seq: 4, type: "grant.added", v: 1, at: "2026-12-03T10:00:00Z", data: {} }), undefined, "a remembered allow is retired and its old events are ignored");
  assert.throws(() => decodeEvent({ seq: 2, type: "persona.model_set", v: 1, at: "2026-12-03T10:00:00Z", data: { persona_id: "celeste", from: 3, to: null } }), /from is not a string_or_null/, "a tier that is not text or null is refused");
  assert.throws(() => decodeEvent({ seq: 3, type: "persona.memory_set", v: 1, at: "2026-12-03T10:00:00Z", data: { persona_id: "celeste", notes_enabled: "no", proposals: false } }), /notes_enabled is not a boolean/);
});

test("a tier, a notes switch or a role change moves the edit revision and tells open pages", () => {
  const store = new Store();
  store.setPersonas([{ id: "celeste", name: "Celeste", role: "pm", custom: true }]);
  let changes = 0;
  store.subscribe(() => void changes++);

  store.ingest(event("persona.model_set", { persona_id: "celeste", from: null, to: "deep" }, 1));
  assert.equal(store.editRevision, 1);
  store.ingest(event("persona.memory_set", { persona_id: "celeste", notes_enabled: false, proposals: false }, 2));
  assert.equal(store.editRevision, 2);
  store.ingest(event("persona.role_changed", { persona_id: "celeste", from: "pm", to: "builder" }, 3));
  assert.equal(store.editRevision, 3);

  assert.equal(changes >= 3, true, "open pages are told every time");
  assert.equal(store.personaOf("celeste")?.role, "builder");
});
