import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { floorOf } from "./floormodel.ts";
import { createDrawer } from "./floordraw.ts";
import { ATLAS_PAD, ATLAS_SCALE, depthOrder, figureFoot, fitCamera, footOf, layoutOf, planOf, project, sceneOf, type Layout, type Scene, type SceneObject } from "./floorscene.ts";
import { showPack } from "./pack.ts";
import { inputOf, team } from "./testing/floorkit.ts";
import { asContext, recordingCanvas, recordingFactory } from "./testing/recording.ts";
import { charVox, type Look, type Pose } from "./voxel.js";
import { FACING_STEPS } from "./voxelturn.ts";

const owner = { activeElement: null };
const plan = planOf(showPack);
const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const calm = () => sceneOf(showPack, floorOf(inputOf({ roster })));
const plain: Look = { skin: "#f6d6bd", hair: "#4a3426", style: "part", shirt: "#4b5a86", acc: [] };
const everyPose: Pose[] = ["work0", "work1", "wave0", "wave1", "still", "sleep", "done0", "done1", "freeze", "walk0", "walk1"];
const SIDE_STEPS = [
  [1, 0],
  [0, 1],
  [-1, 0],
  [0, -1],
] as const;
const layoutAt = (r: number): Layout => layoutOf(plan, 1000, 760, { ...fitCamera(plan), r });

function figureObject(x: number, y: number, facing?: number): SceneObject {
  return { kind: "figure", personaId: "someone", state: null, phase: 0, look: plain, pose: "still", facing, x, y, zb: 0, kx: x, ky: y, bias: 0.5, foot: figureFoot(x, y, facing), low: 0, high: 19 };
}

function block(x0: number, y0: number, x1: number, y1: number): SceneObject {
  return { kind: "model", model: "chair", x: (x0 + x1) / 2, y: (y0 + y1) / 2, zb: 0, kx: (x0 + x1) / 2, ky: (y0 + y1) / 2, bias: 0, foot: { x0, y0, x1, y1 }, low: 0, high: 10 };
}

test("a figure drawn with no facing, with facing 0 and with a whole turn is the same grid and the same atlas as before for every pack look and pose", () => {
  const { make } = recordingFactory(owner);
  const drawer = createDrawer(make);
  for (const look of [...Object.values(showPack.looks), showPack.youLook, showPack.fallbackLook])
    for (const pose of everyPose) {
      const plainModel = drawer.figure("p", look, pose);
      assert.deepEqual(plainModel, charVox(look, pose, pose.endsWith("1") ? 1 : 0));
      assert.equal(drawer.figure("p", look, pose, 0), plainModel);
      assert.equal(drawer.figure("p", look, pose, 4), plainModel);
      assert.equal(drawer.figure("p", look, pose, -4), plainModel);
    }
});

test("each quarter has its own model and atlas, the same quarter is the same object again, and a turn counts modulo four", () => {
  const { make } = recordingFactory(owner);
  const drawer = createDrawer(make);
  const models = [0, 1, 2, 3].map((quarter) => drawer.figure("p", plain, "walk1", quarter));
  assert.equal(new Set(models).size, 4);
  assert.equal(new Set(models.map((model) => drawer.atlasOf(model))).size, 4);
  [0, 1, 2, 3].forEach((quarter, at) => assert.equal(drawer.figure("p", plain, "walk1", quarter), models[at]));
  assert.equal(drawer.figure("p", plain, "walk1", -1), models[3]);
  assert.equal(drawer.figure("p", plain, "walk1", 5), models[1]);
  assert.notEqual(drawer.figure("q", plain, "walk1", 1), models[1]);
  assert.notEqual(drawer.figure("p", plain, "walk0", 1), models[1]);
  assert.notEqual(drawer.figure("p", { ...plain, style: "bob" }, "walk1", 1), models[1]);
});

function paintFigure(facing: number | undefined, r: number) {
  const { make } = recordingFactory(owner);
  const drawer = createDrawer(make);
  const main = recordingCanvas(owner);
  const layout = layoutAt(r);
  const at: [number, number] = [20, 10];
  const scene: Scene = { ...calm(), objects: [figureObject(at[0], at[1], facing)] };
  drawer.draw(asContext(main), { pack: showPack, scene, layout, theme: "night", dpr: 1, tick: 0, motion: false });
  return { drawer, main, layout, at };
}

test("every camera rotation with every facing draws the eyes where the composed rotation puts them: facing steps, turned by the camera", () => {
  for (const r of [0, 1, 2, 3])
    for (const quarter of [0, 1, 2, 3]) {
      const { drawer, main, layout, at } = paintFigure(quarter, r);
      const model = drawer.figure("someone", plain, "still", quarter);
      const atlas = drawer.atlasOf(model);
      const layer = 12;
      const slice = layer * (model.wd * ATLAS_SCALE + 2 * ATLAS_PAD) + ATLAS_PAD;
      const calls = main.calls.filter((call) => call.name === "drawImage" && call.args[0] === atlas.canvas && call.args[1] === slice);
      assert.equal(calls.length, 1);
      const { transform } = calls[0];
      const [a, b, c, d, e, f] = transform;
      const seen = model.vox[layer].flatMap((row, j) => row.flatMap((colour, i) => (colour === "#1c2030" ? [[(i + 0.5) * ATLAS_SCALE - (model.wd * ATLAS_SCALE) / 2, (j + 0.5) * ATLAS_SCALE - (model.dd * ATLAS_SCALE) / 2]] : [])));
      const drawn = seen.map(([u, v]) => [a * u + c * v + e, b * u + d * v + f]).sort((p, q) => p[0] - q[0] || p[1] - q[1]);
      const wanted = [-1.5, 1.5]
        .map((aside) => {
          const world = [at[0] + (SIDE_STEPS[quarter][0] * aside + FACING_STEPS[quarter][0] * 2) / 8, at[1] + (SIDE_STEPS[quarter][1] * aside + FACING_STEPS[quarter][1] * 2) / 8];
          return project(layout, world[0], world[1], layer);
        })
        .sort((p, q) => p[0] - q[0] || p[1] - q[1]);
      assert.equal(drawn.length, 2);
      drawn.forEach((point, k) => {
        assert.ok(Math.abs(point[0] - wanted[k][0]) < 1e-6 && Math.abs(point[1] - wanted[k][1]) < 1e-6, `camera ${r} facing ${quarter}: ${point} vs ${wanted[k]}`);
      });
    }
});

test("a figure with no facing is drawn call for call as a figure with facing 0, in every camera rotation", () => {
  for (const r of [0, 1, 2, 3]) {
    const a = paintFigure(undefined, r).main.calls;
    const b = paintFigure(0, r).main.calls;
    assert.equal(a.length, b.length);
    a.forEach((call, i) => assert.deepEqual([call.name, call.transform, call.args.slice(1)], [b[i].name, b[i].transform, b[i].args.slice(1)]));
  }
});

test("a figure's footprint is 8 by 7 voxels facing along y and 7 by 8 facing along x, around the same centre, and holds every voxel of every look turned that way", () => {
  assert.deepEqual(figureFoot(10, 10), footOf(10, 10, 8, 7));
  assert.deepEqual(figureFoot(10, 10, 2), footOf(10, 10, 8, 7));
  assert.deepEqual(figureFoot(10, 10, 1), footOf(10, 10, 7, 8));
  assert.deepEqual(figureFoot(10, 10, 3), footOf(10, 10, 7, 8));
  const { make } = recordingFactory(owner);
  const drawer = createDrawer(make);
  for (const look of [...Object.values(showPack.looks), showPack.youLook])
    for (const pose of everyPose)
      for (const quarter of [0, 1, 2, 3]) {
        const model = drawer.figure("p", look, pose, quarter);
        const foot = figureFoot(0, 0, quarter);
        model.vox.forEach((layer) =>
          layer.forEach((row, j) =>
            row.forEach((colour, i) => {
              if (colour === null) return;
              const x = (i + 0.5 - model.wd / 2) / 8;
              const y = (j + 0.5 - model.dd / 2) / 8;
              assert.ok(x > foot.x0 && x < foot.x1 && y > foot.y0 && y < foot.y1);
            }),
          ),
        );
      }
});

const positions = (objects: SceneObject[], r: number) => {
  const order = depthOrder(layoutAt(r), objects).order;
  return objects.map((object) => order.indexOf(object));
};

test("a figure turned any way is depth-sorted by its true footprint: a prop touching it, on the wide side or the narrow one, sorts as a prop clearly apart does", () => {
  const touch = 7 / 16;
  for (const r of [0, 1, 2, 3])
    for (const quarter of [0, 1, 2, 3]) {
      const narrowAcross = quarter % 2 === 1;
      const narrowDown = quarter % 2 === 0;
      const placements: [string, boolean, (gap: number) => SceneObject][] = [
        ["east", narrowAcross, (gap) => block(10 + touch + gap, 9, 10 + touch + gap + 1, 11)],
        ["west", narrowAcross, (gap) => block(10 - touch - gap - 1, 9, 10 - touch - gap, 11)],
        ["south", narrowDown, (gap) => block(9, 10 + touch + gap, 11, 10 + touch + gap + 1)],
        ["north", narrowDown, (gap) => block(9, 10 - touch - gap - 1, 11, 10 - touch - gap)],
      ];
      for (const [side, exact, prop] of placements) {
        if (!exact) continue;
        const touching = [figureObject(10, 10, quarter), prop(0)];
        const apart = [figureObject(10, 10, quarter), prop(0.3)];
        assert.deepEqual(positions(touching, r), positions(apart, r), `camera ${r} facing ${quarter} prop ${side}`);
      }
    }
});

test("turning every figure of the real office any way, in any camera rotation, adds no depth cycle and changes no order", () => {
  for (const r of [0, 1, 2, 3]) {
    const base = calm();
    const layout = layoutAt(r);
    const wanted = depthOrder(layout, base.objects);
    for (const quarter of [1, 2, 3]) {
      const turned = base.objects.map((object): SceneObject => (object.kind === "figure" ? { ...object, facing: quarter, foot: figureFoot((object.foot.x0 + object.foot.x1) / 2, (object.foot.y0 + object.foot.y1) / 2, quarter) } : object));
      const got = depthOrder(layout, turned);
      assert.equal(got.cycles, wanted.cycles, `camera ${r} facing ${quarter}`);
      assert.deepEqual(
        got.order.map((object) => base.objects.indexOf(base.objects[turned.indexOf(object)])),
        wanted.order.map((object) => base.objects.indexOf(object)),
        `camera ${r} facing ${quarter}`,
      );
    }
  }
});
