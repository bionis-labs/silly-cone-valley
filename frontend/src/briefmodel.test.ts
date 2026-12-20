import assert from "node:assert/strict";
import { test } from "node:test";

import { BRIEF_SECTIONS, digestOf, digestRows, greetingAt, moreText, needsLine, shortLine } from "./briefmodel.ts";

const body = [
  "> Four items need you today: approve the docs plan and unblock the limiter.",
  "",
  "Previous: [[standups/2026-12-19]].",
  "",
  "## Needs you",
  "",
  "- Plan for goal-1",
  "",
  "## Shipped",
  "",
  "- Goal goal-0000: Ship the rate limiter. Branch scv/goal-0000.",
  "  - Task task-0000-000: Limiter. Receipts: clean.",
  "- Goal goal-0001: Docs",
  "- Goal goal-0002: Faq",
  "- Goal goal-0003: Search",
  "",
  "## Decided",
  "",
  "Nothing.",
  "",
  "## In progress",
  "",
  "- Task task-0009: Wire the [[webhook]] retries",
].join("\n");

test("the greeting follows the hour of the day", () => {
  assert.deepEqual([2, 8, 13, 19].map(greetingAt), ["Up late", "Good morning", "Good afternoon", "Good evening"]);
});

test("a standup body gives its lede, its sections and only the top-level lines", () => {
  const digest = digestOf(body);

  assert.equal(digest.lede, "Four items need you today: approve the docs plan and unblock the limiter.");
  assert.deepEqual(digest.sections.map((section) => section.title), ["Needs you", "Shipped", "Decided", "In progress"]);
  assert.equal(digest.sections[1]!.items.length, 4);
  assert.deepEqual(digest.sections[2]!.items, []);
});

test("a body with no quote has no lede and an empty body has no sections", () => {
  assert.equal(digestOf("## Shipped\n\n- One").lede, null);
  assert.deepEqual(digestOf(""), { lede: null, sections: [] });
});

test("the rows keep the order asked for, three lines each and the count of the rest", () => {
  const rows = digestRows(digestOf(body), BRIEF_SECTIONS);

  assert.deepEqual(rows.map((row) => [row.title, row.count, row.more]), [["Shipped", 4, 1], ["Decided", 0, 0], ["In progress", 1, 0]]);
  assert.equal(rows[0]!.lines.length, 3);
  assert.equal(rows[2]!.lines[0], "Task task-0009: Wire the webhook retries");
  assert.equal(moreText(1), "1 more in the standup");
});

test("a long line is cut with an ellipsis and short lines are untouched", () => {
  assert.equal(shortLine("[[decisions/2026-12-20-x|Plan approved: add it]] and [[records/y]]"), "Plan approved: add it and records/y");
  assert.equal(shortLine("short  line"), "short line");
  const long = shortLine("x".repeat(300));
  assert.equal(long.length, 110);
  assert.ok(long.endsWith("…"));
});

test("the needs line counts the items and says so when there are none", () => {
  assert.deepEqual([0, 1, 4].map(needsLine), ["Nothing needs you.", "1 item needs you.", "4 items need you."]);
});
