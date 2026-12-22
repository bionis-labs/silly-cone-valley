import assert from "node:assert/strict";
import { test } from "node:test";

import { behind, boundsOf, itemsOf, orderOf } from "./citydepth.ts";
import { carsAt, lanesOf, MAX_CARS } from "./citylife.ts";
import { GROUND, layoutCity, type Building, type CityWire } from "./citymodel.ts";
import { codeHeight, kindOf, propsOf, shapeOf } from "./cityshape.ts";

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

const lone = (name: string, size: number, side: number): Building => {
  const lot = { x: 0, y: 0, w: side, d: side };
  return { id: 0, root: "repo", path: `docs/${name}`, name, folder: "docs", rect: lot, footprint: lot, size, churn: 0, district: 0 };
};

test("a document over 60 KB grows a clock tower", () => {
  assert.ok(shapeOf(lone("big.md", 61 * 1024, 10)).top - shapeOf(lone("less.md", 59 * 1024, 10)).top >= 8);
});

test("every kind stays inside its lot at any width and size, and only code and documents pass 40 blocks", () => {
  for (const name of ["a.go", "a.md", "a_test.go", "a.json", "a.png"]) {
    for (let side = 1; side <= 12; side++) {
      for (let kb = 0; kb <= 300; kb += kb < 30 ? 1 : 15) {
        for (let n = 0; n < 6; n++) {
          const b = lone(`${n}${name}`, kb * 1024, side);
          const shape = shapeOf(b);
          assert.ok(shape.parts.length >= 1);
          for (const part of shape.parts) assert.ok(part.x0 >= 0 && part.y0 >= 0 && part.x1 <= side && part.y1 <= side && part.z0 >= GROUND && part.z1 > part.z0, `${name} ${side} ${kb}`);
          if (["config", "test", "media"].includes(shape.kind)) assert.ok(shape.top - GROUND <= 40, `${name} ${side} ${kb} ${shape.top}`);
        }
      }
    }
  }
  for (let side = 1; side <= 12; side++) {
    const hall = shapeOf({ ...lone("README.md", 100, side), folder: "" });
    for (const part of hall.parts) assert.ok(part.x0 >= 0 && part.y0 >= 0 && part.x1 <= side && part.y1 <= side);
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
    const cars = carsAt(city, seconds);
    assert.ok(cars.length > 0 && cars.length <= MAX_CARS);
    assert.deepEqual(carsAt(city, seconds), cars);
    for (const car of cars) {
      for (const b of city.buildings) {
        const apart = car.x1 <= b.rect.x || car.x0 >= b.rect.x + b.rect.w || car.y1 <= b.rect.y || car.y0 >= b.rect.y + b.rect.d;
        assert.ok(apart, `${car.x0},${car.y0} in the plot of ${b.path}`);
      }
    }
  }
  assert.notDeepEqual(carsAt(city, 1), carsAt(city, 2));
});

class FakePath {
  moveTo() {}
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
        const scene = { city, layout, palette: readPalette(style, night), ratio: 2, lit: [{ building: 3, runId: "r", until: 1 }], hover: 5, selected: 7, cars: carsAt(city, 4) };
        const frame = renderCity(context, scene);
        renderOverlay(context, scene, frame);
        assert.ok(calls.fills > 10);
        assert.ok(frame.picks.length > 0 || k > 1);
        assert.equal(frame.quarter, quarter);
      }
    }
  }
});
