import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { fitCamera, layoutOf, project, unproject, zoomAt, panBy } from "./citycamera.ts";
import { pickAt, readPalette } from "./citydraw.ts";
import { folderRows, layoutCity, litOf, LIT_MS, numbersLine, pathOf, seenOf, topFiles, weightOf, type CityFile, type CityWire, type Rect } from "./citymodel.ts";
import { shapeOf } from "./cityshape.ts";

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

const real = (JSON.parse(readFileSync(new URL("./testdata/city_files.json", import.meta.url), "utf8")) as [string, number][]).map(([path, size]): CityFile => [path, size, 0]);

const plan = (list: CityFile[]): Map<string, Rect> => new Map(layoutCity(wire(list)).buildings.map((b) => [pathOf(b), b.rect]));

const moved = (from: Map<string, Rect>, to: Map<string, Rect>): number => {
  let shared = 0;
  let changed = 0;
  for (const [path, a] of from) {
    const b = to.get(path);
    if (b === undefined) continue;
    shared += 1;
    if (a.x !== b.x || a.y !== b.y || a.w !== b.w || a.d !== b.d) changed += 1;
  }
  return changed / shared;
};

const samples = (count: number, share: (i: number) => number): number[] => Array.from({ length: count }, (_, i) => share(i)).sort((a, b) => a - b);

const median = (sorted: number[]): number => sorted[Math.floor(sorted.length / 2)];

const added = (i: number): CityFile => [real[(i * 31 + 7) % real.length][0].replace(/[^/]+$/, `new_${i}.go`), 500 + ((i * 797) % 14000), 0];

const grown = (i: number, by: number): CityFile[] => {
  const at = (i * 53 + 11) % real.length;
  return real.map(([path, size, churn], j): CityFile => [path, j === at ? size + by : size, churn]);
};

test("the same files give the same city in any order", () => {
  assert.deepEqual(plan(real), plan([...real].reverse()));
});

test("one new file moves few buildings", () => {
  const base = plan(real);
  const shares = samples(60, (i) => moved(base, plan([...real, added(i)])));
  assert.ok(median(shares) <= 0.02, `median ${median(shares)}`);
  assert.ok(shares[shares.length - 1] <= 0.35, `worst ${shares[shares.length - 1]}`);
});

test("a file that grows by 4 KB moves almost nothing", () => {
  const base = plan(real);
  const shares = samples(40, (i) => moved(base, plan(grown(i, 4096))));
  assert.ok(median(shares) <= 0.005, `median ${median(shares)}`);
});

test("churn moves nothing and changes no height", () => {
  const calm = layoutCity(wire(real));
  const busy = layoutCity(wire(real.map(([path, size], i): CityFile => [path, size, (i * 37) % 5000])));
  const seen = (city: typeof calm) => city.buildings.map((b) => [b.path, b.rect, shapeOf(b).top]);
  assert.deepEqual(seen(calm), seen(busy));
  assert.equal(calm.tallest, busy.tallest);
});

test("a project with no files, and one with a single file, still lay out", () => {
  for (const some of [[], [["a.go", 10, 0]]] as CityFile[][]) assert.equal(layoutCity(wire(some)).buildings.length, some.length);
});

test("every real file gets a lot of its own, inside the world, and no shape is taller than the camera fits", () => {
  const city = layoutCity(wire(real));
  assert.equal(city.buildings.length, real.length);
  for (const b of city.buildings) {
    assert.ok(b.rect.w > 0 && b.rect.d > 0 && b.footprint.w > 0 && b.footprint.d > 0, b.path);
    assert.ok(b.rect.x >= 0 && b.rect.y >= 0 && b.rect.x + b.rect.w <= city.world.w && b.rect.y + b.rect.d <= city.world.d, b.path);
    assert.ok(shapeOf(b).top < city.tallest, b.path);
  }
  const cells = new Set<number>();
  for (const { rect } of city.buildings) {
    for (let x = rect.x; x < rect.x + rect.w; x++) {
      for (let y = rect.y; y < rect.y + rect.d; y++) {
        assert.equal(cells.has(x * city.world.d + y), false);
        cells.add(x * city.world.d + y);
      }
    }
  }
});

test("a big stylesheet stands among the ten tallest whatever the root is called", () => {
  for (const id of ["repo", "silly-cone-valley", ...Array.from({ length: 8 }, (_, i) => `r${i + 1}`)]) {
    const tallest = layoutCity(wire(real, { id })).buildings.sort((a, b) => shapeOf(b).top - shapeOf(a).top).slice(0, 10);
    assert.ok(tallest.some((b) => b.path === "frontend/public/style.css"), id);
  }
});

test("few lots are long thin strips", () => {
  const strips = layoutCity(wire(real)).buildings.filter(({ rect }) => Math.max(rect.w, rect.d) > 8 * Math.min(rect.w, rect.d));
  assert.ok(strips.length <= 10, `${strips.length} lots longer than 8:1`);
});

const lotless = (city: ReturnType<typeof layoutCity>): string[] => city.buildings.filter(({ rect, footprint }) => Math.min(rect.w, rect.d, footprint.w, footprint.d) < 1).map((b) => b.path);

const inWorld = (city: ReturnType<typeof layoutCity>): boolean => city.buildings.every(({ rect }) => rect.x >= 0 && rect.y >= 0 && rect.x + rect.w <= city.world.w && rect.y + rect.d <= city.world.d);

test("a very deep tree of tiny files still gives every file a lot", () => {
  const files = Array.from({ length: 20 }, (_, depth) => Array.from({ length: 20 }, (_, i): CityFile => [`${Array.from({ length: depth + 1 }, (_, level) => `n${level}`).join("/")}/f${i}.go`, 0, 0])).flat();
  const city = layoutCity(wire(files));
  assert.equal(city.buildings.length, 400);
  assert.deepEqual(lotless(city), []);
  assert.ok(inWorld(city));
  assert.deepEqual(plan(files), plan([...files].reverse()));
});

test("several roots that all have files share the world without overlapping", () => {
  const one = wire(sample()).roots[0];
  const city = layoutCity({ ...wire([]), roots: [one, { ...one, id: "site" }, { ...one, id: "notes", kind: "folder" }] });
  assert.equal(city.buildings.length, 15);
  assert.deepEqual(lotless(city), []);
  assert.ok(inWorld(city));
  for (const [i, a] of city.buildings.entries()) for (const b of city.buildings.slice(i + 1)) assert.equal(overlaps(a.rect, b.rect), false, `${pathOf(a)} and ${pathOf(b)}`);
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

test("the palette is the same object for the same tokens and changes with the theme", () => {
  const tokens: Record<string, string> = { "--bg": "#101820", "--primary": "#1668c2", "--accent": "#0092a7" };
  const style = { getPropertyValue: (name: string) => tokens[name] ?? "" };
  assert.equal(readPalette(style, true), readPalette(style, true));
  assert.notEqual(readPalette(style, true), readPalette(style, false));
  assert.equal(readPalette(style, true).night, true);
});

test("the numbers line starts with the size, then the changed lines", () => {
  const [busy, one, quiet] = layoutCity(wire([["a.go", 18637, 40], ["b.go", 500, 1], ["c.go", 2048, 0]])).buildings.sort((a, b) => (a.name < b.name ? -1 : 1));
  assert.equal(numbersLine(busy, 90), "18.2 KB, 40 changed lines in 90 days");
  assert.equal(numbersLine(one, 90), "500 B, 1 changed line in 90 days");
  assert.equal(numbersLine(quiet, 90), "2 KB, no changes in 90 days");
});
