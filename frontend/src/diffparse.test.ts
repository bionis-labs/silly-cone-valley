import assert from "node:assert/strict";
import { test } from "node:test";

import { parseDiff } from "./diffparse.ts";
import { pick, seeded, unifiedDiff } from "./testing/diffkit.ts";

const modified = `diff --git a/docs/guide.md b/docs/guide.md
index 1111111..2222222 100644
--- a/docs/guide.md
+++ b/docs/guide.md
@@ -1,4 +1,4 @@
 # Guide
-Old line.
+New line.
 Same.
 Same too.
@@ -20,3 +20,4 @@ Heading
 keep
+added
 keep
 keep
`;

test("a modified file gives its path, status and each hunk with the kind, text and start of every line", () => {
  const [file, ...rest] = parseDiff(modified);
  assert.equal(rest.length, 0);
  assert.equal(file.path, "docs/guide.md");
  assert.equal(file.status, "changed");
  assert.equal(file.hunks.length, 2);
  assert.deepEqual([file.hunks[0].oldStart, file.hunks[0].newStart, file.hunks[1].oldStart, file.hunks[1].newStart], [1, 1, 20, 20]);
  assert.deepEqual(file.hunks[0].lines.map((line) => `${line.kind}:${line.text}`), ["context:# Guide", "del:Old line.", "add:New line.", "context:Same.", "context:Same too."]);
  assert.deepEqual(file.hunks[1].lines.map((line) => line.kind), ["context", "add", "context", "context"]);
});

test("a new file and a deleted file carry their status and the null side of the header", () => {
  const files = parseDiff(`diff --git a/new.md b/new.md
new file mode 100644
index 0000000..3333333
--- /dev/null
+++ b/new.md
@@ -0,0 +1,2 @@
+one
+two
diff --git a/gone.md b/gone.md
deleted file mode 100644
index 4444444..0000000
--- a/gone.md
+++ /dev/null
@@ -1,2 +0,0 @@
-one
-two
`);
  assert.deepEqual(files.map((file) => [file.path, file.status, file.hunks[0].lines.length]), [["new.md", "added", 2], ["gone.md", "deleted", 2]]);
  assert.equal(files[0].hunks[0].newStart, 1);
});

test("a no-newline marker is attached to the line before it, whichever side it ends", () => {
  const [file] = parseDiff(`diff --git a/n.txt b/n.txt
--- a/n.txt
+++ b/n.txt
@@ -1,2 +1,2 @@
 keep
-last
\\ No newline at end of file
+last
`);
  assert.deepEqual(file.hunks[0].lines.map((line) => [line.kind, line.noEol]), [["context", false], ["del", true], ["add", false]]);
});

test("a diff cut in the middle of a hunk keeps the lines it has and does not run into anything", () => {
  const [file] = parseDiff("diff --git a/t.md b/t.md\n--- a/t.md\n+++ b/t.md\n@@ -1,50 +1,50 @@\n context\n-gone\n+com");
  assert.deepEqual(file.hunks[0].lines.map((line) => `${line.kind}:${line.text}`), ["context:context", "del:gone", "add:com"]);
});

test("empty text, only blank lines and text that is not a diff give no files", () => {
  assert.deepEqual(parseDiff(""), []);
  assert.deepEqual(parseDiff("\n\n"), []);
  assert.deepEqual(parseDiff("hello\nthere\n"), []);
});

test("Windows line endings are dropped from every line", () => {
  const [file] = parseDiff("diff --git a/w.md b/w.md\r\n--- a/w.md\r\n+++ b/w.md\r\n@@ -1 +1 @@\r\n-old\r\n+new\r\n");
  assert.equal(file.path, "w.md");
  assert.deepEqual(file.hunks[0].lines.map((line) => line.text), ["old", "new"]);
});

test("a removed line that starts with two dashes and an added line that starts with two pluses are lines, not headers", () => {
  const [file, ...rest] = parseDiff(`diff --git a/d.md b/d.md
--- a/d.md
+++ b/d.md
@@ -1,2 +1,2 @@
--- gone
-- gone too
+++ came
++ came too
`);
  assert.equal(rest.length, 0);
  assert.deepEqual(file.hunks[0].lines.map((line) => `${line.kind}:${line.text}`), ["del:-- gone", "del:- gone too", "add:++ came", "add:+ came too"]);
});

test("a blank context line that lost its leading space still counts as a context line", () => {
  const [file] = parseDiff("diff --git a/b.md b/b.md\n--- a/b.md\n+++ b/b.md\n@@ -1,3 +1,3 @@\n a\n\n-b\n+c\n");
  assert.deepEqual(file.hunks[0].lines.map((line) => `${line.kind}:${line.text}`), ["context:a", "context:", "del:b", "add:c"]);
});

test("a hunk header without counts means one line on each side", () => {
  const [file] = parseDiff("--- a/one.md\n+++ b/one.md\n@@ -3 +3 @@\n-a\n+b\n");
  assert.equal(file.path, "one.md");
  assert.deepEqual([file.hunks[0].oldStart, file.hunks[0].lines.length], [3, 2]);
});

test("a plain unified diff with no git header gives each file from its dash and plus lines", () => {
  const files = parseDiff("--- a/p.md\t2026-01-01\n+++ b/p.md\t2026-01-02\n@@ -1 +1 @@\n-a\n+b\n--- a/q.md\n+++ b/q.md\n@@ -1 +1 @@\n-c\n+d\n");
  assert.deepEqual(files.map((file) => file.path), ["p.md", "q.md"]);
});

test("a quoted path with octal escapes is read as its UTF-8 name", () => {
  const [file] = parseDiff('diff --git "a/caf\\303\\251.md" "b/caf\\303\\251.md"\n--- "a/caf\\303\\251.md"\n+++ "b/caf\\303\\251.md"\n@@ -1 +1 @@\n-a\n+b\n');
  assert.equal(file.path, "café.md");
});

test("a path with spaces is read from the header when both sides are equal", () => {
  const [file] = parseDiff("diff --git a/my notes/a b.md b/my notes/a b.md\nindex 1..2 100644\n");
  assert.equal(file.path, "my notes/a b.md");
});

test("a change of mode alone is a file with no hunks", () => {
  const [file] = parseDiff("diff --git a/run.sh b/run.sh\nold mode 100644\nnew mode 100755\n");
  assert.deepEqual([file.path, file.status, file.hunks.length], ["run.sh", "changed", 0]);
});

test("text before the first header, such as a commit line, is ignored", () => {
  assert.equal(parseDiff("commit abc\nAuthor: x\n\n" + modified).length, 1);
});

const vocabulary = ["", "plain", "two words", "-- dashes", "++ pluses", "--- three", "+++ three", "@@ -1 +1 @@", "diff --git a/x b/x", "\\ not a marker", "日本語 text", "trailing space ", "  indented", "é"];

test("parsing a generated diff reproduces the old lines from the context and removed lines and the new lines from the context and added lines of every hunk", () => {
  const random = seeded(23);
  for (let round = 0; round < 150; round++) {
    const before = Array.from({ length: Math.floor(random() * 30) }, () => pick(random, vocabulary));
    const after = before.filter(() => random() > 0.2).flatMap((line) => (random() > 0.85 ? [line, pick(random, vocabulary)] : [line]));
    const diff = unifiedDiff("gen.md", before, after);
    const files = parseDiff(diff);
    if (JSON.stringify(before) === JSON.stringify(after)) {
      assert.deepEqual(files.flatMap((file) => file.hunks), []);
      continue;
    }
    assert.equal(files.length, 1);
    let removed = 0;
    let added = 0;
    for (const hunk of files[0].hunks) {
      const oldSide = hunk.lines.filter((line) => line.kind !== "add").map((line) => line.text);
      const newSide = hunk.lines.filter((line) => line.kind !== "del").map((line) => line.text);
      assert.deepEqual(oldSide, before.slice(hunk.oldStart - (oldSide.length === 0 ? 0 : 1), hunk.oldStart - (oldSide.length === 0 ? 0 : 1) + oldSide.length));
      assert.deepEqual(newSide, after.slice(hunk.newStart - (newSide.length === 0 ? 0 : 1), hunk.newStart - (newSide.length === 0 ? 0 : 1) + newSide.length));
      removed += hunk.lines.filter((line) => line.kind === "del").length;
      added += hunk.lines.filter((line) => line.kind === "add").length;
    }
    assert.equal(removed - added, before.length - after.length);
  }
});

test("cutting a generated diff at every byte gives the start of the full parse: the same files, the same hunks, the same lines, and a last line that is the start of the full one", () => {
  const random = seeded(5);
  const before = Array.from({ length: 12 }, () => pick(random, vocabulary));
  const after = before.map((line, at) => (at % 3 === 0 ? `${line} changed` : line));
  const diff = `${unifiedDiff("one.md", before, after)}${unifiedDiff("two.md", before.slice(2), after.slice(2))}`;
  const full = parseDiff(diff);
  assert.equal(full.length, 2);
  for (let cut = 0; cut <= diff.length; cut++) {
    const prefix = parseDiff(diff.slice(0, cut));
    assert.ok(prefix.length <= full.length);
    prefix.forEach((file, fileAt) => {
      assert.ok(file.hunks.length <= full[fileAt].hunks.length);
      file.hunks.forEach((hunk, hunkAt) => {
        const whole = full[fileAt].hunks[hunkAt];
        const last = hunk.lines.length - 1;
        assert.deepEqual(hunk.lines.slice(0, Math.max(last, 0)), whole.lines.slice(0, Math.max(last, 0)));
        if (last >= 0) {
          assert.equal(hunk.lines[last].kind, whole.lines[last].kind);
          assert.ok(whole.lines[last].text.startsWith(hunk.lines[last].text));
        }
        if (hunkAt < file.hunks.length - 1) assert.deepEqual(hunk, whole);
      });
    });
  }
});

test("lines of one hundred thousand lines parse without a stack error", () => {
  const count = 130_000;
  const text = `diff --git a/ids.txt b/ids.txt\nnew file mode 100644\n--- /dev/null\n+++ b/ids.txt\n@@ -0,0 +1,${count} @@\n${Array.from({ length: count }, (_, at) => `+${at % 1000}`).join("\n")}\n`;
  const [file] = parseDiff(text);
  assert.equal(file.hunks[0].lines.length, count);
});
