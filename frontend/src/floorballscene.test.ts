import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { createDrawer } from "./floordraw.ts";
import { BALL_HEIGHT, ballSize } from "./floorball.ts";
import { floorOf } from "./floormodel.ts";
import { depthOrder, fitCamera, layoutOf, planOf, sceneOf, withBall } from "./floorscene.ts";
import { HAND_Z, type Ball } from "./flooralwaysblue.ts";
import { showPack } from "./pack.ts";
import { inputOf, team } from "./testing/floorkit.ts";
import { asContext, recordingCanvas, recordingFactory } from "./testing/recording.ts";

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const owner = { activeElement: null };
const plan = planOf(showPack);
const scene = sceneOf(showPack, floorOf(inputOf({ roster })));
const ball = (state: Ball["state"], pos: [number, number] = [4.5, 21.5], z = HAND_Z, spin = 0): Ball => ({ pos, z, rise: z - HAND_Z, state, spin });

test("no ball is the very same scene, and a ball is one more object at its place, as big as its picture and as high as it is held", () => {
  assert.equal(withBall(scene, null), scene);
  const withIt = withBall(scene, ball("open", [4.5, 21.5], 20, 3));
  assert.equal(withIt.objects.length, scene.objects.length + 1);
  assert.equal(scene.objects.length, sceneOf(showPack, floorOf(inputOf({ roster }))).objects.length, "the scene itself is not touched");
  const added = withIt.objects.at(-1)!;
  assert.equal(added.kind, "ball");
  if (added.kind !== "ball") return;
  assert.deepEqual([added.x, added.y, added.zb, added.state, added.spin], [4.5, 21.5, 20, "open", 3]);
  assert.equal(added.low, 20);
  assert.equal(added.high, 20 + BALL_HEIGHT);
  const half = ballSize("open") / 16;
  assert.deepEqual(added.foot, { x0: 4.5 - half, y0: 21.5 - half, x1: 4.5 + half, y1: 21.5 + half });
});

test("a ball in front of a figure is drawn after it, and one behind is drawn before it", () => {
  const layout = layoutOf(plan, 1000, 760, fitCamera(plan));
  const figure = scene.objects.find((object) => object.kind === "figure" && object.personaId === "erlich")!;
  const where = (offset: number) => {
    const ordered = depthOrder(layout, withBall(scene, ball("blue", [figure.x + 0.6, figure.y + offset])).objects).order;
    return ordered.indexOf(ordered.find((object) => object.kind === "ball")!) - ordered.indexOf(figure);
  };
  assert.ok(where(0.9) > 0, "in front, later");
  assert.ok(where(-0.9) < 0, "behind, earlier");
});

test("the drawer draws the ball with its own picture: five layers closed, three open, and a shadow on the floor", () => {
  const drawn = (state: Ball["state"], spin = 0) => {
    const { make } = recordingFactory(owner);
    const drawer = createDrawer(make);
    const main = recordingCanvas(owner);
    const layout = layoutOf(plan, 1000, 760, fitCamera(plan));
    const draw = (input: typeof scene) => drawer.draw(asContext(main), { pack: showPack, scene: input, layout, theme: "day", dpr: 1, tick: 0, motion: false });
    draw(scene);
    const before = main.calls.filter((call) => call.name === "drawImage").length;
    main.calls.length = 0;
    draw(withBall(scene, ball(state, [4.5, 21.5], HAND_Z, spin)));
    return main.calls.filter((call) => call.name === "drawImage").length - before;
  };
  assert.equal(drawn("blue"), 6, "five layers and the shadow");
  assert.equal(drawn("yellow"), 6);
  assert.equal(drawn("open", 2), 4, "three layers and the shadow");
});

test("the shadow under the ball is fainter the higher the ball is", () => {
  const alphas = (rise: number) => {
    const { make } = recordingFactory(owner);
    const drawer = createDrawer(make);
    const main = recordingCanvas(owner);
    const layout = layoutOf(plan, 1000, 760, fitCamera(plan));
    drawer.draw(asContext(main), { pack: showPack, scene: withBall(scene, { pos: [4.5, 21.5], z: HAND_Z + rise, rise, state: "open", spin: 0 }), layout, theme: "day", dpr: 1, tick: 0, motion: false });
    return main.calls.filter((call) => call.name === "drawImage").map((call) => Number(call.alpha));
  };
  const low = alphas(0);
  const high = alphas(14);
  assert.equal(low.length, high.length);
  const dim = low.filter((value, i) => value !== high[i]);
  assert.equal(dim.length, 1, "only the shadow changes");
  assert.ok(Math.min(...high.filter((value, i) => value !== low[i])) < Math.min(...dim));
});

test("the atlas of each picture is baked once and kept: the same drawer draws a ball again without baking", () => {
  const { make, made } = recordingFactory(owner);
  const drawer = createDrawer(make);
  const main = recordingCanvas(owner);
  const layout = layoutOf(plan, 1000, 760, fitCamera(plan));
  const input = withBall(scene, ball("open", [4.5, 21.5], HAND_Z, 1));
  drawer.draw(asContext(main), { pack: showPack, scene: input, layout, theme: "day", dpr: 1, tick: 0, motion: false });
  const baked = made.length;
  drawer.draw(asContext(main), { pack: showPack, scene: input, layout, theme: "day", dpr: 1, tick: 0, motion: false });
  assert.equal(made.length, baked);
});
