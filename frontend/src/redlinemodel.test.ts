import assert from "node:assert/strict";
import { test } from "node:test";

import { defaultDiffMode, CHANGED_LINES_LIMIT, redlineOf, ROWS_LIMIT, type RedlineBlock, type RedlineFile, type RedlineRow } from "./redlinemodel.ts";
import { pick, seeded, unifiedDiff } from "./testing/diffkit.ts";
import { newTextOf, oldTextOf } from "./worddiff.ts";

const rowsOf = (blocks: RedlineBlock[]): RedlineRow[] => blocks.flatMap((block) => (block.kind === "rows" ? block.rows : []));
const shape = (row: RedlineRow) => `${row.change}|${row.pieces.map((piece) => `${piece.mark}:${piece.text}`).join("|")}`;
const filesOf = (text: string, truncated = false): RedlineFile[] => redlineOf(text, truncated)!;

test("a document task and a research task read as a redline, and a code task as a plain diff", () => {
  assert.equal(defaultDiffMode("document"), "redline");
  assert.equal(defaultDiffMode("research"), "redline");
  assert.equal(defaultDiffMode("code"), "plain");
});

const guide = `diff --git a/guide.md b/guide.md
--- a/guide.md
+++ b/guide.md
@@ -1,5 +1,5 @@
 # Guide
-The quick brown fox jumps over the dog.
+The quick red fox jumps over the lazy dog.

 Unchanged paragraph.
-Gone paragraph, entirely removed.
+Fresh text.
@@ -40,2 +40,3 @@
 tail
+appended line
 end
`;

test("a changed line marks the words inside it, an unchanged line is plain, and a blank line is an empty row", () => {
  const [file] = filesOf(guide);
  const rows = rowsOf(file.blocks);
  assert.equal(shape(rows[0]), "none|same:# Guide");
  assert.equal(shape(rows[1]), "changed|same:The quick |del:brown|add:red|same: fox jumps over the|add: lazy|same: dog.");
  assert.deepEqual([rows[2].change, rows[2].pieces], ["none", []]);
});

test("a pair of lines with almost nothing in common is shown as a removed line and an added line, not a mess of words", () => {
  const [file] = filesOf(guide);
  const rows = rowsOf(file.blocks);
  assert.equal(shape(rows[4]), "removed|del:Gone paragraph, entirely removed.");
  assert.equal(shape(rows[5]), "added|add:Fresh text.");
});

const changedRows = (before: string, after: string) => rowsOf(filesOf(`diff --git a/a.md b/a.md\n--- a/a.md\n+++ b/a.md\n@@ -1 +1 @@\n-${before}\n+${after}\n`)[0].blocks);

test("a sentence added to the end of a line is one added piece after the unchanged line, however long the new text is", () => {
  const rows = changedRows("Rate limits apply per tenant.", "Rate limits apply per tenant. Each tenant gets 100 requests a minute, and the limit resets every sixty seconds.");
  assert.deepEqual(rows.map((row) => row.change), ["changed"]);
  assert.deepEqual(rows[0].pieces.map((piece) => piece.mark), ["same", "add"]);
});

test("a heading that is extended keeps its old words unchanged and adds the new ones", () => {
  const rows = changedRows("## Limits", "## Limits and quotas for every tenant");
  assert.deepEqual(rows.map((row) => row.change), ["changed"]);
  assert.equal(shape(rows[0]), "changed|same:## Limits|add: and quotas for every tenant");
});

test("a gap between two hunks says how many lines were left out, and the first hunk at the top has no gap", () => {
  const [file] = filesOf(guide);
  assert.deepEqual(file.blocks.map((block) => (block.kind === "gap" ? `gap ${block.hidden}` : "rows")), ["rows", "gap 34", "rows"]);
});

test("lines left over in a block stay whole, and lines paired by position but unlike each other are split into a removal and an addition", () => {
  const [file] = filesOf("diff --git a/a.md b/a.md\n--- a/a.md\n+++ b/a.md\n@@ -1,3 +1,2 @@\n-alpha beta\n-gamma delta\n-epsilon\n+alpha gamma\n+extra\n");
  assert.deepEqual(rowsOf(file.blocks).map((row) => row.change), ["changed", "removed", "added", "removed"]);
});

test("a new file is plain lines under its status, with no mark and no bar, and a deleted file is all removed lines", () => {
  const [added, removed] = filesOf("diff --git a/n.md b/n.md\nnew file mode 100644\n--- /dev/null\n+++ b/n.md\n@@ -0,0 +1,2 @@\n+one\n+\ndiff --git a/g.md b/g.md\ndeleted file mode 100644\n--- a/g.md\n+++ /dev/null\n@@ -1,2 +0,0 @@\n-one\n-two\n");
  assert.equal(added.status, "added");
  assert.deepEqual(rowsOf(added.blocks).map(shape), ["none|same:one", "none|"]);
  assert.deepEqual(rowsOf(removed.blocks).map((row) => row.change), ["removed", "removed"]);
  assert.equal(removed.blocks.some((block) => block.kind === "gap"), false);
});

test("a change of the final newline alone is a changed row with a note, not an unchanged line", () => {
  const [file] = filesOf("diff --git a/e.txt b/e.txt\n--- a/e.txt\n+++ b/e.txt\n@@ -1 +1 @@\n-same\n\\ No newline at end of file\n+same\n");
  const [row] = rowsOf(file.blocks);
  assert.deepEqual([row.change, row.note], ["changed", "A final newline was added."]);
  const [back] = filesOf("diff --git a/e.txt b/e.txt\n--- a/e.txt\n+++ b/e.txt\n@@ -1 +1 @@\n-same\n+same\n\\ No newline at end of file\n");
  assert.equal(rowsOf(back.blocks)[0].note, "The final newline was removed.");
});

test("two lines too long to compare word by word are marked whole, and the file says so", () => {
  const many = (prefix: string) => Array.from({ length: 900 }, (_, at) => `${prefix}${at}`).join(" ");
  const [file] = filesOf(`diff --git a/l.md b/l.md\n--- a/l.md\n+++ b/l.md\n@@ -1 +1 @@\n-${many("a")}\n+${many("b")}\n`);
  assert.equal(file.coarse, true);
  assert.deepEqual(rowsOf(file.blocks).map((row) => row.change), ["removed", "added"]);
});

test("a very long line with one changed word is compared by word, because the table is charged for what is left after the shared ends are cut", () => {
  const words = Array.from({ length: 2000 }, (_, at) => `word${at}`);
  const changed = words.map((word, at) => (at === 1000 ? "CHANGED" : word));
  const [file] = filesOf(`diff --git a/l.md b/l.md\n--- a/l.md\n+++ b/l.md\n@@ -1 +1 @@\n-${words.join(" ")}\n+${changed.join(" ")}\n`);
  assert.equal(file.coarse, false);
  assert.deepEqual(rowsOf(file.blocks).map((row) => row.change), ["changed"]);
});

test("a file with more changed lines than the limit is marked whole from the start", () => {
  const count = CHANGED_LINES_LIMIT / 2 + 1;
  const before = Array.from({ length: count }, (_, at) => `line number ${at} stays mostly`);
  const after = before.map((line) => `${line} but changes`);
  const [file] = filesOf(unifiedDiff("big.md", before, after, 0));
  assert.equal(file.coarse, true);
  assert.ok(rowsOf(file.blocks).every((row) => row.change === "removed" || row.change === "added"));
});

test("a file whose word comparisons use up the work budget finishes the rest as whole lines", () => {
  const count = 700;
  const sentence = (at: number, mark: string) => `${mark}${at} ${Array.from({ length: 60 }, (_, word) => `w${at}x${word}`).join(" ")} ${mark}`;
  const before = Array.from({ length: count }, (_, at) => sentence(at, "old"));
  const after = Array.from({ length: count }, (_, at) => sentence(at, "new"));
  const [file] = filesOf(unifiedDiff("budget.md", before, after, 0));
  const changes = rowsOf(file.blocks).map((row) => row.change);
  assert.equal(file.coarse, true);
  assert.ok(changes.includes("changed"), "the first lines are still compared by word");
  assert.ok(changes.includes("removed"), "the last lines are whole");
});

test("a change longer than the row limit is not built, so the page can show the plain diff", () => {
  const text = (lines: number) => `diff --git a/ids.txt b/ids.txt\nnew file mode 100644\n--- /dev/null\n+++ b/ids.txt\n@@ -0,0 +1,${lines} @@\n${Array.from({ length: lines }, (_, at) => `+${at}`).join("\n")}\n`;
  assert.equal(redlineOf(text(ROWS_LIMIT + 1), false), null);
  assert.equal(filesOf(text(ROWS_LIMIT))[0].blocks.length, 1);
  assert.equal(redlineOf(text(130_000), false), null);
});

test("a cut diff drops a last file that has no lines yet, and keeps one that has", () => {
  const whole = "diff --git a/a.md b/a.md\n--- a/a.md\n+++ b/a.md\n@@ -1 +1 @@\n-x\n+y\n";
  assert.deepEqual(filesOf(`${whole}diff --git a/b.md b/b.md\nindex 1..2`, true).map((file) => file.path), ["a.md"]);
  assert.deepEqual(filesOf(`${whole}diff --git a/b.md b/b.md\n--- a/b.md\n+++ b/b.md\n@@ -1,40 +1,40 @@\n-start`, true).map((file) => file.path), ["a.md", "b.md"]);
  assert.deepEqual(filesOf(`${whole}diff --git a/run.sh b/run.sh\nold mode 100644\nnew mode 100755\n`, false).map((file) => file.path), ["a.md", "run.sh"]);
  assert.equal(filesOf(`${whole}diff --git a/run.sh b/run.sh\nold mode 100644\nnew mode 100755\n`)[1].blocks.length, 0);
});

test("empty text and text that is not a diff give no files", () => {
  assert.deepEqual(filesOf(""), []);
  assert.deepEqual(filesOf("just words\n"), []);
});

const vocabulary = ["", "the quick brown fox", "the slow brown fox", "# Title", "- item one", "- item two", "日本語 café", "a b c d e f", "x y", "  indented words here", "-- dashes", "++ pluses"];

test("the unchanged and removed text of every row is the old document and the unchanged and added text is the new one, for random edits", () => {
  const random = seeded(99);
  for (let round = 0; round < 150; round++) {
    const before = Array.from({ length: Math.floor(random() * 25) }, () => pick(random, vocabulary));
    const after = before.filter(() => random() > 0.2).map((line) => (random() > 0.8 ? `${line} extra words` : line)).concat(random() > 0.5 ? [pick(random, vocabulary)] : []);
    const [file] = filesOf(unifiedDiff("r.md", before, after, 1000));
    if (file === undefined || file.blocks.length === 0) {
      assert.deepEqual(before, after);
      continue;
    }
    const rows = rowsOf(file.blocks);
    assert.deepEqual(rows.filter((row) => row.change !== "added").map((row) => oldTextOf(row.pieces)), before);
    assert.deepEqual(rows.filter((row) => row.change !== "removed").map((row) => newTextOf(row.pieces)), after);
  }
});
