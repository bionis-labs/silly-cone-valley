import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { maxProps, propIds } from "./deskmodel.ts";
import { createDrawer } from "./floordraw.ts";
import { floorOf, type FloorView } from "./floormodel.ts";
import { officeOf } from "./flooroffice.ts";
import { deskBox, figureBox, overlaps, plateOf, plateSpot, paintNameplate, PLATE_MAX_FONT, PLATE_MIN_FONT } from "./floornameplate.ts";
import { DESK_SLOTS, PROP_BASE, PROP_DEPTH, PROP_HEIGHT, PROP_WIDTH, fitText, propModels, slotsOf } from "./floorprops.ts";
import { depthOrder, fitCamera, footOf, layoutOf, planOf, sceneOf, sceneSignature, tagLabel, tagsOf, type SceneObject } from "./floorscene.ts";
import { showPack } from "./pack.ts";
import { inputOf, team } from "./testing/floorkit.ts";
import { asContext, recordingCanvas, recordingFactory } from "./testing/recording.ts";

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const owner = { activeElement: null };
const plan = planOf(showPack);
const everyProp = ["plant", "mug", "lamp", "figurine"];

const viewWith = (dress: Record<string, { title?: string; props?: string[] }>): FloorView => floorOf(inputOf({ roster: roster.map((persona) => ({ ...persona, ...dress[persona.id] })) }));
const dressed = (): FloorView => viewWith({ dinesh: { title: "Chief of Vibes", props: everyProp } });
const props = (objects: SceneObject[]) => objects.filter((object): object is Extract<SceneObject, { kind: "prop" }> => object.kind === "prop");
const deskOf = (view: FloorView, id: string) => view.desks.find((desk) => desk.personaId === id)!;

test("the closed list of props has seven ids, each with a model of its own, at most four on a desk", () => {
  assert.equal(propIds.length, 7);
  assert.equal(maxProps, 4);
  const models = propModels();
  assert.deepEqual(Object.keys(models).sort(), [...propIds].sort());
  assert.deepEqual(Object.keys(PROP_HEIGHT).sort(), [...propIds].sort());
  assert.equal(DESK_SLOTS.length, maxProps);
});

test("every prop model is a small voxel object, three by two, as high as its height says, with something in it", () => {
  const models = propModels();
  for (const id of propIds) {
    const model = models[id];
    assert.deepEqual([model.wd, model.dd, model.hd], [PROP_WIDTH, PROP_DEPTH, PROP_HEIGHT[id]], id);
    const filled = model.vox.flat(2).filter((voxel) => voxel !== null);
    assert.ok(filled.length >= 3, id);
    assert.ok(filled.every((voxel) => /^#[0-9a-f]{6}$/i.test(String(voxel))), id);
    assert.ok(model.vox[0].flat().some((voxel) => voxel !== null), `${id} stands on the desk`);
  }
  assert.equal(new Set(propModels().stickers.vox[0].flat()).size, 6, "a sheet of six stickers");
});

test("the slots are the desk's free corners: inside the desk, clear of the monitor and the desk's own mug and papers, and clear of each other", () => {
  const monitor = { x0: 4, x1: 12, y0: 3.4, y1: 5.4 };
  const mugAndPaper = [
    { x0: 11, x1: 14, y0: 5, y1: 7 },
    { x0: 12, x1: 14, y0: 2, y1: 4 },
  ];
  const boxes = DESK_SLOTS.map(([x, y]) => ({ x0: x, x1: x + PROP_WIDTH, y0: y, y1: y + PROP_DEPTH }));
  for (const box of boxes) {
    assert.ok(box.x0 >= 1 && box.x1 <= 15 && box.y0 >= 1 && box.y1 <= 8, "inside the desk top");
    for (const other of [monitor, ...mugAndPaper]) assert.ok(box.x1 <= other.x0 || other.x1 <= box.x0 || box.y1 <= other.y0 || other.y1 <= box.y0, `${JSON.stringify(box)} clear of ${JSON.stringify(other)}`);
  }
  boxes.forEach((a, i) =>
    boxes.slice(i + 1).forEach((b) => assert.ok(a.x1 <= b.x0 || b.x1 <= a.x0 || a.y1 <= b.y0 || b.y1 <= a.y0, "no two overlap")),
  );
});

test("slots follow the engine's order, drop strangers and repeats and stop at four, around the seat they are given", () => {
  const seat: [number, number] = [10, 20];
  const slots = slotsOf(["books", "rocket", "plant", "plant", "lamp", "mug", "frame"], seat);
  assert.deepEqual(slots.map((slot) => slot.id), ["plant", "mug", "lamp", "frame"]);
  slots.forEach((slot, index) => {
    const [sx, sy] = DESK_SLOTS[index];
    assert.equal(slot.x, 10 + (sx + 1.5) / 8);
    assert.equal(slot.y, 20 + (sy + 1) / 8);
  });
  assert.deepEqual(slotsOf(undefined, seat), []);
  assert.deepEqual(slotsOf([], seat), []);
});

test("a desk's props are scene objects sitting on the desk top: on its own seat, above the desk surface, in their own footprint", () => {
  const view = dressed();
  const scene = sceneOf(showPack, view);
  const found = props(scene.objects);
  assert.deepEqual(found.map((object) => object.id), everyProp);
  const [tx, ty] = deskOf(view, "dinesh").at!;
  const desk = footOf(tx + 1, ty + 0.5, 16, 8);
  for (const object of found) {
    assert.equal(object.zb, PROP_BASE);
    assert.equal(object.low, 6);
    assert.equal(object.high, 6 + PROP_HEIGHT[object.id]);
    assert.ok(object.foot.x0 >= desk.x0 && object.foot.x1 <= desk.x1 && object.foot.y0 >= desk.y0 && object.foot.y1 <= desk.y1, "within the desk");
    assert.deepEqual([object.kx, object.ky], [tx + 1, ty + 0.5], "sorted with its desk");
  }
  assert.equal(props(sceneOf(showPack, viewWith({})).objects).length, 0, "no props, no objects");
  assert.equal(props(sceneOf(showPack, viewWith({ gwart: { props: ["rocket"] } })).objects).length, 0, "an id this page does not know draws nothing");
});

test("a desk drawn empty for a war room keeps its props and its person's title, and a spare desk has none", () => {
  const view = dressed();
  const away: FloorView = { ...view, desks: view.desks.map((desk) => (desk.personaId === "dinesh" ? { ...desk, atWarRoom: true } : desk)) };
  const scene = sceneOf(showPack, away);
  assert.deepEqual(props(scene.objects).map((object) => object.id), everyProp);
  const seat = deskOf(view, "dinesh").seat!.at;
  assert.ok(props(scene.objects).every((object) => object.kx === seat[0] + 1 && object.ky === seat[1] + 0.5), "on their own desk");
  assert.deepEqual(scene.plates.map((plate) => [plate.personaId, plate.title]), [["dinesh", "Chief of Vibes"]]);
  assert.equal(props(sceneOf(showPack, viewWith({})).objects).length, 0, "nobody's props, nobody's plates");
  assert.equal(sceneOf(showPack, viewWith({})).plates.length, 0);
});

test("at every quarter turn the props are drawn after their desk, nothing is in a cycle, and a prop is never behind the desk it stands on", () => {
  const view = viewWith({ dinesh: { props: [...everyProp] }, gwart: { props: ["frame", "stickers", "books", "plant"] }, erlich: { props: ["lamp"] } });
  const scene = sceneOf(showPack, view);
  for (let turn = 0; turn < 4; turn++) {
    const layout = layoutOf(plan, 1000, 760, { ...fitCamera(plan, turn), k: 3 });
    const { order, cycles } = depthOrder(layout, scene.objects);
    assert.equal(cycles, 0, `turn ${turn}`);
    for (const prop of props(scene.objects)) {
      const desk = scene.objects.find((object) => object.kind === "model" && object.model === "desk" && object.kx === prop.kx && object.ky === prop.ky);
      assert.ok(desk, "its desk");
      assert.ok(order.indexOf(prop) > order.indexOf(desk), `turn ${turn} ${prop.id}`);
    }
  }
});

test("the scene signature changes with a title and with props, so the Map is drawn again when either is set", () => {
  const base = sceneSignature(viewWith({}));
  assert.notEqual(sceneSignature(viewWith({ dinesh: { title: "Chief of Vibes" } })), base);
  assert.notEqual(sceneSignature(viewWith({ dinesh: { props: ["mug"] } })), base);
  assert.notEqual(sceneSignature(viewWith({ dinesh: { props: ["mug"] } })), sceneSignature(viewWith({ dinesh: { props: ["lamp"] } })));
  assert.equal(sceneSignature(viewWith({ dinesh: { title: "" } })), base);
});

test("props change nothing the people walk through: the office, its blockers, stops and doorways are the same with and without them", () => {
  const plain = officeOf(showPack, viewWith({}));
  const withProps = officeOf(showPack, viewWith({ dinesh: { title: "Chief of Vibes", props: everyProp }, gwart: { props: ["lamp", "books"] }, erlich: { props: [...propIds].slice(0, 4) } }));
  assert.deepEqual(withProps, plain);
  assert.equal(withProps.props.filter((block) => block.name === "prop").length, 0);
  const source = readFileSync(new URL("flooroffice.ts", import.meta.url), "utf8");
  assert.match(source, /object\.kind === "prop"/);
});

test("the Map tag says the title right after the name, and a hostile title cannot break out of it", () => {
  const view = viewWith({ dinesh: { title: "Chief of Vibes" } });
  const label = tagLabel(deskOf(view, "dinesh"), "Stealth garage");
  assert.match(label, /^\u2068Dinesh\u2069, \u2068Chief of Vibes\u2069, /);
  const hostile = viewWith({ dinesh: { title: "x\u202e</button><img src=x>" } });
  const text = tagLabel(deskOf(hostile, "dinesh"), "Stealth garage");
  assert.ok(!text.includes("\u202e"), "the bidi override is never in the name");
  assert.match(text, /\u2068x<U\+202E><\/button><img src=x>\u2069/, "shown as a code point, kept as text, isolated");
  assert.doesNotMatch(tagLabel(deskOf(viewWith({}), "dinesh"), "Stealth garage"), /, , /, "no title, no empty slot");
});

const measure = (text: string): number => [...text].length * 6;

test("a title that fits is kept, one that does not is cut at a character with an ellipsis that fits, and nothing fits in no room", () => {
  assert.equal(fitText(measure, "Chief of Vibes", 100), "Chief of Vibes");
  const cut = fitText(measure, "Chief of Vibes and Pizza Delivery", 100);
  assert.ok(cut.endsWith("…"));
  assert.ok(measure(cut) <= 100);
  assert.ok(cut.length > 5, "as much as fits");
  assert.ok(measure(fitText(measure, "a".repeat(40), 61)) <= 61);
  assert.equal(fitText(measure, "Chief", 0), "");
  assert.equal(fitText(measure, "Chief", 5), "", "not even the ellipsis fits");
  assert.equal(fitText(measure, "a b c d e f g h", 45).includes(" …"), false, "no space before the ellipsis");
  assert.equal(fitText(measure, "😀".repeat(30), 60).startsWith("😀"), true, "a character is never split in two");
});

test("a cut never lands inside a character the eye sees as one: a letter with its marks, a flag, an emoji with its skin tone", () => {
  const wide = (text: string): number => [...text].length * 6;
  for (const unit of ["e\u0301", "\u{1F1E8}\u{1F1F1}", "\u{1F44B}\u{1F3FD}", "\u0915\u094d\u0937", "\u{1F469}\u200d\u{1F4BB}", "\u2764\ufe0f", "\u{1F3F3}\ufe0f\u200d\u{1F308}"]) {
    const cut = fitText(wide, `x${unit.repeat(30)}`, 100);
    assert.ok(cut.endsWith("…"), JSON.stringify(unit));
    const body = cut.slice(0, -1);
    assert.equal(body.slice(1), unit.repeat((body.length - 1) / unit.length), `only whole ${JSON.stringify(unit)}`);
  }
});

test("a plate is as wide as its text needs and never wider than the room it has, and no title is no plate", () => {
  assert.equal(plateOf(measure, "", 100, 100, 200, 56), null);
  assert.equal(plateOf(measure, "Chief", 100, 100, 0, 56), null);
  const small = plateOf(measure, "Chief", 100, 100, 200, 56)!;
  assert.equal(small.text, "Chief");
  assert.ok(small.width < 200);
  assert.equal(small.x + small.width / 2, 100, "centred");
  const long = plateOf(measure, "a".repeat(40), 100, 100, 120, 56)!;
  assert.ok(long.width <= 120, "never wider than the room");
  assert.ok(long.text.endsWith("…"));
  assert.ok(measure(long.text) + 2 * long.size * 0.55 <= 120 + 1e-9);
  assert.ok(small.size >= PLATE_MIN_FONT && small.size <= PLATE_MAX_FONT);
  assert.equal(plateOf(measure, "Chief", 0, 0, 200, 4)!.size, PLATE_MIN_FONT);
  assert.equal(plateOf(measure, "Chief", 0, 0, 200, 900)!.size, PLATE_MAX_FONT);
});

function ctxWithText() {
  const canvas = recordingCanvas(owner);
  canvas.props.measureText = (text: string) => ({ width: measure(text) });
  return { canvas, ctx: asContext(canvas) };
}

test("a nameplate is drawn with the canvas text API inside a clip the size of the plate, in ltr, and the title is only ever the text drawn", () => {
  const { canvas, ctx } = ctxWithText();
  const plate = paintNameplate(ctx, "Chief of Vibes", 200, 100, 150, 56, true)!;
  const names = canvas.calls.map((call) => call.name);
  assert.ok(names.includes("fillText"));
  assert.ok(names.includes("clip"), "the text is clipped");
  assert.ok(names.indexOf("clip") < names.indexOf("fillText"), "clipped before the text is drawn");
  assert.deepEqual(canvas.calls.find((call) => call.name === "fillText")!.args.slice(0, 1), ["Chief of Vibes"]);
  assert.equal(plate.text, "Chief of Vibes");
  assert.equal(canvas.props.direction, "ltr");
  const rect = canvas.calls.filter((call) => call.name === "rect").at(-1)!;
  assert.deepEqual(rect.args, [plate.x, plate.y, plate.width, plate.height]);
  assert.ok(plate.width <= 150);

  const tight = ctxWithText();
  const squeezed = paintNameplate(tight.ctx, "Chief of Vibes and Pizza Delivery", 200, 100, 90, 56, false)!;
  assert.ok(squeezed.width <= 90);
  assert.ok(squeezed.text.endsWith("…"));
  assert.equal(tight.canvas.calls.find((call) => call.name === "fillText")!.args[0], squeezed.text);

  const none = ctxWithText();
  assert.equal(paintNameplate(none.ctx, "Chief", 200, 100, 3, 56, false), null);
  assert.ok(!none.canvas.calls.some((call) => call.name === "fillText"), "nothing is drawn when not even the ellipsis fits");
  assert.equal(none.canvas.calls.at(-1)!.name, "restore", "the state is restored");
});

function paintMap(view: FloorView, k: number, turn = 0) {
  const { make, made } = recordingFactory(owner);
  const drawer = createDrawer(make);
  const { canvas, ctx } = ctxWithText();
  const layout = layoutOf(plan, 1000, 760, { ...fitCamera(plan, turn), k });
  drawer.draw(ctx, { pack: showPack, scene: sceneOf(showPack, view), layout, theme: "night", dpr: 1, tick: 0, motion: false, wall: view.wall });
  return { canvas, made, layout };
}

test("on the Map a title is a nameplate at the desk once the zoom is close, and not before", () => {
  const view = viewWith({ dinesh: { title: "Chief of Vibes" }, gwart: { title: "x".repeat(40) } });
  const far = paintMap(view, 1);
  assert.equal(far.canvas.calls.some((call) => call.name === "fillText"), false, "no text at the far zoom");
  const close = paintMap(view, 3);
  const texts = close.canvas.calls.filter((call) => call.name === "fillText").map((call) => String(call.args[0]));
  assert.ok(texts.includes("Chief of Vibes"));
  assert.equal(texts.length, 2, "one plate for each titled desk");
  assert.ok(texts.every((text) => measure(text) <= close.layout.scale * 2.2), "no plate text is wider than the room it has");
  const untitled = paintMap(viewWith({}), 3);
  assert.equal(untitled.canvas.calls.some((call) => call.name === "fillText"), false, "no title, no plate");
});

test("the nameplate stays at every quarter turn, and a desk drawn empty for a war room keeps it", () => {
  const view = viewWith({ dinesh: { title: "Chief of Vibes" } });
  for (let turn = 0; turn < 4; turn++) {
    const texts = paintMap(view, 3, turn).canvas.calls.filter((call) => call.name === "fillText");
    assert.equal(texts.length, 1, `turn ${turn}`);
  }
  const away: FloorView = { ...view, desks: view.desks.map((desk) => (desk.personaId === "dinesh" ? { ...desk, atWarRoom: true } : desk)) };
  assert.equal(paintMap(away, 3).canvas.calls.filter((call) => call.name === "fillText").length, 1);
});

const everyoneTitled = (): FloorView => floorOf(inputOf({ roster: roster.map((persona) => ({ ...persona, title: "Chief of Vibes" })) }));
const seatsOf = (scene: ReturnType<typeof sceneOf>) => scene.seats.map(({ at }) => at);

test("at every quarter turn and zoom a plate has a place for every desk of the pack, clear of the seated figure and of every other card tag", () => {
  const view = everyoneTitled();
  const scene = sceneOf(showPack, view);
  assert.equal(scene.plates.length, 15);
  for (const [width, height, k] of [[1000, 760, 3], [1000, 760, 5], [600, 500, 6]] as const) {
    for (let turn = 0; turn < 4; turn++) {
      const layout = layoutOf(plan, width, height, { ...fitCamera(plan, turn), k });
      const tags = tagsOf(showPack, view, layout).filter((tag) => tag.level === "card");
      assert.equal(tags.length, 15, "card tags at this zoom");
      for (const plate of scene.plates) {
        const spot = plateSpot(layout, plate.seat, seatsOf(scene));
        assert.ok(spot, `turn ${turn} ${plate.personaId} has a place`);
        assert.ok(spot.width <= layout.scale * 2.2 + 1e-9 && spot.width >= layout.scale * 1.2 - 1e-9);
        const tall = Math.max(8, Math.min(16, layout.scale * 0.2)) * 1.7;
        const box = { x0: spot.x - spot.width / 2, x1: spot.x + spot.width / 2, y0: spot.y - tall / 2, y1: spot.y + tall / 2 };
        assert.equal(overlaps(box, figureBox(layout, plate.seat)), false, `turn ${turn} ${plate.personaId}: not on the seated figure`);
        for (const tag of tags) {
          if (tag.personaId === plate.personaId) continue;
          const tagRect = { x0: tag.x - 108, x1: tag.x + 108, y0: tag.y - 64, y1: tag.y };
          assert.equal(overlaps(box, tagRect), false, `turn ${turn} ${plate.personaId}: not under ${tag.personaId}'s tag`);
        }
      }
    }
  }
});

test("the plate drawn on the canvas is the one placed, and at no turn is it on the seated figure", () => {
  const view = viewWith({ dinesh: { title: "Chief of Vibes" } });
  for (let turn = 0; turn < 4; turn++) {
    const { canvas, layout } = paintMap(view, 3, turn);
    const clipped = canvas.calls.flatMap((call, index) => (call.name === "clip" && canvas.calls[index - 1]?.name === "rect" ? [canvas.calls[index - 1].args as number[]] : []));
    assert.equal(clipped.length, 1, `turn ${turn}`);
    const [x, y, w, h] = clipped[0];
    const seat = deskOf(view, "dinesh").seat!.at;
    assert.equal(overlaps({ x0: x, y0: y, x1: x + w, y1: y + h }, figureBox(layout, seat)), false, `turn ${turn}`);
  }
});

test("the placement is a pure function of the layout, and at the first turn it is below the desk's front edge", () => {
  const view = viewWith({ dinesh: { title: "Chief" } });
  const scene = sceneOf(showPack, view);
  const layout = layoutOf(plan, 1000, 760, { ...fitCamera(plan, 0), k: 3 });
  const seat = deskOf(view, "dinesh").seat!.at;
  const first = plateSpot(layout, seat, seatsOf(scene));
  assert.deepEqual(plateSpot(layout, seat, seatsOf(scene)), first);
  const surface = deskBox(layout, seat, 6);
  assert.ok(first!.y > surface.y1, "below the desk's front edge at the first turn");
});

test("a hostile title is drawn as text and is not a path to the page", () => {
  const hostile = "<img src=x onerror=alert(1)>";
  const view = viewWith({ dinesh: { title: hostile } });
  const texts = paintMap(view, 3).canvas.calls.filter((call) => call.name === "fillText").map((call) => String(call.args[0]));
  assert.ok(texts.every((text) => hostile.startsWith(text.replace(/…$/, "")) || text === hostile));
  const source = ["floornameplate.ts", "floorprops.ts", "deskmodel.ts", "views/deskeditor.ts"].map((file) => readFileSync(new URL(file, import.meta.url), "utf8")).join("\n");
  assert.doesNotMatch(source, /innerHTML|outerHTML|insertAdjacentHTML|document\.write/);
});

test("props are painted on the Map: the same view draws more with four props than with none", () => {
  const plain = paintMap(viewWith({}), 3);
  const full = paintMap(viewWith({ dinesh: { props: everyProp }, gwart: { props: ["frame", "stickers", "books", "plant"] } }), 3);
  const count = (run: ReturnType<typeof paintMap>) => run.canvas.calls.filter((call) => call.name === "drawImage").length;
  assert.ok(count(full) > count(plain));
  assert.ok(full.made.length > plain.made.length, "an atlas is baked for each new model");
});

test("a right to left title is drawn isolated from the paragraph direction, and the ellipsis stays at the end of its own text", () => {
  const view = viewWith({ dinesh: { title: "\u0645\u062f\u064a\u0631 \u0627\u0644\u0645\u0646\u062a\u062c \u0648\u0627\u0644\u0645\u0628\u064a\u0639\u0627\u062a \u0641\u064a \u0627\u0644\u0634\u0631\u0643\u0629 \u0627\u0644\u0643\u0628\u064a\u0631\u0629" } });
  const { canvas } = paintMap(view, 3);
  const drawn = canvas.calls.filter((call) => call.name === "fillText").map((call) => String(call.args[0]));
  assert.equal(drawn.length, 1);
  assert.match(drawn[0], /^\u2068\u0645.*…\u2069$/u);
});

test("a title in another script that a stored row can hold is still drawn on the plate, measured and clipped, and never overflows it", () => {
  const view = viewWith({ dinesh: { title: "Ωmega lead of the very long and winding title" } });
  const { canvas, layout } = paintMap(view, 3);
  const drawn = canvas.calls.filter((call) => call.name === "fillText").map((call) => String(call.args[0]));
  assert.equal(drawn.length, 1);
  assert.ok(drawn[0].endsWith("…"));
  assert.ok(drawn[0].length * 6 <= layout.scale * 2.2);
  assert.ok(canvas.calls.some((call) => call.name === "clip"));
});
