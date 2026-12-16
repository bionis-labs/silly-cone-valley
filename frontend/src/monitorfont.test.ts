import assert from "node:assert/strict";
import { test } from "node:test";

import { cellsOf, glyphCount, glyphOf, GLYPH_COLUMNS } from "./monitorfont.ts";

const art = (character: string) => cellsOf(character).map((row) => row.map((on) => (on ? "#" : ".")).join(""));

test("every printable ASCII character has a glyph of five columns that fit seven rows", () => {
  assert.equal(glyphCount, 0x7e - 0x20 + 1);
  for (let code = 0x20; code <= 0x7e; code++) {
    const columns = glyphOf(String.fromCharCode(code));
    assert.equal(columns.length, GLYPH_COLUMNS);
    assert.ok(columns.every((bits) => bits >= 0 && bits <= 0x7f), String.fromCharCode(code));
  }
});

test("a letter is drawn as the five by seven dots it is", () => {
  assert.deepEqual(art("A"), [".###.", "#...#", "#...#", "#...#", "#####", "#...#", "#...#"]);
});

test("a character the font lacks is a box, and a space is empty", () => {
  assert.deepEqual(art("é"), ["#####", "#...#", "#...#", "#...#", "#...#", "#...#", "#####"]);
  assert.ok(art(" ").every((row) => row === "....."));
});

test("no two printable characters share a glyph", () => {
  const seen = new Map<string, string>();
  for (let code = 0x21; code <= 0x7e; code++) {
    const key = glyphOf(String.fromCharCode(code)).join(",");
    assert.equal(seen.get(key), undefined, `${String.fromCharCode(code)} repeats ${seen.get(key)}`);
    seen.set(key, String.fromCharCode(code));
  }
});
