import assert from "node:assert/strict";
import { test } from "node:test";

import { codeTokens, familyOf, fileStyleOf, markdownLineOf, markdownTokens } from "./codesyntax.ts";

const painted = (line: string, family: string) => codeTokens(line, family).filter((token) => token.kind !== "text").map((token): [string, string] => [token.kind, token.text]);

test("files are told apart by their extension: binary, markdown, plain prose, or code", () => {
  assert.deepEqual(["a/logo.png", "docs/DISENO.md", "notes.txt", "src/a.ts", "Makefile", "x.woff2"].map(fileStyleOf), ["binary", "markdown", "prose", "code", "code", "binary"]);
  assert.equal(familyOf("src/a.tsx"), "js");
  assert.equal(familyOf("Makefile"), null);
});

test("keywords, strings, numbers and comments are coloured, and everything else is left as text", () => {
  assert.deepEqual(painted(`export const total = 42; // sum`, "js"), [["kw", "export"], ["kw", "const"], ["num", "42"], ["com", "// sum"]]);
  assert.deepEqual(painted(`func main() { return "a // b" }`, "go"), [["kw", "func"], ["kw", "return"], ["str", `"a // b"`]]);
  assert.deepEqual(painted(`  "informe": "tsx src/x.ts",`, "json"), [["str", `"informe"`], ["str", `"tsx src/x.ts"`]]);
  assert.deepEqual(painted(`x = None  # note`, "py"), [["kw", "None"], ["com", "# note"]]);
});

test("block comments run to their end or to the end of the line, and a line inside one is a comment", () => {
  assert.deepEqual(painted(`a /* b */ c`, "js"), [["com", "/* b */"]]);
  assert.deepEqual(painted(`/* open`, "js"), [["com", "/* open"]]);
  assert.deepEqual(painted(` * middle of a block`, "js"), [["com", " * middle of a block"]]);
});

test("a word that merely contains a keyword is not one, and an unknown language stays plain", () => {
  assert.deepEqual(painted(`constant returned`, "js"), []);
  assert.deepEqual(codeTokens("const a = 1", null), [{ kind: "text", text: "const a = 1" }]);
});

test("no line loses a character", () => {
  for (const line of ["", "  ", `a "b`, "`tpl ${x}`", "0x1F + 3.5e-2px", "@media (a) { b: #fff }", "$x = '\\''"]) {
    for (const family of ["js", "go", "py", "json", "css", "html", "sh", "data", "rs", "c"]) assert.equal(codeTokens(line, family).map((token) => token.text).join(""), line);
  }
});

test("a markdown line is told apart by its start, and its backticks and bold text are marked inline", () => {
  assert.deepEqual(["## Title", "- item", "3. step", "> said", "| a | b |", "plain"].map(markdownLineOf), ["heading", "list", "list", "quote", "table", ""]);
  assert.deepEqual(markdownTokens("Run `npm test` or **both**").map((token): [string, string] => [token.kind, token.text]), [["text", "Run "], ["mark", "`"], ["code", "npm test"], ["mark", "`"], ["text", " or "], ["bold", "**both**"]]);
  assert.deepEqual(markdownTokens("- a | b").map((token) => token.kind), ["mark", "text", "mark", "text"]);
});

test("markdown tokens keep every character, even for an unfinished backtick or a lone star", () => {
  for (const line of ["", "`open", "a * b", "** x", "|", "# ", "`a` `b`", "> > deep"]) assert.equal(markdownTokens(line).map((token) => token.text).join(""), line);
});
