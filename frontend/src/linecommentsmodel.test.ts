import assert from "node:assert/strict";
import { test } from "node:test";

import { anchorKey, commentCount, destinationWords, draftBook, lengthProblem, quoteOf, savedDrafts, withoutDraft, withoutSent, withText, withTyping, type DraftComment } from "./linecommentsmodel.ts";

const draft = (line: number, text: string, extra: Partial<DraftComment> = {}): DraftComment => ({ path: "a.ts", side: "new", line, quote: "q", text, ...extra });

function storage() {
  const held = new Map<string, string>();
  return { held, getItem: (key: string) => held.get(key) ?? null, setItem: (key: string, value: string) => void held.set(key, value), removeItem: (key: string) => void held.delete(key) };
}

test("the quote is cut by code points and loses a trailing carriage return", () => {
  assert.equal(quoteOf("const a = 1;\r"), "const a = 1;");
  assert.equal(quoteOf("🍑".repeat(201)), "🍑".repeat(200));
});

test("a second comment on the same line and side replaces the first, and the other side is its own line", () => {
  const list = withText(withText(withText([], draft(3, ""), "one"), draft(3, ""), "two"), draft(3, "", { side: "old" }), "old");
  assert.deepEqual(list.map((item) => item.text), ["two", "old"]);
  assert.deepEqual(withoutDraft(list, anchorKey(draft(3, ""))).map((item) => item.text), ["old"]);
});

test("a send drops what was sent and keeps a comment changed or added meanwhile", () => {
  const now = [draft(1, "changed"), draft(2, "b"), draft(3, "new")];
  assert.deepEqual(withoutSent(now, [draft(1, "a"), draft(2, "b")]).map((item) => item.text), ["changed", "new"]);
});

test("the destination and the count read as words", () => {
  assert.equal(`${commentCount(1)} ${destinationWords("task", "Dinesh")}`, "1 comment to Dinesh");
  assert.equal(`${commentCount(3)} ${destinationWords("goal", "Dinesh")}`, "3 comments as a new task in this goal");
  assert.equal(destinationWords("pull_request", ""), "as a goal on the pull request");
  assert.equal(destinationWords("new_goal", "Dinesh"), "as a new goal");
  assert.equal(destinationWords("task", ""), "to the builder");
});

test("typing is kept beside the saved text, and a send keeps only what was not sent", () => {
  const typing = withTyping([], draft(1, ""), "half");
  assert.deepEqual(typing, [draft(1, "", { typing: "half" })]);
  assert.deepEqual(savedDrafts(typing), []);
  assert.deepEqual(withTyping(typing, draft(1, ""), ""), []);
  const edited = withTyping([draft(2, "saved")], draft(2, ""), "saved and more");
  assert.deepEqual(savedDrafts(edited), [draft(2, "saved")]);
  assert.deepEqual(withoutSent(edited, [draft(2, "saved")]), [draft(2, "", { typing: "saved and more" })]);
  assert.deepEqual(withTyping(edited, draft(2, ""), "saved"), [draft(2, "saved")]);
});

test("the length is counted in code points after trimming", () => {
  assert.equal(lengthProblem(` ${"🍑".repeat(4000)} `), "");
  assert.equal(lengthProblem("x".repeat(4012)), "A comment takes 4000 characters at most. This one has 4012.");
});

test("drafts are kept by task and commit, each change reads storage again, and anything unreadable is left out", () => {
  const kept = storage();
  const book = draftBook(kept, "t1");
  book.change("aaa", () => [draft(1, "a")]);
  draftBook(kept, "t1").change("bbb", () => [draft(2, "b")]);
  book.change("aaa", (list) => [...list, draft(3, "c")]);
  assert.deepEqual(book.all(), { aaa: [draft(1, "a"), draft(3, "c")], bbb: [draft(2, "b")] });
  book.keepOnly("bbb");
  assert.deepEqual(book.all(), { bbb: [draft(2, "b")] });
  book.change("bbb", () => []);
  assert.equal(kept.held.has("scv.linecomments.t1"), false);
  kept.setItem("scv.linecomments.t3", "not json");
  assert.deepEqual(draftBook(kept, "t3").all(), {});
  kept.setItem("scv.linecomments.t4", JSON.stringify({ aaa: [{ path: "a" }, null, draft(2, "ok")], bbb: 7 }));
  assert.deepEqual(draftBook(kept, "t4").all(), { aaa: [draft(2, "ok")] });
});
