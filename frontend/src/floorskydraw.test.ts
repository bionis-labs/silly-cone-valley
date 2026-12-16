import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { createDrawer, type DrawInput } from "./floordraw.ts";
import { floorOf } from "./floormodel.ts";
import { fitCamera, layoutOf, planOf, sceneOf } from "./floorscene.ts";
import { skyOf } from "./floorsky.ts";
import { conditionsOf, DRIFT_MS, type Outside } from "./floorweather.ts";
import { showPack, type Theme } from "./pack.ts";
import { inputOf, team } from "./testing/floorkit.ts";
import { asContext, recordingCanvas, recordingFactory, type Call, type Recorded } from "./testing/recording.ts";

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const owner = { activeElement: null };
const plan = planOf(showPack);
const at = (hours: number, minutes = 0) => new Date(2026, 11, 13, hours, minutes).getTime();

function band(options: { theme?: Theme; sky?: DrawInput["sky"]; conditions?: DrawInput["conditions"] }): Recorded {
  const { make, made } = recordingFactory(owner);
  const drawer = createDrawer(make);
  const view = floorOf(inputOf({ roster }));
  const layout = layoutOf(plan, 1000, 760, fitCamera(plan, 0));
  drawer.draw(asContext(recordingCanvas(owner)), { pack: showPack, scene: sceneOf(showPack, view), layout, theme: options.theme ?? "night", dpr: 1, tick: 0, motion: false, wall: view.wall, sky: options.sky, conditions: options.conditions });
  const found = made.find((canvas) => canvas.width === Math.ceil(plan.w * 64) && canvas.height === 80);
  assert.ok(found);
  return found;
}

const outside = (kind: Outside["kind"]): Outside => ({ kind, tempC: 12, place: "Santiago" });
const fills = (canvas: Recorded, colour: string) => canvas.calls.filter((call) => call.name === "fillRect" && call.fill === colour);
const plain = (call: Call) => JSON.stringify([call.name, call.args, typeof call.fill === "string" ? call.fill : "g"]);
const same = (a: Recorded, b: Recorded) => a.calls.length === b.calls.length && a.calls.every((call, i) => plain(call) === plain(b.calls[i]));

test("with no sky given the band is the one the floor study draws", () => {
  assert.ok(same(band({}), band({ sky: undefined, conditions: undefined })));
});

test("a night sky draws stars and the moon, a noon sky draws neither", () => {
  const night = band({ sky: skyOf(at(1)) });
  const noon = band({ sky: skyOf(at(12, 30)), theme: "day" });
  assert.ok(night.calls.filter((call) => call.name === "fillRect" && call.args[2] === 2 && call.args[3] === 2).length >= 20, "stars");
  assert.ok(fills(night, "#eef3ff").length > 0, "moon");
  assert.equal(fills(noon, "#eef3ff").length, 0);
  assert.ok(fills(noon, "#ffe27a").length > 0, "sun");
});

test("the sky changes at the ten minute step and not between", () => {
  assert.ok(same(band({ sky: skyOf(at(12, 1)) }), band({ sky: skyOf(at(12, 9)) })));
  assert.ok(!same(band({ sky: skyOf(at(12, 9)) }), band({ sky: skyOf(at(12, 10)) })));
});

test("golden hour washes the wall ends in warm light", () => {
  const warm = band({ sky: skyOf(at(18)), theme: "day" });
  assert.ok(warm.calls.some((call) => typeof call.fill === "string" && call.fill.startsWith("rgba(255,176,80")));
});

test("each kind of weather draws its own thing and every one is deterministic", () => {
  const sky = skyOf(at(13));
  const drawn = (kind: Outside["kind"], ms = 0, motion = true) => band({ sky, theme: "day", conditions: conditionsOf(outside(kind), ms, motion) });
  const clear = band({ sky, theme: "day", conditions: conditionsOf(outside("clear"), 0, true) });
  assert.ok(same(drawn("rain"), drawn("rain")));
  assert.ok(drawn("rain").calls.filter((call) => call.name === "fillRect" && call.args[2] === 2 && call.args[3] === 4).length > 20, "rain streaks");
  assert.ok(drawn("snow").calls.filter((call) => call.name === "fillRect" && call.fill === "rgba(255,255,255,0.92)").length > 20, "snow");
  assert.ok(drawn("fog").calls.some((call) => call.name === "addColorStop" && call.args[1] === "rgba(232,238,246,0)"), "fog band");
  assert.ok(!same(drawn("cloudy"), clear), "clouds");
  assert.ok(!same(drawn("fog"), clear));
});

test("clouds drift one step per beat with Motion on and stay put with it off", () => {
  const sky = skyOf(at(13));
  const cloudy = (ms: number, motion: boolean) => band({ sky, theme: "day", conditions: conditionsOf(outside("cloudy"), ms, motion) });
  assert.ok(!same(cloudy(0, true), cloudy(DRIFT_MS, true)));
  assert.ok(same(cloudy(0, false), cloudy(DRIFT_MS * 5, false)));
  assert.ok(same(cloudy(0, true), cloudy(DRIFT_MS - 1, true)));
});

test("lightning is a brighter frame in a storm with Motion on, and never otherwise", () => {
  const sky = skyOf(at(13));
  const storm = (ms: number, motion: boolean) => band({ sky, theme: "day", conditions: conditionsOf(outside("storm"), ms, motion) });
  const bolt = (canvas: Recorded) => fills(canvas, "#fff7c0").length;
  assert.ok(bolt(storm(100, true)) > 0);
  assert.equal(bolt(storm(2000, true)), 0);
  assert.equal(bolt(storm(100, false)), 0);
});
