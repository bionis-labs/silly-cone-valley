import assert from "node:assert/strict";
import { test } from "node:test";
import { glyphRows, hologramAllowed, hologramOf } from "./hologram.ts";
import type { Task } from "./api.ts";

const of = (state: Task["state"], kind: Task["kind"] = "code", persona_id = "p", owner = "") => hologramOf({ state, kind, persona_id, owner });

test("a working task acts out its kind", () => {
  assert.deepEqual(of("active", "code"), { frames: ["work0", "work1"], glyph: "monitor", person: true });
  assert.deepEqual(of("active", "document"), { frames: ["work0", "work1"], glyph: "records", person: true });
  assert.deepEqual(of("active", "research"), { frames: ["work0", "still"], glyph: "knowledge", person: true });
});

test("review, changes, frozen, verified and done states have their own pose", () => {
  assert.equal(of("verifying").glyph, "search");
  assert.deepEqual(of("changes_requested").frames, ["wave0", "wave1"]);
  assert.deepEqual(of("frozen").frames, ["freeze", "freeze"]);
  assert.deepEqual(of("verified").frames, ["done0", "done1"]);
  assert.deepEqual(of("done").frames, ["done0", "done1"]);
});

test("a ready task with nobody on it sleeps, with someone it stands by", () => {
  assert.deepEqual(of("ready", "code", "").frames, ["sleep", "sleep"]);
  assert.deepEqual(of("ready", "code", "p").frames, ["still", "still"]);
  assert.deepEqual(of("deferred").frames, ["sleep", "sleep"]);
});

test("a task with no owner has no person, only the glyph", () => {
  assert.equal(of("active", "code", "").person, false);
  assert.equal(of("active", "code", "", "dinesh").person, true);
});

test("only a mouse with motion on sees it", () => {
  assert.equal(hologramAllowed(true, "mouse"), true);
  assert.equal(hologramAllowed(true, "touch"), false);
  assert.equal(hologramAllowed(true, "pen"), false);
  assert.equal(hologramAllowed(false, "mouse"), false);
});

test("every glyph is 12 by 12", () => {
  for (const rows of Object.values(glyphRows)) {
    assert.equal(rows.length, 12);
    for (const row of rows) assert.equal(row.length, 12);
  }
});
