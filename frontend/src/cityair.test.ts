import assert from "node:assert/strict";
import { test } from "node:test";

import { airOf, signFace, signsOf, signText, skyColoursOf } from "./cityair.ts";
import { layoutCity, pathOf, type City, type CityWire } from "./citymodel.ts";
import { shapeOf } from "./cityshape.ts";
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
  assert.deepEqual(airOf(null, 3, true), { drops: [], flakes: [], fog: 0, shadows: [], snowy: false });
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
