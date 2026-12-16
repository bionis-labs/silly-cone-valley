import assert from "node:assert/strict";
import { test } from "node:test";

import { fitCamera, layoutOf, project, unproject, zoomAt, panBy } from "./citycamera.ts";
import { heatOf, pickAt, readPalette } from "./citydraw.ts";
import { folderRows, heightOf, layoutCity, litOf, LIT_MS, MAX_HEIGHT, seenOf, topFiles, weightOf, type CityWire } from "./citymodel.ts";

const wire = (files: [string, number, number][], extra: Partial<CityWire["roots"][number]> = {}): CityWire => ({
  project: "p",
  name: "Town",
  days: 90,
  scanned_at: "2026-12-13T10:00:00Z",
  roots: [{ id: "repo", kind: "repository", path: "/w/repo", branch: "main", files, truncated: false, ...extra }],
});

const sample = (): [string, number, number][] => [
  ["README.md", 2000, 0],
  ["src/a.go", 6000, 40],
  ["src/b.go", 4000, 900],
  ["src/deep/c.go", 100, 3],
  ["docs/guide.md", 9000, 1],
];

const overlaps = (a: { x: number; y: number; w: number; d: number }, b: { x: number; y: number; w: number; d: number }) => a.x < b.x + b.w - 1e-9 && b.x < a.x + a.w - 1e-9 && a.y < b.y + b.d - 1e-9 && b.y < a.y + a.d - 1e-9;

test("height grows with churn, never below one voxel and never past the cap", () => {
  assert.equal(heightOf(0), 1);
  assert.ok(heightOf(10) < heightOf(1000));
  assert.equal(heightOf(10 ** 12), MAX_HEIGHT);
});

test("footprint grows with size but a tiny file keeps a building", () => {
  assert.ok(weightOf(0) >= 1);
  assert.ok(weightOf(100000) > weightOf(100));
});

test("every file becomes a building inside the world and no two footprints overlap", () => {
  const city = layoutCity(wire(sample()));
  assert.equal(city.buildings.length, 5);
  for (const building of city.buildings) {
    assert.ok(building.footprint.x >= 0 && building.footprint.y >= 0);
    assert.ok(building.footprint.x + building.footprint.w <= city.world.w + 1e-6);
    assert.ok(building.footprint.y + building.footprint.d <= city.world.d + 1e-6);
  }
  for (const [i, a] of city.buildings.entries()) for (const b of city.buildings.slice(i + 1)) assert.equal(overlaps(a.footprint, b.footprint), false, `${a.path} and ${b.path}`);
});

test("the layout depends on names and sizes only, so more churn moves nothing", () => {
  const calm = layoutCity(wire(sample()));
  const busy = layoutCity(wire(sample().map(([path, size, churn]) => [path, size, churn * 7 + 3] as [string, number, number])));
  assert.deepEqual(calm.buildings.map((b) => b.footprint), busy.buildings.map((b) => b.footprint));
  assert.ok(busy.buildings[0].height >= calm.buildings[0].height);
});

test("the order the scan lists files in does not change the layout", () => {
  const forward = layoutCity(wire(sample()));
  const backward = layoutCity(wire(sample().reverse()));
  const key = (city: typeof forward) => city.buildings.map((b) => [b.path, b.footprint]).sort((a, b) => (a[0] as string).localeCompare(b[0] as string));
  assert.deepEqual(key(forward), key(backward));
});

test("a file sits inside the plot of its folder and the folder counts its files", () => {
  const city = layoutCity(wire(sample()));
  const src = city.districts.find((district) => district.path === "repo/src")!;
  const a = city.buildings.find((building) => building.path === "src/a.go")!;
  assert.ok(a.footprint.x >= src.rect.x && a.footprint.x + a.footprint.w <= src.rect.x + src.rect.w + 1e-6);
  assert.equal(src.files, 3);
  assert.equal(src.churn, 943);
});

test("two roots each get a district and an empty root still lays out", () => {
  const two: CityWire = { ...wire(sample()), roots: [...wire(sample()).roots, { id: "notes", kind: "folder", path: "/w/notes", branch: "", files: [], truncated: false }] };
  const city = layoutCity(two);
  assert.deepEqual(city.roots.map((root) => root.id), ["repo", "notes"]);
  assert.ok(city.districts.some((district) => district.path === "notes"));
  assert.equal(layoutCity({ ...two, roots: [] }).buildings.length, 0);
});

test("folder rows list top level folders busiest first and top files by churn", () => {
  const city = layoutCity(wire(sample()));
  assert.deepEqual(folderRows(city).map((row) => row.path), ["repo/src", "repo/docs"]);
  const src = city.districts.find((district) => district.path === "repo/src")!;
  assert.deepEqual(topFiles(city, src, 2).map((file) => file.path), ["src/b.go", "src/a.go"]);
});

test("a file mark lights the building with that base name for a few seconds and only for allowed runs", () => {
  const city = layoutCity(wire(sample()));
  const seen = seenOf([
    { runId: "r1", at: 1000, parts: [{ kind: "app", text: "Editing " }, { kind: "model", text: "b.go" }] },
    { runId: "r2", at: 1000, parts: [{ kind: "app", text: "Running tests" }] },
    { runId: "r3", at: 1000, parts: [{ kind: "app", text: "Reading " }, { kind: "model", text: "guide.md" }] },
  ]);
  assert.equal(seen.length, 2);
  const lit = litOf(city, seen, 1000 + 100, (runId) => runId !== "r3");
  assert.deepEqual(lit.map((entry) => city.buildings[entry.building].path), ["src/b.go"]);
  assert.deepEqual(litOf(city, seen, 1000 + LIT_MS, () => true), []);
});

test("a base name cut with an ellipsis matches by its start and a name in too many places lights nothing", () => {
  const files: [string, number, number][] = [["very/long-file-name-here.ts", 10, 1], ...Array.from({ length: 6 }, (_, i): [string, number, number] => [`d${i}/index.ts`, 10, 1])];
  const city = layoutCity(wire(files));
  const named = (name: string) => [{ runId: "r", at: 0, name }];
  assert.equal(litOf(city, named("long-file-name…"), 1, () => true).length, 1);
  assert.equal(litOf(city, named("long-file-name-here.ts"), 1, () => true).length, 1);
  assert.equal(litOf(city, named("index.ts"), 1, () => true).length, 0);
  assert.equal(litOf(city, named("nothing.ts"), 1, () => true).length, 0);
});

test("projection and unprojection agree at every quarter turn and zoom keeps the point under the pointer", () => {
  const city = layoutCity(wire(sample()));
  for (const r of [0, 1, 2, 3]) {
    const layout = layoutOf(city, 1200, 800, { ...fitCamera(city, r), k: 2, x: city.world.w / 3, y: city.world.d / 3 });
    const [px, py] = project(layout, 10, 7);
    const [x, y] = unproject(layout, px, py);
    assert.ok(Math.abs(x - 10) < 1e-6 && Math.abs(y - 7) < 1e-6);
  }
  const layout = layoutOf(city, 1200, 800, { ...fitCamera(city), k: 2, x: city.world.w / 2, y: city.world.d / 2 });
  const before = unproject(layout, 300, 400);
  const next = layoutOf(city, 1200, 800, zoomAt(city, layout, 1.4, 300, 400));
  const after = unproject(next, 300, 400);
  assert.ok(next.cam.k > 2);
  assert.ok(Math.abs(before[0] - after[0]) < 1e-6 || next.cam.x === 0 || next.cam.x === city.world.w);
  assert.equal(zoomAt(city, layoutOf(city, 1200, 800, fitCamera(city)), 0.1, 10, 10).k, 1);
});

test("panning moves the camera with the drag and a fitted city does not pan", () => {
  const city = layoutCity(wire(sample()));
  const fitted = layoutOf(city, 1200, 800, fitCamera(city));
  assert.deepEqual(panBy(city, fitted, 50, 50), fitCamera(city));
  const zoomed = layoutOf(city, 1200, 800, { ...fitCamera(city), k: 3 });
  assert.ok(panBy(city, zoomed, 100, 0).x < zoomed.cam.x);
});

test("the nearest building under a point wins and a point on nothing finds none", () => {
  const picks = [
    { building: 1, depth: 1, faces: [{ points: [[0, 0], [10, 0], [10, 10], [0, 10]] as [number, number][] }] },
    { building: 2, depth: 2, faces: [{ points: [[5, 5], [15, 5], [15, 15], [5, 15]] as [number, number][] }] },
  ];
  assert.equal(pickAt(picks, 7, 7), 2);
  assert.equal(pickAt(picks, 2, 2), 1);
  assert.equal(pickAt(picks, 30, 30), null);
});

test("heat is quiet for untouched files, grows with churn and is quantised so colours repeat", () => {
  assert.equal(heatOf(0), 0);
  assert.ok(heatOf(5) < heatOf(5000));
  assert.equal(heatOf(10 ** 9), 1);
  assert.equal(heatOf(100), heatOf(101));
});

test("the palette is the same object for the same tokens and changes with the theme", () => {
  const tokens: Record<string, string> = { "--bg": "#101820", "--primary": "#1668c2", "--accent": "#0092a7" };
  const style = { getPropertyValue: (name: string) => tokens[name] ?? "" };
  assert.equal(readPalette(style, true), readPalette(style, true));
  assert.notEqual(readPalette(style, true), readPalette(style, false));
  assert.equal(readPalette(style, true).night, true);
});
