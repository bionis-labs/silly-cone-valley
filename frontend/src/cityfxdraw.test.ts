import assert from "node:assert/strict";
import { test } from "node:test";

import { fitCamera, layoutOf } from "./citycamera.ts";
import { drawDust, drawShell, DUST_COLOURS, dustRoom, FIRE_MOST, MOST_PARTICLES, SPARK_COLOURS } from "./cityfxdraw.ts";
import { layoutCity } from "./citymodel.ts";
import { burstsAt, SHIP_MS } from "./floorcelebrate.ts";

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

test("everything that plays at once stays within 600 particles", () => {
  const spots = Array.from({ length: 30 }, (_, i) => ({ x: i, y: i, z: 5 }));
  let most = 0;
  for (let ms = 0; ms < SHIP_MS; ms += 5) {
    const { context, cubes } = counting();
    for (const burst of burstsAt(spots, "e", ms)) drawShell(context, burst, 600, 500, 60, false);
    most = Math.max(most, cubes());
  }
  assert.ok(most > 100 && most <= FIRE_MOST, `${most}`);
  for (const kind of ["topped", "demolished"] as const) {
    let dust = 0;
    for (let part = 0; part < 1; part += 0.05) {
      const { context, cubes, seen } = counting();
      drawDust(context, layout, city.buildings[0], kind, part, false);
      assert.equal(seen.saves, 0);
      dust = Math.max(dust, cubes());
    }
    assert.ok(dust > 10 && dust * dustRoom(false) <= MOST_PARTICLES, `${kind} ${dust} x ${dustRoom(false)}`);
    assert.ok(dust * dustRoom(true) + FIRE_MOST <= MOST_PARTICLES && dustRoom(true) > 0, `${kind} ${dust} x ${dustRoom(true)}`);
  }
});

test("by day the sparks and the dust are darker than by night", () => {
  assert.equal(SPARK_COLOURS.day.length, SPARK_COLOURS.night.length);
  SPARK_COLOURS.day.forEach((colour, i) => assert.ok(brightness(colour) < brightness(SPARK_COLOURS.night[i]), colour));
  DUST_COLOURS.day.forEach((colour, i) => assert.ok(brightness(colour) < brightness(DUST_COLOURS.night[i]), colour));
});

test("a shell rises before it bursts wider", () => {
  const spread = (ms: number) => {
    const xs: number[] = [];
    const ys: number[] = [];
    const context = new Proxy({} as CanvasRenderingContext2D, { get: (_target, name) => (name === "moveTo" || name === "lineTo" ? (x: number, y: number) => void (xs.push(x), ys.push(y)) : () => {}), set: () => true });
    for (const burst of burstsAt([{ x: 0, y: 0, z: 0 }], "e", ms).slice(0, 1)) drawShell(context, burst, 600, 500, 60, false);
    return { wide: Math.max(...xs) - Math.min(...xs), low: Math.max(...ys) };
  };
  assert.ok(spread(20).low > spread(300).low);
  assert.ok(spread(1000).wide > spread(300).wide + 40, `${spread(1000).wide} ${spread(300).wide}`);
});
