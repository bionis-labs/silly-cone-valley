import assert from "node:assert/strict";
import { test } from "node:test";

import { draftOf, fileLine, joinDraft, linkOf, parseShare, refusalText, shareTitle } from "./incomingmodel.ts";

test("a share keeps what is well formed and drops the rest", () => {
  const share = parseShare({
    text: "  https://example.com/a  ",
    subject: "A page",
    files: [{ id: 0, name: "notes.pdf", type: "application/pdf", size: 2048 }, { id: "x", name: "bad" }, { id: 1, name: "" }, null],
    refused: [{ name: "big.mov", reason: "too_large" }, { name: "odd", reason: "other" }],
  });
  assert.deepEqual(share, {
    text: "https://example.com/a",
    subject: "A page",
    files: [{ id: 0, name: "notes.pdf", type: "application/pdf", size: 2048 }],
    refused: [{ name: "big.mov", reason: "too_large" }],
  });
});

test("an empty or foreign payload is no share", () => {
  assert.equal(parseShare(null), null);
  assert.equal(parseShare("text"), null);
  assert.equal(parseShare({ text: "  ", files: [], refused: [] }), null);
});

test("the draft is the subject over the text, and a subject the text already holds is not repeated", () => {
  const link = parseShare({ text: "https://example.com/a", subject: "A page" })!;
  assert.equal(draftOf(link), "A page\nhttps://example.com/a");
  const same = parseShare({ text: "A page https://example.com/a", subject: "A page" })!;
  assert.equal(draftOf(same), "A page https://example.com/a");
  assert.equal(linkOf(link), "https://example.com/a");
  assert.equal(linkOf(parseShare({ text: "no link here" })!), null);
});

test("shared text joins an existing draft after a blank line", () => {
  assert.equal(joinDraft("", "https://example.com"), "https://example.com");
  assert.equal(joinDraft("Look at this.\n", "https://example.com"), "Look at this.\n\nhttps://example.com");
  assert.equal(joinDraft("Look", ""), "Look");
});

test("each refusal says why the file was left out", () => {
  assert.equal(refusalText({ name: "big.mov", reason: "too_large" }), "big.mov is over 25 MB and was left out.");
  assert.match(refusalText({ name: "x", reason: "too_many" }), /20 files at most/);
  assert.match(refusalText({ name: "x", reason: "unreadable" }), /could not be read/);
  assert.match(refusalText({ name: "x", reason: "not_shareable" }), /belongs to another app/);
});

test("titles count files, and tell a bare link from a note", () => {
  assert.equal(shareTitle(parseShare({ files: [{ id: 0, name: "a", type: "", size: 1 }, { id: 1, name: "b", type: "", size: 1 }] })!), "2 files");
  assert.equal(shareTitle(parseShare({ files: [{ id: 0, name: "a", type: "", size: 1 }] })!), "1 file");
  assert.equal(shareTitle(parseShare({ text: "https://example.com" })!), "A link");
  assert.equal(shareTitle(parseShare({ text: "see https://example.com", subject: "A page" })!), "A link");
  assert.equal(shareTitle(parseShare({ text: "remember the milk" })!), "A note");
  assert.equal(shareTitle(parseShare({ refused: [{ name: "big.mov", reason: "too_large" }] })!), "Nothing to send");
  assert.equal(fileLine({ id: 0, name: "notes.pdf", type: "", size: 340_000 }), "notes.pdf, 340 KB");
});
