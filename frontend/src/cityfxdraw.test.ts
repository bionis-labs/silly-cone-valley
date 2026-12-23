import assert from "node:assert/strict";
import { test } from "node:test";

import { fitCamera, layoutOf } from "./citycamera.ts";
import { drawDust, drawShell, drawVeil, DUST_COLOURS, dustRoom, MOST_PARTICLES, shellCost, SPARK_COLOURS, VEILS } from "./cityfxdraw.ts";
import { layoutCity } from "./citymodel.ts";
import { SHIP_MS } from "./floorcelebrate.ts";
import { burstsAt } from "./views/cityfx.ts";

const city = layoutCity({ project: "p", name: "t", days: 90, scanned_at: "", roots: [{ id: "repo", kind: "folder", path: "repo", branch: "", truncated: false, files: [["a.go", 9000, 0]] }] });
const layout = layoutOf(city, 1200, 800, fitCamera(city));

function counting() {
  const seen = { faces: 0, fills: [] as string[], saves: 0 };
  let fill = "";
  const context = new Proxy({} as CanvasRenderingContext2D, {
    get: (_target, name) => {
      if (name === "closePath") return () => void seen.faces++;
      if (name === "fill") return () => void seen.fills.push(fill);
      return () => void (name === "save" ? seen.saves++ : name === "restore" ? seen.saves-- : 0);
    },
    set: (_target, name, value) => {
      if (name === "fillStyle") fill = String(value);
      return true;
    },
  });
  return { context, seen, cubes: () => seen.faces / 3 };
}

const brightness = (hex: string) => [1, 3, 5].reduce((sum, at) => sum + Number.parseInt(hex.slice(at, at + 2), 16), 0);

test("everything that plays at once stays within 600 particles, and dust gives way first", () => {
  const spots = Array.from({ length: 30 }, (_, i) => ({ x: i, y: i, z: 5 }));
  let most = 0;
  for (const id of ["a", "b", "c", "d", "e", "f"]) {
    for (let ms = 0; ms < SHIP_MS; ms += 10) {
      const bursts = burstsAt(spots, id, ms);
      let sparking = 0;
      for (const burst of bursts) {
        const { context, cubes, seen } = counting();
        drawShell(context, burst, 600, 500, 90, false, 1200, 800);
        assert.equal(cubes(), shellCost(burst), `${id} ${ms} ${burst.age}`);
        assert.equal(seen.saves, 0);
        sparking += cubes();
      }
      most = Math.max(most, sparking);
      assert.ok(sparking + dustRoom(sparking) * 30 <= MOST_PARTICLES);
    }
  }
  assert.ok(most > 300 && most <= MOST_PARTICLES, `${most}`);
  assert.ok(dustRoom(0) === 20 && dustRoom(most) < 8);
  for (const kind of ["topped", "demolished"] as const) {
    let dust = 0;
    for (let part = 0; part < 1; part += 0.05) {
      const { context, cubes, seen } = counting();
      drawDust(context, layout, city.buildings[0], kind, part, false);
      assert.equal(seen.saves, 0);
      dust = Math.max(dust, cubes());
    }
    assert.ok(dust > 10 && dust <= 30, `${kind} ${dust}`);
  }
});

function points(ms: number, x: number, y: number, night = false, width = 1200, height = 800) {
  const xs: number[] = [];
  const ys: number[] = [];
  const context = new Proxy({} as CanvasRenderingContext2D, { get: (_target, name) => (name === "moveTo" || name === "lineTo" ? (px: number, py: number) => void (xs.push(px), ys.push(py)) : () => {}), set: () => true });
  for (const burst of burstsAt([{ x: 0, y: 0, z: 0 }], "e", ms).slice(0, 1)) drawShell(context, burst, x, y, 100, night, width, height);
  return { left: Math.min(...xs), right: Math.max(...xs), top: Math.min(...ys), bottom: Math.max(...ys) };
}

test("a trail climbs from the roof and the shell opens clear above it, inside the canvas", () => {
  assert.ok(points(150, 600, 600).bottom > 595, "the trail starts at the roof");
  const open = points(750, 600, 600);
  assert.ok((open.top + open.bottom) / 2 < 600 - 2 * 65, `${open.top} ${open.bottom}`);
  assert.ok(open.bottom < 600 - 40, `${open.bottom}`);
  for (const [x, y] of [[5, 600], [1195, 600], [600, 130]]) {
    const edge = points(750, x, y);
    assert.ok(edge.left > -8 && edge.right < 1208 && edge.top > -8, `${x} ${y}: ${edge.left} ${edge.right} ${edge.top}`);
  }
});

test("by day the sparks and the dust are darker than by night", () => {
  assert.equal(SPARK_COLOURS.day.length, SPARK_COLOURS.night.length);
  SPARK_COLOURS.day.forEach((colour, i) => assert.ok(brightness(colour) < brightness(SPARK_COLOURS.night[i]), colour));
  DUST_COLOURS.day.forEach((colour, i) => assert.ok(brightness(colour) < brightness(DUST_COLOURS.night[i]), colour));
});

test("a shell rises before it bursts wider", () => {
  const wide = (ms: number) => points(ms, 600, 600).right - points(ms, 600, 600).left;
  assert.ok(points(20, 600, 600).top > points(350, 600, 600).top);
  assert.ok(wide(1100) > wide(350) + 40, `${wide(1100)} ${wide(350)}`);
});

test("the veil behind the fireworks comes in and lifts slowly, over the whole map", () => {
  for (const night of [false, true]) {
    for (const [ms, alpha] of [[0, 0], [200, 0.5], [400, 1], [2500, 1], [SHIP_MS - 350, 0.5], [SHIP_MS, 0]] as const) {
      const painted: unknown[] = [];
      const context = {
        save() {},
        restore() {},
        fillRect(...at: number[]) {
          painted.push([this.fillStyle, this.globalAlpha, ...at]);
        },
        fillStyle: "",
        globalAlpha: 1,
      };
      drawVeil(context as unknown as CanvasRenderingContext2D, 1200, 800, ms, night);
      assert.deepEqual(painted, [[VEILS[night ? "night" : "day"], alpha, 0, 0, 1200, 800]], `${ms}`);
    }
  }
});

test("a shell stays inside the canvas at the sides and at the bottom", () => {
  for (const [x, y, height] of [[0, 600, 800], [1200, 600, 800], [600, 800, 500], [600, 600, 300]] as const) {
    for (let ms = 700; ms < 1400; ms += 50) {
      const { left, right, bottom } = points(ms, x, y, false, 1200, height);
      assert.ok(left >= 0 && right <= 1200 && bottom <= height, `${x} ${y} ${height} at ${ms}: ${left} ${right} ${bottom}`);
    }
  }
});

test("a demolition's cloud rises to clear what stands nearer", () => {
  const building = city.buildings[0]!;
  const top = (clear?: number) => {
    let highest = Infinity;
    const context = new Proxy({} as CanvasRenderingContext2D, { get: (_target, name) => (name === "moveTo" || name === "lineTo" ? (_x: number, y: number) => void (highest = Math.min(highest, y)) : () => {}), set: () => true });
    drawDust(context, layout, building, "demolished", 0.6, false, clear);
    return highest;
  };
  assert.ok(top() - top(60) > 30 * layout.lift, `${top()} ${top(60)} ${layout.lift}`);
});
