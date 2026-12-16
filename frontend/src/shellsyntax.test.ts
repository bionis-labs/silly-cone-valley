import assert from "node:assert/strict";
import { test } from "node:test";

import { shellTokens, type ShellToken } from "./shellsyntax.ts";

const kinds = (command: string) => shellTokens(command).filter((token) => token.kind !== "text" || token.text.trim() !== "").map((token): [string, string] => [token.kind, token.text]);
const joined = (tokens: ShellToken[]) => tokens.map((token) => token.text).join("");

test("the command word, its flags and its arguments get their own kinds", () => {
  assert.deepEqual(kinds("git log --oneline -5 src"), [["cmd", "git"], ["text", "log"], ["flag", "--oneline"], ["flag", "-5"], ["text", "src"]]);
});

test("every word after a pipe, a semicolon or && is a command again", () => {
  assert.deepEqual(kinds("cd a && ls | head -20; pwd"), [["cmd", "cd"], ["text", "a"], ["op", "&&"], ["cmd", "ls"], ["op", "|"], ["cmd", "head"], ["flag", "-20"], ["op", ";"], ["cmd", "pwd"]]);
});

test("quotes keep their spaces and operators inside one string, and a flag glued to a quote stays a flag", () => {
  assert.deepEqual(kinds(`grep -n 'a | b; c' "x y" --format='%B'`), [["cmd", "grep"], ["flag", "-n"], ["str", "'a | b; c'"], ["str", `"x y"`], ["flag", "--format="], ["str", "'%B'"]]);
});

test("redirects are operators and do not start a command", () => {
  assert.deepEqual(kinds("make 2>&1 > out.txt"), [["cmd", "make"], ["op", "2>&1"], ["op", ">"], ["text", "out.txt"]]);
});

test("a variable assignment before a command leaves the command word still to come", () => {
  assert.deepEqual(kinds("CI=1 npm test $HOME"), [["var", "CI=1"], ["cmd", "npm"], ["text", "test"], ["var", "$HOME"]]);
});

test("a new line starts a new command, and an escaped character stays in its word", () => {
  assert.deepEqual(kinds("echo a\nls grep\\|x"), [["cmd", "echo"], ["text", "a"], ["cmd", "ls"], ["text", "grep\\|x"]]);
});

test("an unfinished quote runs to the end, and no input loses a character", () => {
  assert.deepEqual(kinds(`echo "never closed`), [["cmd", "echo"], ["str", `"never closed`]]);
  for (const command of ["", "   ", "git show 3ad9b90 -- a.md b.ts | tail -20", `x='a b' "c\\"d" $(y) \\`, "a;;b ((c))", "{ ls; }"]) assert.equal(joined(shellTokens(command)), command);
});
