import assert from "node:assert/strict";
import { test } from "node:test";

import { isIdle, monitorLabel, parseMonitor, rowsOf, scrollOffset, spokenLine, SCROLL_PAUSE_SECONDS, SCROLL_ROWS_PER_SECOND } from "./monitormodel.ts";

const wire = (roots: unknown[] = [], more = false) => ({ persona_id: "dinesh", task_id: "t1", roots, more });
const root = (name: string, files: unknown[]) => ({ root: name, branch: "main", files });
const file = (path: string, lines: { kind: string; text: string }[]) => ({ path, added: lines.filter((l) => l.kind === "add").length, removed: lines.filter((l) => l.kind === "remove").length, lines });

test("the engine's answer is read into a view and anything out of shape is refused whole", () => {
  const view = parseMonitor(wire([root("r1", [file("a.go", [{ kind: "add", text: "x" }])])]));
  assert.equal(view?.taskId, "t1");
  assert.equal(view?.roots[0].files[0].lines[0].text, "x");
  for (const bad of [null, [], {}, { ...wire(), more: "no" }, wire([{ root: "r1" }]), wire([root("r1", [{ path: "a", added: -1, removed: 0, lines: [] }])]), wire([root("r1", [file("a", [{ kind: "shell", text: "x" }])])])]) assert.equal(parseMonitor(bad), null);
});

test("rows are the files and their lines in order, with the root named only when there are several", () => {
  const one = parseMonitor(wire([root("r1", [file("a.go", [{ kind: "hunk", text: "func f" }, { kind: "remove", text: "old" }, { kind: "add", text: "new" }])])]))!;
  assert.deepEqual(rowsOf(one).map((row) => [row.kind, row.text]), [["file", "a.go"], ["hunk", "func f"], ["remove", "old"], ["add", "new"]]);
  assert.equal(rowsOf(one)[0].stat, "+1 -1");
  const two = parseMonitor(wire([root("r1", [file("a", [{ kind: "add", text: "x" }])]), root("r2", [file("b", [{ kind: "add", text: "y" }])])], true))!;
  assert.deepEqual(rowsOf(two).map((row) => row.kind), ["root", "file", "add", "root", "file", "add", "more"]);
});

test("nothing to show is idle: no task, no files or no answer", () => {
  assert.equal(isIdle(null), true);
  assert.equal(isIdle(parseMonitor({ ...wire(), task_id: "" })), true);
  assert.equal(isIdle(parseMonitor(wire())), true);
  assert.equal(isIdle(parseMonitor(wire([root("r1", [file("a", [{ kind: "add", text: "x" }])])]))), false);
});

test("a long diff scrolls slowly from the top, rests at each end and starts again", () => {
  const rows = 50;
  const visible = 20;
  const travel = (rows - visible) / SCROLL_ROWS_PER_SECOND;
  assert.equal(scrollOffset(rows, visible, 0), 0);
  assert.equal(scrollOffset(rows, visible, SCROLL_PAUSE_SECONDS), 0);
  assert.equal(scrollOffset(rows, visible, SCROLL_PAUSE_SECONDS + 1), SCROLL_ROWS_PER_SECOND);
  assert.equal(scrollOffset(rows, visible, SCROLL_PAUSE_SECONDS + travel + 0.5), rows - visible);
  assert.equal(scrollOffset(rows, visible, SCROLL_PAUSE_SECONDS * 2 + travel), 0);
  assert.equal(scrollOffset(10, visible, 99), 0, "a short diff stays put");
  assert.equal(scrollOffset(rows, visible, -1), 0);
  assert.equal(scrollOffset(rows, visible, Number.NaN), 0);
});

test("each row has words for a screen reader", () => {
  const view = parseMonitor(wire([root("r1", [file("a.go", [{ kind: "add", text: "new" }, { kind: "context", text: "same" }])])], true))!;
  assert.deepEqual(rowsOf(view).map(spokenLine), ["File: a.go, +1 -0", "Added: new", "Unchanged: same", "More changes are not shown"]);
  assert.equal(monitorLabel("Dinesh", null), "Dinesh's monitor, no changes yet");
  assert.equal(monitorLabel("Dinesh", view), "Dinesh's monitor, the changes in their working folder");
});
