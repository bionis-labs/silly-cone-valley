import assert from "node:assert/strict";
import { test } from "node:test";

import { CARD_PAIRS, MAX_TEXT_BYTES, cellsOfLine, imageRefUrl, linesOf, pairsForCard, pairsOf, parseShare, parseShareList, pillMeta, plainFilesOf, sharedOfTask, sizeText, tableRows, viewOf, type Share } from "./sharemodel.ts";
import { pairFiles, sideFile } from "./testing/pairs.ts";

const file = (n: number, name: string, kind: string, extra: Record<string, unknown> = {}) => ({ n, name, kind, media: "x/y", size: 1500, hash: "h", table: false, url: `/shared/s1/${n}/${name}`, ...extra });
const wire = (files: unknown[], extra: Record<string, unknown> = {}) => ({ id: "s1", persona_id: "dinesh", run_id: "r1", task_id: "", title: "Results", note: "", created_at: "2026-12-10T10:00:00Z", removed_at: null, files, ...extra });
const shareOf = (files: unknown[], extra: Record<string, unknown> = {}): Share => parseShare(wire(files, extra))!;

test("the wire becomes a share with its files in the order they were shared, and a bad row is dropped", () => {
  const share = shareOf([file(2, "b.md", "markdown"), file(1, "a.png", "image"), { n: 3, kind: "movie", url: "/x" }, "nope"]);
  assert.deepEqual(share.files.map((f) => f.name), ["a.png", "b.md"]);
  assert.equal(share.removedAt, null);
  assert.equal(parseShare({ title: "no id" }), null);
  assert.equal(parseShare(null), null);
  assert.equal(shareOf([], { removed_at: "2026-12-10T11:00:00Z" }).removedAt, "2026-12-10T11:00:00Z");
  assert.equal(parseShareList({ as_of_seq: 4, shares: [wire([]), 7] })?.shares.length, 1);
  assert.equal(parseShareList({ shares: [] }), null);
});

test("a file is shown by its kind, and a text file marked as a table is a table", () => {
  const views = [file(1, "a.png", "image"), file(2, "a.svg", "svg"), file(3, "a.md", "markdown"), file(4, "a.csv", "text", { table: true }), file(5, "a.txt", "text"), file(6, "a.html", "html"), file(7, "a.zip", "file")];
  assert.deepEqual(shareOf(views).files.map(viewOf), ["image", "svg", "markdown", "table", "text", "html", "file"]);
});

test("text too long to read in the window is a file to download, and a picture of any size is still shown", () => {
  const over = { size: MAX_TEXT_BYTES + 1 };
  const views = [file(1, "a.md", "markdown", over), file(2, "a.csv", "text", { ...over, table: true }), file(3, "a.log", "text", over), file(4, "a.log", "text", { size: MAX_TEXT_BYTES }), file(5, "a.png", "image", over), file(6, "a.html", "html", over)];
  assert.deepEqual(shareOf(views).files.map(viewOf), ["file", "file", "file", "text", "image", "html"]);
});

test("the pill says the kind and size of one file, and the count and total of several", () => {
  assert.equal(pillMeta(shareOf([file(1, "a.csv", "text", { table: true, size: 48_200 })])), "Table, 48.2 KB");
  assert.equal(pillMeta(shareOf([file(1, "a.png", "image", { size: 800 })])), "Image, 800 B");
  assert.equal(pillMeta(shareOf([file(1, "a.png", "image", { size: 1_200_000 }), file(2, "b.md", "markdown", { size: 300_000 })])), "2 files, 1.5 MB");
  assert.equal(sizeText(2000), "2 KB");
  assert.equal(sizeText(3_000_000), "3 MB");
});

test("a task lists its live shares newest first", () => {
  const make = (id: string, at: string, task: string, removed: string | null = null) => parseShare(wire([], { id, created_at: at, task_id: task, removed_at: removed }))!;
  const shares = [make("a", "2026-12-10T09:00:00Z", "t1"), make("b", "2026-12-10T11:00:00Z", "t1"), make("c", "2026-12-10T12:00:00Z", "t2"), make("d", "2026-12-10T13:00:00Z", "t1", "2026-12-10T14:00:00Z")];
  assert.deepEqual(sharedOfTask(shares, "t1").map((share) => share.id), ["b", "a"]);
});

test("a text file shows 40 lines until Show all, and Show all stops at a limit it names", () => {
  const source = Array.from({ length: 100 }, (_, at) => `line ${at}`).join("\n") + "\n";
  assert.deepEqual([linesOf(source, false).lines.length, linesOf(source, false).total], [40, 100]);
  assert.equal(linesOf(source, true).lines.length, 100);
  const huge = Array.from({ length: 11000 }, () => "x").join("\n");
  assert.deepEqual([linesOf(huge, true).lines.length, linesOf(huge, true).cut], [10000, true]);
  assert.equal(linesOf("a\r\nb\rc", false).lines.length, 3);
});

test("csv cells honour quotes, doubled quotes and tabs, and short rows are padded", () => {
  assert.deepEqual(cellsOfLine('a,"b,c","d ""q"""', ","), ["a", "b,c", 'd "q"']);
  assert.deepEqual(cellsOfLine("a\tb c\t", "\t"), ["a", "b c", ""]);
  assert.deepEqual(tableRows(["h1,h2,h3", "1,2", "3,4,5"], ","), { head: ["h1", "h2", "h3"], body: [["1", "2", ""], ["3", "4", "5"]] });
});

test("a reply's image address becomes the engine's reference address only for a path", () => {
  assert.equal(imageRefUrl("r1", "out/shot 1.png"), "/shared/ref?run=r1&path=out%2Fshot%201.png");
  assert.equal(imageRefUrl("r1", "/tmp/a.png"), "/shared/ref?run=r1&path=%2Ftmp%2Fa.png");
  for (const address of ["https://x.example/a.png", "http://x/a.png", "data:image/png;base64,AA", "javascript:alert(1)", "//host/a.png", "\\\\host\\a.png", "file:///etc/passwd", "", "a\u0000b.png", "x".repeat(2000)]) assert.equal(imageRefUrl("r1", address), null, address);
  assert.equal(imageRefUrl("", "a.png"), null);
});

test("files that carry a pair number and two sides become one pair, and the rest stay plain files", () => {
  const share = shareOf([...pairFiles(2, 1, "Settings, dark"), file(1, "notes.md", "markdown"), sideFile(5, 2, "after", "Menu"), sideFile(4, 2, "before", "Menu")]);
  assert.deepEqual(pairsOf(share).map((pair) => [pair.n, pair.label, pair.before.n, pair.after.n]), [[1, "Settings, dark", 2, 3], [2, "Menu", 4, 5]]);
  assert.deepEqual(plainFilesOf(share).map((f) => f.n), [1]);
});

test("a pair with a missing or doubled side is left out, and its pictures show as plain files", () => {
  const share = shareOf([sideFile(1, 1, "before", "Half"), sideFile(2, 2, "before", "Twice"), sideFile(3, 2, "before", "Twice"), sideFile(4, 2, "after", "Twice"), sideFile(5, 3, "middle" as "after", "Odd")]);
  assert.deepEqual(pairsOf(share), []);
  assert.deepEqual(plainFilesOf(share).map((f) => f.n), [1, 2, 3, 4, 5]);
});

test("the pill counts a before and after pair as a pair", () => {
  assert.equal(pillMeta(shareOf(pairFiles(1, 1, "A").map((f) => ({ ...f, size: 600_000 })))), "1 before and after pair, 1.2 MB");
  assert.equal(pillMeta(shareOf([file(1, "a.md", "markdown", { size: 600_000 }), ...pairFiles(2, 1, "A").map((f) => ({ ...f, size: 600_000 })), ...pairFiles(4, 2, "B").map((f) => ({ ...f, size: 600_000 }))])), "1 file and 2 before and after pairs, 3 MB");
  assert.equal(pillMeta(shareOf([file(1, "a.md", "markdown"), file(2, "b.md", "markdown"), ...pairFiles(3, 1, "A")])), "2 files and 1 before and after pair, 803 KB");
});

const pairShare = (id: string, taskId: string, createdAt: string, label: string, extra: Record<string, unknown> = {}) =>
  parseShare({ id, task_id: taskId, title: label, created_at: createdAt, files: pairFiles(1, 1, label).map((file) => ({ ...file, url: `/shared/${id}/${file.n}/${file.name}` })), ...extra })!;
const labelsOf = (found: { shown: { taskId: string; pair: { label: string } }[] }) => found.shown.map(({ taskId, pair }) => `${taskId} ${pair.label}`);

test("a card takes the newest pair of each task in the order of the plan", () => {
  const shares = [pairShare("s3", "t2", "2026-12-03T00:00:00Z", "two new"), pairShare("s1", "t1", "2026-12-05T00:00:00Z", "one"), pairShare("s2", "t2", "2026-12-02T00:00:00Z", "two old")];
  assert.deepEqual(labelsOf(pairsForCard(shares, ["t1", "t2"])), ["t1 one", "t2 two new"]);
  assert.deepEqual(labelsOf(pairsForCard(shares, ["t2", "t1"])), ["t2 two new", "t1 one"]);
});

test("the newest share that has a pair gives its first pair", () => {
  const plain = parseShare({ id: "s9", task_id: "t1", title: "notes", created_at: "2026-12-09T00:00:00Z", files: [{ n: 1, name: "a.md", kind: "markdown", url: "/shared/s9/1/a.md" }] })!;
  const two = parseShare({ id: "s2", task_id: "t1", created_at: "2026-12-02T00:00:00Z", files: [...pairFiles(3, 2, "second"), ...pairFiles(1, 1, "first")] })!;
  assert.deepEqual(labelsOf(pairsForCard([plain, two], ["t1"])), ["t1 first"]);
});

test("of two shares of the same moment the later id gives the pair", () => {
  const at = "2026-12-01T00:00:00Z";
  const shares = [pairShare("s1", "t1", at, "lower"), pairShare("s2", "t1", at, "higher")];
  assert.deepEqual(labelsOf(pairsForCard(shares, ["t1"])), ["t1 higher"]);
  assert.deepEqual(labelsOf(pairsForCard([...shares].reverse(), ["t1"])), ["t1 higher"]);
});

test("a task with no pair, a removed share and a share of plain files add nothing", () => {
  const plain = parseShare({ id: "s9", task_id: "t2", title: "notes", files: [{ n: 1, name: "a.md", kind: "markdown", url: "/shared/s9/1/a.md" }] })!;
  const removed = pairShare("s1", "t1", "2026-12-05T00:00:00Z", "gone", { removed_at: "2026-12-06T00:00:00Z" });
  assert.deepEqual(pairsForCard([plain, removed], ["t1", "t2", "t3"]), { shown: [], more: 0 });
  assert.deepEqual(labelsOf(pairsForCard([removed, pairShare("s0", "t1", "2026-12-01T00:00:00Z", "before the removed one")], ["t1"])), ["t1 before the removed one"]);
});

test("a card shows four tasks and counts the rest", () => {
  const ids = ["t1", "t2", "t3", "t4", "t5", "t6"];
  const found = pairsForCard(ids.map((id) => pairShare(`s-${id}`, id, "2026-12-01T00:00:00Z", id)), [...ids, "t7"]);
  assert.equal(CARD_PAIRS, 4);
  assert.deepEqual(found.shown.map((entry) => entry.taskId), ["t1", "t2", "t3", "t4"]);
  assert.equal(found.more, 2);
});
