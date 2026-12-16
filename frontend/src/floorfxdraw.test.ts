import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Show } from "./floorcelebrate.ts";
import { COLOURS, confettiOf, CONFETTI_MAX } from "./floorconfetti.ts";
import { createDrawer } from "./floordraw.ts";
import { paintNotice, SIREN_SIZE, sirenModel, type DrawEffects } from "./floorfxdraw.ts";
import { cheerers, cheerPose, planFx, quiet, withEffects, type Plan } from "./floorglance.ts";
import { floorOf, type FloorView } from "./floormodel.ts";
import { fitCamera, layoutOf, planOf, rectOf, sceneOf } from "./floorscene.ts";
import { showPack } from "./pack.ts";
import { inputOf, team } from "./testing/floorkit.ts";
import { asContext, recordingCanvas, recordingFactory, type Recorded } from "./testing/recording.ts";

const owner = { activeElement: null };
const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const view = floorOf(inputOf({ roster }));
const plan = planOf(showPack);
const layout = layoutOf(plan, 1000, 760, fitCamera(plan));
const none = new Set<string>();
const show = (extra: Partial<Show>): Show => ({ ship: null, pending: false, sirens: [], heads: null, ...extra });
const pieces = confettiOf("goal.shipped#1", [rectOf(showPack, "pitch-deck"), rectOf(showPack, "stealth-garage")]);

function draw(scene: ReturnType<typeof sceneOf>, input: { plan?: Plan; effects?: DrawEffects; motion?: boolean; tick?: number; theme?: "night" | "day"; v?: FloorView }) {
  const { make } = recordingFactory(owner);
  const drawer = createDrawer(make);
  const main = recordingCanvas(owner);
  drawer.draw(asContext(main), { pack: showPack, scene: withEffects(scene, input.plan ?? quiet), layout, theme: input.theme ?? "night", dpr: 1, tick: input.tick ?? 0, motion: input.motion ?? true, effects: input.effects });
  return { main, drawer };
}

const swatches = (main: Recorded) => main.calls.filter((call) => call.name === "fillRect" && COLOURS.includes(call.fill as (typeof COLOURS)[number]));
const shape = (main: Recorded) => main.calls.map((call) => [call.name, call.transform, call.alpha, call.fill]);

test("confetti is drawn only as the small rectangles of its six colours, at most 120, and only with Motion on", () => {
  const scene = sceneOf(showPack, view);
  const effects: DrawEffects = { confetti: { pieces, age: 1.5 }, notices: [], touched: new Set() };
  const on = swatches(draw(scene, { effects }).main);
  assert.ok(on.length > 0 && on.length <= CONFETTI_MAX, String(on.length));
  assert.equal(swatches(draw(scene, { effects, motion: false }).main).length, 0, "Motion off draws no effect at all");
  assert.equal(swatches(draw(scene, {}).main).length, 0, "no effects, no confetti");
  assert.equal(swatches(draw(scene, { effects: { confetti: null, notices: [], touched: new Set() } }).main).length, 0);
});

test("every swatch lands on the stage", () => {
  const scene = sceneOf(showPack, view);
  const { main } = draw(scene, { effects: { confetti: { pieces, age: 4 }, notices: [], touched: new Set() } });
  for (const call of swatches(main)) {
    const [x, y] = call.args as number[];
    assert.ok(x >= 0 && x <= layout.w && y >= 0 && y <= layout.h, "on the stage");
  }
});

test("a falling piece is lower later and a landed pile does not move, so the same age is the same picture", () => {
  const scene = sceneOf(showPack, view);
  const at = (age: number) => swatches(draw(scene, { effects: { confetti: { pieces, age }, notices: [], touched: new Set() } }).main).map((call) => call.args);
  assert.deepEqual(at(2), at(2));
  assert.deepEqual(at(3.9), at(3.9));
  assert.notDeepEqual(at(1.5), at(2.5));
  const landed = (age: number) => swatches(draw(scene, { effects: { confetti: { pieces, age }, notices: [], touched: new Set() } }).main).map((call) => call.args);
  assert.deepEqual(landed(3.7), landed(3.9), "everything has landed by then and the pile is still");
});

test("the confetti fades in the last second and is gone at the end", () => {
  const scene = sceneOf(showPack, view);
  const alphas = (age: number) => swatches(draw(scene, { effects: { confetti: { pieces, age }, notices: [], touched: new Set() } }).main).map((call) => call.alpha as number);
  assert.ok(alphas(2).every((alpha) => alpha === 1));
  assert.ok(alphas(4.5).every((alpha) => alpha < 1 && alpha > 0));
  assert.equal(alphas(5.01).length, 0);
});

test("cheering people are drawn in the done pose and the pose flips between its two frames as the age goes", () => {
  const scene = sceneOf(showPack, view);
  const planned = (age: number) => planFx(showPack, view, show({ ship: { id: "a", age } }), none);
  const drawnOf = (age: number, id: string, pose: "done0" | "done1" | "work0" | "work1" | "still") => {
    const { main, drawer } = draw(scene, { plan: planned(age), effects: { confetti: null, notices: [], touched: new Set() } });
    const canvas = drawer.atlasOf(drawer.figure(id, showPack.looks[id], pose)).canvas as unknown as Recorded;
    return main.calls.filter((call) => call.name === "drawImage" && call.args[0] === canvas).length;
  };
  const phase = (id: string) => (sceneOf(showPack, view).objects.find((object) => object.kind === "figure" && object.personaId === id) as { phase: number }).phase;
  for (const id of ["richard", "erlich"]) {
    assert.ok(cheerers(view, none).has(id));
    const first = cheerPose(0, phase(id));
    const second = cheerPose(500, phase(id));
    assert.notEqual(first, second);
    assert.ok(drawnOf(0, id, first) > 0, `${id} at age 0`);
    assert.equal(drawnOf(0, id, second), 0);
    assert.ok(drawnOf(500, id, second) > 0, `${id} at age 500`);
  }
});

test("a person in a booth keeps their own pose through a celebration", () => {
  const scene = sceneOf(showPack, view);
  const quietDraw = draw(scene, {});
  const cheerDraw = draw(scene, { plan: planFx(showPack, view, show({ ship: { id: "a", age: 0 } }), none) });
  const atlasCalls = (run: ReturnType<typeof draw>, pose: "work0" | "work1" | "still" | "done0" | "done1") => {
    const canvas = run.drawer.atlasOf(run.drawer.figure("gilfoyle", showPack.looks.gilfoyle, pose)).canvas as unknown as Recorded;
    return run.main.calls.filter((call) => call.name === "drawImage" && call.args[0] === canvas).length;
  };
  for (const pose of ["work0", "work1", "still", "done0", "done1"] as const) assert.equal(atlasCalls(cheerDraw, pose), atlasCalls(quietDraw, pose), pose);
});

test("a siren adds drawings to the floor, a glow and the lamp's layers, and draws the same at every tick: it never blinks", () => {
  const scene = sceneOf(showPack, view);
  const sirenPlan = planFx(showPack, view, show({ sirens: [{ id: "s", personaId: "dinesh", age: 0 }] }), none);
  assert.equal(sirenPlan.sirens.length, 1);
  const plain = draw(scene, { tick: 0 });
  const lit = draw(scene, { plan: sirenPlan, tick: 0 });
  assert.ok(lit.main.calls.length > plain.main.calls.length);
  assert.deepEqual(shape(draw(scene, { plan: sirenPlan, tick: 0 }).main), shape(draw(scene, { plan: sirenPlan, tick: 37 }).main), "the siren is a static light");
  assert.ok(draw(scene, { plan: sirenPlan, tick: 0, theme: "day" }).main.calls.length > plain.main.calls.length, "and in the day theme too");
});

test("the siren lamp is a four-voxel red and white model that fits its footprint and has both colours", () => {
  const model = sirenModel();
  assert.deepEqual([model.wd, model.dd, model.hd], SIREN_SIZE);
  const colours = new Set(model.vox.flat(2).filter((voxel) => voxel !== null));
  assert.ok([...colours].some((colour) => /^#e5282a$/i.test(colour as string)), "red");
  assert.ok([...colours].some((colour) => /^#f4f1ea$/i.test(colour as string)), "white");
  assert.ok(model.vox[0].flat().some((voxel) => voxel !== null), "it has a base");
});

test("a notice mark is a small pale square with an exclamation drawn in ink above a head, and nothing else", () => {
  const main = recordingCanvas(owner);
  paintNotice(asContext(main), layout, [12, 21.5]);
  assert.ok(main.calls.some((call) => call.name === "fillRect" && call.fill === "#fff3c4"));
  assert.equal(main.calls.filter((call) => call.name === "fillRect").length, 3);
  const scene = sceneOf(showPack, view);
  const { main: drawn } = draw(scene, { effects: { confetti: null, notices: [[12, 21.5], [15, 21.5]], touched: new Set() } });
  assert.equal(drawn.calls.filter((call) => call.name === "fillRect" && call.fill === "#fff3c4").length, 2);
  assert.equal(draw(scene, { effects: { confetti: null, notices: [[12, 21.5]], touched: new Set() }, motion: false }).main.calls.filter((call) => call.fill === "#fff3c4").length, 0);
});

test("the cheer is the existing done pose and not a new one, so the pins of the pack's looks stay as they are", () => {
  for (const pose of [cheerPose(0, 0), cheerPose(500, 0)]) assert.ok(["done0", "done1"].includes(pose), "the cheer is the existing done pose, not a new one");
});

test("a person the effects touch is drawn without sleep marks, three strokes each, and only while the effects are drawn", () => {
  const scene = sceneOf(showPack, view);
  const strokes = (main: Recorded) => main.calls.filter((call) => call.name === "stroke").length;
  const quiet = strokes(draw(scene, {}).main);
  assert.ok(quiet >= 3 * 15, "fifteen idle people each have three z strokes");
  const touched = new Set(["richard", "erlich"]);
  assert.equal(strokes(draw(scene, { effects: { confetti: null, notices: [], touched } }).main), quiet - 3 * touched.size);
  assert.equal(strokes(draw(scene, { effects: { confetti: null, notices: [], touched }, motion: false }).main), quiet, "Motion off draws nothing of the effects, the marks stay");
  assert.equal(strokes(draw(scene, { effects: { confetti: null, notices: [], touched: new Set() } }).main), quiet);
});
