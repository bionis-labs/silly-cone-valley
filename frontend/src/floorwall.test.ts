import assert from "node:assert/strict";
import { test } from "node:test";

import { stages } from "./board.ts";
import { boxOf as thingBox, facing, fitCamera, layoutOf, planOf, project, shownThing, thingsOf } from "./floorscene.ts";
import { boardOf, emptyWall, gridOf, NOTE_COLOURS, placeNotes, WALL_CAP, wallAnchor, wallLabel, wallMore, wallOf } from "./floorwall.ts";
import { showPack } from "./pack.ts";
import { task } from "./testing/floorkit.ts";
import type { TaskState } from "./api.ts";

const many = (count: number, state: TaskState, extra: (i: number) => object = () => ({})) => Array.from({ length: count }, (_, i) => task(`${state}-${String(i).padStart(3, "0")}`, { state, ...extra(i) }));

test("the wall counts the Board's columns, one count per column and in the Board's order, and its words are the Board's titles", () => {
  const view = wallOf([...many(3, "active"), ...many(2, "verifying"), ...many(1, "ready")]);
  assert.deepEqual(view.counts.map((count) => count.title), stages.filter((stage) => stage.id !== "off").map((stage) => stage.title));
  assert.deepEqual(view.counts.filter((count) => count.count > 0).map((count) => [count.stage, count.count]), [["ready", 1], ["working", 3], ["checking", 2]]);
  assert.equal(wallLabel(view), "Task wall: 6 tasks, 1 ready, 3 working, 2 checking");
  assert.equal(view.total, 6);
  assert.equal(view.notes.length, 6);
});

test("tasks off the Board (frozen, deferred, cancelled) are neither counted nor drawn", () => {
  const view = wallOf([...many(2, "frozen"), ...many(1, "deferred"), ...many(4, "cancelled"), ...many(1, "draft")]);
  assert.equal(view.total, 1);
  assert.equal(wallLabel(view), "Task wall: 1 task, 1 planning");
});

test("an empty wall says so and draws nothing", () => {
  const view = wallOf([]);
  assert.deepEqual(view, emptyWall);
  assert.equal(wallLabel(view), "Task wall: no tasks");
  assert.deepEqual(view.notes, []);
  assert.equal(wallMore(view), "");
  assert.equal(placeNotes(boardOf(showPack)!, view.notes).length, 0);
});

test("notes run by column, then by age with the oldest first, then by id, whatever order the tasks arrive in", () => {
  const tasks = [
    task("b", { state: "active", state_since: "2026-12-01T10:00:00Z" }),
    task("a", { state: "active", state_since: "2026-12-01T10:00:00Z" }),
    task("old", { state: "active", state_since: "2026-11-30T10:00:00Z" }),
    task("unknown", { state: "active", state_since: "" }),
    task("ready", { state: "ready", state_since: "2026-12-02T10:00:00Z" }),
    task("done", { state: "done", state_since: "2026-11-01T10:00:00Z" }),
  ];
  const expected = ["ready", "old", "a", "b", "unknown", "done"];
  assert.deepEqual(wallOf(tasks).notes.map((note) => note.id), expected);
  assert.deepEqual(wallOf([...tasks].reverse()).notes.map((note) => note.id), expected);
});

test("a very large board draws at most 60 notes, the earliest columns first, counts everything, and says how many are left out", () => {
  const view = wallOf([...many(10, "active"), ...many(40, "verifying"), ...many(200, "done")]);
  assert.equal(view.notes.length, WALL_CAP);
  assert.equal(view.total, 250);
  assert.equal(view.more, 190);
  assert.equal(wallMore(view), "+190 more are not drawn on the wall");
  const drawn = (stage: string) => view.notes.filter((note) => note.stage === stage).length;
  assert.deepEqual([drawn("working"), drawn("checking"), drawn("done")], [10, 25, 25], "the sixty are shared out: a small column in full, the big ones evenly");
  assert.match(wallLabel(view), /^Task wall: 250 tasks, 10 working, 40 checking, 200 done$/);
  assert.equal(wallOf(many(60, "ready")).more, 0);
  assert.equal(wallOf(many(61, "ready")).more, 1);
});

test("the grid grows with the count, so a few tasks are big notes and sixty are small ones that still fit the board", () => {
  assert.deepEqual([0, 1, 14, 15, 30, 31, 60].map((count) => gridOf(count).cols * gridOf(count).rows >= count), [true, true, true, true, true, true, true]);
  assert.ok(gridOf(3).cols < gridOf(60).cols);
  const board = boardOf(showPack)!;
  for (const count of [1, 14, 15, 30, 60]) {
    const notes = placeNotes(board, wallOf(many(count, "active")).notes);
    assert.equal(notes.length, count);
    for (const note of notes) {
      assert.ok(note.x >= board.x0 && note.x + note.w <= board.x0 + board.width, `${count} inside across`);
      assert.ok(note.top <= board.top && note.top - note.h >= board.top - board.height, `${count} inside down`);
      assert.ok(note.w > 0 && note.h > 0);
    }
    const spots = new Set(notes.map((note) => `${note.x.toFixed(4)},${note.top.toFixed(4)}`));
    assert.equal(spots.size, count, `${count} notes never share a spot`);
  }
});

test("every column has its own colour, and no two columns share one", () => {
  const colours = Object.values(NOTE_COLOURS);
  assert.equal(new Set(colours).size, colours.length);
  assert.equal(colours.length, wallOf([]).counts.length);
  for (const stage of wallOf([]).counts.map((count) => count.stage)) assert.match(NOTE_COLOURS[stage], /^#[0-9a-f]{6}$/);
});

test("the wall is the whiteboard of the owner's room, and a pack without that room has none", () => {
  const board = boardOf(showPack)!;
  const room = showPack.rooms.find((candidate) => candidate.id === "office")!;
  assert.equal(board.x0, room.rect.x + 2.1);
  assert.equal(board.width, 4.8);
  assert.equal(board.height, 6.2);
  assert.equal(boardOf({ ...showPack, rooms: showPack.rooms.filter((candidate) => candidate.id !== "office") }), null);
  assert.deepEqual(wallAnchor(board), [board.x0 + 2.4, 0, board.top]);
});

test("the wall is a back-wall thing whose box is the board, and a back wall turned away from the viewer is not shown", () => {
  const plan = planOf(showPack);
  const board = boardOf(showPack)!;
  const wall = thingsOf(showPack).find((thing) => thing.id === "wall")!;
  assert.equal(wall.back, true);
  assert.deepEqual(wall.foot, { x0: board.x0, y0: 0, x1: board.x0 + board.width, y1: 0 });
  assert.equal(wall.high, board.top);
  assert.equal(wall.low, board.top - board.height);
  const layout = layoutOf(plan, 1000, 760, fitCamera(plan));
  assert.equal(shownThing(layout, wall), true);
  const box = thingBox(layout, wall.foot, wall.low, wall.high);
  const [cx, cy] = project(layout, board.x0 + board.width / 2, 0, board.top - board.height / 2);
  assert.ok(cx > box.x && cx < box.x + box.w && cy > box.y && cy < box.y + box.h);
  const [floorX, floorY] = project(layout, 20, 10);
  assert.ok(floorX < box.x || floorX > box.x + box.w || floorY < box.y || floorY > box.y + box.h);
  const behind = layoutOf(plan, 1000, 760, fitCamera(plan, 2));
  assert.equal(facing(behind, "N"), false);
  assert.equal(shownThing(behind, wall), false);
});

test("the cap is shared across the columns: every column that has tasks keeps at least one note, however many another has, in a fixed order", () => {
  const view = wallOf([...many(500, "ready"), ...many(1, "active"), ...many(1, "done"), ...many(2, "changes_requested")]);
  assert.equal(view.notes.length, WALL_CAP);
  const drawn = (stage: string) => view.notes.filter((note) => note.stage === stage).length;
  assert.deepEqual([drawn("ready"), drawn("working"), drawn("changes"), drawn("done")], [56, 1, 2, 1]);
  assert.deepEqual(view.notes.map((note) => note.stage).filter((stage, i, all) => i === 0 || stage !== all[i - 1]), ["ready", "working", "changes", "done"], "columns stay in the Board's order");
  const sevenColumns = wallOf((["draft", "ready", "active", "verifying", "changes_requested", "verified", "done"] as const).flatMap((state) => many(100, state)));
  assert.deepEqual(sevenColumns.counts.map((count) => sevenColumns.notes.filter((note) => note.stage === count.stage).length), [9, 9, 9, 9, 8, 8, 8]);
  assert.deepEqual(wallOf([...many(500, "ready"), ...many(1, "done")]).notes.filter((note) => note.stage === "done").length, 1);
  const again = wallOf([...many(500, "ready"), ...many(1, "active"), ...many(1, "done"), ...many(2, "changes_requested")]);
  assert.deepEqual(again.notes, view.notes);
});

test("the oldest tasks of a column are the ones drawn when the column is cut", () => {
  const tasks = Array.from({ length: 80 }, (_, i) => task(`t${String(i).padStart(2, "0")}`, { state: "ready", state_since: new Date(Date.parse("2026-12-01T00:00:00Z") + (79 - i) * 1000).toISOString() }));
  const view = wallOf(tasks);
  assert.equal(view.notes.length, 60);
  assert.equal(view.notes[0].id, "t79");
  assert.equal(view.notes[59].id, "t20");
});

test("dates are parsed once for each task, and a tie on age falls back to the id", () => {
  let parsed = 0;
  const real = Date.parse;
  Date.parse = (text: string) => (parsed++, real(text));
  try {
    wallOf(Array.from({ length: 50 }, (_, i) => task(`t${i}`, { state: "ready", state_since: "2026-12-01T00:00:00Z" })));
  } finally {
    Date.parse = real;
  }
  assert.equal(parsed, 50);
});
