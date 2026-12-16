import assert from "node:assert/strict";
import { test } from "node:test";

import type { Claim, Task } from "./api.ts";
import { claimsEmpty, claimsOf, claimsSummary, claimsToggleLabel, markLabel, partnersOf, partnersText, patternsText } from "./claimsmodel.ts";
import { task } from "./testing/floorkit.ts";

const open = (id: string, extra: Partial<Task> = {}) => task(id, { title: id.toUpperCase(), scope: ["src/**"], ...extra });
const claim = (first: string, second: string, ...patterns: [string, string][]): Claim => ({ first, second, patterns: patterns.map(([a, b]) => ({ first: a, second: b })) });

test("no claims gives no groups, no marks and a plain summary", () => {
  const claims = claimsOf([], [open("a"), open("b")]);

  assert.deepEqual(claims.groups, []);
  assert.equal(claims.markOf.size, 0);
  assert.equal(claims.overlaps, 0);
  assert.equal(claimsSummary(claims), "No overlapping claims.");
  assert.equal(claimsToggleLabel(claims), "Show claims (0 overlaps)");
});

test("a pair gets mark 1 and carries both tasks and the patterns in conflict", () => {
  const a = open("a");
  const b = open("b");

  const claims = claimsOf([claim("a", "b", ["src/**", "src/x.go"], ["docs/**", "docs/*.md"])], [a, b]);

  assert.equal(claims.groups.length, 1);
  assert.deepEqual(claims.groups[0].tasks.map((candidate) => candidate.id), ["a", "b"]);
  assert.equal(claims.markOf.get("a"), 1);
  assert.equal(claims.markOf.get("b"), 1);
  assert.deepEqual(claims.groups[0].pairs[0].patterns, [{ first: "src/**", second: "src/x.go" }, { first: "docs/**", second: "docs/*.md" }]);
  assert.equal(claimsSummary(claims), "1 overlap between 2 tasks.");
  assert.equal(markLabel(1), "Overlap 1");
});

test("overlaps that share a task are one group, in any order of the claims", () => {
  const tasks = ["a", "b", "c", "d", "e", "f"].map((id) => open(id));
  const forward = claimsOf([claim("a", "b"), claim("b", "c"), claim("d", "e")], tasks);
  const backward = claimsOf([claim("b", "c"), claim("a", "b"), claim("e", "d")], tasks);

  for (const claims of [forward, backward]) {
    assert.equal(claims.groups.length, 2);
    assert.equal(claims.markOf.get("a"), claims.markOf.get("c"));
    assert.notEqual(claims.markOf.get("a"), claims.markOf.get("d"));
    assert.equal(claims.markOf.get("f"), undefined);
  }
  assert.equal(claimsSummary(forward), "3 overlaps between 5 tasks.");
  assert.deepEqual(partnersOf(forward.groups[0], "b"), ["A", "C"]);
  assert.deepEqual(partnersOf(forward.groups[0], "a"), ["B"]);
});

test("a claim naming a task that is not on the page is left out whole", () => {
  const claims = claimsOf([claim("a", "ghost")], [open("a")]);

  assert.equal(claims.overlaps, 0);
  assert.equal(claims.markOf.size, 0);
});

test("the tasks that cannot be compared are the open code and document tasks with no patterns", () => {
  const tasks = [open("a"), open("b", { scope: [] }), open("c", { scope: [], state: "done" }), open("d", { scope: [], state: "cancelled" }), open("e", { scope: [], kind: "research" }), open("f", { scope: [], state: "draft" })];

  const claims = claimsOf([], tasks);

  assert.equal(claims.unscoped, 2);
  assert.equal(claimsEmpty(claims), "No two open tasks claim the same files. 2 open tasks have no file patterns, so they are not checked.");
  assert.equal(claimsEmpty(claimsOf([], [open("a")])), "No two open tasks claim the same files.");
  assert.equal(claimsEmpty(claimsOf([], [open("b", { scope: [] })])), "No two open tasks claim the same files. 1 open task has no file patterns, so it is not checked.");
});

test("a pattern the two tasks share is said once", () => {
  assert.equal(patternsText({ first: "src/**", second: "src/**" }), "src/**");
  assert.equal(patternsText({ first: "src/**", second: "src/x.go" }), "src/** and src/x.go");
});

test("partner names read as a short sentence and stop at three", () => {
  assert.equal(partnersText(["A"]), "A");
  assert.equal(partnersText(["A", "B"]), "A and B");
  assert.equal(partnersText(["A", "B", "C"]), "A, B and C");
  assert.equal(partnersText(["A", "B", "C", "D"]), "A, B, C and 1 more");
  assert.equal(partnersText(["A", "B", "C", "D", "E", "F"]), "A, B, C and 3 more");
});

test("too many scopes to compare is its own state with its own sentence, never read as no overlap", () => {
  const claims = claimsOf([], [open("a"), open("b")], true);

  assert.equal(claims.tooMany, true);
  assert.equal(claims.overlaps, 0);
  assert.equal(claimsSummary(claims), "Too many scopes to compare. Use fewer or narrower file patterns, or finish some tasks.");
  assert.equal(claimsToggleLabel(claims), "Show claims (too many scopes to compare)");
});
