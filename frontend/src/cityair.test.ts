import assert from "node:assert/strict";
import { test } from "node:test";

import { airOf, signFace, signsOf, signText, skyColoursOf } from "./cityair.ts";
import { clearOfSigns, drawAir, signBox, type SignBox } from "./cityairdraw.ts";
import { fitCamera, layoutOf, project } from "./citycamera.ts";
import { layoutCity, pathOf, type City, type CityWire } from "./citymodel.ts";
import { plain } from "./pixeltext.ts";
import { shapeOf, type Part, type Shape } from "./cityshape.ts";
import type { WeatherKind } from "./floorweather.ts";

const cityOf = (files: CityWire["roots"][number]["files"]): City =>
  layoutCity({ project: "p", name: "town", days: 90, scanned_at: "2026-01-01T00:00:00Z", roots: [{ id: "repo", kind: "folder", path: "repo", branch: "", truncated: false, files }] });

const files = (count: number): CityWire["roots"][number]["files"] => Array.from({ length: count }, (_, i) => [`d${i % 3}/f${i}.go`, 900 + ((i * 977) % 30000), i % 7]);

const conditions = (kind: WeatherKind) => ({ kind, drift: 0, flash: false });

test("the ten tallest towers get a sign, the tallest first and ties by path", () => {
  const city = cityOf(files(60));
  const signs = signsOf(city).map((id) => city.buildings[id]);
  assert.equal(signs.length, 10);
  const wanted = [...city.buildings].sort((a, b) => shapeOf(b).top - shapeOf(a).top || (pathOf(a) < pathOf(b) ? -1 : 1)).slice(0, 10);
  assert.deepEqual(signs.map(pathOf), wanted.map(pathOf));
  const reversed = cityOf([...files(60)].reverse());
  assert.deepEqual(signsOf(reversed).map((id) => pathOf(reversed.buildings[id])), signs.map(pathOf));
});

test("a city of six files signs all of them", () => {
  assert.equal(signsOf(cityOf(files(6))).length, 6);
});

test("a sign's words are cut to the letters that fit", () => {
  assert.equal(signText("floorstage.ts", 6), "floor…");
  assert.equal(signText("go.mod", 6), "go.mod");
});

test("a sign's face is a visible wall of the building that nothing sticks out of", () => {
  const city = cityOf(files(60));
  for (let quarter = 0; quarter < 4; quarter++) {
    const angle = (quarter * Math.PI) / 2 + Math.PI / 4;
    const [s, c] = [Math.sin(angle), Math.cos(angle)];
    for (const id of signsOf(city)) {
      const shape = shapeOf(city.buildings[id]);
      const face = signFace(shape, s, c)!;
      assert.ok(face.nx * s + face.ny * c > 0 && face.z1 > face.z0 && face.width >= 2, JSON.stringify(face));
      const inFront = shape.parts.filter((part) => (face.nx === 1 ? part.x1 > face.x : face.nx === -1 ? part.x0 < face.x : face.ny === 1 ? part.y1 > face.y : part.y0 < face.y));
      const along = (part: (typeof inFront)[number]) => (face.nx === 0 ? part.x0 <= face.x && part.x1 >= face.x : part.y0 <= face.y && part.y1 >= face.y);
      assert.ok(!inFront.some((part) => along(part) && part.z0 < face.z1 && part.z1 > face.z0), JSON.stringify(face));
    }
  }
});

test("no weather is no air", () => {
  assert.deepEqual(airOf(null, 3, true), { drops: [], flakes: [], fog: 0, veil: 0, shadows: [], snowy: false });
});

test("each kind of weather puts its own things in the air", () => {
  const rain = airOf(conditions("rain"), 0, true);
  assert.ok(rain.drops.length > 0 && rain.flakes.length === 0 && !rain.snowy);
  assert.ok(airOf(conditions("storm"), 0, true).drops.length > rain.drops.length);
  const snow = airOf(conditions("snow"), 0, true);
  assert.ok(snow.snowy && snow.flakes.length > 0 && snow.drops.length === 0);
  for (const kind of ["clear", "partly_cloudy", "cloudy", "rain", "storm", "snow"] as const) assert.equal(airOf(conditions(kind), 0, true).fog, 0);
  assert.ok(airOf(conditions("fog"), 0, true).fog > 0);
  assert.ok(airOf(conditions("cloudy"), 0, true).shadows.length > airOf(conditions("partly_cloudy"), 0, true).shadows.length);
  assert.equal(airOf(conditions("clear"), 0, true).shadows.length, 0);
});

test("the air moves with motion and stands still without it", () => {
  for (const kind of ["rain", "snow", "cloudy"] as const) {
    assert.notDeepEqual(airOf(conditions(kind), 0, true), airOf(conditions(kind), 10, true));
    assert.deepEqual(airOf(conditions(kind), 0, false), airOf(conditions(kind), 10, false));
  }
});

test("an overcast sky is darker by night than by day", () => {
  const brightness = (hour: number) => {
    const { top } = skyColoursOf(new Date(2026, 0, 1, hour).getTime(), false, "rain", (colour) => colour);
    return [1, 3, 5].reduce((sum, at) => sum + Number.parseInt(top.slice(at, at + 2), 16), 0);
  };
  assert.ok(brightness(23) < brightness(12) * 0.75, `${brightness(23)} ${brightness(12)}`);
});

const flat = (x: number, y: number, z: number): [number, number] => [x * 10 + y * 10, -z * 10];
const zoomed = (k: number) => (x: number, y: number, z: number): [number, number] => [(x + y) * k, -z * k];

test("a sign on a wide short face gets smaller letters and not no sign", () => {
  const box = signBox(flat, 2, { nx: 0, ny: 1, x: 0, y: 0, width: 12, z0: 0, z1: 4 }, "ab.go")!;
  assert.ok(box !== null && box.letters.length >= 3 && box.tall <= 40, JSON.stringify(box));
  assert.ok(box.unit * 2 === Math.floor(box.unit * 2));
});

test("more zoom never shows fewer letters on a sign", () => {
  for (const name of ["style.css", "a_very_long_file_name.ts"]) {
    let most = 0;
    for (let k = 1; k <= 30; k += 0.25) {
      const count = signBox(zoomed(k), 2, { nx: 0, ny: 1, x: 0, y: 0, width: 3, z0: 0, z1: 45 }, name)?.letters.length ?? 0;
      assert.ok(count >= most, `${name} at ${k}: ${count} after ${most}`);
      most = count;
    }
    assert.ok(most >= 9, `${most}`);
  }
});

test("accents are dropped from a sign's letters", () => {
  for (const name of ["caf\u00e9.ts", "cafe\u0301.ts"]) assert.equal(signBox(zoomed(8), 2, { nx: 0, ny: 1, x: 0, y: 0, width: 4, z0: 0, z1: 40 }, name)!.letters.join(""), "cafe.ts");
});

test("on a stepped tower the board hangs on the outermost wall and rises past the step", () => {
  const part = (x0: number, y0: number, x1: number, y1: number, z0: number, z1: number): Part => ({ x0, y0, x1, y1, z0, z1, tone: "body", windows: false });
  const shape = { parts: [part(0, 0, 10, 10, 0, 6), part(2, 2, 8, 8, 6, 40), part(4, 4, 5, 5, 40, 50)], props: [], seed: 0, top: 50 } as unknown as Shape;
  const face = signFace(shape, Math.SQRT1_2, Math.SQRT1_2)!;
  assert.deepEqual([face.z0, face.z1, face.width], [0, 40, 10]);
  assert.equal(face.nx === 0 ? face.y : face.x, 10);
});

test("the ten tallest towers of a big city all have a sign at full view", () => {
  const city = cityOf(Array.from({ length: 1200 }, (_, i) => [`d${i % 40}/e${i % 7}/file${i}.go`, i % 97 === 0 ? 14000 + i * 20 : 500 + ((i * 977) % 9000), 0]));
  for (let r = 0; r < 4; r++) {
    const layout = layoutOf(city, 1088, 807, fitCamera(city, r));
    const boxes = signsOf(city).map((id) => {
      const face = signFace(shapeOf(city.buildings[id]), layout.s, layout.c)!;
      return signBox((x, y, z) => project(layout, x, y, z), 2, face, city.buildings[id].name);
    });
    assert.equal(boxes.filter((box) => box !== null).length, 10, `turn ${r}`);
  }
});

test("a folder's label moves below every sign it would cover", () => {
  const sign = (top: number, left = 90): SignBox => ({ left, top, wide: 20, tall: 30, unit: 1, letters: [] });
  assert.equal(clearOfSigns(100, 100, 30, 10, [sign(80)]), 120);
  assert.equal(clearOfSigns(100, 100, 30, 10, [sign(80), sign(125)]), 165);
  assert.equal(clearOfSigns(100, 100, 30, 10, [sign(80, 400)]), 100);
  assert.equal(clearOfSigns(100, 100, 30, 10, []), 100);
});

test("rain and snow veil the city and a storm veils it most", () => {
  assert.ok(airOf(conditions("rain"), 0, true).veil > 0);
  assert.ok(airOf(conditions("storm"), 0, true).veil > airOf(conditions("rain"), 0, true).veil);
  assert.ok(airOf(conditions("snow"), 0, true).veil > 0);
  for (const kind of ["clear", "partly_cloudy", "cloudy", "fog"] as const) assert.equal(airOf(conditions(kind), 0, true).veil, 0);
});

test("accents are dropped from a name and Korean stays whole", () => {
  assert.equal(plain("Señal de é"), "Senal de e");
  assert.equal(plain("설정 화면"), "설정 화면");
});

test("fog is painted once and copied until the size, theme or thickness changes", () => {
  let painted = 0;
  const context = () => new Proxy({}, { get: (_, name) => (name === "createRadialGradient" ? () => (painted++, { addColorStop() {} }) : () => {}), set: () => true }) as unknown as CanvasRenderingContext2D;
  (globalThis as { document?: unknown }).document = { createElement: () => ({ width: 0, height: 0, getContext: context }) };
  const city = cityOf(files(6));
  const frame = (w: number, night: boolean, fog = 1) => drawAir(context(), city, layoutOf(city, w, 600, fitCamera(city)), night, { ...airOf(conditions("fog"), 0, true), fog });
  frame(800, false);
  frame(800, false);
  assert.equal(painted, 1);
  frame(900, false);
  frame(900, true);
  assert.equal(painted, 3);
  frame(900, true, 0.5);
  assert.equal(painted, 4);
  delete (globalThis as { document?: unknown }).document;
});
