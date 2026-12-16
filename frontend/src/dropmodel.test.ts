import assert from "node:assert/strict";
import { test } from "node:test";

import { addItems, baseName, chipText, hasFiles, itemOfFile, itemOfPath, MAX_DROPPED, messageOf, sizeText } from "./dropmodel.ts";

test("a path gives its last part as the name, on either separator", () => {
  assert.equal(baseName("/Users/u/Report Q3.pdf"), "Report Q3.pdf");
  assert.equal(baseName("C:\\Users\\z\\notes.txt"), "notes.txt");
  assert.equal(baseName("/Users/u/Photos/"), "Photos");
});

test("control and line break characters never reach a name or a path", () => {
  const item = itemOfPath("/tmp/a\nb\u202c.txt");
  assert.equal(item.name.includes("\n"), false);
  assert.equal(item.path?.includes("\n"), false);
});

test("sizes read in plain units", () => {
  assert.equal(sizeText(512), "512 B");
  assert.equal(sizeText(2_100_000), "2.1 MB");
  assert.equal(sizeText(340_000), "340 KB");
});

test("chips say folder or size when the browser knows it", () => {
  assert.equal(chipText(itemOfFile({ name: "a.csv", size: 1500 }, false)), "a.csv, 1.5 KB");
  assert.equal(chipText(itemOfFile({ name: "src", size: 0 }, true)), "src, folder");
  assert.equal(chipText(itemOfPath("/x/y.md")), "y.md");
});

test("items are kept once and cut at the cap with a count of the rest", () => {
  const many = Array.from({ length: MAX_DROPPED + 5 }, (_, index) => itemOfPath(`/f/${index}.txt`));
  const first = addItems([], many);
  assert.equal(first.items.length, MAX_DROPPED);
  assert.equal(first.left, 5);
  const again = addItems(first.items, [itemOfPath("/f/0.txt")]);
  assert.equal(again.left, 0);
  assert.equal(again.items.length, MAX_DROPPED);
});

test("the message lists the absolute paths before the owner's words and never any content", () => {
  const text = messageOf([itemOfPath("/Users/u/My Docs/a.pdf"), itemOfFile({ name: "b.txt", size: 3 }, false)], "  Summarise these  ");
  const [head, first, second, blank, said] = text.split("\n");
  assert.match(head, /^Files from the owner/);
  assert.equal(first, "- /Users/u/My Docs/a.pdf");
  assert.equal(second, "- b.txt (name only, the path is not known)");
  assert.equal(blank, "");
  assert.equal(said, "Summarise these");
});

test("files with no words still make a message, and no files leave the words alone", () => {
  assert.match(messageOf([itemOfPath("/a")], ""), /^Files from the owner[^\n]*\n- \/a$/);
  assert.equal(messageOf([], " hi "), "hi");
});

test("only a drag that carries files counts", () => {
  assert.equal(hasFiles(["text/plain", "Files"]), true);
  assert.equal(hasFiles(["text/plain"]), false);
  assert.equal(hasFiles(null), false);
});
