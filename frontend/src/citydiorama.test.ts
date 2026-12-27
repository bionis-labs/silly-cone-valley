import assert from "node:assert/strict";
import { test } from "node:test";

import { fitCamera, layoutOf } from "./citycamera.ts";
import { hideNearer, type Scene } from "./citydraw.ts";
import { behind, boundsOf, itemsOf, orderOf } from "./citydepth.ts";
import { faceSize, faceUnder, placeFaces, siteBust, type FaceWant, type PlacedFace } from "./cityfaces.ts";
import { craneAngle, FENCE_YELLOW, sitePlanOf } from "./citysitedraw.ts";
import type { Site } from "./citysites.ts";
import { carsAt, lanesOf, MAX_CARS } from "./citylife.ts";
import { GROUND, layoutCity, type Building, type CityWire } from "./citymodel.ts";
import { darken, lighten } from "./colour.ts";
import { codeHeight, CRANE_RISE, kindOf, propsOf, shapeOf, siteCeiling, type Part } from "./cityshape.ts";

const files = (): [string, number, number][] => {
  const out: [string, number, number][] = [];
  for (let i = 0; i < 160; i++) out.push([`app/d${i % 7}/f${i}.${["go", "md", "json", "html", "ts"][i % 5]}`, 800 + ((i * 977) % 90000), (i * 37) % 400]);
  out.push(["app/d0/a_test.go", 500, 3], ["app/d1/logo.png", 40000, 0], ["README.md", 100, 0]);
  return out;
};

const wire = (list = files()): CityWire => ({ project: "p", name: "Town", days: 90, scanned_at: "", roots: [{ id: "repo", kind: "repository", path: "/w", branch: "main", files: list, truncated: false }] });

const named = (name: string, folder = "") => ({ name, folder });

test("kinds follow the extension, tests win over it and only the top README is the hall", () => {
  for (const name of ["main.go", "style.css", "theme.scss", "index.HTML", "a.htm"]) assert.equal(kindOf(named(name)), "code", name);
  assert.equal(kindOf(named("a_test.go")), "test");
  assert.equal(kindOf(named("x.spec.ts")), "test");
  assert.equal(kindOf(named("package.json")), "config");
  assert.equal(kindOf(named("logo.png")), "media");
  assert.equal(kindOf(named("README.md")), "hall");
  assert.equal(kindOf(named("README.md", "docs")), "docs");
});

test("height follows size, up to what the lot is wide enough to carry", () => {
  assert.equal(codeHeight(213 * 1024, 12), 72);
  assert.equal(codeHeight(213 * 1024, 4), 34);
  assert.equal(codeHeight(0, 6), 2);
  assert.ok(codeHeight(20 * 1024, 8) > codeHeight(2 * 1024, 8));
});

const lone = (name: string, size: number, w: number, d = w, folder = "docs"): Building => {
  const lot = { x: 0, y: 0, w, d };
  return { id: 0, root: "repo", path: `${folder}/${name}`, name, folder, rect: lot, footprint: lot, size, churn: 0, district: 0, sites: [] };
};

test("a document over 60 KB grows a clock tower", () => {
  assert.ok(shapeOf(lone("big.md", 61 * 1024, 10)).top - shapeOf(lone("less.md", 59 * 1024, 10)).top >= 8);
});

const touches = (a: Part, b: Part): boolean => {
  const spans = [
    [a.x0, a.x1, b.x0, b.x1],
    [a.y0, a.y1, b.y0, b.y1],
    [a.z0, a.z1, b.z0, b.z1],
  ];
  return spans.every(([a0, a1, b0, b1]) => a0 <= b1 && b0 <= a1) && spans.filter(([a0, a1, b0, b1]) => a0 < b1 && b0 < a1).length >= 2;
};

const floating = (parts: Part[]): number => {
  const held = parts.filter((part) => part.z0 === GROUND);
  const loose = new Set(parts.filter((part) => part.z0 !== GROUND));
  for (const support of held) {
    for (const part of loose) {
      if (!touches(support, part)) continue;
      loose.delete(part);
      held.push(part);
    }
  }
  return loose.size;
};

test("every kind stands in its lot with no part in the air at any width and size, and only code and documents pass 40 blocks", () => {
  const sizes = [0, 1, 2, 3, 5, 7, 10, 13, 18, 24, 25, 31, 40, 59, 61, 90, 140, 200, 300];
  for (const name of ["a.go", "a.md", "a_test.go", "a.json", "a.png", "README.md"]) {
    for (let w = 1; w <= 12; w++) {
      for (let d = 1; d <= 12; d++) {
        for (const kb of sizes) {
          for (let n = 0; n < 8; n++) {
            const hall = name === "README.md";
            const shape = shapeOf(lone(hall ? name : `${n}${name}`, kb * 1024, w, d, hall ? "" : "docs"));
            const at = `${name} ${w}x${d} ${kb}KB ${n}`;
            assert.ok(shape.parts.length >= 1, at);
            for (const part of shape.parts) assert.ok(part.x0 >= 0 && part.y0 >= 0 && part.x1 <= w && part.y1 <= d && part.z0 >= GROUND && part.z1 > part.z0, at);
            assert.equal(floating(shape.parts), 0, at);
            if (["config", "test", "media"].includes(shape.kind)) assert.ok(shape.top - GROUND <= 40, `${at} ${shape.top}`);
            if (hall) break;
          }
        }
      }
    }
  }
});

test("a water tower is half its lot wide and never wider than four", () => {
  for (const [side, width] of [[4, 2], [6, 3], [12, 4]]) {
    const { parts } = shapeOf(lone("big.json", 200 * 1024, side));
    assert.equal(Math.max(...parts.map((p) => p.x1)) - Math.min(...parts.map((p) => p.x0)), width);
    assert.equal(Math.max(...parts.map((p) => p.y1)) - Math.min(...parts.map((p) => p.y0)), width);
  }
});

test("every plot, footprint and world size is a whole number of voxels", () => {
  const city = layoutCity(wire());
  assert.ok(Number.isInteger(city.world.w) && Number.isInteger(city.world.d));
  for (const b of city.buildings) for (const r of [b.rect, b.footprint]) for (const v of [r.x, r.y, r.w, r.d]) assert.ok(Number.isInteger(v), `${b.path} ${v}`);
});

test("a shape stays inside its footprint, stands on the pad and is the same every time", () => {
  const city = layoutCity(wire());
  for (const b of city.buildings) {
    const shape = shapeOf(b);
    assert.deepEqual(shapeOf(b), shape);
    assert.ok(shape.parts.length >= 1);
    for (const part of shape.parts) {
      assert.ok(part.x0 >= b.footprint.x && part.x1 <= b.footprint.x + b.footprint.w, b.path);
      assert.ok(part.y0 >= b.footprint.y && part.y1 <= b.footprint.y + b.footprint.d, b.path);
      assert.ok(part.z0 >= GROUND && part.z1 > part.z0);
    }
  }
  const again = layoutCity(wire());
  assert.deepEqual(city.buildings.map((b) => shapeOf(b).parts), again.buildings.map((b) => shapeOf(b).parts));
});

test("props stand in the plot outside the building, never on each other, and never move", () => {
  const city = layoutCity(wire());
  const kinds = new Set<string>();
  for (const b of city.buildings) {
    const props = propsOf(b);
    assert.ok(props.length <= 15);
    assert.deepEqual(propsOf(b), props);
    const seen = new Set<string>();
    for (const prop of props) {
      kinds.add(prop.kind);
      for (let x = prop.x; x < prop.x + prop.w; x++) {
        for (let y = prop.y; y < prop.y + prop.d; y++) {
          assert.ok(x >= b.rect.x && x < b.rect.x + b.rect.w && y >= b.rect.y && y < b.rect.y + b.rect.d);
          const inFoot = x >= b.footprint.x && x < b.footprint.x + b.footprint.w && y >= b.footprint.y && y < b.footprint.y + b.footprint.d;
          assert.equal(inFoot, false);
          assert.equal(seen.has(`${x},${y}`), false);
          seen.add(`${x},${y}`);
        }
      }
    }
  }
  assert.deepEqual([...kinds].sort(), ["bush", "fountain", "lamp", "pond", "tall", "tree"]);
});

test("the draw order puts whatever is behind first at every quarter turn", () => {
  const city = layoutCity(wire());
  const items = itemsOf(city);
  for (const quarter of [0, 1, 2, 3]) {
    const order = orderOf(city, quarter);
    assert.equal(order.length, items.length);
    assert.equal(new Set(order).size, items.length);
    const at = new Map(order.map((index, place) => [index, place]));
    const bounds = items.map((item) => boundsOf(item.box, quarter));
    let checked = 0;
    for (let i = 0; i < items.length; i += 3) {
      for (let j = 0; j < items.length; j++) {
        if (i === j) continue;
        const a = bounds[i];
        const b = bounds[j];
        if (a[0] >= b[2] || b[0] >= a[2] || a[1] >= b[3] || b[1] >= a[3]) continue;
        const verdict = behind(items[i].box, items[j].box, quarter);
        if (verdict < 0) assert.ok(at.get(i)! < at.get(j)!, `quarter ${quarter}: ${items[i].building.path} before ${items[j].building.path}`);
        if (verdict > 0) assert.ok(at.get(i)! > at.get(j)!, `quarter ${quarter}: ${items[i].building.path} after ${items[j].building.path}`);
        checked += 1;
      }
    }
    assert.ok(checked > 100);
  }
});

test("cars stay on the road, never inside a plot, and drive the same way for the same time", () => {
  const city = layoutCity(wire());
  const lanes = lanesOf(city);
  assert.ok(lanes.length > 0);
  for (const seconds of [0, 1.5, 17, 240]) {
    const cars = carsAt(city, seconds, MAX_CARS);
    assert.ok(cars.length > 0 && cars.length <= MAX_CARS);
    assert.deepEqual(carsAt(city, seconds, MAX_CARS), cars);
    for (const car of cars) {
      for (const b of city.buildings) {
        const apart = car.x1 <= b.rect.x || car.x0 >= b.rect.x + b.rect.w || car.y1 <= b.rect.y || car.y0 >= b.rect.y + b.rect.d;
        assert.ok(apart, `${car.x0},${car.y0} in the plot of ${b.path}`);
      }
    }
  }
  assert.notDeepEqual(carsAt(city, 1, 3), carsAt(city, 2, 3));
});

test("the share of lit windows starts at 5, never falls as change grows and never passes 88", async () => {
  const { shareLit } = await import("./citydraw.ts");
  assert.equal(shareLit(0), 5);
  let last = shareLit(0);
  for (let churn = 1; churn <= 10 ** 7; churn = Math.ceil(churn * 1.3)) {
    const share = shareLit(churn);
    assert.ok(share >= last && share <= 88, `${churn} ${share}`);
    last = share;
  }
  assert.ok(shareLit(5000) > shareLit(5));
});

test("a big city at full view leaves out lamps and bushes and keeps trees and water", async () => {
  const { propsShown } = await import("./citydraw.ts");
  const full = propsShown(1, 2001);
  for (const kind of ["lamp", "bush"] as const) assert.equal(full(kind), false, kind);
  for (const kind of ["tree", "tall", "pond", "fountain"] as const) assert.equal(full(kind), true, kind);
  for (const all of [propsShown(3, 2001), propsShown(1, 2000)]) for (const kind of ["lamp", "bush", "tree", "tall", "pond", "fountain"] as const) assert.equal(all(kind), true, kind);
});

class FakePath {
  drawn = 0;
  moveTo() {
    this.drawn += 1;
  }
  lineTo() {}
  closePath() {}
}

function fakeContext() {
  const calls = { fills: 0, gradients: 0 };
  const target: Record<string, unknown> = {};
  const context = new Proxy(target, {
    get(_, name: string) {
      if (name === "createRadialGradient") return () => (calls.gradients++, { addColorStop() {} });
      if (name === "measureText") return () => ({ width: 40 });
      if (name === "fill") return () => void (calls.fills += 1);
      return typeof target[name] === "undefined" ? () => {} : target[name];
    },
    set(_, name: string, value) {
      target[name] = value;
      return true;
    },
  });
  return { context: context as unknown as CanvasRenderingContext2D, calls };
}

test("the whole scene draws at every zoom level, theme and quarter turn without throwing, lights and cars included", async () => {
  (globalThis as { Path2D?: unknown }).Path2D = FakePath;
  const { fitCamera, layoutOf } = await import("./citycamera.ts");
  const { readPalette, renderCity, renderOverlay } = await import("./citydraw.ts");
  const city = layoutCity(wire());
  const style = { getPropertyValue: (name: string) => ({ "--bg": "#101820", "--primary": "#1668c2", "--accent": "#0092a7" })[name] ?? "" };
  for (const night of [true, false]) {
    for (const quarter of [0, 1, 2, 3]) {
      for (const k of [1, 4, 12]) {
        const layout = layoutOf(city, 1200, 800, { ...fitCamera(city, quarter), k });
        const { context, calls } = fakeContext();
        const scene = { city, layout, palette: readPalette(style, night), ratio: 2, lit: [{ building: 3, runId: "r", until: 1 }], hover: 5, selected: 7, cars: carsAt(city, 4, MAX_CARS) };
        const frame = renderCity(context, scene);
        renderOverlay(context, scene, frame);
        assert.ok(calls.fills > 10);
        assert.ok(frame.picks.length > 0 || k > 1);
        assert.equal(frame.quarter, quarter);
      }
    }
  }
});

test("at night the windows are lit even when the whole city is small on screen", async () => {
  (globalThis as { Path2D?: unknown }).Path2D = FakePath;
  const { fitCamera, layoutOf } = await import("./citycamera.ts");
  const { readPalette, renderCity } = await import("./citydraw.ts");
  const city = layoutCity(wire());
  const layout = layoutOf(city, 200, 150, fitCamera(city));
  assert.ok(layout.scale < 1.4, `${layout.scale}`);
  const filled = (night: boolean): boolean => {
    const palette = readPalette({ getPropertyValue: () => "" }, night);
    let lit = 0;
    let style = "";
    const { context } = fakeContext();
    const watched = new Proxy(context, {
      get: (target, name) => (name === "fill" ? (path?: FakePath) => void (style === palette.window && (lit += path?.drawn ?? 0)) : Reflect.get(target, name)),
      set: (target, name, value) => (name === "fillStyle" && (style = String(value)), Reflect.set(target, name, value)),
    });
    renderCity(watched, { city, layout, palette, ratio: 2, lit: [], hover: null, selected: null, cars: [] });
    return lit > 0;
  };
  assert.equal(filled(true), true);
  assert.equal(filled(false), false);
});

async function painted(city: ReturnType<typeof layoutCity>, options: { night?: boolean; w?: number; h?: number; k?: number; rough?: boolean } = {}) {
  (globalThis as { Path2D?: unknown }).Path2D = FakePath;
  const { fitCamera, layoutOf } = await import("./citycamera.ts");
  const { readPalette, renderCity } = await import("./citydraw.ts");
  const palette = readPalette({ getPropertyValue: () => "" }, options.night ?? false);
  const layout = layoutOf(city, options.w ?? 1200, options.h ?? 800, { ...fitCamera(city), k: options.k ?? 1 });
  const counts = { lit: 0, windowPaths: 0, fills: 0, strokes: 0 };
  let style = "";
  const { context } = fakeContext();
  const watched = new Proxy(context, {
    get: (target, name) => {
      if (name === "stroke") return () => void (counts.strokes += 1);
      if (name !== "fill") return Reflect.get(target, name);
      return (path?: FakePath) => {
        counts.fills += 1;
        if (path === undefined) return;
        counts.windowPaths += 1;
        if (style === palette.window) counts.lit += path.drawn;
      };
    },
    set: (target, name, value) => (name === "fillStyle" && (style = String(value)), Reflect.set(target, name, value)),
  });
  const frame = renderCity(watched, { city, layout, palette, ratio: 2, lit: [], hover: null, selected: null, cars: [], rough: options.rough });
  const items = itemsOf(city);
  const props = frame.visible.flatMap((entry) => items[entry.index].prop?.kind ?? []);
  return { ...counts, props, scale: layout.scale };
}

const churned = (churn: number) => layoutCity(wire(files().map(([path, size]): [string, number, number] => [path, size, churn])));

test("a file that changed more has more lit windows, by night and by day", async () => {
  for (const night of [true, false]) {
    const quiet = await painted(churned(0), { night, k: 6 });
    const busy = await painted(churned(5000), { night, k: 6 });
    assert.ok(quiet.scale >= 1.9);
    assert.ok(quiet.lit > 0 || !night, `${night} ${quiet.lit}`);
    assert.ok(busy.lit > quiet.lit * 3, `night ${night}: ${quiet.lit} then ${busy.lit}`);
  }
});

const crowd = () => layoutCity(wire(Array.from({ length: 900 }, (_, i): [string, number, number] => [`app/d${i % 9}/f${i}.go`, 900 + ((i * 977) % 30000), 0])));

test("a city with more than 2000 props draws no lamp or bush at full view and does zoomed in", async () => {
  const city = crowd();
  assert.ok(itemsOf(city).filter((item) => item.prop !== null).length > 2000);
  const full = await painted(city);
  assert.ok(full.props.includes("tree"));
  assert.ok(!full.props.includes("lamp") && !full.props.includes("bush"));
  const close = await painted(city, { k: 3 });
  assert.ok(close.props.includes("lamp") && close.props.includes("bush"));
});

test("a rough picture has no props and no windows", async () => {
  const city = layoutCity(wire());
  const full = await painted(city, { night: true, k: 4 });
  const rough = await painted(city, { night: true, k: 4, rough: true });
  assert.ok(full.props.length > 0 && full.windowPaths > 0);
  assert.equal(rough.props.length, 0);
  assert.equal(rough.windowPaths, 0);
});

const wooded = () => {
  for (let i = 0; ; i++) {
    const building: Building = { id: 0, root: "repo", path: `docs/t${i}.md`, name: `t${i}.md`, folder: "docs", rect: { x: 0, y: 0, w: 6, d: 6 }, footprint: { x: 1, y: 1, w: 3, d: 3 }, size: 500, churn: 0, district: 0, sites: [] };
    const props = propsOf(building);
    if (props.length > 1 && props.every((prop) => prop.kind === "tree" || prop.kind === "tall")) return { trees: props.length, city: { name: "t", days: 90, world: { w: 6, d: 6 }, roots: [], districts: [], buildings: [building], tallest: 20 } };
  }
};

test("below level 2 a tree is one box with no outline", async () => {
  const { trees, city } = wooded();
  const size = { w: 26, h: 52 };
  const full = await painted(city, size);
  const bare = await painted(city, { ...size, rough: true });
  assert.ok(full.scale >= 1.4 && full.scale < 1.9, `${full.scale}`);
  assert.equal(full.strokes - bare.strokes, 0);
  assert.equal(full.fills - bare.fills, trees * 3);
  const close = await painted(city, { w: 300, h: 300 });
  assert.ok(close.scale >= 1.9);
  const closeBare = await painted(city, { w: 300, h: 300, rough: true });
  assert.ok(close.strokes > closeBare.strokes);
});

test("the highlight stays on the water of a narrow pond", async () => {
  const building = (i: number): Building => ({ id: 0, root: "repo", path: `docs/p${i}.md`, name: `p${i}.md`, folder: "docs", rect: { x: 0, y: 0, w: 8, d: 8 }, footprint: { x: 5, y: 5, w: 3, d: 3 }, size: 500, churn: 0, district: 0, sites: [] });
  let i = 0;
  while (!propsOf(building(i)).some((prop) => prop.kind === "pond" && prop.w === 3)) i++;
  const { layoutOf, fitCamera } = await import("./citycamera.ts");
  const { readPalette, renderCity } = await import("./citydraw.ts");
  const city = { name: "t", days: 90, world: { w: 8, d: 8 }, roots: [], districts: [], buildings: [building(i)], tallest: 20 };
  const water = lighten("#79c3ea", 0.24);
  const quads = new Map<string, [number, number][]>();
  let path: [number, number][] = [];
  let style = "";
  const context = new Proxy(fakeContext().context, {
    get: (target, name) => {
      if (name === "beginPath") return () => void (path = []);
      if (name === "moveTo" || name === "lineTo") return (x: number, y: number) => void path.push([x, y]);
      if (name === "fill") return () => void quads.set(style, path);
      return Reflect.get(target, name);
    },
    set: (target, name, value) => (name === "fillStyle" && (style = String(value)), Reflect.set(target, name, value)),
  });
  renderCity(context, { city, layout: layoutOf(city, 300, 300, fitCamera(city)), palette: readPalette({ getPropertyValue: () => "" }, false), ratio: 2, lit: [], hover: null, selected: null, cars: [] });
  const sheet = quads.get(water)!;
  const inside = ([x, y]: [number, number]) => {
    const sides = sheet.map(([ax, ay], n) => {
      const [bx, by] = sheet[(n + 1) % sheet.length];
      return (bx - ax) * (y - ay) - (by - ay) * (x - ax);
    });
    return sides.every((side) => side >= -20) || sides.every((side) => side <= 20);
  };
  assert.ok(quads.get(lighten(water, 0.25))!.every(inside), JSON.stringify([sheet, quads.get(lighten(water, 0.25))]));
});

test("by night a one-box tree is as dark as the shaded side of a full one", async () => {
  const { city } = wooded();
  const { layoutOf, fitCamera } = await import("./citycamera.ts");
  const { readPalette, renderCity } = await import("./citydraw.ts");
  const palette = readPalette({ getPropertyValue: () => "" }, true);
  const layout = layoutOf(city, 26, 52, fitCamera(city));
  const fills = (rough: boolean) => {
    const styles: string[] = [];
    let style = "";
    const context = new Proxy(fakeContext().context, {
      get: (target, name) => (name === "fill" ? () => void styles.push(style) : Reflect.get(target, name)),
      set: (target, name, value) => (name === "fillStyle" && (style = String(value)), Reflect.set(target, name, value)),
    });
    renderCity(context, { city, layout, palette, ratio: 2, lit: [], hover: null, selected: null, cars: [], rough });
    return styles;
  };
  const without = fills(true);
  const green = (colour: string) => {
    const [r, g, b] = (colour.match(/[0-9a-f]{2}/gi) ?? []).map((part) => parseInt(part, 16));
    return g > r && g > b;
  };
  const trees = fills(false).filter((style) => !without.includes(style) && green(style));
  const brightness = (colour: string) => (colour.match(/[0-9a-f]{2}/gi) ?? []).slice(0, 3).reduce((sum, part) => sum + parseInt(part, 16), 0);
  assert.ok(trees.length > 0);
  assert.ok(trees.every((style) => brightness(style) <= brightness(lighten(darken(palette.leaf, 0.4), 0.26))), trees.join(" "));
});

const filled = async (options: { night?: boolean; rough?: boolean; snow?: boolean }, colour: string) => {
  (globalThis as { Path2D?: unknown }).Path2D = FakePath;
  const { airOf } = await import("./cityair.ts");
  const { fitCamera, layoutOf } = await import("./citycamera.ts");
  const { readPalette, renderCity } = await import("./citydraw.ts");
  const city = layoutCity(wire());
  let style = "";
  let count = 0;
  const context = new Proxy(fakeContext().context, {
    get: (target, name) => (name === "fill" ? () => void (style === colour && (count += 1)) : Reflect.get(target, name)),
    set: (target, name, value) => (name === "fillStyle" && (style = String(value)), Reflect.set(target, name, value)),
  });
  const air = airOf(options.snow ? { kind: "snow", drift: 0, flash: false } : null, 0, false);
  renderCity(context, { city, layout: layoutOf(city, 1200, 800, { ...fitCamera(city), k: 3 }), palette: readPalette({ getPropertyValue: () => "" }, options.night ?? false), ratio: 2, lit: [], hover: null, selected: null, cars: [], rough: options.rough, air });
  return count;
};

test("towers carry plain boards by day and dark ones by night, and none in a rough picture", async () => {
  assert.ok((await filled({}, "#f6f0e2")) > 0);
  assert.equal(await filled({}, "#0b0e1d"), 0);
  assert.ok((await filled({ night: true }, "#0b0e1d")) > 0);
  assert.equal(await filled({ rough: true }, "#f6f0e2"), 0);
});

test("snow lies on the roofs, also in a rough picture", async () => {
  const snow = lighten("#eef3fb", 0.24);
  assert.equal(await filled({}, snow), 0);
  assert.ok((await filled({ snow: true }, snow)) > 90);
  assert.ok((await filled({ snow: true, rough: true }, snow)) > 90);
});

test("a rough picture does not rank the buildings for signs", async () => {
  (globalThis as { Path2D?: unknown }).Path2D = FakePath;
  const { fitCamera, layoutOf } = await import("./citycamera.ts");
  const { readPalette, renderCity, renderOverlay } = await import("./citydraw.ts");
  for (const [rough, wanted] of [[true, false], [false, true]]) {
    const city = layoutCity(wire());
    let ranked = false;
    const real = city.buildings[Symbol.iterator].bind(city.buildings);
    Object.defineProperty(city.buildings, Symbol.iterator, { value: () => ((ranked = true), real()) });
    const scene = { city, layout: layoutOf(city, 1200, 800, fitCamera(city)), palette: readPalette({ getPropertyValue: () => "" }, false), ratio: 2, lit: [], hover: null, selected: null, cars: [], rough };
    const frame = renderCity(fakeContext().context, { ...scene, rough: true });
    ranked = false;
    renderOverlay(fakeContext().context, scene, frame);
    assert.equal(ranked, wanted, `rough ${rough}`);
  }
});

test("a folder label that would lie on the blimp's screen moves below it", async () => {
  (globalThis as { Path2D?: unknown }).Path2D = FakePath;
  const { fitCamera, layoutOf } = await import("./citycamera.ts");
  const { readPalette, renderCity, renderOverlay } = await import("./citydraw.ts");
  const { blimpAt, placeBlimp } = await import("./cityblimp.ts");
  const city = layoutCity(wire());
  const layout = layoutOf(city, 1200, 800, fitCamera(city));
  const { context } = fakeContext();
  const scene = { city, layout, palette: readPalette({ getPropertyValue: () => "" }, false), ratio: 2, lit: [], hover: null, selected: null, cars: [], rough: true };
  const frame = renderCity(context, scene);
  const dots = (screen: { x0: number; y0: number; x1: number; y1: number }[]) => {
    const tops: number[] = [];
    const recording = new Proxy({}, { get: (_, name) => (name === "fillRect" ? (_x: number, y: number) => void tops.push(y) : name === "createRadialGradient" ? () => ({ addColorStop() {} }) : () => {}), set: () => true }) as unknown as CanvasRenderingContext2D;
    const blimp = { ...placeBlimp(city, layout, blimpAt(city, [{ id: "g", name: "x" }], 0, false)!), parts: [], screen };
    renderOverlay(recording, { ...scene, blimp }, frame);
    return tops;
  };
  const free = dots([]);
  const bottom = Math.min(...free) + 40;
  const moved = dots([{ x0: -1e6, y0: bottom - 80, x1: 1e6, y1: bottom }]);
  assert.equal(moved.length, free.length);
  assert.ok(Math.min(...moved) >= bottom, `${Math.min(...moved)} above ${bottom}`);
});

test("far out a car is drawn over the city so that it is seen, and close up a nearer building hides it", async () => {
  (globalThis as { Path2D?: unknown }).Path2D = FakePath;
  const { fitCamera, layoutOf } = await import("./citycamera.ts");
  const { readPalette, renderCity, renderOverlay } = await import("./citydraw.ts");
  const city = layoutCity(wire());
  const drawn = (w: number, h: number, k: number, night: boolean) => {
    const layout = layoutOf(city, w, h, { ...fitCamera(city), k });
    const counts = { clips: 0, lamps: 0 };
    const { context } = fakeContext();
    const watched = new Proxy(context, {
      get: (target, name) => (name === "clip" ? () => void (counts.clips += 1) : name === "fill" ? () => void (Reflect.get(target, "fillStyle") === "#fff3c4" && (counts.lamps += 1)) : Reflect.get(target, name)),
    });
    const scene = { city, layout, palette: readPalette({ getPropertyValue: () => "" }, night), ratio: 2, lit: [], hover: null, selected: null, cars: [] as ReturnType<typeof carsAt>, rough: true };
    const frame = renderCity(context, scene);
    renderOverlay(watched, { ...scene, cars: carsAt(city, 4, 3, layout.scale) }, frame);
    return { ...counts, scale: layout.scale };
  };
  const far = drawn(160, 120, 1, false);
  assert.ok(far.scale < 2, `${far.scale}`);
  assert.equal(far.clips, 0);
  assert.equal(far.lamps, 0);
  assert.ok(drawn(160, 120, 1, true).lamps >= 3);
  const near = drawn(1200, 800, 4, false);
  assert.ok(near.scale >= 2, `${near.scale}`);
  assert.ok(near.clips > 0);
});

async function carPainting(night: boolean, k: number) {
  (globalThis as { Path2D?: unknown }).Path2D = FakePath;
  const { fitCamera, layoutOf } = await import("./citycamera.ts");
  const { readPalette, renderCity, renderOverlay } = await import("./citydraw.ts");
  const city = layoutCity(wire());
  const layout = layoutOf(city, 1200, 800, { ...fitCamera(city), k });
  const scene = { city, layout, palette: readPalette({ getPropertyValue: () => "" }, night), ratio: 2, lit: [], hover: null, selected: null, cars: [] as ReturnType<typeof carsAt>, rough: true };
  const frame = renderCity(fakeContext().context, scene);
  const log: { name: string; args: number[]; alpha: number; fill: unknown }[] = [];
  const target: Record<string, unknown> = {};
  const context = new Proxy(target, {
    get: (_, name: string) => (name === "createRadialGradient" ? () => ({ addColorStop() {} }) : name in target ? target[name] : (...args: number[]) => void log.push({ name, args, alpha: Number(target.globalAlpha ?? 1), fill: target.fillStyle })),
    set: (_, name: string, value) => ((target[name] = value), true),
  }) as unknown as CanvasRenderingContext2D;
  renderOverlay(context, { ...scene, cars: carsAt(city, 4, 3, layout.scale) }, frame);
  return { log, scale: layout.scale };
}

test("close up, all a car paints lies inside what is painted again for the buildings in front of it", async () => {
  const { log, scale } = await carPainting(true, 4);
  assert.ok(scale >= 2, `${scale}`);
  let painted: number[][] = [];
  let repainted = 0;
  for (const { name, args, alpha } of log) {
    if (name === "moveTo" || name === "lineTo") painted.push([args[0], args[1], 0]);
    if (name === "arc") painted.push([args[0], args[1], args[2]]);
    if (name === "rect") {
      const [left, top, wide, tall] = args;
      for (const [x, y, r] of painted) assert.ok(x - r >= left && x + r <= left + wide && y - r >= top && y + r <= top + tall, `${x},${y} r${r} outside ${args}`);
      repainted += 1;
    }
    if (name === "restore" || (name === "fill" && alpha < 1)) painted = [];
    if (name === "rect") painted = [];
  }
  assert.ok(repainted > 0);
});

test("close up, a hidden car shows faintly through what hides it, and far out nothing is faint", async () => {
  const faint = (log: Awaited<ReturnType<typeof carPainting>>["log"]) => log.filter((call) => call.name === "fill" && call.alpha < 1);
  for (const night of [false, true]) {
    const near = faint((await carPainting(night, 4)).log);
    assert.ok(near.length > 0);
    assert.ok(near.every((call) => call.alpha >= 0.25 && call.alpha <= 0.6));
    const far = await carPainting(night, 0.2);
    assert.ok(far.scale < 2, `${far.scale}`);
    assert.equal(faint(far.log).length, 0);
  }
});

test("a hidden car keeps its daytime paint at night, so that it still reads", async () => {
  const paint = async (night: boolean) => (await carPainting(night, 4)).log.filter((call) => call.name === "fill" && call.alpha < 1 && call.fill !== "#fff3c4" && call.fill !== "#ff5d6c").map((call) => call.fill);
  assert.deepEqual(await paint(true), await paint(false));
});

type Shape = (x: number, y: number) => boolean;
type Mark = { alpha: number; covers: Shape; clips: Shape[]; box: [number, number, number, number] };

const polygon = (points: [number, number][]): Shape => (x, y) => {
  let hit = false;
  for (let i = 0, j = points.length - 1; i < points.length; j = i++) {
    const [xi, yi] = points[i];
    const [xj, yj] = points[j];
    if (yi > y !== yj > y && x < ((xj - xi) * (y - yi)) / (yj - yi) + xi) hit = !hit;
  }
  return hit;
};

function faintMarks(log: Awaited<ReturnType<typeof carPainting>>["log"]): Mark[] {
  const marks: Mark[] = [];
  const saved: Shape[][] = [];
  let clips: Shape[] = [];
  let points: [number, number][] = [];
  let rects: number[][] = [];
  for (const { name, args, alpha } of log) {
    if (name === "save") saved.push([...clips]);
    if (name === "restore") clips = saved.pop()!;
    if (name === "beginPath") ((points = []), (rects = []));
    if (name === "moveTo" || name === "lineTo") points.push([args[0], args[1]]);
    if (name === "arc") for (let turn = 0; turn < 12; turn++) points.push([args[0] + args[2] * Math.cos((turn * Math.PI) / 6), args[1] + args[2] * Math.sin((turn * Math.PI) / 6)]);
    if (name === "rect") rects.push(args);
    if (name === "clip") {
      const held = rects;
      clips.push((x, y) => held.filter(([left, top, wide, tall]) => x >= left && x <= left + wide && y >= top && y <= top + tall).length % 2 === 1);
    }
    if (name === "fill" && alpha < 1) {
      const xs = points.map((p) => p[0]);
      const ys = points.map((p) => p[1]);
      marks.push({ alpha, covers: polygon(points), clips: [...clips], box: [Math.min(...xs), Math.min(...ys), Math.max(...xs), Math.max(...ys)] });
    }
  }
  return marks;
}

function coverOf(marks: Mark[], x: number, y: number): number {
  let clear = 1;
  for (const mark of marks) if (mark.covers(x, y) && mark.clips.every((clip) => clip(x, y))) clear *= 1 - mark.alpha;
  return 1 - clear;
}

function samples(marks: Mark[]): [number, number][] {
  return marks.flatMap(({ box: [x0, y0, x1, y1] }) => {
    const out: [number, number][] = [];
    for (let x = x0 + 0.37; x < x1; x += 1) for (let y = y0 + 0.41; y < y1; y += 1) out.push([x, y]);
    return out;
  });
}

test("a hidden car covers what hides it only as much as its one alpha, more at night than by day", async () => {
  const most = async (night: boolean) => {
    const marks = faintMarks((await carPainting(night, 4)).log);
    assert.ok(marks.length > 0);
    const cover = Math.max(...samples(marks).map(([x, y]) => coverOf(marks, x, y)));
    assert.ok(cover <= Math.max(...marks.map((mark) => mark.alpha)) + 1e-9, `night ${night}: ${cover}`);
    return cover;
  };
  const day = await most(false);
  const night = await most(true);
  assert.ok(day < night, `${day} ${night}`);
});

test("a hidden car never covers the letters of a sign", async () => {
  (globalThis as { Path2D?: unknown }).Path2D = FakePath;
  const { fitCamera, layoutOf, project } = await import("./citycamera.ts");
  const { signFace, signsOf } = await import("./cityair.ts");
  const { signBox } = await import("./cityairdraw.ts");
  const { readPalette, renderCity, renderOverlay } = await import("./citydraw.ts");
  const city = layoutCity(wire());
  const layout = layoutOf(city, 1200, 800, { ...fitCamera(city), k: 4 });
  const scene = { city, layout, palette: readPalette({ getPropertyValue: () => "" }, false), ratio: 2, lit: [], hover: null, selected: null, cars: [] as ReturnType<typeof carsAt>, rough: false };
  const frame = renderCity(fakeContext().context, scene);
  const boards = signsOf(city).flatMap((id) => {
    const face = signFace(shapeOf(city.buildings[id]), layout.s, layout.c);
    return face === null ? [] : [signBox((x, y, z) => project(layout, x, y, z), 2, face, city.buildings[id].name)];
  });
  const [ox, oy] = project(layout, 0, 0, 0);
  const [ax, ay] = project(layout, 1, 0, 0).map((v, i) => v - [ox, oy][i]);
  const [bx, by] = project(layout, 0, 1, 0).map((v, i) => v - [ox, oy][i]);
  const cars = boards.map((board) => {
    const [dx, dy] = [board.left + board.wide / 2 - ox, board.top + board.tall / 2 - oy];
    const x = (dx * by - dy * bx) / (ax * by - ay * bx);
    const y = (dy * ax - dx * ay) / (ax * by - ay * bx);
    return { x0: x - 3, y0: y - 3, x1: x + 3, y1: y + 3, tone: 0, warm: false, ahead: [1, 0] as [number, number] };
  });
  const log: Awaited<ReturnType<typeof carPainting>>["log"] = [];
  const target: Record<string, unknown> = {};
  const context = new Proxy(target, {
    get: (_, name: string) => (name === "createRadialGradient" ? () => ({ addColorStop() {} }) : name === "measureText" ? () => ({ width: 40 }) : name in target ? target[name] : (...args: number[]) => void log.push({ name, args, alpha: Number(target.globalAlpha ?? 1), fill: target.fillStyle })),
    set: (_, name: string, value) => ((target[name] = value), true),
  }) as unknown as CanvasRenderingContext2D;
  renderOverlay(context, { ...scene, cars }, frame);
  const marks = faintMarks(log);
  const onSigns = samples(marks).filter(([x, y]) => boards.some((board) => x > board.left && x < board.left + board.wide && y > board.top && y < board.top + board.tall) && marks.some((mark) => mark.covers(x, y)));
  assert.ok(onSigns.length > 0, "no car lies over a sign");
  assert.deepEqual(onSigns.filter(([x, y]) => coverOf(marks, x, y) > 0).length, 0);
});

test("the headlight glow fades to nothing at its edge", async () => {
  (globalThis as { Path2D?: unknown }).Path2D = FakePath;
  const { fitCamera, layoutOf } = await import("./citycamera.ts");
  const { readPalette, renderCity, renderOverlay } = await import("./citydraw.ts");
  const city = layoutCity(wire());
  const layout = layoutOf(city, 160, 120, fitCamera(city));
  const scene = { city, layout, palette: readPalette({ getPropertyValue: () => "" }, true), ratio: 2, lit: [], hover: null, selected: null, cars: [] as ReturnType<typeof carsAt>, rough: true };
  const frame = renderCity(fakeContext().context, scene);
  const glows: { reach: number; stops: [number, string][] }[] = [];
  const context = new Proxy(fakeContext().context, {
    get: (target, name) =>
      name === "createRadialGradient"
        ? (...args: number[]) => {
            const glow = { reach: args[5], stops: [] as [number, string][] };
            glows.push(glow);
            return { addColorStop: (at: number, colour: string) => void glow.stops.push([at, colour]) };
          }
        : Reflect.get(target, name),
  });
  renderOverlay(context, { ...scene, cars: carsAt(city, 4, 3, layout.scale) }, frame);
  const lamps = glows.filter((glow) => glow.reach === 9);
  assert.equal(lamps.length, 3);
  for (const { stops } of lamps) assert.ok(stops.at(-1)![0] === 1 && /,\s*0\)$/.test(stops.at(-1)![1]), JSON.stringify(stops));
});

test("a picture moved for a new camera has its buildings where a fresh one puts them", async () => {
  (globalThis as { Path2D?: unknown }).Path2D = FakePath;
  const { fitCamera, layoutOf } = await import("./citycamera.ts");
  const { movedFrame, readPalette, renderCity } = await import("./citydraw.ts");
  const city = layoutCity(wire());
  const palette = readPalette({ getPropertyValue: () => "" }, false);
  const at = (k: number, x: number) => layoutOf(city, 1200, 800, { ...fitCamera(city), k, x: fitCamera(city).x + x });
  const drawn = (layout: ReturnType<typeof at>) => renderCity(fakeContext().context, { city, layout, palette, ratio: 2, lit: [], hover: null, selected: null, cars: [], rough: true });
  const was = at(3, 0);
  const now = at(4.2, 5);
  const moved = new Map(movedFrame(drawn(was), was, now).visible.map((entry) => [entry.index, entry]));
  let compared = 0;
  for (const fresh of drawn(now).visible) {
    const entry = moved.get(fresh.index);
    if (entry === undefined) continue;
    compared += 1;
    for (const side of ["x0", "y0", "x1", "y1"] as const) assert.ok(Math.abs(entry[side] - fresh[side]) <= 2, `${side} ${entry[side]} ${fresh[side]}`);
  }
  assert.ok(compared > 20, `${compared}`);
});

const worksite = (path: string, over: Partial<Site> = {}): Site => ({ root: "repo", path, change: "changed", phase: "building", size: 30000, taskId: "t1", goalId: "g", personaId: "d", ...over });
const siteFacts = { live: () => true, reviewer: () => "g", verifying: () => true, outfit: () => "#123456" };
const everyState = () => [
  worksite("d0/f0.go"),
  worksite("d1/new.go", { change: "added" }),
  worksite("d2/f2.json", { change: "deleted" }),
  worksite("d3/f3.html", { phase: "checking" }),
  worksite("d4/f4.ts", { phase: "done" }),
  worksite("d5/f5.go", { phase: "done", change: "deleted" }),
  worksite("d6/new.go", { phase: "done", change: "added" }),
  worksite("d0/f7.json", { personaId: "" }),
].map((site) => ({ ...site, path: `app/${site.path}` }));

const planned = (city: ReturnType<typeof layoutCity>) => new Map(city.buildings.filter((b) => b.sites.length > 0).map((b) => [b.id, sitePlanOf(b, siteFacts)]));

test("the scene draws every plan at every zoom and quarter, moving, still and in a rough picture", async () => {
  (globalThis as { Path2D?: unknown }).Path2D = FakePath;
  const { fitCamera, layoutOf } = await import("./citycamera.ts");
  const { readPalette, renderCity, renderOverlay } = await import("./citydraw.ts");
  const city = layoutCity(wire(), everyState());
  const plans = planned(city);
  assert.equal(plans.size, 8);
  for (const night of [true, false]) {
    for (const quarter of [0, 1, 2, 3]) {
      for (const k of [0.2, 1, 4, 12]) {
        for (const [swing, rough] of [[3, false], [null, true]] as const) {
          const layout = layoutOf(city, 1200, 800, { ...fitCamera(city, quarter), k });
          const { context } = fakeContext();
          const scene = { city, layout, palette: readPalette({ getPropertyValue: () => "" }, night), ratio: 2, lit: [], hover: 1, selected: 2, cars: [], plans, swing, rough };
          renderOverlay(context, scene, renderCity(context, scene));
        }
      }
    }
  }
});

async function sitePaint(k: number, personaId: string, over: Partial<Site> = {}) {
  (globalThis as { Path2D?: unknown }).Path2D = FakePath;
  const { fitCamera, layoutOf } = await import("./citycamera.ts");
  const { readPalette, renderCity, renderOverlay } = await import("./citydraw.ts");
  const city = layoutCity(wire(), [worksite("app/d0/f0.go", { personaId, ...over })]);
  const { footprint } = city.buildings.find((b) => b.sites.length > 0)!;
  const layout = layoutOf(city, 1200, 800, { ...fitCamera(city), k, x: footprint.x, y: footprint.y });
  const used = { fills: new Set<string>(), strokes: new Set<string>(), order: [] as string[] };
  const { context } = fakeContext();
  const watched = new Proxy(context, {
    set: (target, name, value) => {
      if (name === "fillStyle") used.fills.add(String(value)), used.order.push(String(value));
      else if (name === "strokeStyle") used.strokes.add(String(value));
      return Reflect.set(target, name, value);
    },
  });
  const plans = new Map(city.buildings.filter((b) => b.sites.length > 0).map((b) => [b.id, sitePlanOf(b, siteFacts)]));
  const scene = { city, layout, palette: readPalette({ getPropertyValue: () => "" }, false), ratio: 2, lit: [], hover: null, selected: null, cars: [], plans, swing: null };
  renderOverlay(watched, scene, renderCity(watched, scene));
  return { ...used, lift: layout.lift };
}

test("close up a site has its crane, and below a 12 px crane only a roof in the outfit's colour", async () => {
  const near = await sitePaint(6, "");
  assert.ok(near.lift * 11 >= 12, `${near.lift}`);
  assert.ok(near.strokes.has("#d68a00"));
  assert.ok(!near.fills.has(lighten(FENCE_YELLOW, 0.24)));
  const far = await sitePaint(0.3, "d");
  assert.ok(far.lift * 11 < 12, `${far.lift}`);
  assert.ok(!far.strokes.has("#d68a00"));
  assert.ok(far.fills.has(lighten("#123456", 0.24)));
  assert.ok((await sitePaint(0.3, "")).fills.has(lighten(FENCE_YELLOW, 0.24)));
});

test("a changed file wears scaffolding, with its crane's arm and a van in the outfit's colour", async () => {
  const site = await sitePaint(6, "d", { path: "app/d2/f135.go" });
  assert.ok(site.strokes.has("#8a5608"), "scaffolding");
  assert.ok(site.fills.has(lighten("#6b6f85", 0.24)), "crane arm");
  assert.ok(site.fills.has(lighten("#123456", 0.24)), "van");
});

test("an added file's fence is closed in front of its frame", async () => {
  const site = await sitePaint(6, "d", { path: "app/d0/new.go", change: "added" });
  const post = site.order.indexOf(lighten("#d9d3c6", 0.24));
  assert.ok(post >= 0 && site.order.lastIndexOf(lighten(FENCE_YELLOW, 0.24)) > post);
});

test("finished work flies its flag close up and far out", async () => {
  for (const k of [6, 0.3]) assert.ok((await sitePaint(k, "d", { phase: "done" })).fills.has("#2fd07f"), `${k}`);
});

test("a site's depth box holds its lot and crane, and its lot has no trees or lamps", () => {
  const site = () => layoutCity(wire(), [worksite("app/d0/f0.go")]);
  const id = site().buildings.find((b) => b.sites.length > 0)!.id;
  assert.ok(propsOf(layoutCity(wire()).buildings[id]).length > 0);
  const city = site();
  const b = city.buildings[id];
  const mine = itemsOf(city).filter((item) => item.building === b);
  assert.deepEqual(mine.map((item) => item.kind), ["pad", "building"]);
  const { x, y, w, d } = b.rect;
  assert.deepEqual(mine[1].box, { x0: x, y0: y, x1: x + w, y1: y + d, z0: GROUND, z1: siteCeiling(b) });
  assert.ok(siteCeiling(b) >= shapeOf(b).top + CRANE_RISE);
});

const towered = () =>
  layoutCity(
    wire(Array.from({ length: 40 }, (_, i): [string, number, number] => [`app/f${String(i).padStart(2, "0")}.go`, i === 7 ? 700 : 600_000, 0])),
    [worksite("app/f07.go")],
  );

async function armBehindTowers() {
  (globalThis as { Path2D?: unknown }).Path2D = FakePath;
  const { fitCamera, layoutOf } = await import("./citycamera.ts");
  const { readPalette, renderCity, renderOverlay } = await import("./citydraw.ts");
  const city = towered();
  const b = city.buildings.find((building) => building.sites.length > 0)!;
  const seen = { clips: 0, fills: new Set<string>() };
  for (const quarter of [0, 1, 2, 3]) {
    const layout = layoutOf(city, 1200, 800, { ...fitCamera(city, quarter), k: 6, x: b.footprint.x, y: b.footprint.y });
    const scene = { city, layout, palette: readPalette({ getPropertyValue: () => "" }, false), ratio: 2, lit: [], hover: null, selected: null, cars: [], plans: planned(city), swing: null };
    const frame = renderCity(fakeContext().context, scene);
    const { context } = fakeContext();
    const watched = new Proxy(context, {
      get: (target, name) => (name === "clip" ? (rule?: string) => void (rule === "evenodd" && seen.clips++) : Reflect.get(target, name)),
      set: (target, name, value) => (name === "fillStyle" && seen.fills.add(String(value)), Reflect.set(target, name, value)),
    });
    renderOverlay(watched, scene, frame);
  }
  return seen;
}

test("a crane's arm behind a taller building is clipped to stand behind it, and nothing else is painted again", async () => {
  const seen = await armBehindTowers();
  assert.ok(seen.clips > 0);
  assert.ok(seen.fills.size > 0 && seen.fills.size <= 9, [...seen.fills].join(" "));
});

const want = (building: number, x: number, over: Partial<FaceWant> = {}): FaceWant => ({ building, persona: "d", inspector: "", task: "t1", since: "1", x, y: 300, ...over });
const overlapping = (faces: PlacedFace[]) => faces.some((a, i) => faces.slice(i + 1).some((b) => a.left < b.left + b.size && b.left < a.left + a.size && a.top < b.top + b.size && b.top < a.top + a.size));

test("faces of one person on one task that would cover each other become one, on the newest", () => {
  const faces = placeFaces([want(1, 100), want(2, 110, { since: "2" }), want(3, 500)], 40, []);
  assert.deepEqual(faces.map((face) => face.building), [2, 3]);
});

test("faces of different people move apart, both showing, no further than a face's width with its card", () => {
  for (const apart of [0, 3, 20]) {
    const faces = placeFaces([want(1, 100), want(2, 100 + apart, { persona: "g", since: "2" })], 40, []);
    assert.equal(faces.length, 2, `${apart} px apart`);
    assert.ok(!overlapping(faces));
    const older = faces[1];
    assert.ok(older.building === 1 && Math.hypot(older.left - 3 - (100 - 24), older.top - 3 - (300 - 8 - 48)) <= 48, JSON.stringify(faces));
  }
});

test("a face with no room within a face's width is left out, the older one", () => {
  const faces = placeFaces([want(1, 100), want(2, 100, { persona: "g", since: "5" }), want(3, 100, { persona: "r", since: "4" }), want(4, 100, { persona: "j", since: "3" }), want(5, 100, { persona: "e", since: "0" })], 40, []);
  assert.ok(!overlapping(faces));
  assert.deepEqual(faces.map((face) => face.building), [2, 3, 4, 1]);
});

test("the inspector stands beside the builder, a site with no one has no face and a reader is not covered", () => {
  const [builder, inspector] = placeFaces([want(1, 100, { inspector: "r" })], 40, []);
  assert.deepEqual([builder.wear, inspector.wear, inspector.persona, inspector.top], ["builder", "inspector", "r", builder.top]);
  assert.ok(inspector.left >= builder.left + 40);
  assert.deepEqual(placeFaces([want(1, 100, { persona: "" })], 40, []), []);
  const reader = { left: 88, top: 260, right: 112, bottom: 284 };
  const [face] = placeFaces([want(1, 100)], 40, [reader]);
  assert.ok(face === undefined || face.left >= reader.right || face.left + 40 <= reader.left || face.top + 40 <= reader.top, JSON.stringify(face));
});

test("a point on a face is its building and a point off it is nothing", () => {
  const faces = placeFaces([want(7, 100)], 40, []);
  assert.equal(faceUnder(faces, faces[0].left + 5, faces[0].top + 5), 7);
  assert.equal(faceUnder(faces, faces[0].left - 20, faces[0].top + 5), null);
});

test("a face's size follows the zoom between 30 and 56 px", () => {
  assert.deepEqual([faceSize(0.5), faceSize(6), faceSize(20)], [30, 42, 56]);
});

test("a site's face wears a hard hat in place of a head piece, and the inspector a white one and a clipboard", () => {
  const look = { skin: "#e8c9ae", hair: "#35261f", style: "long", shirt: "#8a2a2e", acc: [] as string[] };
  const builder = siteBust({ ...look, acc: ["tophat"] }, "builder");
  assert.deepEqual(builder, siteBust(look, "builder"));
  assert.ok(builder[0].includes("#ffcc2e") && builder[2].every((cell) => cell !== null));
  const inspector = siteBust(look, "inspector");
  assert.ok(inspector[0].includes("#f4f6fb") && !inspector[0].includes("#ffcc2e"));
  assert.ok(!builder.flat().includes("#9a6433"));
});

test("the inspector holds a white sheet with a brown clip low at the shoulder, clear of mouth and beard", () => {
  const look = { skin: "#e8c9ae", hair: "#35261f", style: "long", shirt: "#8a2a2e", beard: "#2a1f1a", acc: ["beard"] };
  const builder = siteBust(look, "builder");
  const inspector = siteBust(look, "inspector");
  assert.deepEqual(inspector.slice(3, 7), builder.slice(3, 7));
  assert.deepEqual(inspector.slice(7).map((row) => row.slice(0, 6)), builder.slice(7).map((row) => row.slice(0, 6)));
  assert.deepEqual(inspector.slice(7).map((row) => row.slice(6)), [["#9a6433", "#9a6433"], ["#fffdf4", "#fffdf4"], ["#fffdf4", "#fffdf4"]]);
});

test("every pointer is drawn before the first card, so none runs through a card", async () => {
  const { drawFaces } = await import("./cityfaces.ts");
  const calls: string[] = [];
  const { context } = fakeContext();
  const watched = new Proxy(context, { get: (target, name) => (name === "closePath" || name === "roundRect" ? () => void calls.push(String(name)) : Reflect.get(target, name)) });
  drawFaces(watched, placeFaces([want(1, 100), want(2, 100, { persona: "g", since: "2" })], 40, []), () => [["#000000"]], 2);
  assert.equal(calls.filter((name) => name === "closePath").length, 2);
  assert.ok(calls.lastIndexOf("closePath") < calls.indexOf("roundRect"), calls.join(" "));
});

test("far out, one person's faces for one task within three face widths become one on the newest site", () => {
  const wants = [want(1, 100), want(2, 230, { since: "2" }), want(3, 400, { since: "0" }), want(4, 230, { persona: "g" }), want(5, 100, { task: "t2", since: "0" })];
  const far = placeFaces(wants, 40, [], true).map((face) => face.building);
  assert.ok(!far.includes(1) && far.includes(2) && far.includes(3) && far.includes(4) && far.includes(5), `${far}`);
  assert.ok(placeFaces(wants, 40, []).some((face) => face.building === 1));
});

test("a crane swings there and back in 12 seconds from its own start, and stands still without a clock", () => {
  const city = layoutCity(wire(), [worksite("app/d0/f0.go"), worksite("app/d1/f1.md")]);
  const [a, b] = city.buildings.filter((building) => building.sites.length > 0);
  assert.equal(craneAngle(a, null), craneAngle(a, null));
  assert.notEqual(craneAngle(a, null), craneAngle(b, null));
  assert.notEqual(craneAngle(a, 2), craneAngle(a, 5));
  assert.ok(Math.abs(craneAngle(a, 2) - craneAngle(a, 14)) < 1e-9);
});

test("at night close up a car that nothing stands in front of keeps its lamps unpainted", async () => {
  (globalThis as { Path2D?: unknown }).Path2D = FakePath;
  const { fitCamera, layoutOf } = await import("./citycamera.ts");
  const { readPalette, renderCity, renderOverlay } = await import("./citydraw.ts");
  const city = layoutCity(wire([["a.go", 100, 0]]));
  const layout = layoutOf(city, 1200, 800, fitCamera(city));
  const scene = { city, layout, palette: readPalette({ getPropertyValue: () => "" }, true), ratio: 2, lit: [], hover: null, selected: null, cars: [] as ReturnType<typeof carsAt>, rough: true };
  const frame = renderCity(fakeContext().context, scene);
  const { rect } = city.buildings[0];
  const y = rect.y + rect.d / 2;
  const car: ReturnType<typeof carsAt>[number] = { x0: rect.x - 4, y0: y, x1: rect.x - 3, y1: y + 0.6, ahead: [1, 0], warm: false, tone: 0 };
  const faint: number[] = [];
  const { context } = fakeContext();
  const watched = new Proxy(context, { get: (target, name) => (name === "fill" ? () => void (Number(Reflect.get(target, "globalAlpha") ?? 1) < 1 && faint.push(1)) : Reflect.get(target, name)) });
  renderOverlay(watched, { ...scene, cars: [car] }, frame);
  assert.ok(layout.scale >= 2, `${layout.scale}`);
  assert.equal(faint.length, 0);
});

test("a click on a site's mast or van selects it", async () => {
  (globalThis as { Path2D?: unknown }).Path2D = FakePath;
  const { fitCamera, layoutOf, project } = await import("./citycamera.ts");
  const { pickAt, readPalette, renderCity } = await import("./citydraw.ts");
  const { mastOf, parkingOf } = await import("./citysitedraw.ts");
  const city = layoutCity(wire(), [worksite("app/d2/f135.go")]);
  const b = city.buildings.find((building) => building.sites.length > 0)!;
  const layout = layoutOf(city, 1200, 800, { ...fitCamera(city), k: 6, x: b.footprint.x, y: b.footprint.y });
  const plans = planned(city);
  const frame = renderCity(fakeContext().context, { city, layout, palette: readPalette({ getPropertyValue: () => "" }, false), ratio: 2, lit: [], hover: null, selected: null, cars: [], plans });
  const mine = frame.picks.filter((pick) => pick.building === b.id);
  const mast = mastOf(b, plans.get(b.id)!, layout.s, layout.c);
  assert.equal(pickAt(mine, ...project(layout, mast.x, mast.y, mast.top - 0.5)), b.id, "mast");
  const van = parkingOf(layout, b)!;
  assert.equal(pickAt(mine, ...project(layout, (van.x0 + van.x1) / 2, (van.y0 + van.y1) / 2, GROUND + 1.5)), b.id, "van");
});

test("a car behind a low frame is judged by the frame, not by the height the file will have", async () => {
  (globalThis as { Path2D?: unknown }).Path2D = FakePath;
  const { fitCamera, layoutOf } = await import("./citycamera.ts");
  const { readPalette, renderCity, renderOverlay } = await import("./citydraw.ts");
  const files: [string, number, number][] = [["a.go", 600_000, 0]];
  const built = layoutCity(wire(files));
  const framed = layoutCity(wire([]), [worksite("a.go", { change: "added", size: 600_000 })]);
  const { footprint } = built.buildings[0];
  const hidden = (city: ReturnType<typeof layoutCity>, back: number) => {
    const layout = layoutOf(city, 1200, 800, fitCamera(city));
    const scene = { city, layout, palette: readPalette({ getPropertyValue: () => "" }, false), ratio: 2, lit: [], hover: null, selected: null, cars: [] as ReturnType<typeof carsAt>, rough: true, plans: planned(city) };
    const frame = renderCity(fakeContext().context, scene);
    const x = footprint.x + footprint.w / 2 - back;
    const y = footprint.y + footprint.d / 2 - back;
    let faint = 0;
    const { context } = fakeContext();
    const watched = new Proxy(context, { get: (target, name) => (name === "fill" ? () => void (Number(Reflect.get(target, "globalAlpha") ?? 1) < 1 && faint++) : Reflect.get(target, name)) });
    renderOverlay(watched, { ...scene, cars: [{ x0: x, y0: y, x1: x + 0.6, y1: y + 0.6, ahead: [1, 0], warm: false, tone: 0 }] }, frame);
    return faint > 0;
  };
  assert.deepEqual(framed.buildings[0].footprint, footprint);
  const distances = Array.from({ length: 60 }, (_, i) => i + 4);
  assert.ok(distances.some((back) => hidden(built, back) && !hidden(framed, back)));
});

test("the far flag is big enough to be found", async () => {
  (globalThis as { Path2D?: unknown }).Path2D = FakePath;
  const { fitCamera, layoutOf } = await import("./citycamera.ts");
  const { readPalette, renderCity } = await import("./citydraw.ts");
  const city = layoutCity(wire(), [worksite("app/d0/f0.go", { phase: "done" })]);
  const layout = layoutOf(city, 1200, 800, { ...fitCamera(city), k: 0.3 });
  let path: number[] = [];
  let flag: number[] = [];
  const { context } = fakeContext();
  const watched = new Proxy(context, {
    get: (target, name) => {
      if (name === "beginPath") return () => void (path = []);
      if (name === "moveTo" || name === "lineTo") return (x: number) => void path.push(x);
      if (name === "fill") return () => void (Reflect.get(target, "fillStyle") === "#2fd07f" && (flag = path));
      return Reflect.get(target, name);
    },
  });
  renderCity(watched, { city, layout, palette: readPalette({ getPropertyValue: () => "" }, false), ratio: 2, lit: [], hover: null, selected: null, cars: [], plans: planned(city) });
  assert.ok(Math.max(...flag) - Math.min(...flag) >= 14, `${flag}`);
});

async function armClips(city: ReturnType<typeof layoutCity>, quarter: number) {
  (globalThis as { Path2D?: unknown }).Path2D = FakePath;
  const { fitCamera, layoutOf } = await import("./citycamera.ts");
  const { readPalette, renderCity, renderOverlay } = await import("./citydraw.ts");
  const { footprint } = city.buildings.find((building) => building.sites.length > 0)!;
  const layout = layoutOf(city, 1200, 800, { ...fitCamera(city, quarter), k: 1, x: footprint.x, y: footprint.y });
  const scene = { city, layout, palette: readPalette({ getPropertyValue: () => "" }, false), ratio: 2, lit: [], hover: null, selected: null, cars: [], plans: planned(city), swing: null };
  const frame = renderCity(fakeContext().context, scene);
  const clips: [number, number][][] = [];
  let path: [number, number][] = [];
  const { context } = fakeContext();
  const watched = new Proxy(context, {
    get: (target, name) => {
      if (name === "beginPath") return () => void (path = []);
      if (name === "moveTo" || name === "lineTo") return (x: number, y: number) => void path.push([x, y]);
      if (name === "clip") return (rule?: string) => void (rule === "evenodd" && clips.push(path));
      return Reflect.get(target, name);
    },
  });
  renderOverlay(watched, scene, frame);
  return { clips, layout };
}

test("a tower standing behind a crane never clips its arm, one standing in front does", async () => {
  const { project } = await import("./citycamera.ts");
  const city = layoutCity(wire([["a.go", 100, 0], ["b.go", 600_000, 0]]), [worksite("a.go")]);
  const middle = (path: string) => {
    const { footprint: f } = city.buildings.find((b) => b.path === path)!;
    return [f.x + f.w / 2, f.y + f.d / 2] as const;
  };
  const seen = new Set<boolean>();
  for (const quarter of [0, 1, 2, 3]) {
    const { clips, layout } = await armClips(city, quarter);
    const nearer = project(layout, ...middle("b.go"), 0)[1] > project(layout, ...middle("a.go"), 0)[1];
    seen.add(nearer);
    if (!nearer) assert.equal(clips.length, 0, `quarter ${quarter}: ${clips.length} clips`);
    else if (clips.length > 0) seen.add(true);
  }
  assert.equal(seen.size, 2);
});

test("the arm is clipped by what a nearer tower really fills, not by the box around it", async () => {
  const { project } = await import("./citycamera.ts");
  let tried = 0;
  for (let n = 0; n < 40; n++) {
    const city = layoutCity(wire([["a.go", 100, 0], [`b${n}.go`, 600_000, 0]]), [worksite("a.go")]);
    const tower = city.buildings.find((b) => b.path !== "a.go")!;
    const { x, y, w, d } = tower.footprint;
    const { parts, top } = shapeOf(tower);
    const corners: [number, number][] = [[x + 0.1, y + 0.1], [x + w - 0.1, y + 0.1], [x + w - 0.1, y + d - 0.1], [x + 0.1, y + d - 0.1]];
    if (parts.some((part) => part.z1 > top - 3 && corners.some(([cx, cy]) => cx >= part.x0 && cx <= part.x1 && cy >= part.y0 && cy <= part.y1))) continue;
    for (const quarter of [0, 1, 2, 3]) {
      const { clips, layout } = await armClips(city, quarter);
      if (clips.length === 0) continue;
      tried++;
      const spots = corners.map(([cx, cy]) => project(layout, cx, cy, top));
      assert.ok(spots.some(([px, py]) => !clips.some((clip) => inPolygon(clip, px, py))), `tower ${n} at quarter ${quarter}`);
    }
  }
  assert.ok(tried > 0);
});

test("the crane's mast stands in the city picture, under the arm", async () => {
  (globalThis as { Path2D?: unknown }).Path2D = FakePath;
  const { fitCamera, layoutOf } = await import("./citycamera.ts");
  const { readPalette, renderCity } = await import("./citydraw.ts");
  const city = layoutCity(wire(), [worksite("app/d0/f0.go")]);
  const { footprint } = city.buildings.find((b) => b.sites.length > 0)!;
  const layout = layoutOf(city, 1200, 800, { ...fitCamera(city), k: 6, x: footprint.x, y: footprint.y });
  const strokes = new Set<string>();
  const { context } = fakeContext();
  const watched = new Proxy(context, { set: (target, name, value) => (name === "strokeStyle" && strokes.add(String(value)), Reflect.set(target, name, value)) });
  renderCity(watched, { city, layout, palette: readPalette({ getPropertyValue: () => "" }, false), ratio: 2, lit: [], hover: null, selected: null, cars: [], plans: planned(city) });
  assert.ok(strokes.has("#d68a00"));
});

test("a van parked behind its building is drawn before it, one in front after it", async () => {
  (globalThis as { Path2D?: unknown }).Path2D = FakePath;
  const { fitCamera, layoutOf } = await import("./citycamera.ts");
  const { readPalette, renderCity } = await import("./citydraw.ts");
  const { parkingOf } = await import("./citysitedraw.ts");
  const seen = new Set<boolean>();
  for (const [path] of files()) {
    if (seen.size === 2) break;
    const city = layoutCity(wire(), [worksite(`${path.slice(0, path.lastIndexOf("/"))}/new-${path.slice(path.lastIndexOf("/") + 1)}`, { change: "added" })]);
    const b = city.buildings.find((building) => building.sites.length > 0)!;
    for (const quarter of [0, 1, 2, 3]) {
      const layout = layoutOf(city, 1200, 800, { ...fitCamera(city, quarter), k: 6, x: b.footprint.x, y: b.footprint.y });
      const parked = parkingOf(layout, b);
      if (parked === null) continue;
      const front = parked.side.nx * layout.s + parked.side.ny * layout.c > 1e-6;
      if (seen.has(front)) continue;
      const events: string[] = [];
      const { context } = fakeContext();
      const watched = new Proxy(context, { set: (target, name, value) => ((name === "fillStyle" || name === "strokeStyle") && events.push(String(value)), Reflect.set(target, name, value)) });
      renderCity(watched, { city, layout, palette: readPalette({ getPropertyValue: () => "" }, false), ratio: 2, lit: [], hover: null, selected: null, cars: [], plans: planned(city) });
      const van = events.indexOf(lighten("#123456", 0.24));
      const frame = events.indexOf(lighten("#d9d3c6", 0.24));
      if (van < 0 || frame < 0) continue;
      assert.equal(van > frame, front, `${path} at quarter ${quarter}`);
      seen.add(front);
    }
  }
  assert.equal(seen.size, 2);
});

function inPolygon(poly: readonly [number, number][], x: number, y: number): boolean {
  let hit = false;
  for (let i = 0, j = poly.length - 1; i < poly.length; j = i++) {
    const [xi, yi] = poly[i];
    const [xj, yj] = poly[j];
    if (yi > y !== yj > y && x < ((xj - xi) * (y - yi)) / (yj - yi) + xi) hit = !hit;
  }
  return hit;
}

test("what is nearer hides what it covers, overlaps included, in few clips", () => {
  const city = layoutCity(wire());
  const layout = layoutOf(city, 1200, 800, fitCamera(city));
  const items = itemsOf(city);
  const frame = { picks: [], quarter: Math.round(layout.cam.r), visible: items.map((_, index) => ({ index, x0: -1e6, y0: -1e6, x1: 1e6, y1: 1e6 })) };
  type Ring = [number, number][];
  const clips: Ring[][] = [];
  let path: Ring[] = [];
  const context = {
    beginPath: () => void (path = []),
    rect: (x: number, y: number, w: number, h: number) => void path.push([[x, y], [x + w, y], [x + w, y + h], [x, y + h]]),
    moveTo: (x: number, y: number) => void path.push([[x, y]]),
    lineTo: (x: number, y: number) => void path.at(-1)!.push([x, y]),
    closePath() {},
    clip: () => void clips.push(path),
  };
  const inside = (ring: Ring, [px, py]: [number, number]) =>
    ring.reduce((odd, [x, y], i) => {
      const [nx, ny] = ring[(i + 1) % ring.length]!;
      return y > py !== ny > py && px < x + ((py - y) / (ny - y)) * (nx - x) ? !odd : odd;
    }, false);
  const back = items.flatMap((item) => (item.kind === "building" ? [item.building] : []))[0]!;
  hideNearer(context as unknown as CanvasRenderingContext2D, { city, layout, ratio: 1 } as unknown as Scene, frame, back, [0, 0, 1200, 800]);
  const faces = clips.flatMap((clip) => clip.slice(1));
  assert.ok(faces.length > 30);
  assert.ok(clips.length * 4 < faces.length / 3, `${clips.length} clips for ${faces.length / 3} boxes`);
  let hidden = 0;
  for (let x = 0.37; x < 1200; x += 11) {
    for (let y = 0.41; y < 800; y += 11) {
      const covered = faces.some((ring) => inside(ring, [x, y]));
      const shows = clips.every((clip) => clip.filter((ring) => inside(ring, [x, y])).length % 2 === 1);
      assert.equal(shows, !covered, `${x} ${y}`);
      if (covered) hidden++;
    }
  }
  assert.ok(hidden > 100);
});
