import assert from "node:assert/strict";
import { test } from "node:test";

import { pick, seeded } from "./testing/diffkit.ts";
import { diffWords, lcsOps, newTextOf, oldTextOf, tokenize, trimmedCells, WORD_CELLS, type Piece } from "./worddiff.ts";

const words = ["the", "quick", "brown", "fox", "jumps", "naïve", "café", "日本語", "テスト", "🙂", "é", "**bold**", "[link](x)", "don't", "a_b", "42", ",", ".", "—"];
const gaps = [" ", " ", " ", "  ", "\t", "\r\n", "\n", ""];

function sentence(random: () => number): string {
  const count = Math.floor(random() * 12);
  let text = "";
  for (let at = 0; at < count; at++) text += pick(random, words) + pick(random, gaps);
  return text;
}

function edited(random: () => number, text: string): string {
  const tokens = tokenize(text);
  const out: string[] = [];
  for (const token of tokens) {
    const roll = random();
    if (roll < 0.15) continue;
    out.push(token);
    if (roll > 0.85) out.push(pick(random, words), " ");
  }
  return out.join("");
}

const marks = (pieces: Piece[]) => pieces.map((piece) => `${piece.mark}:${piece.text}`);

test("tokenize splits into words, runs of space and single marks, and joins back to the same text", () => {
  assert.deepEqual(tokenize("Hello,  world!"), ["Hello", ",", "  ", "world", "!"]);
  assert.deepEqual(tokenize(""), []);
  const random = seeded(7);
  for (let round = 0; round < 300; round++) {
    const text = sentence(random);
    assert.equal(tokenize(text).join(""), text);
  }
});

test("a replaced word is one removed word and one added word between the unchanged text", () => {
  assert.deepEqual(marks(diffWords("the quick fox", "the slow fox")!), ["same:the ", "del:quick", "add:slow", "same: fox"]);
});

test("identical text is one unchanged piece, and two empty texts are no pieces", () => {
  assert.deepEqual(marks(diffWords("same text", "same text")!), ["same:same text"]);
  assert.deepEqual(diffWords("", ""), []);
});

test("a wholly new or wholly removed text is a single added or removed piece", () => {
  assert.deepEqual(marks(diffWords("", "new text")!), ["add:new text"]);
  assert.deepEqual(marks(diffWords("old text", "")!), ["del:old text"]);
});

test("spaces between two changed words belong to the change, so a rewritten phrase reads as one removal and one addition", () => {
  assert.deepEqual(marks(diffWords("keep red green blue keep", "keep one two three keep")!), ["same:keep ", "del:red green blue", "add:one two three", "same: keep"]);
});

test("a space shared by changes on both sides stays unchanged when a word separates them", () => {
  assert.deepEqual(marks(diffWords("a b c", "a x c")!), ["same:a ", "del:b", "add:x", "same: c"]);
});

test("every pair of random sentences reproduces the old text from the unchanged and removed pieces and the new text from the unchanged and added pieces", () => {
  const random = seeded(11);
  for (let round = 0; round < 400; round++) {
    const before = sentence(random);
    const after = random() < 0.2 ? sentence(random) : edited(random, before);
    const pieces = diffWords(before, after)!;
    assert.equal(oldTextOf(pieces), before);
    assert.equal(newTextOf(pieces), after);
    for (const [at, piece] of pieces.entries()) {
      assert.notEqual(piece.text, "", "no empty piece");
      if (at > 0 && pieces[at - 1].mark === "same") assert.notEqual(piece.mark, "same", "unchanged runs are merged");
    }
  }
});

test("Windows line endings, tabs, combining marks, emoji and CJK text survive the diff intact", () => {
  const pieces = diffWords("line one\r\nnaïve café\t日本語 🙂", "line one\r\nnaïve thé\t日本語 🙂!")!;
  assert.equal(oldTextOf(pieces), "line one\r\nnaïve café\t日本語 🙂");
  assert.equal(newTextOf(pieces), "line one\r\nnaïve thé\t日本語 🙂!");
  assert.ok(pieces.some((piece) => piece.mark === "del" && piece.text === "café"));
});

test("lcsOps agrees with the length of a longest common subsequence", () => {
  const ops = lcsOps(["a", "b", "c", "d"], ["b", "x", "d"], 1000)!;
  assert.equal(ops.filter((op) => op === "same").length, 2);
  assert.equal(ops.filter((op) => op !== "add").length, 4);
  assert.equal(ops.filter((op) => op !== "del").length, 3);
});

test("a very long line with one changed word is compared at once, because the shared start and end cost nothing", () => {
  const long = Array.from({ length: 20_000 }, (_, at) => `word${at}`);
  const changed = [...long.slice(0, 10_000), "CHANGED", ...long.slice(10_001)];
  const pieces = diffWords(long.join(" "), changed.join(" "))!;
  assert.deepEqual(pieces.filter((piece) => piece.mark !== "same").map((piece) => `${piece.mark}:${piece.text}`), ["del:word10000", "add:CHANGED"]);
});

test("two long lines that share nothing in the middle are refused above the cell limit, and compared below it", () => {
  const many = (prefix: string, count: number) => Array.from({ length: count }, (_, at) => `${prefix}${at}`).join(" ");
  assert.equal(diffWords(many("a", 800), many("b", 800)), null);
  assert.notEqual(diffWords(many("a", 100), many("b", 100)), null);
  assert.ok(1601 * 1601 > WORD_CELLS);
});

test("the cell limit counts only what is left after the shared start and end are trimmed", () => {
  const shared = Array.from({ length: 5000 }, (_, at) => `s${at}`).join(" ");
  assert.notEqual(diffWords(`${shared} a b c`, `${shared} x y z`), null);
});

test("each Han, Hiragana and Katakana character is its own token, so a change in a sentence without spaces marks the characters and not the whole sentence", () => {
  assert.deepEqual(tokenize("日本語テストです"), ["日", "本", "語", "テ", "ス", "ト", "で", "す"]);
  assert.deepEqual(marks(diffWords("私は猫が好き", "私は犬が好き")!), ["same:私は", "del:猫", "add:犬", "same:が好き"]);
});

test("a letter with its combining mark is one token, and so are the letters after it", () => {
  assert.deepEqual(tokenize("cafe\u0301 au lait"), ["cafe\u0301", " ", "au", " ", "lait"]);
  assert.deepEqual(tokenize("e\u0301e\u0301"), ["e\u0301e\u0301"]);
});

test("trimmedCells is the size of the table once the shared start and end are cut off", () => {
  assert.equal(trimmedCells(["a", "b", "c"], ["a", "x", "c"]), 4);
  assert.equal(trimmedCells(["a"], ["a"]), 1);
  assert.equal(trimmedCells(["a", "b"], ["c", "d", "e"]), 12);
});
