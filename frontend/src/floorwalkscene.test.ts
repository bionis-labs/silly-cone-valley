import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { createDrawer, FIGURES_KEPT } from "./floordraw.ts";
import { floorOf } from "./floormodel.ts";
import { ATLAS_PAD, ATLAS_SCALE, depthOrder, figureFoot, fitCamera, layoutOf, lifted, LIFT_PIXELS, planOf, project, sceneOf, tagsOf, withWalkers, type Layout, type Scene, type SceneObject } from "./floorscene.ts";
import { deskOfPlace, type Walking } from "./floorwalker.ts";
import { showPack } from "./pack.ts";
import { approval, inputOf, run, task, team } from "./testing/floorkit.ts";
import { asContext, recordingCanvas, recordingFactory } from "./testing/recording.ts";
import { FACING_STEPS } from "./voxelturn.ts";

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const view = floorOf(inputOf({ roster, runs: [run("r1", "dinesh", { turn_running: true })] }));
const base = sceneOf(showPack, view);
const plan = planOf(showPack);
const layoutAt = (r: number): Layout => layoutOf(plan, 1000, 760, { ...fitCamera(plan), r });
const owner = { activeElement: null };
const seatPlaceOf = (at: [number, number]): [number, number] => [at[0] + 1, at[1] - 0.5];

const walking = (x: number, y: number, facing: 0 | 1 | 2 | 3 = 0, pose: "walk0" | "walk1" = "walk0"): Walking => ({ pos: [x, y], facing, pose, from: [x, y], progress: 1 });
const figureOf = (scene: Scene, id: string) => scene.objects.find((object) => object.kind === "figure" && object.personaId === id) as Extract<SceneObject, { kind: "figure" }>;

function random(seed: number) {
  let state = seed;
  return () => ((state = (state * 1664525 + 1013904223) >>> 0) / 2 ** 32);
}

test("with nobody walking the scene is the very same scene", () => {
  assert.equal(withWalkers(base, new Map()), base);
});

test("a walker is drawn at its drawn place with the walking pose, never the state's, with its sort position, footprint and facing following it", () => {
  const at = figureOf(base, "dinesh");
  assert.equal(at.state, "working");
  const scene = withWalkers(base, new Map([["dinesh", walking(20.25, 11.5, 1, "walk1")]]));
  const walker = figureOf(scene, "dinesh");
  assert.equal(walker.state, null, "the state's typing pose is not played");
  assert.equal(walker.pose, "walk1");
  assert.equal(walker.facing, 1);
  assert.deepEqual([walker.x, walker.y, walker.kx, walker.ky, walker.bias], [20.25, 11.5, 20.25, 11.45, 0.5]);
  assert.deepEqual(walker.foot, figureFoot(20.25, 11.5, 1));
  assert.notEqual(scene.objects, base.objects, "a new array, so the depth cache never serves an old relation");
  for (const [i, object] of base.objects.entries()) if (object !== at) assert.equal(scene.objects[i], object, "everything else is the same object");
  assert.equal(figureOf(base, "dinesh"), at, "the resting scene is untouched");
  assert.deepEqual(scene.seats.find((seat) => seat.desk.personaId === "dinesh")!.walking, deskOfPlace([20.25, 11.5]));
  assert.equal(scene.seats.find((seat) => seat.desk.personaId === "jared")!.walking, undefined);
});

test("every frame that moves a walker is a new array, and the foot is recomputed from the position and the facing each time", () => {
  const frames = [walking(10, 10, 0), walking(10.2, 10, 3), walking(10.4, 10, 3), walking(10.4, 10.2, 0)].map((one) => withWalkers(base, new Map([["dinesh", one]])));
  assert.equal(new Set(frames.map((frame) => frame.objects)).size, frames.length);
  frames.forEach((frame, i) => {
    const walker = figureOf(frame, "dinesh");
    assert.deepEqual(walker.foot, figureFoot(walker.x, walker.y, walker.facing), `frame ${i}`);
  });
});

const corners = (foot: { x0: number; y0: number; x1: number; y1: number }) => [foot.x0, foot.x1].flatMap((x) => [foot.y0, foot.y1].map((y) => [x, y] as const));

test("for many positions near and between props and figures, in all four camera rotations, a moving figure sorts as a from-scratch sort sorts it, and is never drawn behind a prop it stands clear in front of, nor in front of one that stands clear in front of it", () => {
  const next = random(11);
  const props = base.objects.filter((object) => object.kind === "model" || object.kind === "table");
  let checked = 0;
  for (const r of [0, 1, 2, 3]) {
    const layout = layoutAt(r);
    const depth = (x: number, y: number) => x * layout.s + y * layout.c;
    for (let k = 0; k < 120; k++) {
      const prop = props[Math.floor(next() * props.length)];
      const near = next() < 0.7;
      const x = near ? prop.x + (next() - 0.5) * 3.5 : next() * plan.w;
      const y = near ? prop.y + (next() - 0.5) * 3.5 : next() * plan.h;
      const facing = Math.floor(next() * 4) as 0 | 1 | 2 | 3;
      const second = near && next() < 0.5 ? { x: x + (next() - 0.5) * 1.2, y: y + (next() - 0.5) * 1.2 } : { x: next() * plan.w, y: next() * plan.h };
      const scene = withWalkers(base, new Map([["dinesh", walking(x, y, facing)], ["jared", walking(second.x, second.y, (facing + 1) % 4 as 0 | 1 | 2 | 3)]]));
      const got = depthOrder(layout, scene.objects);
      const fresh = depthOrder(layout, [...scene.objects]);
      assert.equal(got.cycles, fresh.cycles);
      assert.deepEqual(got.order.map((object) => scene.objects.indexOf(object)), fresh.order.map((object) => scene.objects.indexOf(object)), `camera ${r} at ${x.toFixed(2)},${y.toFixed(2)}`);
      const index = new Map(got.order.map((object, i) => [object, i]));
      for (const id of ["dinesh", "jared"]) {
        const walker = figureOf(scene, id);
        const mine = corners(walker.foot).map(([cx, cy]) => depth(cx, cy));
        for (const other of scene.objects) {
          if (other.kind === "wall" || other === walker || other.low >= walker.high || walker.low >= other.high) continue;
          if (other.kind === "figure" && (other.personaId === "dinesh" || other.personaId === "jared")) continue;
          const theirs = corners(other.foot).map(([cx, cy]) => depth(cx, cy));
          if (index.get(walker) === undefined || index.get(other) === undefined) continue;
          const clearAhead = Math.min(...mine) >= Math.max(...theirs) + 1e-6;
          const clearBehind = Math.max(...mine) <= Math.min(...theirs) - 1e-6;
          const overlapsAcross = (() => {
            const across = (cx: number, cy: number) => cx * layout.c - cy * layout.s;
            const a = corners(walker.foot).map(([cx, cy]) => across(cx, cy));
            const b = corners(other.foot).map(([cx, cy]) => across(cx, cy));
            return Math.min(...a) < Math.max(...b) && Math.min(...b) < Math.max(...a);
          })();
          if (!overlapsAcross) continue;
          checked++;
          if (clearAhead) assert.ok(index.get(walker)! > index.get(other)!, `camera ${r}: ${id} at ${x.toFixed(2)},${y.toFixed(2)} is clear in front of ${other.kind} at ${other.x},${other.y} and must be drawn after it`);
          if (clearBehind) assert.ok(index.get(walker)! < index.get(other)!, `camera ${r}: ${id} at ${x.toFixed(2)},${y.toFixed(2)} is clear behind ${other.kind} at ${other.x},${other.y} and must be drawn before it`);
        }
      }
    }
  }
  assert.ok(checked > 1000, `${checked} pairs checked`);
});

test("a walker's tag follows its drawn place and its tag state words stay with the persona", () => {
  const layout = layoutAt(0);
  const rest = tagsOf(showPack, view, layout).find((tag) => tag.personaId === "dinesh")!;
  const moved = tagsOf(showPack, view, layout, null, layout, new Map([["dinesh", walking(20, 11, 3)]])).find((tag) => tag.personaId === "dinesh")!;
  const [px] = project(layout, 20, 11);
  assert.ok(Math.abs(moved.x - px) < 1e-6, `${moved.x} vs ${px}`);
  assert.notEqual(moved.x, rest.x);
  assert.deepEqual(moved.at, rest.at, "the logical place is unchanged");
  assert.equal(moved.room, rest.room);
  assert.equal(moved.word, rest.word);
  assert.equal(moved.label, rest.label);
});

const SIDE_STEPS = [[1, 0], [0, 1], [-1, 0], [0, -1]] as const;

test("a walker facing any world way in any camera rotation has its eyes where the composed rotation puts them, 16 pairs, through the draw calls", () => {
  for (const r of [0, 1, 2, 3])
    for (const quarter of [0, 1, 2, 3] as const) {
      const { make } = recordingFactory(owner);
      const drawer = createDrawer(make);
      const main = recordingCanvas(owner);
      const layout = layoutAt(r);
      const spot: [number, number] = [20, 10.4];
      const scene = withWalkers({ ...base, objects: base.objects.filter((object) => object.kind !== "figure" || object.personaId === "dinesh") }, new Map([["dinesh", walking(spot[0], spot[1], quarter, "walk1")]]));
      drawer.draw(asContext(main), { pack: showPack, scene, layout, theme: "night", dpr: 1, tick: 0, motion: true });
      const walker = figureOf(scene, "dinesh");
      const model = drawer.figure("dinesh", walker.look, "walk1", quarter);
      const atlas = drawer.atlasOf(model);
      const layer = 12;
      const slice = layer * (model.wd * ATLAS_SCALE + 2 * ATLAS_PAD) + ATLAS_PAD;
      const calls = main.calls.filter((call) => call.name === "drawImage" && call.args[0] === atlas.canvas && call.args[1] === slice);
      assert.equal(calls.length, 1, `camera ${r} facing ${quarter}: one draw of the walking model, not the typing pose`);
      const [a, b, c, d, e, f] = calls[0].transform;
      const colours = new Set(model.vox[layer].flat().filter((colour) => colour !== null));
      const eye = [...colours].find((colour) => colour === "#1c2030" || colour === "#22262c") ?? "#1c2030";
      const seen = model.vox[layer].flatMap((row, j) => row.flatMap((colour, i) => (colour === eye ? [[(i + 0.5) * ATLAS_SCALE - (model.wd * ATLAS_SCALE) / 2, (j + 0.5) * ATLAS_SCALE - (model.dd * ATLAS_SCALE) / 2]] : [])));
      const drawn = seen.map(([u, v]) => [a * u + c * v + e, b * u + d * v + f]).sort((p, q) => p[0] - q[0] || p[1] - q[1]);
      const wanted = [-1.5, 1.5]
        .map((aside) => project(layout, spot[0] + (SIDE_STEPS[quarter][0] * aside + FACING_STEPS[quarter][0] * 2) / 8, spot[1] + (SIDE_STEPS[quarter][1] * aside + FACING_STEPS[quarter][1] * 2) / 8, layer))
        .sort((p, q) => p[0] - q[0] || p[1] - q[1]);
      assert.equal(drawn.length, 2, `camera ${r} facing ${quarter}`);
      drawn.forEach((point, k) => assert.ok(Math.abs(point[0] - wanted[k][0]) < 1e-6 && Math.abs(point[1] - wanted[k][1]) < 1e-6, `camera ${r} facing ${quarter}: ${point} vs ${wanted[k]}`));
    }
});

test("the figures cache is bounded: it forgets the least recently used model, and keeps what is drawn again and again", () => {
  const { make } = recordingFactory(owner);
  const drawer = createDrawer(make);
  const look = showPack.looks.dinesh;
  const used = drawer.figure("p0", look, "walk0", 1);
  const idle = drawer.figure("idle", look, "walk0", 0);
  for (let k = 1; k <= FIGURES_KEPT + 5; k++) {
    drawer.figure(`p${k}`, look, "walk0", 0);
    drawer.figure("p0", look, "walk0", 1);
  }
  assert.equal(drawer.figure("p0", look, "walk0", 1), used);
  assert.notEqual(drawer.figure("idle", look, "walk0", 0), idle, "the one nobody asked for was dropped");
});

const needy = floorOf(inputOf({ roster, runs: [run("r2", "dinesh", { approvals: [approval("a-r2")] })] }));
const needyScene = sceneOf(showPack, needy);

function paintOnly(scene: Scene, id: string, walkingAt: Walking | null) {
  const { make } = recordingFactory(owner);
  const drawer = createDrawer(make);
  const main = recordingCanvas(owner);
  const only: Scene = { ...scene, objects: scene.objects.filter((object) => object.kind === "figure" && object.personaId === id), seats: scene.seats.filter((seat) => seat.desk.personaId === id) };
  const shown = walkingAt === null ? only : withWalkers(only, new Map([[id, walkingAt]]));
  drawer.draw(asContext(main), { pack: showPack, scene: shown, layout: layoutAt(0), theme: "night", dpr: 1, tick: 0, motion: true });
  return main.calls;
}

const bubbles = (calls: ReturnType<typeof paintOnly>) => calls.flatMap((call, i) => (call.name === "fill" && call.fill === "#ffffff" ? [calls.slice(0, i).reverse().find((before) => before.name === "moveTo")!.args as number[]] : []));
const blobs = (calls: ReturnType<typeof paintOnly>) => calls.filter((call) => call.name === "drawImage" && call.alpha === 0.52).map((call) => call.args as number[]);
const strokes = (calls: ReturnType<typeof paintOnly>) => calls.filter((call) => call.name === "stroke").length;

test("the Needs you bubble and blob follow a walker, and are at the desk when nobody walks", () => {
  const layout = layoutAt(0);
  const desk = needy.desks.find((candidate) => candidate.personaId === "dinesh")!;
  const near = paintOnly(needyScene, "dinesh", walking(20, 10, 0, "walk0"));
  const far = paintOnly(needyScene, "dinesh", walking(23, 10, 0, "walk0"));
  const seated = paintOnly(needyScene, "dinesh", null);
  assert.equal(bubbles(near).length, 1);
  assert.equal(blobs(near).length, 1);
  const shift = project(layout, 23, 10)[0] - project(layout, 20, 10)[0];
  assert.ok(Math.abs(bubbles(far)[0][0] - bubbles(near)[0][0] - shift) < 1e-6, "the bubble moved with the walker");
  assert.ok(Math.abs(blobs(far)[0][1] - blobs(near)[0][1] - shift) < 1e-6, "the blob moved with the walker");
  const home = project(layout, desk.at![0] + 1, desk.at![1] - 0.5)[0];
  assert.ok(Math.abs(bubbles(seated)[0][0] - home) < layout.scale, "seated, the bubble is over the desk");
  assert.ok(Math.abs(bubbles(near)[0][0] - home) > layout.scale, "walking, it is not");
});

test("a sleeper that walks has no Zzz, and a seated one has three", () => {
  const idleScene = sceneOf(showPack, floorOf(inputOf({ roster })));
  const seated = strokes(paintOnly(idleScene, "gwart", null));
  const walkingOne = strokes(paintOnly(idleScene, "gwart", walking(20, 10, 0, "walk0")));
  assert.equal(seated - walkingOne, 3);
});

test("the Coned off tape and the working glow stay at the desk of a walker", () => {
  const coned = floorOf(inputOf({ roster, tasks: [task("t1", { persona_id: "dinesh", state: "frozen", frozen: "safety stop", attention: "frozen" })] }));
  assert.equal(coned.desks.find((candidate) => candidate.personaId === "dinesh")!.state.kind, "coned_off");
  const scene = sceneOf(showPack, coned);
  const at = (position: Walking | null) => paintOnly(scene, "dinesh", position).filter((call) => call.name === "stroke");
  assert.deepEqual(at(walking(20, 10, 0, "walk0")).map((call) => call.transform), at(null).map((call) => call.transform), "the tape is the same wherever the walker is");
});

test("a tag's lift at a lifted bullpen desk blends with the walk: no jump at the start or the end", () => {
  const layout = layoutAt(0);
  const liftedDesk = view.desks.find((desk) => desk.at !== null && lifted(showPack, desk.at))!;
  const needy = floorOf(inputOf({ roster, runs: [run("r1", liftedDesk.personaId, { approvals: [approval("a")] })] }));
  const flat = view.desks.find((desk) => desk.at !== null && !lifted(showPack, desk.at) && desk.room === "stealth-garage")!;
  const at = (progress: number, from: [number, number]) => tagsOf(showPack, needy, layout, liftedDesk.personaId, layout, new Map([[liftedDesk.personaId, { pos: [20, 10], facing: 0, pose: "walk0", from, progress } as Walking]])).find((tag) => tag.personaId === liftedDesk.personaId)!;
  const fromFlat = (progress: number) => at(progress, seatPlaceOf(flat.at!));
  assert.equal(fromFlat(0).level, "pill");
  assert.ok(Math.abs(fromFlat(0).y - fromFlat(1).y - LIFT_PIXELS) < 1e-6, "the whole lift is added over the walk");
  assert.ok(Math.abs(fromFlat(0).y - fromFlat(0.5).y - LIFT_PIXELS / 2) < 1e-6);
  assert.ok(Math.abs(at(0, seatPlaceOf(liftedDesk.at!)).y - at(1, seatPlaceOf(liftedDesk.at!)).y) < 1e-6, "lifted to lifted: no change");
  const resting = tagsOf(showPack, needy, layout, liftedDesk.personaId).find((tag) => tag.personaId === liftedDesk.personaId)!;
  const arrived = tagsOf(showPack, needy, layout, liftedDesk.personaId, layout, new Map([[liftedDesk.personaId, { pos: seatPlaceOf(liftedDesk.at!), facing: 0, pose: "walk0", from: seatPlaceOf(flat.at!), progress: 1 } as Walking]])).find((tag) => tag.personaId === liftedDesk.personaId)!;
  assert.ok(Math.abs(arrived.y - resting.y) < 1e-6, "the last step has the resting lift");
});

test("a focused persona's tag stays on the stage when zoomed in, like a selected one, even while its figure walks off it", () => {
  const zoomed = layoutOf(plan, 1000, 760, { ...fitCamera(plan), k: 2.4, x: 4, y: 4 });
  const far = new Map([["dinesh", { pos: [30, 20], facing: 0, pose: "walk0", from: [30, 20], progress: 1 } as Walking]]);
  const pick = (selected: string | null, focused: string | null) => tagsOf(showPack, view, zoomed, selected, zoomed, far, focused).find((tag) => tag.personaId === "dinesh")!;
  const loose = pick(null, null);
  assert.equal(loose.free, true);
  assert.ok(loose.x > zoomed.w || loose.y > zoomed.h || loose.x < 0 || loose.y < 0, "an unfocused tag follows its figure off the stage");
  for (const tag of [pick("dinesh", null), pick(null, "dinesh")]) {
    assert.equal(tag.free, false);
    assert.ok(tag.x >= 0 && tag.x <= zoomed.w && tag.y >= 0 && tag.y <= zoomed.h, `${tag.x},${tag.y}`);
  }
});

test("a person who left the roster is drawn from the ghost registry while they walk out, once, and only while they walk", () => {
  const look = view.desks.find((desk) => desk.personaId === "dinesh")!.look;
  const gone = withWalkers(base, new Map([["leaver", walking(2, 18.3, 1, "walk1")]]), new Map([["leaver", look]]));
  const leaver = figureOf(gone, "leaver");
  assert.deepEqual([leaver.pose, leaver.facing, leaver.x, leaver.y, leaver.state, leaver.look], ["walk1", 1, 2, 18.3, null, look]);
  assert.deepEqual(leaver.foot, figureFoot(2, 18.3, 1));
  assert.equal(gone.objects.length, base.objects.length + 1);
  assert.equal(withWalkers(base, new Map(), new Map([["leaver", look]])), base, "nobody walks, the same scene");
  assert.equal(withWalkers(base, new Map([["dinesh", walking(5, 5)]]), new Map([["leaver", look]])).objects.length, base.objects.length, "a ghost that is not walking is not drawn");
  const again = withWalkers(base, new Map([["dinesh", walking(5, 5)]]), new Map([["dinesh", look]]));
  assert.equal(again.objects.length, base.objects.length, "someone already in the scene is never drawn twice");
});
