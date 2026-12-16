import assert from "node:assert/strict";
import { test } from "node:test";

import { behind, boundsOf, itemsOf, orderOf } from "./citydepth.ts";
import { carsAt, lanesOf, MAX_CARS } from "./citylife.ts";
import { GROUND, layoutCity, MAX_VOXELS, type CityWire } from "./citymodel.ts";
import { kindOf, propsOf, shapeOf } from "./cityshape.ts";

const files = (): [string, number, number][] => {
  const out: [string, number, number][] = [];
  for (let i = 0; i < 160; i++) out.push([`app/d${i % 7}/f${i}.${["go", "md", "json", "html", "ts"][i % 5]}`, 800 + ((i * 977) % 20000), (i * 37) % 400]);
  out.push(["app/d0/a_test.go", 500, 3], ["README.md", 100, 0]);
  return out;
};

const wire = (list = files()): CityWire => ({ project: "p", name: "Town", days: 90, scanned_at: "", roots: [{ id: "repo", kind: "repository", path: "/w", branch: "main", files: list, truncated: false }] });

test("kinds follow the extension and tests win over it", () => {
  assert.equal(kindOf("main.go"), "tower");
  assert.equal(kindOf("a_test.go"), "warehouse");
  assert.equal(kindOf("x.spec.ts"), "warehouse");
  assert.equal(kindOf("README.md"), "house");
  assert.equal(kindOf("package.json"), "silo");
  assert.equal(kindOf("index.HTML"), "shop");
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
    assert.ok(shape.top <= GROUND + MAX_VOXELS + 6);
  }
  const again = layoutCity(wire());
  assert.deepEqual(city.buildings.map((b) => shapeOf(b).parts), again.buildings.map((b) => shapeOf(b).parts));
});

test("more churn makes a taller building with the same footprint", () => {
  const calm = layoutCity(wire([["a/x.go", 9000, 0], ["a/y.go", 9000, 0]]));
  const busy = layoutCity(wire([["a/x.go", 9000, 4000], ["a/y.go", 9000, 0]]));
  assert.ok(shapeOf(busy.buildings[0]).top > shapeOf(calm.buildings[0]).top);
  assert.deepEqual(calm.buildings[0].footprint, busy.buildings[0].footprint);
});

test("props stand in the plot outside the building, at most five, and never move", () => {
  const city = layoutCity(wire());
  let some = 0;
  for (const b of city.buildings) {
    const props = propsOf(b);
    assert.ok(props.length <= 5);
    assert.deepEqual(propsOf(b), props);
    const seen = new Set<string>();
    for (const prop of props) {
      some += 1;
      assert.ok(prop.x >= b.rect.x && prop.x < b.rect.x + b.rect.w && prop.y >= b.rect.y && prop.y < b.rect.y + b.rect.d);
      const inFoot = prop.x >= b.footprint.x && prop.x < b.footprint.x + b.footprint.w && prop.y >= b.footprint.y && prop.y < b.footprint.y + b.footprint.d;
      assert.equal(inFoot, false);
      assert.equal(seen.has(`${prop.x},${prop.y}`), false);
      seen.add(`${prop.x},${prop.y}`);
    }
  }
  assert.ok(some > 20);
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
