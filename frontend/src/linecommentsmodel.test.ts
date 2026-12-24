import assert from "node:assert/strict";
import { test } from "node:test";

import { anchorKey, commentCount, destinationWords, quoteOf, readDrafts, withDraft, withoutDraft, withoutSent, writeDrafts, type DraftComment } from "./linecommentsmodel.ts";

const draft = (line: number, text: string, extra: Partial<DraftComment> = {}): DraftComment => ({ path: "a.ts", side: "new", line, quote: "q", text, ...extra });

function storage() {
  const held = new Map<string, string>();
  return { held, getItem: (key: string) => held.get(key) ?? null, setItem: (key: string, value: string) => void held.set(key, value) };
}

test("the quote is cut by code points and loses a trailing carriage return", () => {
  assert.equal(quoteOf("const a = 1;\r"), "const a = 1;");
  assert.equal(quoteOf("🍑".repeat(201)), "🍑".repeat(200));
});

test("a second comment on the same line and side replaces the first, and the other side is its own line", () => {
  const list = withDraft(withDraft(withDraft([], draft(3, "one")), draft(3, "two")), draft(3, "old", { side: "old" }));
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
  assert.equal(destinationWords("task", ""), "to the builder");
});

test("drafts are kept by task and commit, and anything unreadable is left out", () => {
  const kept = storage();
  writeDrafts(kept, "t1", { aaa: [draft(1, "a")], bbb: [] });
  assert.deepEqual(readDrafts(kept, "t1"), { aaa: [draft(1, "a")] });
  assert.deepEqual(readDrafts(kept, "t2"), {});
  kept.setItem("scv.linecomments.t3", "not json");
  assert.deepEqual(readDrafts(kept, "t3"), {});
  kept.setItem("scv.linecomments.t4", JSON.stringify({ aaa: [{ path: "a" }, null, draft(2, "ok")], bbb: 7 }));
  assert.deepEqual(readDrafts(kept, "t4"), { aaa: [draft(2, "ok")] });
});
