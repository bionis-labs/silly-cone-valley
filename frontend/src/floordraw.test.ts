import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { createDrawer, wallLayers, wallStyleOf } from "./floordraw.ts";
import { NoContextError } from "./floorpaint.ts";
import { modelsOf } from "./floormodels.ts";
import { floorOf, type Desk, type FloorView, type StateKind } from "./floormodel.ts";
import { ATLAS_SCALE, facing, fitCamera, layoutOf, planOf, project, ringOf, sceneOf, segmentsOf, SQUASH, wallsOf, withCarried, withWalkers, FIGURE_HEIGHT, type Layout, type SceneObject } from "./floorscene.ts";
import { turnAbout, type Matrix } from "./floorhand.ts";
import { showPack, type Theme } from "./pack.ts";
import { inputOf, team, everySeat, spareSeats } from "./testing/floorkit.ts";
import { asContext, recordingCanvas, recordingFactory, type Call, type Recorded } from "./testing/recording.ts";
import { charVox } from "./voxel.js";
import { NOTE_COLOURS, boardOf, placeNotes, wallOf } from "./floorwall.ts";
import { task } from "./testing/floorkit.ts";

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const owner = { activeElement: null };
const plan = planOf(showPack);
const near = (a: number, b: number, what: string) => assert.ok(Math.abs(a - b) < 1e-9, `${what}: ${a} vs ${b}`);

const calm = () => floorOf(inputOf({ roster }));

function stateOf(kind: StateKind): Desk["state"] {
  switch (kind) {
    case "coned_off":
      return { kind, task: { id: "t", title: "Stopped" }, reason: "safety stop" };
    case "working":
      return { kind, doing: { kind: "unknown" } };
    case "in_review":
      return { kind, task: { id: "t", title: "Reviewed" }, reviewer: "Gilfoyle", more: 0 };
    case "away":
      return { kind, back: null };
    case "needs_you":
    case "idle":
      return { kind };
  }
}

function inStates(states: Record<string, StateKind>): FloorView {
  const view = calm();
  return { ...view, desks: view.desks.map((desk): Desk => ({ ...desk, state: stateOf(states[desk.personaId] ?? "idle") })) };
}

type Setup = { drawer: ReturnType<typeof createDrawer>; made: Recorded[]; main: Recorded; ctx: CanvasRenderingContext2D; layout: Layout };

function paint(view: FloorView, options: { theme?: Theme; w?: number; h?: number; dpr?: number; setup?: Setup; k?: number; turn?: number } = {}): Setup {
  const { make, made } = options.setup ? { make: null, made: options.setup.made } : recordingFactory(owner);
  const drawer = options.setup?.drawer ?? createDrawer(make!);
  const main = options.setup?.main ?? recordingCanvas(owner);
  const ctx = asContext(main);
  const layout = layoutOf(plan, options.w ?? 1000, options.h ?? 760, { ...fitCamera(plan, options.turn ?? 0), k: options.k ?? 1 });
  drawer.draw(ctx, { pack: showPack, scene: sceneOf(showPack, view), layout, theme: options.theme ?? "night", dpr: options.dpr ?? 1, wall: view.wall });
  return { drawer, made, main, ctx, layout };
}

const plain = (call: Call) => JSON.stringify([call.name, call.args.map((arg) => (typeof arg === "object" && arg !== null ? "object" : typeof arg === "number" ? Math.round(arg * 1e6) / 1e6 : arg)), call.fill === undefined || typeof call.fill === "string" ? call.fill : "gradient", call.stroke, call.alpha]);
const withFills = (canvas: Recorded, names: string[]) => canvas.calls.filter((call) => names.includes(call.name));

const aroundBoard = (calls: Recorded["calls"]): [Recorded["calls"], Recorded["calls"], Recorded["calls"]] => {
  const start = calls.findIndex((call) => call.name === "fillRect" && call.fill === "#f7f9ff");
  const end = calls.findIndex((call) => call.name === "bezierCurveTo") + 2;
  return [calls.slice(0, start), calls.slice(end), calls.slice(start, end)];
};

test("every persona is drawn at its seat exactly once, layer by layer, and the owner once at their own desk", () => {
  const { drawer, main, layout, ctx } = paint(calm());
  const drawn = (canvas: HTMLCanvasElement) => main.calls.filter((call) => call.name === "drawImage" && call.args[0] === canvas);
  for (const { id } of roster) {
    const seat = everySeat[id].at;
    const model = drawer.figure(id, showPack.looks[id], "sleep");
    const atlas = drawer.atlasOf(model);
    const calls = drawn(atlas.canvas);
    const layers = atlas.has.filter(Boolean).length;
    assert.equal(calls.length, layers, `${id} drawn once, one image per occupied layer`);
    const [x, y] = project(layout, seat[0] + 1, seat[1] - 0.5, 0);
    near(calls[0].transform[4], x, `${id} x`);
    near(calls[0].transform[5], y - layout.lift * atlas.has.findIndex(Boolean), `${id} y`);
  }
  const owned = drawer.atlasOf(drawer.figure(null, showPack.youLook, "still"));
  assert.equal(drawn(owned.canvas).length, owned.has.filter(Boolean).length);
  const [ox] = project(layout, showPack.you[0] + 1, showPack.you[1] - 0.5, 0);
  near(drawn(owned.canvas)[0].transform[4], ox, "owner x");
  assert.equal(ctx, asContext(main));
});

test("a figure hung from the hand is drawn layer for layer as the scene draws them standing, and a turn turns every layer about the pivot", () => {
  const view = calm();
  const { make } = recordingFactory(owner);
  const drawer = createDrawer(make);
  const main = recordingCanvas(owner);
  const layout = layoutOf(plan, 1000, 760, fitCamera(plan, 1));
  const look = showPack.looks.dinesh;
  const seat = everySeat.dinesh.at;
  const pos: [number, number] = [seat[0] + 1, seat[1] - 0.5];
  drawer.draw(asContext(main), { pack: showPack, scene: withCarried(sceneOf(showPack, view), [{ personaId: "dinesh", look, pos, hidden: false }]), layout, theme: "night", dpr: 2 });
  const atlas = drawer.atlasOf(drawer.figure("dinesh", look, "still"));
  const images = (canvas: Recorded) => canvas.calls.filter((call) => call.name === "drawImage" && call.args[0] === atlas.canvas);
  const [x, y] = project(layout, pos[0], pos[1]);
  const straight = recordingCanvas(owner);
  drawer.hang(asContext(straight), { personaId: "dinesh", look, layout, dpr: 2, feet: { x, y }, turn: 0, pivot: { x: 5, y: 5 } });
  const round = (values: readonly unknown[]) => values.map((value) => (typeof value === "number" ? Math.round(value * 1e6) / 1e6 : value));
  assert.equal(images(straight).length, atlas.has.filter(Boolean).length);
  assert.deepEqual(images(straight).map((call) => [round(call.args), round(call.transform)]), images(main).map((call) => [round(call.args), round(call.transform)]));
  const pivot = { x: x + 20, y: y - 60 };
  const turned = recordingCanvas(owner);
  drawer.hang(asContext(turned), { personaId: "dinesh", look, layout, dpr: 2, feet: { x, y }, turn: 0.4, pivot });
  images(turned).forEach((call, i) => {
    const base = images(straight)[i].transform.map((value) => value / 2) as unknown as Matrix;
    assert.deepEqual(round(call.transform), round(turnAbout(pivot, 0.4, base).map((value) => value * 2)));
  });
  assert.equal(turned.calls.at(-1)!.name, "setTransform", "the transform is put back after the figure");
});

test("a standing figure is drawn from the atlas of the nearest quarter, one image per layer, and a heading off a quarter turns each layer", () => {
  const { make } = recordingFactory(owner);
  const drawer = createDrawer(make);
  const look = showPack.looks.dinesh;
  const atlas = drawer.atlasOf(drawer.figure("dinesh", look, "still"));
  const layers = atlas.has.filter(Boolean).length;
  const images = (canvas: Recorded) => canvas.calls.filter((call) => call.name === "drawImage" && call.args[0] === atlas.canvas);
  const front = recordingCanvas(owner);
  drawer.stand(asContext(front), { personaId: "dinesh", look, dpr: 2, x: 100, y: 200, voxel: 4, heading: 0 });
  assert.equal(images(front).length, layers);
  const slanted = recordingCanvas(owner);
  drawer.stand(asContext(slanted), { personaId: "dinesh", look, dpr: 2, x: 100, y: 200, voxel: 4, heading: 0.3 });
  assert.equal(images(slanted).length, layers);
  assert.notDeepEqual(images(slanted)[0].transform, images(front)[0].transform);
});

test("the same look in two poses is two figures, and a persona is never drawn in two poses at once", () => {
  const { drawer, main } = paint(inStates({ dinesh: "working", jared: "needs_you" }));
  const drawn = (canvas: HTMLCanvasElement) => main.calls.filter((call) => call.name === "drawImage" && call.args[0] === canvas).length;
  const poses = ["work0", "work1", "wave0", "wave1", "still", "sleep", "freeze", "done0"] as const;
  const seen = poses.filter((pose) => drawn(drawer.atlasOf(drawer.figure("dinesh", showPack.looks.dinesh, pose)).canvas) > 0);
  assert.deepEqual(seen, ["work0"]);
  const jared = poses.filter((pose) => drawn(drawer.atlasOf(drawer.figure("jared", showPack.looks.jared, pose)).canvas) > 0);
  assert.deepEqual(jared, ["wave0"]);
});

test("the figure cache is keyed by the look as well as the person, so an override redraws the figure and removing it brings back the pack's figure", () => {
  const { drawer } = paint(inStates({ dinesh: "working" }));
  const pack = drawer.figure("dinesh", showPack.looks.dinesh, "work0");
  const override = { ...showPack.looks.dinesh, style: "bun", outfit: "blazer", hair: "#c0392b" };

  const dressed = drawer.figure("dinesh", override, "work0");
  const again = drawer.figure("dinesh", { ...override }, "work0");
  const back = drawer.figure("dinesh", showPack.looks.dinesh, "work0");

  assert.notEqual(dressed, pack, "a change of look is a new figure");
  assert.notEqual(JSON.stringify(dressed.vox), JSON.stringify(pack.vox), "and it is drawn differently");
  assert.equal(again, dressed, "the same override is the same cached figure");
  assert.equal(back, pack, "the pack's look is a cache hit again");
  assert.notEqual(drawer.atlasOf(dressed), drawer.atlasOf(pack));
});

test("nothing is ever drawn as text, on the stage or on any canvas it makes, in any state or theme", () => {
  const everything = inStates({ dinesh: "needs_you", gwart: "coned_off", carla: "working", gabe: "in_review", russ: "away" });
  for (const theme of ["night", "day"] as Theme[]) {
    for (const view of [calm(), everything]) {
      const { main, made } = paint(view, { theme });
      for (const canvas of [main, ...made]) {
        const names = new Set(canvas.calls.map((call) => call.name));
        for (const forbidden of ["fillText", "strokeText", "measureText"]) assert.equal(names.has(forbidden), false, forbidden);
        assert.equal("font" in canvas.props, false);
        assert.equal("textAlign" in canvas.props, false);
      }
    }
  }
  for (const file of ["floordraw.ts", "floorscene.ts", "floormodels.ts", "views/floorstage.ts"]) {
    assert.doesNotMatch(readFileSync(new URL(file, import.meta.url), "utf8"), /fillText|strokeText|measureText|\.font\b|textAlign/, file);
  }
});

test("a needs-you desk gets the speech bubble, the glow and the page's pink, a coned-off desk gets tape and a cone, an idle desk gets its z's", () => {
  const view = inStates({ dinesh: "needs_you", gwart: "coned_off", carla: "working" });
  const { drawer, main, made } = paint(view);
  const pink = ringOf(showPack, "needs_you", "night");
  const rects = main.calls.filter((call) => call.name === "fillRect" && call.fill === pink);
  assert.equal(rects.length, 2, "the two marks inside the bubble");
  assert.equal(main.calls.filter((call) => call.name === "stroke" && call.stroke === "#ffc857").length, 1);
  assert.equal(main.calls.filter((call) => call.name === "stroke" && call.stroke === "#1c2030").length, 1);
  const cone = drawer.atlasOf(drawer.models()!.cone);
  assert.equal(main.calls.filter((call) => call.name === "drawImage" && call.args[0] === cone.canvas).length, cone.has.filter(Boolean).length);
  assert.equal(main.calls.filter((call) => call.name === "stroke" && call.stroke === "#aab6d8").length, 12 * 3);
  const glowOf = (colour: string) => made.find((canvas) => canvas.calls.some((call) => call.name === "addColorStop" && call.args[1] === colour.replace(/^#(..)(..)(..)$/i, (_, r: string, g: string, b: string) => `rgba(${parseInt(r, 16)},${parseInt(g, 16)},${parseInt(b, 16)},1)`)));
  const needsGlow = glowOf(pink);
  const workingGlow = glowOf(ringOf(showPack, "working", "night"));
  assert.ok(needsGlow && workingGlow);
  assert.equal(main.calls.filter((call) => call.name === "drawImage" && call.args[0] === needsGlow).length, 2, "one on the floor, one over the desk");
  assert.equal(main.calls.filter((call) => call.name === "drawImage" && call.args[0] === workingGlow).length, 1);
  const none = paint(calm());
  assert.equal(none.main.calls.filter((call) => call.name === "stroke" && call.stroke === "#ffc857").length, 0);
  assert.equal(none.main.calls.filter((call) => call.name === "fillRect" && call.fill === pink).length, 0);
});

test("each state's monitor is lit in that state's colour, and an idle one is dark", () => {
  for (const theme of ["night", "day"] as Theme[]) {
    const models = modelsOf(showPack.art, theme);
    const colours = (kind: keyof typeof models.monitors) => new Set(models.monitors[kind].vox.flat(2).filter((c): c is string => c !== null));
    assert.ok(colours("working").has(showPack.art.tones.working[theme]));
    assert.ok(colours("needs").has(showPack.art.tones.needs[theme]));
    assert.ok(colours("frozen").has(showPack.art.tones.frozen[theme]));
    assert.equal(colours("idle").has(showPack.art.tones.idle[theme]), false);
    assert.ok(colours("idle").has("#16203a"));
  }
});

test("a theme change rebuilds the art: the old palette is not kept, and going back brings the first one back", () => {
  const view = calm();
  const night = paint(view, { theme: "night" });
  const nightDesk = JSON.stringify(night.drawer.models()!.desk.vox);
  const floorsBefore = night.made.filter((canvas) => canvas.width === Math.ceil(plan.w * 56)).length;
  assert.equal(floorsBefore, 1);
  const day = paint(view, { theme: "day", setup: night });
  const dayDesk = JSON.stringify(day.drawer.models()!.desk.vox);
  assert.notEqual(dayDesk, nightDesk);
  assert.ok(dayDesk.includes(showPack.art.palette.day.desk.length > 0 ? "#" : ""));
  const floors = night.made.filter((canvas) => canvas.width === Math.ceil(plan.w * 56));
  assert.equal(floors.length, 2);
  assert.equal(floors[1].calls.find((call) => call.name === "fillRect")?.fill, showPack.art.ground.day[0]);
  assert.equal(floors[0].calls.find((call) => call.name === "fillRect")?.fill, showPack.art.ground.night[0]);
  const again = paint(view, { theme: "night", setup: night });
  assert.equal(JSON.stringify(again.drawer.models()!.desk.vox), nightDesk);
  assert.equal(night.made.filter((canvas) => canvas.width === Math.ceil(plan.w * 56)).length, 3);
  const wallNight = night.main.calls.filter((call) => call.name === "fill" && call.fill === wallLayers(segmentsOf(wallsOf(showPack, plan).walls)[0], showPack.art, "night", night.layout)[0].fill);
  assert.ok(wallNight.length > 0);
});

test("the floor and the band are baked once and reused while nothing about the seats or the theme changes", () => {
  const first = paint(calm());
  const count = first.made.length;
  paint(inStates({ dinesh: "working" }), { setup: first });
  const after = first.made.length;
  assert.equal(after - count <= 3, true, "only the new figure's atlases and glows are added");
  assert.equal(first.made.filter((canvas) => canvas.width === Math.ceil(plan.w * 56)).length, 1);
  assert.equal(first.made.filter((canvas) => canvas.width === Math.ceil(plan.w * 8 * 8)).length, 1);
});

test("drawing is deterministic: two drawers given the same scene make the same calls on every canvas", () => {
  const view = inStates({ dinesh: "needs_you", gwart: "coned_off", carla: "working" });
  const a = paint(view);
  const b = paint(view);
  assert.equal(a.made.length, b.made.length);
  const log = (setup: Setup) => JSON.stringify([setup.main, ...setup.made].map((canvas) => [canvas.width, canvas.height, canvas.calls.map(plain)]));
  assert.equal(log(a), log(b));
});

test("at a device pixel ratio of 2 the whole stage is scaled, and the figures are drawn at the scaled spot", () => {
  const one = paint(calm(), { dpr: 1 });
  const two = paint(calm(), { dpr: 2 });
  assert.deepEqual(two.main.calls[0].args, [2, 0, 0, 2, 0, 0]);
  const figure = (setup: Setup) => {
    const model = setup.drawer.figure("dinesh", showPack.looks.dinesh, "sleep");
    return setup.main.calls.find((call) => call.name === "drawImage" && call.args[0] === setup.drawer.atlasOf(model).canvas)!.transform;
  };
  near(figure(two)[0], figure(one)[0] * 2, "scale");
  near(figure(two)[4], figure(one)[4] * 2, "x");
  near(figure(two)[5], figure(one)[5] * 2, "y");
});

test("zooming in moves and scales the figures the same way the projection does", () => {
  const fit = paint(calm());
  const zoomed = paint(calm(), { k: 2 });
  const spot = (setup: Setup) => {
    const model = setup.drawer.figure("dinesh", showPack.looks.dinesh, "sleep");
    return setup.main.calls.find((call) => call.name === "drawImage" && call.args[0] === setup.drawer.atlasOf(model).canvas)!.transform;
  };
  near(spot(zoomed)[0] / spot(fit)[0], 2, "scale ratio");
  const [x] = project(zoomed.layout, everySeat.dinesh.at[0] + 1, everySeat.dinesh.at[1] - 0.5, 0);
  near(spot(zoomed)[4], x, "x");
});

test("a stage that cannot make a 2D canvas fails loudly where the stage can catch it", () => {
  const drawer = createDrawer(() => ({ width: 0, height: 0, getContext: () => null }) as unknown as HTMLCanvasElement);
  assert.throws(() => drawer.draw(asContext(recordingCanvas(owner)), { pack: showPack, scene: sceneOf(showPack, calm()), layout: layoutOf(plan, 1000, 760, fitCamera(plan)), theme: "night", dpr: 1 }), NoContextError);
});

test("only an idle desk gets z's: an away, working, in-review, needs-you or coned-off desk gets none", () => {
  const zs = (states: Record<string, StateKind>) => paint(inStates(states)).main.calls.filter((call) => call.name === "stroke" && call.stroke === "#aab6d8").length;
  assert.equal(zs({}), 15 * 3);
  assert.equal(zs({ dinesh: "away", jared: "away" }), 13 * 3);
  assert.equal(zs({ dinesh: "working", jared: "in_review", gwart: "needs_you", carla: "coned_off" }), 11 * 3);
});

test("figures and furniture are drawn crisp once a voxel is two device pixels or more, and smoothed below that, as the floor study does", () => {
  const smoothing = (dpr: number, k: number) => {
    const { drawer, main } = paint(calm(), { dpr, k });
    const figure = drawer.atlasOf(drawer.figure("dinesh", showPack.looks.dinesh, "sleep")).canvas;
    const desk = drawer.atlasOf(drawer.models()!.desk).canvas;
    const of = (canvas: HTMLCanvasElement) => [...new Set(main.calls.filter((call) => call.name === "drawImage" && call.args[0] === canvas).map((call) => call.smooth))];
    return { figure: of(figure), desk: of(desk) };
  };
  assert.deepEqual(smoothing(1, 1), { figure: [true], desk: [true] });
  assert.deepEqual(smoothing(2, 1), { figure: [true], desk: [true] });
  assert.deepEqual(smoothing(2, 3), { figure: [false], desk: [false] });
  assert.deepEqual(smoothing(1, 3.6), { figure: [false], desk: [false] });
});

function paintAt(view: FloorView, r: number, theme: Theme = "night") {
  const { make, made } = recordingFactory(owner);
  const drawer = createDrawer(make);
  const main = recordingCanvas(owner);
  const layout = layoutOf(plan, 1000, 760, fitCamera(plan, r));
  drawer.draw(asContext(main), { pack: showPack, scene: sceneOf(showPack, view), layout, theme, dpr: 1 });
  return { drawer, main, made, layout };
}

const modelOfObject = (models: NonNullable<ReturnType<ReturnType<typeof createDrawer>["models"]>>, object: SceneObject) => (object.kind === "table" ? models.table(object.size[0], object.size[1], object.fit) : object.kind === "model" ? models[object.model] : null);

test("every prop is drawn once for each place it stands in, layer by layer, and no other model is drawn more often", () => {
  const view = calm();
  const { drawer, main } = paintAt(view, 0);
  const models = drawer.models()!;
  const expected = new Map<HTMLCanvasElement, number>();
  for (const object of sceneOf(showPack, view).objects) {
    const model = modelOfObject(models, object);
    if (model === null) continue;
    const atlas = drawer.atlasOf(model);
    expected.set(atlas.canvas, (expected.get(atlas.canvas) ?? 0) + atlas.has.filter(Boolean).length);
  }
  assert.ok(expected.size >= 20, "twenty kinds of model stand in the office");
  for (const [canvas, count] of expected) assert.equal(main.calls.filter((call) => call.name === "drawImage" && call.args[0] === canvas).length, count);
});

test("at every turn every prop stands where the projection puts it, drawn with the matrix of that turn", () => {
  for (const r of [0, 1, 2, 3, 0.37, 1.5]) {
    const view = calm();
    const { drawer, main, layout } = paintAt(view, r);
    const models = drawer.models()!;
    const k = layout.voxel / ATLAS_SCALE;
    const places = new Map<HTMLCanvasElement, string[]>();
    for (const object of sceneOf(showPack, view).objects) {
      const model = modelOfObject(models, object);
      if (model === null || object.kind === "wall") continue;
      const atlas = drawer.atlasOf(model);
      const first = atlas.has.findIndex(Boolean);
      const [x, y] = project(layout, object.x, object.y);
      places.set(atlas.canvas, [...(places.get(atlas.canvas) ?? []), [x, y - layout.lift * (first + object.zb)].map((value) => value.toFixed(4)).join(",")]);
    }
    for (const [canvas, wanted] of places) {
      const calls = main.calls.filter((call) => call.name === "drawImage" && call.args[0] === canvas);
      const firsts = new Set(calls.map((call) => `${call.transform[4].toFixed(4)},${call.transform[5].toFixed(4)}`));
      for (const spot of wanted) assert.ok(firsts.has(spot), `r ${r}: nothing drawn at ${spot}`);
      for (const call of calls) {
        near(call.transform[0], k * layout.c, `r ${r} a`);
        near(call.transform[1], k * layout.s * SQUASH, `r ${r} b`);
        near(call.transform[2], -k * layout.s, `r ${r} c`);
        near(call.transform[3], k * layout.c * SQUASH, `r ${r} d`);
      }
    }
  }
});

test("the lamps, the owner's lamp at night, the pendant lamps and the neon sign each cast their glow, in the colours of the theme", () => {
  const expected: Record<Theme, number[]> = { night: [4, 3, 1], day: [3, 3, 1] };
  for (const [theme, colours] of [["night", ["#ffb347", "#ffd98a", "#ff5a82"]], ["day", ["#ffe0a8", "#fff0c8", "#ff8aa4"]]] as [Theme, string[]][]) {
    const { main, made } = paintAt(calm(), 0, theme);
    const glowOf = (colour: string) => made.find((canvas) => canvas.calls.some((call) => call.name === "addColorStop" && call.args[1] === colour.replace(/^#(..)(..)(..)$/i, (_, r: string, g: string, b: string) => `rgba(${parseInt(r, 16)},${parseInt(g, 16)},${parseInt(b, 16)},1)`)));
    const counts = colours.map((colour) => main.calls.filter((call) => call.name === "drawImage" && call.args[0] === glowOf(colour)).length);
    assert.deepEqual(counts, expected[theme], theme);
  }
});

test("the back wall is drawn only while the window wall faces the viewer, and the walls that face away are left out", () => {
  for (const r of [0, 1, 3, 0.37, -0.4]) {
    const { main, made, layout } = paintAt(calm(), r);
    const band = made.find((canvas) => canvas.width === Math.ceil(plan.w * 64) && canvas.height === 80)!;
    assert.equal(facing(layout, "N"), true);
    assert.equal(main.calls.filter((call) => call.name === "drawImage" && call.args[0] === band).length, 1, `r ${r}`);
  }
  for (const r of [2, 1.5, 2.6]) {
    const { main, made, layout } = paintAt(calm(), r);
    const band = made.find((canvas) => canvas.width === Math.ceil(plan.w * 64) && canvas.height === 80)!;
    assert.equal(facing(layout, "N"), false);
    assert.equal(main.calls.filter((call) => call.name === "drawImage" && call.args[0] === band).length, 0, `r ${r}`);
  }
});

test("a turn is part of what is drawn: the floor is baked once and drawn again at a new angle with no new texture", () => {
  const { make, made } = recordingFactory(owner);
  const drawer = createDrawer(make);
  const first = recordingCanvas(owner);
  const second = recordingCanvas(owner);
  const input = { pack: showPack, scene: sceneOf(showPack, calm()), theme: "night" as Theme, dpr: 1 };
  drawer.draw(asContext(first), { ...input, layout: layoutOf(plan, 1000, 760, fitCamera(plan, 0)) });
  const baked = made.length;
  drawer.draw(asContext(second), { ...input, layout: layoutOf(plan, 1000, 760, fitCamera(plan, 1)) });
  assert.equal(made.length, baked, "no canvas is made for a new angle");
  const floor = made.find((canvas) => canvas.width === Math.ceil(plan.w * 56))!;
  const turned = second.calls.find((call) => call.name === "drawImage" && call.args[0] === floor)!;
  near(turned.transform[0], 0, "a");
  assert.ok(turned.transform[1] > 0 && turned.transform[2] < 0, "the floor is turned a quarter");
});

const noteFills = (canvas: Recorded) => canvas.calls.filter((call) => call.name === "fillRect" && Object.values(NOTE_COLOURS).includes(call.fill as string));
const tasksOf = (count: number, state: "active" | "ready" | "done") => Array.from({ length: count }, (_, i) => task(`${state}-${i}`, { state }));

test("the wall draws one note per task in the colour of its column, on the board's own transform, and nothing for an empty board", () => {
  assert.equal(noteFills(paint(calm()).main).length, 0);
  const view = { ...calm(), wall: wallOf([...tasksOf(3, "active"), ...tasksOf(2, "ready"), ...tasksOf(1, "done")]) };
  const { main, layout } = paint(view);
  const notes = noteFills(main);
  assert.deepEqual(notes.map((call) => call.fill), [NOTE_COLOURS.ready, NOTE_COLOURS.ready, NOTE_COLOURS.working, NOTE_COLOURS.working, NOTE_COLOURS.working, NOTE_COLOURS.done]);
  const [first] = notes;
  const [a, b, , d, e, f] = first.transform;
  const top = project(layout, 0, 0);
  const end = project(layout, planOf(showPack).w, 0);
  assert.ok(Math.abs(a - (end[0] - top[0]) / Math.ceil(planOf(showPack).w * 64)) < 1e-6, "the band's across scale");
  assert.ok(Math.abs(b) < 1e-6 && Math.abs(d - (layout.lift * 10) / 80) < 1e-6);
  assert.ok(Math.abs(e - top[0]) < 1e-6 && Math.abs(f - (top[1] - layout.lift * 10)) < 1e-6);
  const board = boardOf(showPack)!;
  const placed = placeNotes(board, view.wall.notes)[0];
  assert.deepEqual(first.args, [placed.x * 64, (10 - placed.top) * 8, placed.w * 64, placed.h * 8]);
});

test("a board of 250 tasks draws 60 notes and a mark for the rest, and the same wall draws the same calls twice", () => {
  const view = { ...calm(), wall: wallOf([...tasksOf(10, "active"), ...tasksOf(240, "done")]) };
  const first = paint(view);
  assert.equal(noteFills(first.main).length, 60);
  const dots = first.main.calls.filter((call) => call.name === "arc" && call.args[3] === 0 && call.args[4] === 6.3 && call.fill === "#4a3f94");
  assert.equal(dots.length, 3);
  const second = paint(view);
  assert.deepEqual(second.main.calls.map(plain), first.main.calls.map(plain));
  assert.equal(paint({ ...calm(), wall: wallOf(tasksOf(60, "active")) }).main.calls.filter((call) => call.name === "arc" && call.fill === "#4a3f94").length, 0, "no mark when nothing is left out");
});

test("a back wall turned away from the viewer draws no notes, and one turned a quarter does", () => {
  const view = { ...calm(), wall: wallOf(tasksOf(5, "active")) };
  assert.equal(noteFills(paint(view, { turn: 2 }).main).length, 0);
  assert.equal(noteFills(paint(view, { turn: 1 }).main).length, 5);
  assert.equal(noteFills(paint(view, { theme: "day" }).main).length, 5);
});

test("a hovered persona is outlined by eight tinted silhouettes under the figure, and nobody else is", () => {
  const view = calm();
  const { make } = recordingFactory(owner);
  const drawer = createDrawer(make);
  const layout = layoutOf(plan, 1000, 760, fitCamera(plan, 0));
  const draw = (outline: string | null) => {
    const main = recordingCanvas(owner);
    drawer.draw(asContext(main), { pack: showPack, scene: sceneOf(showPack, view), layout, theme: "night", dpr: 1, wall: view.wall, outline });
    return main;
  };
  const atlas = drawer.atlasOf(drawer.figure("dinesh", showPack.looks.dinesh, "sleep"));
  const layers = atlas.has.filter(Boolean).length;
  const imagesOf = (main: Recorded, canvas: HTMLCanvasElement) => main.calls.filter((call) => call.name === "drawImage" && call.args[0] === canvas);
  const plainRun = draw(null);
  const ringed = draw("dinesh");
  const total = (main: Recorded) => main.calls.filter((call) => call.name === "drawImage").length;
  assert.equal(imagesOf(plainRun, atlas.canvas).length, layers);
  assert.equal(imagesOf(ringed, atlas.canvas).length, layers, "the figure itself is still drawn once");
  assert.equal(total(ringed) - total(plainRun), 8 * layers, "eight shifted silhouettes per layer, no more");
  const jared = drawer.atlasOf(drawer.figure("jared", showPack.looks.jared, "sleep"));
  assert.equal(imagesOf(ringed, jared.canvas).length, imagesOf(plainRun, jared.canvas).length, "nobody else grows an outline");
});

test("someone standing away from their desk has the mark centred over their own head", () => {
  const view = inStates({ jared: "needs_you" });
  const { drawer, main, ctx, layout } = paint(view);
  const pos: [number, number] = [5.5, 8.6];
  const scene = withWalkers(sceneOf(showPack, view), new Map([["jared", { pos, facing: 2, pose: "still" as const, from: pos, progress: 1 }]]));
  const before = main.calls.length;
  drawer.draw(ctx, { pack: showPack, scene, layout, theme: "night", dpr: 1, wall: view.wall });
  const marks = main.calls.slice(before).filter((call) => call.name === "fillRect" && call.fill === ringOf(showPack, "needs_you", "night"));
  const [x, , width] = marks[0].args as number[];
  assert.ok(Math.abs(x + width / 2 - project(layout, ...pos, FIGURE_HEIGHT)[0]) < 0.5);
});
