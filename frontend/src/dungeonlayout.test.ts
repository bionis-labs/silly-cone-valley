import assert from "node:assert/strict";
import { test } from "node:test";

import { cellsOf, EXIT_ID, layoutDungeon, moveFrom, type Dungeon, type Item } from "./dungeonlayout.ts";

const chain = (n: number): Item[] => Array.from({ length: n }, (_, i) => ({ id: `c${i}`, deps: i === 0 ? [] : [`c${i - 1}`] }));
const fan = (n: number): Item[] => Array.from({ length: n }, (_, i) => ({ id: `f${i}`, deps: [] }));
const diamond: Item[] = [
  { id: "a", deps: [] },
  { id: "b", deps: ["a"] },
  { id: "c", deps: ["a"] },
  { id: "d", deps: ["b", "c"] },
];

function seeded(count: number, seed: number): Item[] {
  let state = seed;
  const next = () => (state = (state * 1103515245 + 12345) % 2147483648) / 2147483648;
  return Array.from({ length: count }, (_, i) => ({
    id: `t${i}`,
    deps: Array.from({ length: Math.floor(next() * 4) }, () => Math.floor(next() * i)).filter((dep) => dep < i).map((dep) => `t${dep}`),
  }));
}

const inside = (room: { col: number; row: number; w: number; h: number }, x: number, y: number) => x >= room.col && x < room.col + room.w && y >= room.row && y < room.row + room.h;

function assertSound(items: Item[], dungeon: Dungeon) {
  const byId = new Map(dungeon.rooms.map((room) => [room.id, room]));
  assert.equal(dungeon.rooms.length, new Set(items.map((item) => item.id)).size + 1);
  for (const a of dungeon.rooms) {
    assert.ok(a.col >= 0 && a.row >= 0 && a.col + a.w <= dungeon.cols && a.row + a.h <= dungeon.rows, `${a.id} is inside the grid`);
    for (const b of dungeon.rooms) {
      if (a === b) continue;
      const apart = a.col + a.w <= b.col || b.col + b.w <= a.col || a.row + a.h <= b.row || b.row + b.h <= a.row;
      assert.ok(apart, `${a.id} and ${b.id} do not overlap`);
    }
  }
  for (const item of items) for (const dep of item.deps) if (byId.has(dep) && dep !== item.id) assert.ok(byId.get(dep)!.layer < byId.get(item.id)!.layer, `${dep} comes before ${item.id}`);
  for (const corridor of dungeon.corridors) {
    const cells = cellsOf(corridor);
    const from = byId.get(corridor.from)!;
    const to = byId.get(corridor.to)!;
    assert.ok(inside(from, cells[0].x, cells[0].y), "starts in its room");
    assert.ok(inside(to, cells[cells.length - 1].x, cells[cells.length - 1].y), "ends in its room");
    cells.slice(1, -1).forEach((cell) => {
      for (const room of dungeon.rooms) assert.ok(!inside(room, cell.x, cell.y), `corridor ${corridor.from}>${corridor.to} crosses ${room.id}`);
      assert.ok(cell.x >= 0 && cell.y >= 0 && cell.x < dungeon.cols && cell.y < dungeon.rows);
    });
    corridor.points.slice(1).forEach((point, at) => assert.ok(point.x === corridor.points[at].x || point.y === corridor.points[at].y, "orthogonal"));
  }
}

test("a task with no dependencies is one room next to the exit", () => {
  const dungeon = layoutDungeon([{ id: "only", deps: [] }]);
  assertSound([{ id: "only", deps: [] }], dungeon);
  assert.deepEqual(dungeon.rooms.map((room) => [room.id, room.layer]), [["only", 0], [EXIT_ID, 1]]);
  assert.equal(dungeon.corridors.length, 1);
});

test("a goal with no tasks is only the exit", () => {
  const dungeon = layoutDungeon([]);
  assert.deepEqual(dungeon.rooms.map((room) => room.id), [EXIT_ID]);
  assert.equal(dungeon.corridors.length, 0);
});

test("a diamond has two rooms in its middle layer and joins them again", () => {
  const dungeon = layoutDungeon(diamond);
  assertSound(diamond, dungeon);
  const layers = dungeon.rooms.map((room) => room.layer);
  assert.deepEqual(layers, [0, 1, 1, 2, 3]);
  assert.equal(dungeon.corridors.length, 5);
});

test("a long chain is one room per layer in a straight line", () => {
  const items = chain(12);
  const dungeon = layoutDungeon(items);
  assertSound(items, dungeon);
  assert.equal(dungeon.layers, 13);
  assert.equal(new Set(dungeon.rooms.map((room) => room.row)).size, 1);
});

test("a wide fan stacks its rooms in the input order and sends every one to the exit", () => {
  const items = fan(20);
  const dungeon = layoutDungeon(items);
  assertSound(items, dungeon);
  assert.deepEqual(dungeon.rooms.filter((room) => room.layer === 0).map((room) => room.id), items.map((item) => item.id));
  assert.equal(dungeon.corridors.length, 20);
  assert.ok(dungeon.corridors.every((corridor) => corridor.to === EXIT_ID));
});

test("a long edge goes round the rooms of the layers it skips", () => {
  const items: Item[] = [
    { id: "a", deps: [] },
    { id: "b", deps: ["a"] },
    { id: "c", deps: ["b"] },
    { id: "d", deps: ["c", "a"] },
  ];
  const dungeon = layoutDungeon(items);
  assertSound(items, dungeon);
  const skip = dungeon.corridors.find((corridor) => corridor.from === "a" && corridor.to === "d")!;
  assert.ok(skip.points.length >= 4);
});

test("a dozen to thirty random plans never overlap rooms or cross one", () => {
  for (const count of [12, 18, 24, 30]) {
    for (const seed of [1, 7, 42]) {
      const items = seeded(count, seed);
      assertSound(items, layoutDungeon(items));
    }
  }
});

test("the same plan lays out the same way every time", () => {
  const items = seeded(26, 99);
  assert.equal(JSON.stringify(layoutDungeon(items)), JSON.stringify(layoutDungeon(structuredClone(items))));
});

test("a layer's order follows the rooms it waits for, ties keep the plan's order", () => {
  const items: Item[] = [
    { id: "p", deps: [] },
    { id: "q", deps: [] },
    { id: "needs-q", deps: ["q"] },
    { id: "needs-p", deps: ["p"] },
  ];
  const dungeon = layoutDungeon(items);
  const order = dungeon.rooms.filter((room) => room.layer === 1).map((room) => room.id);
  assert.deepEqual(order, ["needs-p", "needs-q"]);
});

test("duplicate ids, unknown or self dependencies and cycles do not break the layout", () => {
  const items: Item[] = [
    { id: "a", deps: ["b", "ghost", "a"] },
    { id: "b", deps: ["a"] },
    { id: "a", deps: [] },
    { id: EXIT_ID, deps: [] },
  ];
  const dungeon = layoutDungeon(items);
  assert.equal(dungeon.rooms.length, 3);
  assertSound([{ id: "a", deps: ["b"] }, { id: "b", deps: [] }], dungeon);
});

test("arrow movement follows corridors along a row and steps through a layer", () => {
  const dungeon = layoutDungeon(diamond);
  assert.equal(moveFrom(dungeon, "a", "right"), "b");
  assert.equal(moveFrom(dungeon, "d", "left"), "b");
  assert.equal(moveFrom(dungeon, "b", "down"), "c");
  assert.equal(moveFrom(dungeon, "c", "up"), "b");
  assert.equal(moveFrom(dungeon, "b", "up"), null);
  assert.equal(moveFrom(dungeon, "a", "left"), null);
  assert.equal(moveFrom(dungeon, "nobody", "right"), null);
});
