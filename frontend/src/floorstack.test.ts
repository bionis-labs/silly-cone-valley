import assert from "node:assert/strict";
import { test } from "node:test";

import type { Usage } from "./api.ts";
import { createDrawer } from "./floordraw.ts";
import { floorOf } from "./floormodel.ts";
import { fitCamera, layoutOf, planOf, project, rectOf, sceneOf, thingsOf } from "./floorscene.ts";
import { BOXES, boxesOf, CARDBOARD, INK, limitReached, paintStackMark, QUESTION, WARNING, STACK_HEIGHT, stackColours, stackModel } from "./floorstack.ts";
import { stackOf, type Reading, type UsageStack } from "./floorusage.ts";
import { showPack } from "./pack.ts";
import { contrast } from "./testing/colours.ts";
import { inputOf, team } from "./testing/floorkit.ts";
import { asContext, recordingCanvas, recordingFactory, type Recorded } from "./testing/recording.ts";
import type { VoxelModel } from "./voxel.js";

const owner = { activeElement: null };
const now = Date.parse("2026-12-03T12:00:00Z");
const colours = stackColours(showPack);

const window = (utilization: number, status = "allowed", over: Partial<Usage["windows"][number]> = {}): Usage["windows"][number] => ({ kind: "seven_day", status, utilization, resets_at: "2026-12-03T15:00:00Z", seen_at: "2026-12-03T11:59:00Z", ...over });
const usageOf = (windows: Usage["windows"]): UsageStack => stackOf({ windows } as Usage, now);
const reading = (fraction: number | null, status = "allowed"): Reading => usageOf(fraction === null ? [] : [window(fraction, status)]).shown;

const columnOf = (model: VoxelModel) => model.vox.map((layer) => layer.flat().filter(Boolean) as string[]);
const filled = (model: VoxelModel) => columnOf(model).filter((layer, z) => z > 0 && layer.length > 0).length;

function marks(given: Reading): Recorded {
  const canvas = recordingCanvas(owner);
  paintStackMark(asContext(canvas), 200, 150, 40, given, colours);
  return canvas;
}

test("one box stands for each tenth used: none at zero, one for any use, nine short of full and ten only when full", () => {
  assert.deepEqual([0, 0.01, 0.5, 0.8, 0.87, 0.99, 1].map((fraction) => boxesOf(reading(fraction))), [0, 1, 5, 8, 9, 9, BOXES]);
});

test("unknown stacks no box, whether nothing was reported or the window has reset", () => {
  assert.equal(boxesOf(reading(null)), 0);
  assert.equal(boxesOf(usageOf([window(0.9, "allowed", { resets_at: "2026-12-03T11:00:00Z" })]).shown), 0);
});

test("the stack stands as high as its boxes, on a pallet that stays when nothing is used", () => {
  assert.equal(filled(stackModel(reading(0), colours)), 0);
  assert.equal(columnOf(stackModel(reading(0), colours))[0].length > 0, true);
  assert.equal(filled(stackModel(reading(0.5), colours)), 10);
  assert.equal(filled(stackModel(reading(0.8), colours)), 16);
});

test("each box is its level colour under a cardboard top, so the boxes read as separate pieces", () => {
  const layers = columnOf(stackModel(reading(0.3), colours));
  for (const z of [1, 3, 5]) assert.deepEqual([...new Set(layers[z])], [colours.low]);
  for (const z of [2, 4]) assert.deepEqual([...new Set(layers[z])], [CARDBOARD]);
  assert.deepEqual([...new Set(layers[6])].sort(), [colours.low, CARDBOARD].sort(), "the top lid carries a stamp");
});

test("a reached limit props the top box open above the stack, and nothing else does", () => {
  assert.equal(limitReached(reading(1)), true);
  assert.equal(limitReached(reading(0.9, "rejected")), true);
  assert.equal(limitReached(reading(0.99)), false);
  assert.equal(limitReached(reading(null)), false);
  assert.equal(filled(stackModel(reading(0.99), colours)), 18);
  assert.equal(filled(stackModel(reading(1), colours)), STACK_HEIGHT - 1);
});

test("a warning triangle marks the stack from 80 per cent and a question mark marks unknown; below that there is no mark", () => {
  assert.deepEqual(marks(reading(0.3)).calls, []);
  assert.deepEqual(marks(reading(0.79)).calls, []);
  const triangle = (given: Reading) => marks(given).calls.filter((call) => call.name === "fillRect" && call.fill === colours[limitReached(given) ? "full" : given.kind === "known" ? given.level : "low"]);
  assert.ok(triangle(reading(0.8)).length > 0, "a triangle in the level's colour");
  assert.ok(triangle(reading(0.5, "rejected")).length > 0, "a limit reached early still warns");
  const unknown = marks(reading(null)).calls;
  assert.ok(unknown.some((call) => call.name === "fillRect" && call.fill === CARDBOARD), "a cardboard badge");
  assert.ok(unknown.some((call) => call.name === "fillRect" && call.fill === INK), "an ink question mark");
});

test("the marks are pixel art: only whole-pixel squares and rectangles, no curves, no outlines and no smoothing", () => {
  for (const given of [reading(0.9), reading(null), reading(1, "rejected")]) {
    const calls = marks(given).calls;
    assert.deepEqual(calls.filter((call) => !["save", "restore", "fillRect"].includes(call.name) && call.name !== "setTransform"), []);
    for (const call of calls.filter((entry) => entry.name === "fillRect")) assert.ok((call.args as number[]).every(Number.isInteger), `${call.args}`);
  }
});

test("both mark sprites are a rectangle of one width", () => {
  for (const rows of [QUESTION, WARNING]) assert.ok(rows.every((row) => row.length === rows[0].length));
});

test("nothing is ever drawn as text, so no number is on the canvas", () => {
  for (const given of [reading(0.9), reading(null), reading(1, "rejected")]) assert.deepEqual(marks(given).calls.filter((call) => /text/i.test(call.name)), []);
});

test("the box colours are the pack's tones, one blue below 80, and they read against the cardboard at 3 to 1", () => {
  assert.equal(colours.low, colours.mid);
  assert.equal(new Set([colours.low, colours.high, colours.full]).size, 3);
  for (const [level, colour] of Object.entries(colours)) assert.ok(contrast(colour, CARDBOARD) >= 3, `${level} ${colour} ${contrast(colour, CARDBOARD).toFixed(2)}`);
});

const plan = planOf(showPack);
const roster = team("dinesh\tDinesh\tbuilder\nerlich\tErlich\thost");
const calm = () => floorOf(inputOf({ roster, usage: { windows: [window(0.9, "allowed_warning")] } as Usage, now }));

function drawn(usage?: UsageStack): Recorded {
  const { make } = recordingFactory(owner);
  const drawer = createDrawer(make);
  const main = recordingCanvas(owner);
  const view = calm();
  drawer.draw(asContext(main), { pack: showPack, scene: sceneOf(showPack, view), layout: layoutOf(plan, 1000, 760, fitCamera(plan)), theme: "night", dpr: 1, tick: 0, motion: false, wall: view.wall, usage });
  return main;
}

test("the drawer marks the stack from the window it is given, and with no reading at all marks it unknown, not empty or full", () => {
  const marked = (recorded: Recorded) => recorded.calls.filter((call) => call.name === "fillRect" && call.fill === CARDBOARD).length;
  const full = drawn(usageOf([window(1, "rejected")]));
  assert.ok(full.calls.some((call) => call.name === "fillRect" && call.fill === colours.full), "the full mark is the needs-you pink");
  assert.equal(marked(drawn(usageOf([window(0.3)]))), marked(full));
  assert.ok(marked(drawn()) > marked(full));
  assert.equal(marked(drawn()), marked(drawn(usageOf([]))));
});

test("the stack stands in the Pitch deck, the host's room, and touches nothing else in the scene at any turn", () => {
  const scene = sceneOf(showPack, calm());
  const object = scene.objects.find((candidate) => candidate.kind === "fixture" && candidate.id === "stack")!;
  const room = rectOf(showPack, "pitch-deck");
  assert.ok(object.foot.x0 >= room.x && object.foot.x1 <= room.x + room.w && object.foot.y0 >= room.y && object.foot.y1 <= room.y + room.h);
  for (const other of scene.objects) {
    if (other === object || other.kind === "wall") continue;
    const apart = other.foot.x1 <= object.foot.x0 || other.foot.x0 >= object.foot.x1 || other.foot.y1 <= object.foot.y0 || other.foot.y0 >= object.foot.y1;
    assert.ok(apart, `the stack overlaps a ${other.kind}`);
  }
});

test("the stack is where its tag is: its top projects inside the stage at Fit at every turn, wide and narrow", () => {
  const stack = thingsOf(showPack).find((thing) => thing.id === "stack")!;
  for (const [w, h] of [[1440, 820], [375, 520]]) {
    for (const turn of [0, 1, 2, 3]) {
      const [x, y] = project(layoutOf(plan, w, h, fitCamera(plan, turn)), stack.centre[0], stack.centre[1], stack.high + 3);
      assert.ok(x > 0 && x < w && y > 0 && y < h, `turn ${turn} at ${w}`);
    }
  }
});
