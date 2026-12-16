import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { createShot, scaleOf, SHOT_DEPTH, SHOT_SLAB, SHOT_WALL, SHOT_WIDTH, SPOTS, type Station } from "./floorcloseup.ts";
import { NoContextError } from "./floorpaint.ts";
import { modelsOf } from "./floormodels.ts";
import type { StateKind } from "./floormodel.ts";
import { ringOf } from "./floorscene.ts";
import { lookOfPersona, showPack, type Theme } from "./pack.ts";
import { asContext, recordingCanvas, recordingFactory, type Call, type Recorded } from "./testing/recording.ts";
import { charVox } from "./voxel.js";

const owner = { activeElement: null };
const white = (value: unknown) => (value === "#fff" ? "#ffffff" : value);
const plain = (call: Call) => JSON.stringify([call.name, call.args.map((arg) => (typeof arg === "object" && arg !== null ? "object" : typeof arg === "number" ? Math.round(arg * 1e6) / 1e6 : arg)), call.fill === undefined || typeof call.fill === "string" ? white(call.fill) : "gradient", call.stroke === undefined || typeof call.stroke === "string" ? call.stroke : "gradient", call.alpha]);

const pageState: Partial<Record<StateKind, string>> = { needs_you: "needs", coned_off: "frozen", working: "working", idle: "idle", done: "done" };
const sizes: [number, number, number][] = [
  [304, 253, 1],
  [304, 253, 2],
  [384, 320, 1],
];

function station(state: StateKind, room: Station["room"] = "stealth-garage"): Station {
  return { personaId: "dinesh", look: lookOfPersona(showPack, { id: "dinesh" }), title: "", props: [], state, room, away: false };
}

function mine(shot: ReturnType<typeof createShot>, input: Station, options: { theme?: Theme; width?: number; height?: number; dpr?: number } = {}) {
  const main = recordingCanvas(owner);
  shot.draw(asContext(main), { pack: showPack, station: input, theme: options.theme ?? "night", width: options.width ?? 304, height: options.height ?? 253, dpr: options.dpr ?? 1 });
  return main;
}

const fresh = () => {
  const factory = recordingFactory(owner);
  return { factory, shot: createShot(factory.make) };
};

const layers = (made: Recorded[], width: number, height: number, dpr: number) => made.filter((canvas) => canvas.width === Math.ceil(width * dpr) && canvas.height === Math.ceil(height * dpr));

test("the size of the close-up follows the box it is given, as the floor study sizes its station", () => {
  const natural = (a: number) => [(SHOT_WIDTH + SHOT_DEPTH) * a + 4, (SHOT_WIDTH + SHOT_DEPTH) * a * 0.5 + (SHOT_WALL + SHOT_SLAB) * a * 1.1 + 4];
  for (const [width, height] of [[304, 253], [384, 320], [200, 400], [600, 200]]) {
    const [w, h] = natural(scaleOf(width, height));
    const a = scaleOf(width, height);
    assert.ok(w <= width && h <= height, `${width}x${height} holds the station`);
    assert.ok(Math.abs(a * (SHOT_WIDTH + SHOT_DEPTH) - width * 0.94) < 1e-9 || Math.abs(a * ((SHOT_WIDTH + SHOT_DEPTH) * 0.55 + (SHOT_WALL + SHOT_SLAB) * 1.1) - (height - 8)) < 1e-9, `${width}x${height} is filled in one direction`);
  }
  assert.ok(scaleOf(600, 500) > scaleOf(300, 250));
});

test("the figure sits in the chair and the desk stands in front of it, at the spots the floor study gives them", () => {
  const same = (spot: { x: number; y: number; z: number }, x: number, y: number, z: number, what: string) => assert.ok(Math.abs(spot.x - x) < 1e-9 && Math.abs(spot.y - y) < 1e-9 && spot.z === z, what);
  same(SPOTS.chair, (2 + 1) * 8 - 3, (2.2 - 0.55) * 8 - 3, 0, "chair");
  same(SPOTS.figure, (2 + 1) * 8 - 4, (2.2 - 0.5) * 8 - 3.5, 0, "figure");
  same(SPOTS.desk, (2 + 1) * 8 - 8, (2.2 + 0.5) * 8 - 4, 0, "desk");
  same(SPOTS.monitor, (2 + 1) * 8 - 4, (2.2 + 0.55) * 8 - 1, 6, "monitor");
  same(SPOTS.cone, (2 + 2.3) * 8 - 3, (2.2 + 0.7) * 8 - 3, 6, "cone");
});

test("each state shows its own props: tape and a cone for Coned off, the bubble for Needs you, the z's for Idle, and nothing extra for the rest", () => {
  const stats = (state: StateKind) => {
    const main = mine(fresh().shot, station(state));
    return {
      tape: main.calls.filter((call) => call.name === "stroke" && call.stroke === "#ffc857").length,
      ink: main.calls.filter((call) => call.name === "stroke" && call.stroke === "#1c2030").length,
      bubble: main.calls.filter((call) => call.name === "fillRect" && call.fill === ringOf(showPack, "needs_you", "night")).length,
      zs: main.calls.filter((call) => call.name === "stroke" && call.stroke === "#aab6d8").length,
    };
  };
  assert.deepEqual(stats("coned_off"), { tape: 2, ink: 2, bubble: 0, zs: 0 });
  assert.deepEqual(stats("needs_you"), { tape: 0, ink: 0, bubble: 2, zs: 0 });
  assert.deepEqual(stats("idle"), { tape: 0, ink: 0, bubble: 0, zs: 3 });
  for (const state of ["working", "in_review", "done", "away"] as StateKind[]) assert.deepEqual(stats(state), { tape: 0, ink: 0, bubble: 0, zs: 0 }, state);
});

test("a state shows the pose and the monitor its place on the map gives it, so the close-up and the map agree", () => {
  for (const state of Object.keys(showPack.art.states) as StateKind[]) {
    const { shot } = fresh();
    const main = mine(shot, station(state));
    const art = showPack.art.states[state];
    const look = lookOfPersona(showPack, { id: "dinesh" });
    const figure = charVox(look, art.pose, art.pose.endsWith("1") ? 1 : 0);
    const monitor = modelsOf(showPack.art, "night").monitors[art.tone];
    const sized = (model: { wd: number; dd: number; hd: number }) => {
      const a = scaleOf(304, 253);
      return [Math.ceil((model.wd + model.dd) * a + 2), Math.ceil((model.wd + model.dd) * a * 0.5 + model.hd * a * 1.1 + 3)];
    };
    const drawnSprites = main.calls.filter((call) => call.name === "drawImage").map((call) => call.args[0] as Recorded);
    const wantFigure = sized(figure);
    const wantMonitor = sized(monitor);
    assert.ok(drawnSprites.some((canvas) => canvas.width === wantFigure[0] && canvas.height === wantFigure[1]), `${state} figure`);
    assert.ok(drawnSprites.some((canvas) => canvas.width === wantMonitor[0] && canvas.height === wantMonitor[1]), `${state} monitor`);
    const fills = (canvas: Recorded) => new Set(canvas.calls.filter((call) => call.name === "fill").map((call) => call.fill));
    const tone = modelsOf(showPack.art, "night").monitors[art.tone];
    const toneColour = tone.vox.flat(2).find((colour): colour is string => colour !== null && colour.toLowerCase() === showPack.art.tones[art.tone].night.toLowerCase());
    if (art.tone !== "idle") assert.ok(toneColour !== undefined, `${state} monitor is lit`);
    assert.ok([...fills(drawnSprites.find((canvas) => canvas.width === wantMonitor[0] && canvas.height === wantMonitor[1])!)].length > 0);
  }
});

test("a close-up is baked once for a room, a theme and a size: the same desk again, or another persona or state in the same room, bakes nothing new but a figure", () => {
  const { factory, shot } = fresh();
  mine(shot, station("working"));
  const first = factory.made.length;
  mine(shot, station("working"));
  assert.equal(factory.made.length, first, "the same desk again makes no canvas");
  mine(shot, station("needs_you"));
  assert.ok(factory.made.length - first <= 3, "a new state bakes only its figure, its monitor and perhaps a glow");
  const layersBefore = layers(factory.made, 304, 253, 1).length;
  mine(shot, { personaId: "gwart", look: lookOfPersona(showPack, { id: "gwart" }), title: "", props: [], state: "needs_you", room: "stealth-garage", away: false });
  assert.equal(layers(factory.made, 304, 253, 1).length, layersBefore, "another persona in the same room keeps the walls and the floor");
  mine(shot, station("working", "pitch-deck"));
  assert.equal(layers(factory.made, 304, 253, 1).length, layersBefore + 2, "another room has its own floor");
  mine(shot, station("working", "pitch-deck"), { width: 320 });
  assert.equal(layers(factory.made, 320, 253, 1).length, 2, "another size bakes again");
  mine(shot, station("working", "pitch-deck"), { width: 320, theme: "day" });
  assert.equal(layers(factory.made, 320, 253, 1).length, 4, "another theme bakes again, with the colours of the other");
});

test("the theme of the close-up is the theme asked for: the day station has day colours and none of the night's", () => {
  const night = fresh();
  const day = fresh();
  mine(night.shot, station("working"), { theme: "night" });
  mine(day.shot, station("working"), { theme: "day" });
  const colours = (made: Recorded[]) => new Set(made.flatMap((canvas) => canvas.calls.filter((call) => call.name === "fill").map((call) => String(call.fill))));
  const nightColours = colours(night.factory.made);
  const dayColours = colours(day.factory.made);
  assert.ok(nightColours.has(showPack.art.palette.night.wall) && !nightColours.has(showPack.art.palette.day.wall));
  assert.ok(dayColours.has(showPack.art.palette.day.wall) && !dayColours.has(showPack.art.palette.night.wall));
});

test("a persona the pack does not know, and a desk with no room, still get a close-up with the plain look and the plain floor", () => {
  for (const room of [null, "stealth-garage"] as const) {
    const main = mine(fresh().shot, { personaId: "__proto__", look: lookOfPersona(showPack, { id: "__proto__" }), title: "", props: [], state: "working", room });
    assert.ok(main.calls.length > 10);
  }
  assert.equal(lookOfPersona(showPack, { id: "__proto__" }), showPack.fallbackLook);
});

test("with no 2D canvas the close-up says so by the error the map uses, and does not fail in any other way", () => {
  const shot = createShot(() => ({ width: 0, height: 0, getContext: () => null }) as unknown as HTMLCanvasElement);
  assert.throws(() => shot.draw(asContext(recordingCanvas(owner)), { pack: showPack, station: station("working"), theme: "night", width: 304, height: 253, dpr: 1 }), NoContextError);
});

test("the close-up of a desk with no title is only decoration: no text is drawn, and it needs nothing of the desk but who, which state, which room, the title and props and whether they are away", () => {
  const { factory, shot } = fresh();
  const main = mine(shot, station("idle"));
  for (const canvas of [main, ...factory.made]) {
    const names = new Set(canvas.calls.map((call) => call.name));
    for (const forbidden of ["fillText", "strokeText", "measureText"]) assert.equal(names.has(forbidden), false, forbidden);
    assert.equal("font" in canvas.props, false);
  }
  const source = readFileSync(new URL("floorcloseup.ts", import.meta.url), "utf8");
  assert.doesNotMatch(source, /fillText|strokeText|measureText|\.font\b|textAlign|innerHTML|document\.|window\./);
  const first = mine(fresh().shot, station("working"));
  const second = mine(fresh().shot, { ...station("working"), personaId: "dinesh" });
  assert.deepEqual(first.calls.map(plain), second.calls.map(plain));
  assert.deepEqual(Object.keys(station("working")).sort(), ["away", "look", "personaId", "props", "room", "state", "title"]);
});

test("a figure is cached by its pose: the same persona in two states is two figures, and a state seen again is the figure already baked", () => {
  const { factory, shot } = fresh();
  const spritesOf = () => factory.made.filter((canvas) => canvas.calls.some((call) => call.name === "fill" && call.fill === lookOfPersona(showPack, { id: "dinesh" }).skin));
  mine(shot, station("working"));
  const first = factory.made.length;
  mine(shot, station("needs_you"));
  const second = factory.made.length;
  assert.ok(second > first, "another pose bakes another figure");
  mine(shot, station("working"));
  assert.equal(factory.made.length, second, "the first pose is not baked again");
  assert.ok(spritesOf().length >= 2, "and the two poses are two sprites");
});

test("a sprite is kept for one scale and pixel ratio: a new ratio bakes every sprite again at its own size, the same ratio bakes nothing, and going back bakes again", () => {
  const { factory, shot } = fresh();
  const sprites = (from: number, to: number) => factory.made.slice(from, to).filter((canvas) => !(canvas.width === 64 && canvas.height === 64));
  mine(shot, station("working"));
  const atOne = factory.made.length;
  mine(shot, station("working"), { dpr: 2 });
  const atTwo = factory.made.length;
  assert.equal(sprites(atOne, atTwo).length, sprites(0, atOne).length, "every sprite and layer is baked again at the new ratio");
  const sizes = (list: Recorded[]) => list.map((canvas) => `${canvas.width}x${canvas.height}`);
  assert.equal(sizes(sprites(atOne, atTwo)).filter((size) => sizes(sprites(0, atOne)).includes(size)).length, 0, "and none of them at the size it had");
  mine(shot, station("working"), { dpr: 2 });
  assert.equal(factory.made.length, atTwo, "the same ratio again bakes nothing");
  mine(shot, station("working"));
  assert.equal(sprites(atTwo, factory.made.length).length, sprites(0, atOne).length, "the old ratio was let go, so everything is baked again");
});

test("while the person is away from the desk the desk is drawn empty: no figure, no bubble, no z's, and the monitor and the tape stay", () => {
  const drawn = (state: StateKind, away: boolean) => {
    const main = mine(fresh().shot, { ...station(state), away });
    return {
      images: main.calls.filter((call) => call.name === "drawImage").length,
      bubble: main.calls.filter((call) => call.name === "fillRect" && call.fill === ringOf(showPack, "needs_you", "night")).length,
      zs: main.calls.filter((call) => call.name === "stroke" && call.stroke === "#aab6d8").length,
      tape: main.calls.filter((call) => call.name === "stroke" && call.stroke === "#ffc857").length,
    };
  };
  for (const state of ["working", "needs_you", "idle", "coned_off"] as StateKind[]) {
    const here = drawn(state, false);
    const gone = drawn(state, true);
    assert.equal(gone.images, here.images - 1, `${state}: one picture less, the figure`);
    assert.equal(gone.tape, here.tape, `${state}: the desk's tape stays`);
  }
  assert.equal(drawn("needs_you", true).bubble, 0);
  assert.equal(drawn("idle", true).zs, 0);
});

test("the close-up puts the props on the desk top and a nameplate under the desk, and leaves both out for a desk with neither", () => {
  const plain = fresh();
  const bare = mine(plain.shot, station("working"));
  const dressed = fresh();
  const full = mine(dressed.shot, { ...station("working"), title: "Chief of Vibes", props: ["books", "plant", "lamp", "mug"] });

  const texts = (canvas: ReturnType<typeof mine>) => canvas.calls.filter((call) => call.name === "fillText").map((call) => String(call.args[0]));
  assert.deepEqual(texts(bare), []);
  assert.deepEqual(texts(full), ["Chief of Vibes"]);
  assert.ok(full.calls.filter((call) => call.name === "drawImage").length >= bare.calls.filter((call) => call.name === "drawImage").length + 4, "a sprite for each prop");
  assert.ok(dressed.factory.made.length > plain.factory.made.length, "each prop model is baked once");
  assert.ok(full.calls.some((call) => call.name === "clip"), "the plate text is clipped to the plate");
});

test("a title wider than the close-up is cut to fit inside it, and a prop id this page does not know draws nothing", () => {
  const { factory, shot } = fresh();
  const long = mine(shot, { ...station("idle"), title: "x".repeat(40), props: ["rocket"] }, { width: 304 });
  const drawn = long.calls.filter((call) => call.name === "fillText").map((call) => String(call.args[0]));

  assert.equal(drawn.length, 1);
  assert.ok(drawn[0].endsWith("…"));
  assert.ok(drawn[0].length * 6 + 2 * 8 * 0.55 <= 304 * 0.8 + 1e-9);
  const bare = fresh();
  const none = mine(bare.shot, { ...station("idle"), props: [] });
  assert.equal(factory.made.length, bare.factory.made.length, "an unknown prop bakes nothing");
  assert.equal(long.calls.filter((call) => call.name === "drawImage").length, none.calls.filter((call) => call.name === "drawImage").length, "no sprite for the stranger");
});
