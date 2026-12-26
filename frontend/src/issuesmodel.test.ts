import assert from "node:assert/strict";
import { test } from "node:test";

import type { IssueWire } from "./api.ts";
import { briefOfIssue, labelsShown, matchingIssues, replacesTyped, updatedWords } from "./issuesmodel.ts";

const issue = (number: number, extra: Partial<IssueWire> = {}): IssueWire => ({ address: `https://github.com/acme/shop/issues/${number}`, repo: "acme/shop", number, title: `Issue ${number}`, body: "", labels: [], author: "a", updated_at: "2026-12-24T10:00:00Z", goal_id: "", ...extra });

test("the brief is the title, a blank line and the text", () => {
  assert.equal(briefOfIssue("Login breaks", "Step one\nStep two"), "Login breaks\n\nStep one\nStep two");
  assert.equal(briefOfIssue("Login breaks", ""), "Login breaks");
});

const length = (text: string) => [...text].length;

test("a long issue ends at a line end when that keeps three quarters, counting characters and not code units", () => {
  const cut = briefOfIssue("T", ["🐛".repeat(19_500), "b".repeat(19_500), "c".repeat(19_500)].join("\n"));

  assert.equal(cut, `T\n\n${"🐛".repeat(19_500)}\n${"b".repeat(19_500)}`);
});

test("a line end that would keep less than three quarters gives way to a word end", () => {
  const cut = briefOfIssue("Title", `short line\n${"word ".repeat(20_000)}`);

  assert.ok(cut.endsWith("word"));
  assert.ok(length(cut) > 49_990 && length(cut) <= 50_000);
});

test("a line that ends exactly at the limit is kept whole", () => {
  const line = "a".repeat(50_000 - 3);

  assert.equal(briefOfIssue("T", `${line}\nmore`), `T\n\n${line}`);
});

test("a text with no line or word end late enough is cut at the limit, title first", () => {
  const cut = briefOfIssue("Title", "y".repeat(60_000));

  assert.equal(length(cut), 50_000);
  assert.ok(cut.startsWith("Title\n\ny"));
});

test("the filter matches the number, the title, a label and the repository, all words at once", () => {
  const list = [issue(7, { title: "Login breaks", labels: ["bug"] }), issue(12, { repo: "acme/api", labels: ["good first issue"] })];
  const found = (query: string) => matchingIssues(list, query).map((each) => each.number);

  assert.deepEqual(found("#7"), [7]);
  assert.deepEqual(found("LOGIN bug"), [7]);
  assert.deepEqual(found("acme/api first"), [12]);
  assert.deepEqual(found("  "), [7, 12]);
  assert.deepEqual(found("nothing"), []);
});

test("five labels are shown and the rest are counted", () => {
  assert.deepEqual(labelsShown(["a", "b"]), { shown: ["a", "b"], more: 0 });
  assert.deepEqual(labelsShown(["a", "b", "c", "d", "e", "f", "g"]), { shown: ["a", "b", "c", "d", "e"], more: 2 });
});

test("only words the owner typed are asked about before they are replaced", () => {
  assert.equal(replacesTyped("", null), false);
  assert.equal(replacesTyped("  \n", null), false);
  assert.equal(replacesTyped("mine", null), true);
  assert.equal(replacesTyped("Filled", "Filled"), false);
  assert.equal(replacesTyped("Filled and edited", "Filled"), true);
});

test("the age is in words, and empty for a date that cannot be read", () => {
  const now = Date.parse("2026-12-24T12:00:00Z");

  assert.match(updatedWords("2026-12-21T12:00:00Z", now), /3/);
  assert.match(updatedWords("2026-12-24T10:00:00Z", now), /2/);
  assert.equal(updatedWords("", now), "");
});
