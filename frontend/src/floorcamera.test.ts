import assert from "node:assert/strict";
import { everySeat } from "./testing/floorkit.ts";
import { test } from "node:test";

import { BEARING_MARGIN, bearingCamera, bearingOf, centreCamera, clampCamera, degreesOf, FACES, faceOf, panCamera, revealCamera, sameCamera, seenAt, SIDEWAYS, snapTurn, turnCamera, dragTurn, wheelFactor, zoomAt, LINE_PIXELS, TURN_PIXELS, WHEEL_RATE, ZOOM_MAX, ZOOM_MIN, ZOOM_STEP, zoomCamera, type Bearing } from "./floorcamera.ts";
import { FIGURE_HEIGHT, fitCamera, FOLD, layoutOf, offStage, planOf, project, SQUASH, type Camera, type Layout } from "./floorscene.ts";
import { showPack } from "./pack.ts";

const plan = planOf(showPack);
const fit = fitCamera(plan);
const stage = (w: number, h: number, cam: Camera = fit) => layoutOf(plan, w, h, cam);
const sizes: [number, number][] = [
  [1440, 900],
  [800, 600],
  [375, 337],
  [648, 960],
];

test("zoom is held between 1 and 3.6, and at 1 the camera is the centred fit", () => {
  assert.deepEqual(clampCamera(plan, { x: 5, y: 5, k: 0.4, r: 0 }), fit);
  assert.deepEqual(clampCamera(plan, { x: 5, y: 5, k: 1, r: 0 }), fit);
  assert.equal(clampCamera(plan, { x: 5, y: 5, k: 9, r: 0 }).k, ZOOM_MAX);
  assert.deepEqual(clampCamera(plan, { x: -4, y: 99, k: 2, r: 0 }), { x: 0, y: plan.h, k: 2, r: 0 });
  assert.equal(ZOOM_MIN, 1);
});

test("zooming in by the step and out again returns to the fit, and zooming out never goes below it", () => {
  const closer = zoomCamera(plan, fit, ZOOM_STEP);
  assert.equal(closer.k, ZOOM_STEP);
  assert.deepEqual(zoomCamera(plan, closer, 1 / ZOOM_STEP), fit);
  assert.deepEqual(zoomCamera(plan, fit, 1 / ZOOM_STEP), fit);
  let cam = fit;
  for (let i = 0; i < 12; i++) cam = zoomCamera(plan, cam, ZOOM_STEP);
  assert.equal(cam.k, ZOOM_MAX);
});

test("dragging moves the floor with the pointer, not against it, and stays inside the plan", () => {
  const layout = stage(1000, 760, { x: plan.w / 2, y: plan.h / 2, k: 2, r: 0 });
  const [x0, y0] = project(layout, 10, 6);
  const dragged = panCamera(plan, layout, 80, -30);
  const [x1, y1] = project(layoutOf(plan, 1000, 760, dragged), 10, 6);
  assert.ok(Math.abs(x1 - x0 - 80) < 1e-6, `${x1 - x0}`);
  assert.ok(Math.abs(y1 - y0 + 30) < 1e-6, `${y1 - y0}`);
  const far = panCamera(plan, layout, -1e6, 1e6);
  assert.equal(far.x, plan.w);
  assert.equal(far.y, 0);
  assert.equal(sameCamera(panCamera(plan, layout, 0, 0), layout.cam), true);
});

test("a desk that is on the screen leaves the camera alone, and one that is not brings it into view", () => {
  for (const [w, h] of sizes) {
    const cam: Camera = { x: plan.w / 2, y: plan.h / 2, k: 3, r: 0 };
    const layout = stage(w, h, cam);
    for (const seat of Object.values(everySeat)) {
      const next = revealCamera(plan, layout, seat.at);
      if (seenAt(layout, seat.at)) assert.equal(next, cam);
      else assert.equal(seenAt(layoutOf(plan, w, h, next), seat.at), true, `${seat.room} at ${w}`);
    }
  }
});

test("at the fit every desk is already in view, so revealing changes nothing", () => {
  for (const [w, h] of sizes.slice(0, 2)) {
    const layout = stage(w, h);
    for (const seat of Object.values(everySeat)) assert.equal(sameCamera(revealCamera(plan, layout, seat.at), fit), true, `${seat.room} at ${w}`);
  }
});

test("a desk within a hand's width of the stage's edge is not counted as in view, and the margin is a third of a narrow stage at most", () => {
  const at = everySeat.dinesh.at;
  const near = (w: number, from: number) => {
    const k = 3;
    const probe = layoutOf(plan, w, 700, { x: 0, y: at[1], k, r: 0 });
    const cam: Camera = { x: at[0] + 1 + (w / 2 - from) / probe.scale, y: at[1] + 0.5, k, r: 0 };
    return layoutOf(plan, w, 700, cam);
  };
  assert.equal(seenAt(near(1000, 300), at), true);
  assert.equal(seenAt(near(1000, 50), at), false);
  assert.equal(seenAt(near(1000, 950), at), false);
  assert.equal(seenAt(near(300, 120), at), true);
  assert.equal(seenAt(near(300, 90), at), false);
});

function withHeadAt(w: number, h: number, at: [number, number], x: number, y: number) {
  const k = 3;
  const first = layoutOf(plan, w, h, { x: at[0] + 1, y: at[1], k, r: 0 });
  const [hx, hy] = project(first, at[0] + 1, at[1] - 0.5, FIGURE_HEIGHT);
  const cam: Camera = { x: at[0] + 1 - (x - hx) / first.scale, y: at[1] - (y - hy) / (first.scale * SQUASH), k, r: 0 };
  const layout = layoutOf(plan, w, h, cam);
  const [gx, gy] = project(layout, at[0] + 1, at[1] - 0.5, FIGURE_HEIGHT);
  assert.ok(Math.abs(gx - x) < 1e-6 && Math.abs(gy - y) < 1e-6, "the head is where the test put it");
  return layout;
}

test("the top and the bottom of the stage count as out of view by the tag's own size and its largest lift, measured from the stage box", () => {
  const at = everySeat.dinesh.at;
  const w = 1000;
  const h = 700;
  assert.equal(seenAt(withHeadAt(w, h, at, 500, 40), at), false, "the tag would hang above the stage");
  assert.equal(seenAt(withHeadAt(w, h, at, 500, 90), at), false, "a lifted pill would still cross the top");
  assert.equal(seenAt(withHeadAt(w, h, at, 500, 100), at), true);
  assert.equal(seenAt(withHeadAt(w, h, at, 500, h - 20), at), true);
  assert.equal(seenAt(withHeadAt(w, h, at, 500, h + 20), at), false);
});

test("a desk that is in view has no tag that is off, whatever its level and its lift", () => {
  const at = everySeat.dinesh.at;
  for (const x of [60, 120, 300, 500, 880, 940]) {
    for (let y = 0; y <= 760; y += 6) {
      const layout = withHeadAt(1000, 760, at, x, y);
      if (!seenAt(layout, at)) continue;
      for (const level of ["dot", "pill", "card"] as const) {
        for (const raise of [2, 4, 8, 26, 30]) assert.equal(offStage(level, x, y - raise, layout), false, `${level} raise ${raise} head at ${x},${y}`);
      }
    }
  }
});

test("centring puts the desk in the middle of the stage, clamped to the plan", () => {
  const layout = stage(1000, 760, { x: 3, y: 3, k: 3, r: 0 });
  const centred = layoutOf(plan, 1000, 760, centreCamera(plan, layout, 21, 14.6));
  const [x] = project(centred, 21, 14.6);
  assert.ok(Math.abs(x - 500) < 1e-6);
  assert.equal(centreCamera(plan, layout, -9, 99).x, 0);
  assert.equal(centreCamera(plan, layout, -9, 99).y, plan.h);
});

test("after a reveal at any zoom, the desk's head is inside the stage by the card's margins, which the test states itself", () => {
  const top = 64 + 30;
  for (const [w, hh] of sizes) {
    const side = Math.min(108, w / 3);
    for (const k of [1.4, 2, 3.6]) {
      for (const seat of Object.values(everySeat)) {
        const layout = layoutOf(plan, w, hh, { x: 0, y: 0, k, r: 0 });
        const next = layoutOf(plan, w, hh, revealCamera(plan, layout, seat.at));
        const [x, y] = project(next, seat.at[0] + 1, seat.at[1] - 0.5, FIGURE_HEIGHT);
        assert.ok(x >= side - 1e-6 && x <= w - side + 1e-6, `${seat.room} x ${x} at ${w} zoom ${k}`);
        assert.ok(y >= top - 1e-6 && y <= hh + 2 + 1e-6, `${seat.room} y ${y} at ${hh} zoom ${k}`);
      }
    }
  }
});

const unproject = (layout: Layout, sx: number, sy: number, z = 0): [number, number] => {
  const across = sx - layout.w / 2;
  const down = (sy - layout.h / 2 - FOLD - layout.offset + z * layout.lift) / SQUASH;
  return [layout.cam.x + (across * layout.c + down * layout.s) / layout.scale, layout.cam.y + (-across * layout.s + down * layout.c) / layout.scale];
};

const turns = [0, 1, 2, 3, 0.37, 1.5, -1, 5];

test("a point on the floor projects to the screen and comes back to the same place, at every turn, zoom and height", () => {
  for (const r of turns)
    for (const k of [1, 1.7, 3.6])
      for (const [w, h] of sizes) {
        const layout = stage(w, h, { x: 12.5, y: 9.25, k, r });
        for (const [x, y, z] of [[0, 0, 0], [plan.w, plan.h, 0], [20, 4, 19], [31.1, 21.4, 4]] as const) {
          const [sx, sy] = project(layout, x, y, z);
          const [bx, by] = unproject(layout, sx, sy, z);
          assert.ok(Math.abs(bx - x) < 1e-9 && Math.abs(by - y) < 1e-9, `r ${r} k ${k} ${w}: ${x},${y} came back as ${bx},${by}`);
        }
      }
});

test("the whole office, with its slab, fits the stage at every quarter turn and in between, at three sizes", () => {
  for (const r of turns)
    for (const [w, h] of sizes) {
      const layout = stage(w, h, fitCamera(plan, r));
      for (const [x, y] of [[0, 0], [plan.w, 0], [0, plan.h], [plan.w, plan.h]]) {
        const [sx, sy] = project(layout, x, y);
        assert.ok(sx >= -1 && sx <= w + 1, `r ${r} ${w}x${h}: corner ${x},${y} at x ${sx}`);
        assert.ok(sy >= 0 && sy <= h + 1, `r ${r} ${w}x${h}: corner ${x},${y} at y ${sy}`);
      }
    }
});

test("a turn keeps the centre and the zoom, adds a quarter, and zooming out or fitting keeps the turn", () => {
  const zoomed = { x: 12, y: 8, k: 2, r: 1 };
  assert.deepEqual(turnCamera(zoomed, 1), { x: 12, y: 8, k: 2, r: 2 });
  assert.deepEqual(turnCamera(zoomed, -1), { x: 12, y: 8, k: 2, r: 0 });
  assert.deepEqual(clampCamera(plan, { x: 3, y: 3, k: 0.5, r: 3 }), fitCamera(plan, 3));
  assert.equal(clampCamera(plan, { x: 3, y: 3, k: 2, r: 3 }).r, 3);
  assert.equal(zoomCamera(plan, { ...fit, r: 2 }, 1 / ZOOM_STEP).r, 2);
  assert.equal(zoomCamera(plan, { ...fit, r: 2 }, ZOOM_STEP).r, 2);
  assert.equal(fitCamera(plan).r, 0);
  assert.equal(sameCamera({ ...fit, r: 1 }, fit), false);
  assert.equal(sameCamera({ ...fit }, fit), true);
});

test("the window wall is named where it is on screen, for every turn, forward and back", () => {
  assert.deepEqual([...FACES], ["top", "right", "bottom", "left"]);
  const wall = (r: number) => {
    const layout = stage(1000, 760, fitCamera(plan, r));
    const [x, y] = project(layout, plan.w / 2, 0);
    const [cx, cy] = project(layout, plan.w / 2, plan.h / 2);
    return Math.abs(x - cx) > Math.abs(y - cy) ? (x > cx ? "right" : "left") : y > cy ? "bottom" : "top";
  };
  for (const r of [-6, -5, -4, -3, -2, -1, 0, 1, 2, 3, 4, 5, 6, 7]) assert.equal(faceOf(r), wall(r), `r ${r}`);
});

test("a drag moves the floor with the pointer at every turn", () => {
  for (const r of [0, 1, 2, 3, 0.37]) {
    const layout = stage(1000, 760, { x: plan.w / 2, y: plan.h / 2, k: 2, r });
    const dragged = panCamera(plan, layout, 30, -20);
    const [x0, y0] = project(layout, 17, 9);
    const [x1, y1] = project(layout, 17, 9);
    const [x2, y2] = project(stage(1000, 760, dragged), 17, 9);
    assert.equal(dragged.r, r);
    assert.ok(Math.abs(x2 - x1 - 30) < 1e-9 && Math.abs(y2 - y1 + 20) < 1e-9, `r ${r}: moved ${x2 - x0},${y2 - y0}`);
  }
});


test("zooming at a point keeps the floor under the pointer where it was, at every turn", () => {
  for (const r of [0, 1, 2, 3, 0.37])
    for (const [w, h] of sizes) {
      const layout = stage(w, h, { x: plan.w / 2, y: plan.h / 2, k: 1.5, r });
      for (const [px, py] of [[w / 2, h / 2], [w * 0.4, h * 0.45], [w * 0.55, h * 0.6]]) {
        const [wx, wy] = unproject(layout, px, py);
        const next = zoomAt(plan, layout, 1.3, px, py);
        assert.ok(next.k > layout.cam.k);
        assert.ok(next.x > 0 && next.x < plan.w && next.y > 0 && next.y < plan.h);
        const [sx, sy] = project(stage(w, h, next), wx, wy);
        assert.ok(Math.abs(sx - px) < 1e-6 && Math.abs(sy - py) < 1e-6, `r ${r} ${w}: ${sx},${sy} for ${px},${py}`);
      }
    }
});

test("zooming at a point never goes below the fit and never above the maximum", () => {
  const layout = stage(1000, 760, { x: 10, y: 8, k: 1.2, r: 1 });
  assert.deepEqual(zoomAt(plan, layout, 0.1, 300, 300), fitCamera(plan, 1));
  assert.deepEqual(zoomAt(plan, stage(1000, 760, fitCamera(plan, 2)), 1 / ZOOM_STEP, 300, 300), fitCamera(plan, 2));
  let cam: Camera = fit;
  for (let i = 0; i < 20; i++) cam = zoomAt(plan, stage(1000, 760, cam), ZOOM_STEP, 250, 400);
  assert.equal(cam.k, ZOOM_MAX);
});

test("the wheel factor zooms in on a scroll up, out on a scroll down, and is held to one step either way", () => {
  assert.equal(wheelFactor(0, false), 1);
  assert.ok(wheelFactor(-100, false) > 1);
  assert.ok(wheelFactor(100, false) < 1);
  assert.ok(Math.abs(wheelFactor(-100, false) * wheelFactor(100, false) - 1) < 1e-12);
  assert.ok(Math.abs(wheelFactor(-100, false) - Math.exp(100 * WHEEL_RATE)) < 1e-12);
  assert.equal(wheelFactor(-1e6, false), ZOOM_STEP);
  assert.equal(wheelFactor(1e6, false), 1 / ZOOM_STEP);
  assert.equal(wheelFactor(-1e6, true), ZOOM_STEP);
});

test("a wheel in line mode counts each line as a fixed number of pixels", () => {
  assert.ok(Math.abs(wheelFactor(-3, true) - wheelFactor(-3 * LINE_PIXELS, false)) < 1e-12);
  assert.ok(Math.abs(wheelFactor(2, true) - wheelFactor(2 * LINE_PIXELS, false)) < 1e-12);
});

test("a horizontal drag turns the floor by a quarter per set distance and a drag to the left turns back", () => {
  assert.equal(dragTurn(1, 0), 1);
  assert.equal(dragTurn(0, TURN_PIXELS), 1);
  assert.equal(dragTurn(2, -TURN_PIXELS / 2), 1.5);
  assert.equal(dragTurn(0.25, 3 * TURN_PIXELS), 3.25);
});

test("a turn settles on the nearest quarter", () => {
  assert.equal(snapTurn(0.49), 0);
  assert.equal(snapTurn(0.51), 1);
  assert.equal(snapTurn(-0.7), -1);
  assert.equal(snapTurn(2.4), 2);
  assert.equal(snapTurn(3), 3);
  assert.equal(faceOf(snapTurn(dragTurn(0, 1.2 * TURN_PIXELS))), "right");
});

const fitScale = (w: number, h: number, r: number, of = plan) => layoutOf(of, w, h, fitCamera(of, r)).base;

test("a window that is not taller than wide always rests upright, even where the turned office would be drawn larger", () => {
  assert.ok(fitScale(1100, 1080, SIDEWAYS) > fitScale(1100, 1080, 0), "the case the stage's shape has to rule out");
  for (const [w, h] of [[1800, 1080], [1100, 1080], [904, 768], [1000, 1000], [800, 800], [375, 337], [1080, 1079]])
    for (const was of [null, 0, SIDEWAYS] as const) assert.equal(bearingOf(plan, w, h, was), 0, `${w}x${h} from ${was}`);
});

test("a portrait window turns the office on its side when that draws it larger, and keeps it upright when it does not", () => {
  for (const [w, h] of [[648, 1024], [390, 784], [700, 800], [600, 620], [300, 2000], [599, 600], [600, 601]]) {
    const wanted = fitScale(w, h, SIDEWAYS) > fitScale(w, h, 0) ? SIDEWAYS : 0;
    assert.equal(bearingOf(plan, w, h), wanted, `${w}x${h}`);
  }
  assert.equal(bearingOf(plan, 648, 1024), SIDEWAYS);
  assert.ok(fitScale(648, 1024, SIDEWAYS) > 1.25 * fitScale(648, 1024, 0), "at 768 by 1024 the turned office is drawn a quarter larger");
  assert.equal(bearingOf(plan, 600, 601), 0, "a stage a pixel taller than wide gains nothing from the turn");
});

test("when both quarters fit the office at the same scale the office stays upright", () => {
  const square = { ...plan, w: 20, h: 20 };
  for (const [w, h] of [[500, 900], [640, 1024], [390, 784]]) {
    assert.ok(Math.abs(fitScale(w, h, SIDEWAYS, square) - fitScale(w, h, 0, square)) < 1e-9, `${w}x${h}`);
    assert.equal(bearingOf(square, w, h), 0, `${w}x${h}`);
  }
});

test("an upright office turns once the window is more than 5% taller than wide, and a turned one stays turned until the window is no longer taller than wide", () => {
  assert.equal(BEARING_MARGIN, 0.05);
  const h = 1024;
  assert.equal(bearingOf(plan, 976, h, 0), 0, "4.9% taller: an upright office stays upright");
  assert.equal(bearingOf(plan, 975, h, 0), SIDEWAYS, "5.03% taller: it turns");
  assert.equal(bearingOf(plan, 1023, h, SIDEWAYS), SIDEWAYS, "a pixel taller than wide: a turned office stays turned");
  assert.equal(bearingOf(plan, 1024, h, SIDEWAYS), 0, "square: it is upright again");
  let bearing: Bearing = 0;
  const flips: number[] = [];
  for (const w of [1100, 1030, 1000, 990, 980, 970, 990, 1010, 1020, 985, 1000, 1023, 1030, 1000, 990, 1010]) {
    const next = bearingOf(plan, w, h, bearing);
    if (next !== bearing) flips.push(w);
    bearing = next;
  }
  assert.deepEqual(flips, [970, 1030], "a window dragged back and forth inside the margin never flips");
});

test("the resting camera is the fit at the nearest whole turn of the chosen quarter, so a fit glides one quarter at most where it can", () => {
  assert.deepEqual(bearingCamera(plan, 0, SIDEWAYS), fitCamera(plan, -1), "the Q turn from upright");
  assert.deepEqual(bearingCamera(plan, 2, SIDEWAYS), fitCamera(plan, 3));
  assert.deepEqual(bearingCamera(plan, 7.2, SIDEWAYS), fitCamera(plan, 7));
  assert.deepEqual(bearingCamera(plan, -1, 0), fitCamera(plan, 0));
  assert.deepEqual(bearingCamera(plan, 3, 0), fitCamera(plan, 4));
  assert.deepEqual(bearingCamera(plan, 0.4, 0), fitCamera(plan, 0));
  for (const from of [-5, -2, -1, 0, 1, 2, 3, 6.5]) {
    for (const bearing of [0, SIDEWAYS] as const) {
      const cam = bearingCamera(plan, from, bearing);
      assert.equal(degreesOf(cam.r), bearing * 90, `from ${from} to ${bearing}`);
      assert.ok(Math.abs(cam.r - from) <= 2, `from ${from} to ${bearing}: ${cam.r}`);
      assert.equal(cam.k, ZOOM_MIN);
    }
  }
  assert.equal(faceOf(SIDEWAYS), "left", "turned on its side the window wall is on the left, as in the owner's prototype");
});
