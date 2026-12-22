import assert from "node:assert/strict";
import { test } from "node:test";

import { itemsOf } from "./citydepth.ts";
import { layoutCity, pathOf, type City, type CityFile } from "./citymodel.ts";
import { hasMoved, movedBetween } from "./citymove.ts";
import { shapeOf } from "./cityshape.ts";

const town = (files: CityFile[], id = "repo"): City => layoutCity({ project: "p", name: "town", days: 90, scanned_at: "", roots: [{ id, kind: "folder", path: id, branch: "", truncated: false, files }] });
const files: CityFile[] = Array.from({ length: 30 }, (_, i) => [`d${i % 3}/f${i}.go`, 900 + i * 700, 0]);
const a = town(files);
const b = town([...files, ...Array.from({ length: 20 }, (_, i): CityFile => [`d3/new${i}.go`, 40000, 0])]);
const rectOf = (city: City, path: string) => city.buildings.find((building) => pathOf(building) === path)!.rect;
const shifted = b.buildings.map(pathOf).find((path) => path.startsWith("repo/d0/") && JSON.stringify(rectOf(a, path)) !== JSON.stringify(rectOf(b, path)))!;

test("the whole way is the new city itself", () => {
  assert.equal(movedBetween(a, b, 1), b);
});

test("at the start every shared building stands where it stood", () => {
  const start = movedBetween(a, b, 0);
  for (const building of a.buildings) assert.deepEqual(rectOf(start, pathOf(building)), building.rect);
  assert.deepEqual(start.world, a.world);
});

test("half way a moved building is between the two places", () => {
  const [from, half, to] = [a, movedBetween(a, b, 0.5), b].map((city) => rectOf(city, shifted));
  for (const side of ["x", "y", "w", "d"] as const) if (from[side] !== to[side]) assert.ok((half[side] - from[side]) * (to[side] - half[side]) > 0, `${side}: ${from[side]} ${half[side]} ${to[side]}`);
});

test("a new building rises from the ground and a gone one is gone at once", () => {
  const added = b.buildings.findIndex((building) => building.name === "new0.go");
  const heights = [0, 0.5, 1].map((part) => shapeOf(movedBetween(a, b, part).buildings[added]).top);
  assert.ok(heights[0] < heights[1] && heights[1] < heights[2], `${heights}`);
  assert.equal(movedBetween(b, a, 0).buildings.length, a.buildings.length);
});

test("nothing stands off the ground on the way", () => {
  for (const part of [0, 0.3, 0.7]) {
    const at = movedBetween(a, b, part);
    for (const { rect } of [...at.buildings, ...at.districts]) assert.ok(rect.x + rect.w <= at.world.w + 1e-9 && rect.y + rect.d <= at.world.d + 1e-9, `${part}: ${JSON.stringify(rect)} on ${JSON.stringify(at.world)}`);
  }
});

test("a city on the way carries no props to sort", () => {
  const props = (city: City) => itemsOf(city).filter((item) => item.prop !== null).length;
  assert.equal(props(movedBetween(a, b, 0.5)), 0);
  assert.ok(props(b) > 0);
});

test("two cities with nothing shared move without trouble", () => {
  const other = town(files, "other");
  assert.equal(movedBetween(a, other, 0.5).buildings.length, other.buildings.length);
  assert.equal(hasMoved(a, other), true);
});

test("a city where nothing moved or appeared has not moved", () => {
  assert.equal(hasMoved(a, town(files.map(([path, size]) => [path, size, 50]))), false);
  assert.equal(hasMoved(a, b), true);
});
