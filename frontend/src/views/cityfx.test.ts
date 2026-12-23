import assert from "node:assert/strict";
import { test } from "node:test";

import { fitCamera, layoutOf, project } from "../citycamera.ts";
import { layoutCity, pathOf, type Building, type City } from "../citymodel.ts";
import { shapeOf } from "../cityshape.ts";
import { lighten } from "../colour.ts";
import { SHELL_MS, SHIP_MS } from "../floorcelebrate.ts";
import type { Site } from "../citysites.ts";
import type { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { burstsAt, cityEffects, MOST_BURSTS } from "./cityfx.ts";
import { SPARK_COLOURS } from "../cityfxdraw.ts";

installPage();

const SPARKS: readonly string[] = SPARK_COLOURS.day.map((colour) => lighten(colour, 0.3));

const city = layoutCity({ project: "p", name: "t", days: 90, scanned_at: "", roots: [{ id: "repo", kind: "folder", path: "repo", branch: "", truncated: false, files: Array.from({ length: 90 }, (_, i) => [`d${i % 3}/f${i}.go`, 900 + ((i * 977) % 30000), i % 40]) }] });
const layout = layoutOf(city, 1100, 800, fitCamera(city));
const context = new Proxy({} as CanvasRenderingContext2D, { get: () => () => {}, set: () => true });

const fromMiddle = ({ footprint }: Building): number => {
  const [x, y] = project(layout, footprint.x + footprint.w / 2, footprint.y + footprint.d / 2, 0);
  return Math.hypot(x - layout.w / 2, y - layout.h / 2);
};

test("when not every building can have its dust, those nearest the middle of the view do", () => {
  const effects = cityEffects({ store: { effectMarks: [] } as unknown as Store, projectId: "p", playable: () => true, wake: () => {} });
  const dusted: number[] = [];
  effects.topOut(city.buildings.slice(0, 30).map(pathOf));
  effects.tick();
  effects.dust(context, city, city, layout, false, (building) => (dusted.push(building.id), 0));
  const far = city.buildings.slice(0, 30).map(fromMiddle).sort((a, b) => a - b);
  assert.equal(dusted.length, 20);
  assert.deepEqual(dusted.map((id) => fromMiddle(city.buildings[id])), far.slice(0, 20));
  effects.close();
});

const roof = ({ footprint, ...rest }: Building, on = layout): [number, number] => project(on, footprint.x + footprint.w / 2, footprint.y + footprint.d / 2, shapeOf({ footprint, ...rest }).top);
const near = (a: [number, number], b: [number, number]) => Math.hypot(a[0] - b[0], a[1] - b[1]) < 0.01;
const claimed = (on: City, ids: readonly number[]): City => ({ ...on, buildings: on.buildings.map((building) => (ids.includes(building.id) ? { ...building, sites: [{ goalId: "g1" } as Site] } : building)) });
const within = (at: [number, number]) => at[0] >= 0 && at[0] <= layout.w && at[1] >= 0 && at[1] <= layout.h;

function show() {
  const marks: unknown[] = [];
  let wall = 1_000_000;
  const store = { effectMarks: marks, goals: [{ id: "g1", project_id: "p", brief: "Ship" }], effectEnv: { wall: () => wall } } as unknown as Store;
  const effects = cityEffects({ store, projectId: "p", playable: () => true, wake: () => {} });
  marks.push({ kind: "ship", what: "goal", id: "m1", goalId: "g1", taskId: "", name: "Ship", at: wall });
  effects.hear();
  const frame = (city: City, on = layout) => {
    const blocks: [number, number][] = [];
    let veiled = false;
    let from: [number, number] = [0, 0];
    let first = false;
    let fill = "";
    let path: [number, number][] = [];
    const recording = new Proxy({} as CanvasRenderingContext2D, {
      get: (_target, name) => {
        if (name === "beginPath") return () => void (path = []);
        if (name === "moveTo") return (x: number, y: number) => void ((from = [x, y]), (first = true));
        if (name === "lineTo")
          return (x: number, y: number) => {
            if (first) path.push([from[0], from[1] + 1.5 * (x - from[0])]);
            first = false;
          };
        if (name === "fill") return () => void (SPARKS.includes(fill) && blocks.push(...path));
        if (name === "fillRect") return () => void (veiled = true);
        return () => {};
      },
      set: (_target, name, value) => {
        if (name === "fillStyle") fill = String(value);
        return true;
      },
    });
    effects.tick();
    effects.dust(recording, city, city, on, false, () => 0);
    effects.fireworks(recording, on, false);
    return { blocks, veiled };
  };
  return { frame, pass: (ms: number) => void (wall += ms), close: () => effects.close() };
}

function launched(city: City, on = layout) {
  const playing = show();
  const blocks: [number, number][] = [];
  for (let ms = 0; ms < 5000; ms += 16) {
    blocks.push(...playing.frame(city, on).blocks);
    playing.pass(16);
  }
  playing.close();
  return (building: Building) => blocks.some((at) => near(at, roof(building, on)));
}

test("with more buildings than shells, those nearest the middle of the view get them", () => {
  const ids = city.buildings.slice(0, 30).map((building) => building.id);
  const from = launched(claimed(city, ids));
  const nearest = city.buildings.slice(0, 30).sort((a, b) => fromMiddle(a) - fromMiddle(b)).slice(0, 12);
  assert.deepEqual(city.buildings.slice(0, 30).filter(from).map((building) => building.id).sort((a, b) => a - b), nearest.map((building) => building.id).sort((a, b) => a - b));
});

const close = layoutOf(city, 1100, 800, { ...fitCamera(city), x: city.buildings[0]!.footprint.x, y: city.buildings[0]!.footprint.y, k: 8 });
const inside = city.buildings.find((building) => within(roof(building, close)))!;
const outside = city.buildings.find((building) => !within(roof(building, close)))!;

test("a chosen building out of view has no shell while another in view does", () => {
  const playing = show();
  const both = claimed(city, [inside.id, outside.id]);
  let blocks: [number, number][] = [];
  for (let ms = 0; ms < 5000; ms += 16) {
    blocks = blocks.concat(playing.frame(both, close).blocks);
    playing.pass(16);
  }
  assert.ok(blocks.some((at) => near(at, roof(inside, close))));
  assert.ok(!blocks.some((at) => near(at, roof(outside, close))));
  playing.close();
});

test("with none of the goal's buildings in view the fireworks go off over the middle of the view", () => {
  const playing = show();
  const first = playing.frame(claimed(city, [outside.id]), close);
  playing.pass(600);
  const later = playing.frame(claimed(city, [outside.id]), close);
  assert.ok(first.blocks.length > 0 && first.blocks.every((at) => near(at, [550, 400])), `${first.blocks[0]}`);
  assert.ok(later.veiled);
  playing.close();
});

test("the map is not veiled while the view holds none of the fireworks", () => {
  const playing = show();
  const one = claimed(city, [inside.id]);
  playing.pass(600);
  assert.ok(playing.frame(one, close).veiled);
  const away = layoutOf(city, 1100, 800, { ...close.cam, x: close.cam.x + city.world.w, y: close.cam.y + city.world.d });
  const gone = playing.frame(one, away);
  assert.equal(gone.veiled, false);
  assert.equal(gone.blocks.length, 0);
  playing.close();
});

test("a chosen building that leaves the city keeps its place, and one that moves is followed", () => {
  const [a, b] = [city.buildings[3]!, city.buildings[60]!];
  const playing = show();
  playing.frame(claimed(city, [a.id, b.id]));
  const moved: City = {
    ...city,
    buildings: city.buildings.filter((building) => building.id !== b.id).map((building, id) => (building.id === a.id ? { ...building, id, footprint: { ...building.footprint, x: building.footprint.x + 9 } } : { ...building, id })),
  };
  let blocks: [number, number][] = [];
  for (let ms = 0; ms < 5000; ms += 16) {
    blocks = blocks.concat(playing.frame(moved).blocks);
    playing.pass(16);
  }
  assert.ok(blocks.some((at) => near(at, roof(b))), "the one that left");
  assert.ok(blocks.some((at) => near(at, roof(moved.buildings.find((building) => pathOf(building) === pathOf(a))!))), "the one that moved");
  playing.close();
});

test("demolitions take no more than the particles allow, nearest the middle of the view first", () => {
  const effects = cityEffects({ store: { effectMarks: [] } as unknown as Store, projectId: "p", playable: () => true, wake: () => {} });
  const dusted: number[] = [];
  effects.fell(new Set(city.buildings.slice(0, 30).map((building) => building.id)), true);
  effects.tick();
  effects.dust(context, city, city, layout, false, (building) => (dusted.push(building.id), 0));
  const far = city.buildings.slice(0, 30).map(fromMiddle).sort((a, b) => a - b);
  assert.equal(dusted.length, 20);
  assert.deepEqual(dusted.map((id) => fromMiddle(city.buildings[id])), far.slice(0, 20));
  effects.close();
});

test("an effect whose building is gone before it is first painted is dropped", () => {
  const effects = cityEffects({ store: { effectMarks: [] } as unknown as Store, projectId: "p", playable: () => true, wake: () => {} });
  effects.topOut(["repo/gone.go", pathOf(city.buildings[0]!)]);
  effects.topOut([pathOf(city.buildings[0]!)]);
  effects.tick();
  effects.dust(context, city, city, layout, false, () => 0);
  effects.tick();
  assert.equal(effects.playing(), true);
  const after = performance.now() + 5000;
  const now = performance.now;
  performance.now = () => after;
  effects.tick();
  effects.dust(context, city, city, layout, false, () => 0);
  performance.now = now;
  assert.equal(effects.playing(), false);
  effects.close();
});

const roofs = (count: number) => Array.from({ length: count }, (_, i) => ({ x: i, y: i * 2, z: 5 }));
const launches = (count: number, id: string) => {
  const seen = new Map<number, { at: number; x: number }>();
  for (let ms = 0; ms < SHIP_MS; ms += 1) for (const burst of burstsAt(roofs(count), id, ms)) if (!seen.has(burst.seed)) seen.set(burst.seed, { at: ms - burst.age, x: burst.x });
  return [...seen.values()];
};

test("fireworks are the same for the same event, differ between events and are over at five seconds", () => {
  assert.deepEqual(burstsAt(roofs(5), "goal.shipped#7", 1234), burstsAt(roofs(5), "goal.shipped#7", 1234));
  assert.notDeepEqual(burstsAt(roofs(5), "goal.shipped#7", 1234), burstsAt(roofs(5), "goal.shipped#8", 1234));
  assert.ok(burstsAt(roofs(5), "goal.shipped#7", 1234).length > 0);
  assert.deepEqual(burstsAt(roofs(5), "goal.shipped#7", SHIP_MS), []);
  assert.deepEqual(burstsAt(roofs(5), "goal.shipped#7", -1), []);
  assert.deepEqual(burstsAt([], "goal.shipped#7", 100), []);
});

test("shells cover every building up to twelve, never flash more than three times a second, and all finish in time", () => {
  for (const count of [1, 5, 12, 30]) {
    const shells = launches(count, "goal.shipped#7");
    assert.equal(new Set(shells.map((shell) => shell.x)).size, Math.min(count, MOST_BURSTS), `${count}`);
    const flashes = [...new Set(shells.map((shell) => shell.at))].sort((a, b) => a - b);
    for (let i = 3; i < flashes.length; i++) assert.ok(flashes[i] - flashes[i - 3] > 1000, `${count}: four flashes within a second at ${flashes[i]}`);
    assert.ok(flashes[0] === 0 && flashes.at(-1)! + SHELL_MS === SHIP_MS, `${count}: ${flashes}`);
  }
});

test("usually three to five shells are in the air, and the last second is the fullest", () => {
  const inAir = (ms: number) => burstsAt(roofs(12), "goal.shipped#7", ms).length;
  const times = Array.from({ length: 220 }, (_, i) => 1000 + i * 10);
  assert.ok(times.filter((ms) => inAir(ms) >= 3 && inAir(ms) <= 5).length > times.length * 0.75);
  const early = Math.max(...Array.from({ length: 300 }, (_, i) => inAir(i * 10)));
  const late = Math.max(...Array.from({ length: 100 }, (_, i) => inAir(3600 + i * 10)));
  assert.ok(late > early && late >= 6, `${early} ${late}`);
});
