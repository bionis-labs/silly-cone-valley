import assert from "node:assert/strict";
import { test } from "node:test";

import { ApiError } from "./api.ts";
import { changesFailureText, changesKey, diffTextOf, opened, stillThere, withDiff, withFailure, withMode } from "./changesmodel.ts";

const note = { type: "note", untrusted: false } as const;
const research = { type: "research", untrusted: true } as const;
const revision = (commit: string) => ({ commit, at: "2026-11-28T12:00:00Z", author: "erlich", subject: "s" });

test("a revision opens loading, as a redline, and moves through ready, failed and the other mode without losing which revision it is", () => {
  const start = opened("a".repeat(40));
  assert.deepEqual(start, { commit: "a".repeat(40), phase: "loading", mode: "redline", problem: "" });
  assert.equal(withDiff(start).phase, "ready");
  assert.equal(withMode(withDiff(start), "plain").mode, "plain");
  const failed = withFailure(start, new Error("no"));
  assert.equal(failed.phase, "failed");
  assert.equal(failed.commit, start.commit);
  assert.equal(withDiff(failed).problem, "", "a retry that works clears the sentence");
});

test("failures are worded by what the person can do: wait, reload, or try again", () => {
  assert.equal(changesFailureText(new ApiError(409, "conflict", "x")), "Git is busy right now. Try again in a moment.");
  assert.equal(changesFailureText(new ApiError(404, "not_found", "x")), "This revision is no longer in the history of the record. Reload the page.");
  assert.equal(changesFailureText(new ApiError(500, "internal", "x")), "The changes could not be loaded. Try again.");
  assert.equal(changesFailureText(new TypeError("Failed to fetch")), "The changes could not be loaded. Try again.");
});

test("an open revision stays open while the history still lists it and closes when it does not", () => {
  const state = opened("b".repeat(40));
  assert.equal(stillThere(state, [revision("c".repeat(40)), revision("b".repeat(40))]), state);
  assert.equal(stillThere(state, [revision("c".repeat(40))]), null);
  assert.equal(stillThere(state, []), null);
  assert.equal(stillThere(null, [revision("b".repeat(40))]), null);
});

test("the text of a research record loses control and direction characters, the text of a note is kept as written", () => {
  const text = "+a ‮b⁦c\u0007d\n-e\tf\n";
  assert.equal(diffTextOf(note, { commit: "a", text, truncated: false }).text, text);
  assert.equal(diffTextOf(research, { commit: "a", text, truncated: false }).text, "+a  b c d\n-e\tf\n");
  assert.equal(diffTextOf({ type: "note", untrusted: true }, { commit: "a", text, truncated: true }).text.includes("‮"), false, "the untrusted flag counts, not only the type");
  assert.equal(diffTextOf(research, { commit: "a", text: "x", truncated: true }).truncated, true);
});

test("the render key changes with the phase, the mode and the text that is there, and is empty when nothing is open", () => {
  const state = withDiff(opened("a".repeat(40)));
  assert.equal(changesKey(null, null), "");
  assert.notEqual(changesKey(state, { text: "x", truncated: false }), changesKey(state, { text: "xy", truncated: false }));
  assert.notEqual(changesKey(state, { text: "x", truncated: false }), changesKey(withMode(state, "plain"), { text: "x", truncated: false }));
  assert.notEqual(changesKey(state, { text: "x", truncated: false }), changesKey(state, { text: "x", truncated: true }));
  assert.notEqual(changesKey(opened("a".repeat(40)), null), changesKey(state, null));
});
