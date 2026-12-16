import assert from "node:assert/strict";
import { test } from "node:test";

import { ApiError, type RecordDetail } from "./api.ts";
import { parseDiff } from "./diffparse.ts";
import {
  askLeave, askReload, attemptKeyOf, bodyProblem, BODY_LIMIT_BYTES, bytesOf, canSave, conflictDiff, copyTextOf, counterText, failed, isDirty, keepEditing, keepMine, openEdit, payloadOf, saveButton, saving,
  savedDetail, stayHere, titleProblem, typed, type EditState,
} from "./recordeditmodel.ts";
import { redlineOf } from "./redlinemodel.ts";

const hash = "a".repeat(64);
const opened = (over: Partial<Pick<RecordDetail, "body" | "base_hash">> & { title?: string } = {}) => openEdit({ base_hash: over.base_hash ?? hash, body: over.body ?? "Ship it.", record: { title: over.title ?? "Rate limit" } });
const error = (status: number, code: string, message = "m", field?: string, current?: ApiError["current"]) => new ApiError(status, code as ApiError["code"], message, field, current);

test("an editor opens on the title and text the page showed, against the hash the page gave, and is not dirty", () => {
  const state = opened();

  assert.equal(state.title, "Rate limit");
  assert.equal(state.body, "Ship it.");
  assert.equal(state.base.hash, hash);
  assert.equal(state.phase, "editing");
  assert.equal(isDirty(state), false);
  assert.equal(canSave(state), false, "nothing to save yet");
});

test("dirty means the text the engine would store differs: spaces at the ends and Windows line endings do not count", () => {
  const state = opened({ body: "one\ntwo" });

  assert.equal(isDirty(typed(state, { body: "one\ntwo\n\n" })), false);
  assert.equal(isDirty(typed(state, { body: "one\r\ntwo" })), false);
  assert.equal(isDirty(typed(state, { title: "  Rate limit " })), false);
  assert.equal(isDirty(typed(state, { body: "one\ntwo!" })), true);
  assert.equal(isDirty(typed(state, { title: "Rate limits" })), true);
  assert.equal(isDirty(typed(typed(state, { body: "changed" }), { body: "one\ntwo" })), false, "typing it back is clean again");
});

test("the byte count is the one the engine caps: UTF-8 bytes of the trimmed text", () => {
  assert.equal(bytesOf("abc"), 3);
  assert.equal(bytesOf("  abc \n"), 3);
  assert.equal(bytesOf("ñ"), 2);
  assert.equal(bytesOf("✓"), 3);
  assert.equal(bytesOf("😀"), 4);
  assert.equal(bytesOf("a\r\nb"), 3);
});

test("the counter says how much of the cap is used and, over it, by how much, and the problem text stays the same as the count changes", () => {
  assert.equal(counterText("abc"), "3 of 262,144 bytes");
  assert.equal(counterText("x".repeat(BODY_LIMIT_BYTES)), "262,144 of 262,144 bytes");
  assert.equal(counterText("x".repeat(BODY_LIMIT_BYTES + 5)), "5 bytes over the limit of 262,144");
  assert.equal(bodyProblem("x".repeat(BODY_LIMIT_BYTES)), "");
  assert.equal(bodyProblem("x".repeat(BODY_LIMIT_BYTES + 1)), bodyProblem("x".repeat(BODY_LIMIT_BYTES + 900)), "an alert region is not re-read on every key");
  assert.equal(bodyProblem("é".repeat(BODY_LIMIT_BYTES / 2 + 1)).length > 0, true, "two bytes a character count as two");
});

test("a title must have a letter and at most 200 characters, counted as people count them", () => {
  assert.equal(titleProblem("Rate limit"), "");
  assert.equal(titleProblem("   "), "Give the record a title.");
  assert.equal(titleProblem("x".repeat(200)), "");
  assert.equal(titleProblem("x".repeat(201)), "The title is over 200 characters.");
  assert.equal(titleProblem("😀".repeat(200)), "", "an emoji is one character");
});

test("Save is on only for a changed, valid record in the editing phase", () => {
  const changed = typed(opened(), { body: "Ship it on Monday." });

  assert.equal(canSave(changed), true);
  assert.equal(canSave(typed(changed, { title: " " })), false);
  assert.equal(canSave(typed(changed, { body: "x".repeat(BODY_LIMIT_BYTES + 1) })), false);
  assert.equal(canSave(saving(changed)), false, "a second click while saving is nothing");
  assert.deepEqual(saveButton(changed), { label: "Save", busy: false, enabled: true });
  assert.deepEqual(saveButton(saving(changed)), { label: "Saving…", busy: true, enabled: false });
});

test("the payload names the record, the base hash, the trimmed title and the typed text, and nothing else", () => {
  const state = typed(opened(), { title: "  Rate limit, revised ", body: "New text\n" });

  const payload = payloadOf("decisions/2026-11-28-x", state);

  assert.deepEqual(payload, { id: "decisions/2026-11-28-x", base_hash: hash, title: "Rate limit, revised", body: "New text\n" });
  assert.deepEqual(Object.keys(payload), ["id", "base_hash", "title", "body"]);
  assert.equal(attemptKeyOf(payload), attemptKeyOf({ ...payload }), "the same attempt has the same key content");
  assert.notEqual(attemptKeyOf(payload), attemptKeyOf({ ...payload, body: "other" }));
});

test("every failure keeps the typed text and says what happened in the words the page owns", () => {
  const state = typed(opened(), { title: "Mine", body: "my text" });
  const cases: [unknown, Partial<{ text: string; field: string; terminal: boolean; retry: boolean }>][] = [
    [error(400, "invalid", "invalid: title: must be 1 to 200 characters on one line", "title"), { text: "title: must be 1 to 200 characters on one line", field: "title", retry: false }],
    [error(400, "invalid", "invalid: body: is too long or holds characters that are not text", "body"), { field: "body", retry: false }],
    [error(400, "invalid", "invalid: base_hash: must be the 64 character hash", "base_hash"), { terminal: true, retry: false }],
    [error(413, "too_large"), { field: "body", retry: false, text: "The text is over the limit of 262,144 bytes. Cut it and save again." }],
    [error(409, "read_only", "This note was saved in an older format and cannot be edited here. Open it in the vault folder."), { terminal: true, text: "This note was saved in an older format and cannot be edited here. Open it in the vault folder." }],
    [error(404, "not_found"), { terminal: true, text: "This record is no longer in the vault. Copy your text before you leave." }],
    [error(500, "internal"), { retry: true, text: "Couldn't save. Your text is still here. Try again." }],
    [new TypeError("network"), { retry: true, text: "Couldn't save. Your text is still here. Try again." }],
    [error(401, "unauthenticated", "Your session ended."), { retry: true, text: "Your session ended." }],
  ];

  for (const [thrown, want] of cases) {
    const next = failed(saving(state), thrown);

    assert.equal(next.phase, "editing");
    assert.equal(next.title, "Mine");
    assert.equal(next.body, "my text");
    for (const [key, value] of Object.entries(want)) assert.equal((next.problem as Record<string, unknown>)[key], value, `${String(thrown)} ${key}`);
  }
});

test("a terminal failure turns Save off and typing does not clear it, while any other failure clears when the person types", () => {
  const state = typed(opened(), { body: "mine" });
  const readOnly = failed(saving(state), error(409, "read_only", "No."));
  const slow = failed(saving(state), error(500, "internal"));

  assert.equal(canSave(readOnly), false);
  assert.notEqual(typed(readOnly, { body: "more" }).problem, null);
  assert.equal(typed(slow, { body: "more" }).problem, null);
  assert.equal(canSave(typed(slow, { body: "more" })), true);
});

const theirs = { base_hash: "b".repeat(64), has_text: true, title: "Rate limit", body: "Ship it on Friday." };

test("a conflict keeps what was typed, carries their version and hash, and offers Keep editing against the new base", () => {
  const state = typed(opened(), { body: "Ship it on Monday." });

  const conflicted = failed(saving(state), error(409, "conflict", "m", undefined, theirs));

  assert.equal(conflicted.phase, "conflict");
  assert.deepEqual(conflicted.conflict, { hash: "b".repeat(64), hasText: true, title: "Rate limit", body: "Ship it on Friday." });
  assert.equal(conflicted.body, "Ship it on Monday.");
  assert.equal(conflicted.base.hash, hash, "nothing changes until the person chooses");
  const kept = keepEditing(conflicted);
  assert.equal(kept.phase, "editing");
  assert.equal(kept.base.hash, "b".repeat(64));
  assert.equal(kept.overwrites, true);
  assert.equal(kept.conflict, null);
  assert.equal(kept.body, "Ship it on Monday.");
  assert.deepEqual(saveButton(kept), { label: "Save mine over theirs", busy: false, enabled: true });
  assert.equal(payloadOf("x", kept).base_hash, "b".repeat(64));
});

test("a conflict that came without their text is still a conflict, and keeping the old hash is never invented", () => {
  const state = typed(opened(), { body: "Ship it on Monday." });

  const conflicted = failed(saving(state), error(409, "conflict", "m", undefined, { base_hash: "c".repeat(64), has_text: false, title: "", body: "" }));
  const bare = failed(saving(state), error(409, "conflict"));

  assert.equal(conflicted.conflict?.hasText, false);
  assert.equal(bare.phase, "conflict");
  assert.equal(keepEditing(bare).base.hash, hash, "with no new hash the old base stays");
  assert.equal(keepEditing(bare).overwrites, false);
});

test("the prompts to reload and to leave open and close without changing the text", () => {
  const state = typed(opened(), { body: "mine" });

  assert.equal(askReload(state).reloading, true);
  assert.equal(keepMine(askReload(state)).reloading, false);
  assert.deepEqual(askLeave(state, "#/inbox").leaving, { to: "#/inbox" });
  assert.equal(stayHere(askLeave(state, null)).leaving, null);
  assert.equal(stayHere(askLeave(state, null)).body, "mine");
});

test("Copy my text copies the title and the text", () => {
  assert.equal(copyTextOf(typed(opened(), { title: "T", body: "B" })), "T\n\nB");
});

test("the conflict diff is a unified diff the redline reads: their version struck, your text added, shared lines as context", () => {
  const diff = conflictDiff("one\ntwo\nthree", "one\n2\nthree\nfour")!;

  const files = parseDiff(diff.text);
  assert.equal(files.length, 1);
  assert.deepEqual(files[0].hunks[0].lines.map((line) => `${line.kind}:${line.text}`), ["context:one", "del:two", "add:2", "context:three", "add:four"]);
  const redline = redlineOf(diff.text, false);
  assert.notEqual(redline, null);
  assert.equal(redline?.[0].path, "Text");
  assert.equal(diff.truncated, false);
});

test("the conflict diff copes with an empty side and says nothing when the texts are too long to compare", () => {
  const fromEmpty = parseDiff(conflictDiff("", "new")!.text);
  const toEmpty = parseDiff(conflictDiff("old", "")!.text);

  assert.deepEqual(fromEmpty[0].hunks[0].lines.map((line) => line.kind), ["add"]);
  assert.deepEqual(toEmpty[0].hunks[0].lines.map((line) => line.kind), ["del"]);
  const left = Array.from({ length: 1200 }, (_, i) => `left ${i}`).join("\n");
  const right = Array.from({ length: 1200 }, (_, i) => `right ${i}`).join("\n");
  assert.equal(conflictDiff(left, right), null);
});

test("after a save the detail the page holds carries the new hash, title, text and time, so it needs no second look to be right", () => {
  const detail = { record: { title: "Rate limit", updated: "2026-11-28T10:00:00Z" }, body: "Ship it.", base_hash: hash } as RecordDetail;
  const state: EditState = typed(opened(), { title: " Rate limit, revised ", body: "Ship it on Monday.\r\n" });

  const next = savedDetail(detail, state, { id: "x", base_hash: "d".repeat(64), updated: "2026-11-29T09:00:00Z", revision: null, uncommitted: "" });

  assert.equal(next.base_hash, "d".repeat(64));
  assert.equal(next.body, "Ship it on Monday.");
  assert.equal(next.record.title, "Rate limit, revised");
  assert.equal(next.record.updated, "2026-11-29T09:00:00Z");
});
