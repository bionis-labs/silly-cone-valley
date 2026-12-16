import assert from "node:assert/strict";
import { test } from "node:test";
import { HISTORY_LIMIT, boostOf, clip, fuzzy, isPaletteKey, jumpGroup, moreText, parseQuery, pieces, recordPick, resultsText, search, stepRow, wantsGoal, type PaletteGroup, type PaletteItem } from "./palettemodel.ts";

const item = (label: string, group: PaletteGroup = "Go to", hint = "", keywords = ""): PaletteItem => ({ id: `${group}:${label}`, label, hint, keywords, group, icon: "floor", preview: `Opens ${label}`, run: () => {} });
const list = [
  item("Go to the Floor"),
  item("Go to the Inbox"),
  item("Open the Inbox", "Actions", "what needs you"),
  item("Chat with Dinesh", "People", "builder"),
  item("Open Dinesh's page", "People", "builder"),
  item("Fix the login", "Tasks", "Working", "t-4411"),
  item("Plan the launch", "Goals", "Running"),
  item("New war room", "Actions"),
];
const labels = (query: string, history: string[] = [], limit = 12) => search(list, query, history, limit).rows.map((row) => row.item.label);

test("prefixes pick a mode and the text after them", () => {
  assert.deepEqual(parseQuery("  > theme"), { mode: "actions", text: "theme" });
  assert.deepEqual(parseQuery("@din"), { mode: "people", text: "din" });
  assert.deepEqual(parseQuery("#login"), { mode: "work", text: "login" });
  assert.deepEqual(parseQuery("goal: ship it"), { mode: "goal", text: "ship it" });
  assert.deepEqual(parseQuery("GOAL:x"), { mode: "goal", text: "x" });
  assert.deepEqual(parseQuery("plain words"), { mode: "all", text: "plain words" });
});

test("each prefix keeps only its own groups", () => {
  assert.deepEqual(labels(">"), ["Open the Inbox", "New war room", "Go to the Floor", "Go to the Inbox"]);
  assert.deepEqual(labels("@"), ["Chat with Dinesh", "Open Dinesh's page"]);
  assert.deepEqual(labels("#").sort(), ["Fix the login", "Plan the launch"]);
  assert.deepEqual(labels("# fix"), ["Fix the login"]);
  assert.deepEqual(labels("@ inbox"), []);
});

test("every word must match, in the label, its hint or its keywords", () => {
  assert.deepEqual(labels("builder"), ["Chat with Dinesh", "Open Dinesh's page"]);
  assert.deepEqual(labels("fix login"), ["Fix the login"]);
  assert.deepEqual(labels("t-4411"), ["Fix the login"]);
  assert.deepEqual(labels("zzz nothing"), []);
});

test("a label that starts with the word beats a word start, which beats the middle, which beats the hint", () => {
  const set = [item("Alpha hint", "Go to", "zeta"), item("Say zeta"), item("Mazeta"), item("Zeta first")];
  assert.deepEqual(search(set, "zeta", []).rows.map((row) => row.item.label), ["Zeta first", "Say zeta", "Mazeta", "Alpha hint"]);
});

test("a subsequence matches with a gap penalty and marks its letters", () => {
  const near = fuzzy("Open the Inbox", "opn");
  assert.ok(near !== null);
  assert.deepEqual([near.at.length, near.at[0]], [3, 0]);
  assert.equal(fuzzy("abc", "ca"), null);
  assert.equal(fuzzy("Accessibility", "city"), null);
  const tight = fuzzy("xx ab", "ab")!.points;
  const loose = fuzzy("xx a.b", "ab")!.points;
  assert.ok(tight > loose);
  assert.deepEqual(labels("opeinbox").slice(0, 1), ["Open the Inbox"]);
});

test("one letter never matches loosely", () => {
  assert.deepEqual(labels("q"), []);
});

test("matched characters are reported for the label", () => {
  const row = search(list, "inbox", []).rows[0]!;
  assert.equal(pieces(row.item.label, row.marks).filter((part) => part.hit).map((part) => part.text).join(""), "Inbox");
  assert.deepEqual(pieces("abc", []), [{ text: "abc", hit: false }]);
  assert.deepEqual(pieces("abcd", [1, 2]), [{ text: "a", hit: false }, { text: "bc", hit: true }, { text: "d", hit: false }]);
});

test("a recent pick rises, but never past a better kind of match", () => {
  const set = [item("Inbox one"), item("Inbox two"), item("Say inbox")];
  assert.deepEqual(search(set, "inbox", [set[1]!.id]).rows.map((row) => row.item.label), ["Inbox two", "Inbox one", "Say inbox"]);
  assert.deepEqual(search(set, "inbox", [set[2]!.id]).rows.map((row) => row.item.label), ["Inbox one", "Inbox two", "Say inbox"]);
});

test("history keeps the newest first, no repeats, at most 20", () => {
  assert.deepEqual(recordPick(["a", "b", "c"], "b"), ["b", "a", "c"]);
  let history: string[] = [];
  for (let n = 0; n < 30; n++) history = recordPick(history, `id${n}`);
  assert.equal(history.length, HISTORY_LIMIT);
  assert.equal(history[0], "id29");
  assert.equal(boostOf(["x"], "y"), 0);
  assert.ok(boostOf(["x", "y"], "x") >= boostOf(["x", "y"], "y"));
});

test("an empty query shows recent picks first, then actions and pages", () => {
  const found = search(list, "", [list[3]!.id, list[5]!.id]);
  assert.deepEqual(found.sections.map((section) => section.group), ["Recent", "Actions", "Go to"]);
  assert.deepEqual(found.sections[0]!.rows.map((row) => row.item.label), ["Chat with Dinesh", "Fix the login"]);
  assert.equal(found.sections[1]!.rows.some((row) => row.item.label === "Chat with Dinesh"), false);
});

test("a history id that no longer exists is skipped", () => {
  assert.deepEqual(search(list, "", ["gone"]).sections[0]!.group, "Actions");
});

test("results are grouped in a fixed order, stay stable on ties and stop at the limit with a count", () => {
  const many = Array.from({ length: 20 }, (_, n) => item(`Item ${String(n).padStart(2, "0")}`, "Tasks"));
  const found = search(many, "item", []);
  assert.equal(found.rows.length, 12);
  assert.equal(found.more, 8);
  assert.equal(found.total, 20);
  assert.deepEqual(found.rows.map((row) => row.item.label), many.slice(0, 12).map((one) => one.label));
  assert.equal(moreText(8), "and 8 more");
  const mixed = search(list, "the", []);
  assert.deepEqual(mixed.sections.map((section) => section.group), [...new Set(mixed.sections.map((section) => section.group))]);
});

test("a goal is offered for goal: text and when nothing matches", () => {
  assert.equal(wantsGoal(search(list, "goal: write docs", [])), true);
  assert.equal(wantsGoal(search(list, "goal:", [])), false);
  assert.equal(wantsGoal(search(list, "zzzzqq", [])), true);
  assert.equal(wantsGoal(search(list, "inbox", [])), false);
  assert.equal(wantsGoal(search(list, ">zzzzqq", [])), false);
});

test("Tab jumps between groups and wraps", () => {
  const found = search(list, "the", []);
  const starts: number[] = [];
  let seen = 0;
  for (const section of found.sections) {
    starts.push(seen);
    seen += section.rows.length;
  }
  assert.equal(jumpGroup(found.rows, 0, 1), starts[1]);
  assert.equal(jumpGroup(found.rows, starts.at(-1)!, 1), 0);
  assert.equal(jumpGroup(found.rows, 0, -1), starts.at(-1));
  assert.equal(jumpGroup([], 0, 1), 0);
});

test("arrows wrap, Home and End go to the ends", () => {
  assert.equal(stepRow(3, 2, "next"), 0);
  assert.equal(stepRow(3, 0, "previous"), 2);
  assert.equal(stepRow(3, 1, "first"), 0);
  assert.equal(stepRow(3, 1, "last"), 2);
  assert.equal(stepRow(0, 0, "next"), 0);
});

test("long text is cut on one line", () => {
  assert.equal(clip("a\n  b", 10), "a b");
  assert.equal(clip("abcdefghij", 5), "abcd…");
});

test("Cmd or Ctrl and K opens it, and nothing else does", () => {
  const key = (over: object) => ({ key: "k", metaKey: false, ctrlKey: false, altKey: false, shiftKey: false, ...over });
  assert.equal(isPaletteKey(key({ metaKey: true })), true);
  assert.equal(isPaletteKey(key({ ctrlKey: true, key: "K" })), true);
  assert.equal(isPaletteKey(key({})), false);
  assert.equal(isPaletteKey(key({ metaKey: true, shiftKey: true })), false);
});

test("the count is said in words", () => {
  assert.deepEqual([[0], [1], [4], [12, 3]].map(([count, more]) => resultsText(count!, more)), ["No matching result", "1 result", "4 results", "12 results, 3 more"]);
});
