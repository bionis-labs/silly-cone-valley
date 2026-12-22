import assert from "node:assert/strict";
import { test } from "node:test";

import type { Goal, Task } from "./api.ts";
import { BLIMP_PASS_S, blimpAt, blimpHit, blimpUnder, placeBlimp, screenLines, workOf, type FlownGoal } from "./cityblimp.ts";
import { fitCamera, layoutOf } from "./citycamera.ts";
import { carCount, carsAt } from "./citylife.ts";
import { layoutCity, type City, type CityWire } from "./citymodel.ts";
import { shapeOf } from "./cityshape.ts";

const files: CityWire["roots"][number]["files"] = Array.from({ length: 200 }, (_, i) => [`d${i % 7}/f${i}.go`, 900 + ((i * 977) % 90000), i % 40]);
const city: City = layoutCity({ project: "p", name: "town", days: 90, scanned_at: "", roots: [{ id: "repo", kind: "folder", path: "repo", branch: "", truncated: false, files }] });
const goals: FlownGoal[] = [{ id: "g1", name: "Add exports" }, { id: "g2", name: "Fix the build" }];

test("a quiet project has three cars and each persona at work adds two, up to fourteen", () => {
  assert.equal(carCount(0, 20), 3);
  assert.equal(carCount(2, 20), 7);
  assert.equal(carCount(9, 20), 14);
  assert.equal(carCount(0, 0), 0);
});

test("the cars asked for are on the road, and more of them leave the others where they were", () => {
  assert.equal(carsAt(city, 12, 14).length, 14);
  assert.deepEqual(carsAt(city, 12, 14).slice(0, 3), carsAt(city, 12, 3));
  assert.deepEqual(carsAt(city, 12, 0), []);
});

test("there is no blimp without a running goal", () => {
  assert.equal(blimpAt(city, [], 10, true), null);
});

test("each pass shows the next goal and flies one way across the city", () => {
  const at = (seconds: number) => blimpAt(city, goals, seconds, true)!;
  assert.equal(at(1).goal.id, "g1");
  assert.equal(at(BLIMP_PASS_S + 1).goal.id, "g2");
  assert.equal(at(2 * BLIMP_PASS_S + 1).goal.id, "g1");
  assert.ok(at(1).x < city.world.w * 0.2 && at(BLIMP_PASS_S - 1).x > city.world.w * 0.8);
  assert.ok(at(30).x > at(10).x);
  for (const b of city.buildings) assert.ok(at(30).z > shapeOf(b).top, b.path);
});

test("with motion off the blimp stands over the middle", () => {
  const still = blimpAt(city, goals, 5, false)!;
  assert.deepEqual([still.x, still.y], [city.world.w / 2, city.world.d / 2]);
  assert.deepEqual(blimpAt(city, goals, 500, false), still);
});

test("a name takes one or two lines and a longer one is cut", () => {
  assert.deepEqual(screenLines("Add exports", 14), ["Add exports"]);
  assert.deepEqual(screenLines("Add a settings page for exports", 14), ["Add a settings", "page for expo…"]);
  assert.deepEqual(screenLines("Internationalisation", 9), ["Internati", "onalisat…"]);
  assert.deepEqual(screenLines("설정", 14), ["설정"]);
});

test("the whole blimp stays on the stage for the whole pass, at every zoom and turn", () => {
  const [w, h] = [1100, 800];
  for (const k of [1, 4, 14]) {
    for (const quarter of [0, 1, 2, 3]) {
      for (const offset of [0, city.world.w / 2]) {
        const layout = layoutOf(city, w, h, { ...fitCamera(city, quarter), x: offset, y: offset, k });
        for (let seconds = 0; seconds < BLIMP_PASS_S; seconds += 7) {
          const { boxes } = placeBlimp(city, layout, blimpAt(city, goals, seconds, true)!);
          const [x0, y0, x1, y1] = [Math.min(...boxes.map((b) => b.x0)), Math.min(...boxes.map((b) => b.y0)), Math.max(...boxes.map((b) => b.x1)), Math.max(...boxes.map((b) => b.y1))];
          const where = `zoom ${k} quarter ${quarter} at ${seconds}: ${[x0, y0, x1, y1].map(Math.round)}`;
          assert.ok(x0 >= 0 && y0 >= 0 && x1 <= w && y1 <= h, where);
          assert.ok(x1 - x0 < w / 2 && y1 - y0 < h / 2, where);
        }
      }
    }
  }
});

test("a zoomed pass still crosses the stage", () => {
  const layout = layoutOf(city, 1100, 800, { ...fitCamera(city), k: 8 });
  const at = (seconds: number) => placeBlimp(city, layout, blimpAt(city, goals, seconds, true)!).x;
  assert.ok(at(BLIMP_PASS_S - 2) - at(2) > 300);
});

test("a hit is inside the box and nowhere else", () => {
  const box = { x0: 10, y0: 20, x1: 50, y1: 40 };
  assert.ok(blimpHit(box, 10, 20) && blimpHit(box, 30, 30) && blimpHit(box, 50, 40));
  for (const [x, y] of [[9, 30], [51, 30], [30, 19], [30, 41]]) assert.equal(blimpHit(box, x, y), false);
});

test("the goals flown are this project's running ones, and a persona at work counts once", () => {
  const goal = (id: string, project: string, state: string, brief: string) => ({ id, project_id: project, state, brief }) as unknown as Goal;
  const task = (project: string, state: string, persona: string) => ({ project_id: project, state, persona_id: persona }) as unknown as Task;
  const work = workOf(
    [goal("a", "p", "running", "\n  Add exports  \nwith CSV"), goal("b", "other", "running", "No"), goal("c", "p", "proposed", "No"), goal("d", "p", "running", "Rewrite the whole onboarding flow from the start"), goal("e", "p", "running", " ")],
    [task("p", "active", "ana"), task("p", "active", "ana"), task("p", "active", "bo"), task("p", "queued", "cy"), task("other", "active", "di")],
    "p",
  );
  assert.deepEqual(work.goals.map((g) => [g.id, g.name]), [["a", "Add exports"], ["d", "Rewrite the whole onboarding flow from the start"], ["e", "Untitled goal"]]);
  assert.equal(work.working, 2);
});

test("goals that begin alike are named apart and a hidden bidi mark is spelled out", () => {
  const goal = (id: string, brief: string) => ({ id, project_id: "p", state: "running", brief }) as unknown as Goal;
  const names = workOf([goal("a", "Add a settings page for exports as CSV"), goal("b", "Add a settings page for exports as PDF"), goal("c", "Ship \u202ethe fix")], [], "p").goals.map((g) => g.name);
  assert.notEqual(names[0], names[1]);
  assert.ok(!names[2].includes("\u202e") && names[2].includes("202E"), names[2]);
});

test("a blimp that has almost faded out takes no click", () => {
  const boxes = [{ x0: 0, y0: 0, x1: 10, y1: 10 }];
  assert.equal(blimpUnder({ fade: 1, boxes }, 5, 5), true);
  assert.equal(blimpUnder({ fade: 0.5, boxes }, 5, 5), true);
  assert.equal(blimpUnder({ fade: 0.49, boxes }, 5, 5), false);
  assert.equal(blimpUnder({ fade: 1, boxes }, 11, 5), false);
});

test("a name with nothing left to show leaves the screen blank", () => {
  assert.deepEqual(screenLines("\u0301", 14), [""]);
  assert.deepEqual(screenLines("", 14), [""]);
});

test("a car has a smallest size on screen and its world size close up", () => {
  const sides = (scale: number) => carsAt(city, 12, 14, scale).map((car) => [car.x1 - car.x0, car.y1 - car.y0].sort((a, b) => b - a));
  for (const [long, wide] of sides(1)) assert.ok(Math.abs(long - 10) < 1e-9 && Math.abs(wide - 6) < 1e-9, `${long} by ${wide}`);
  for (const [long, wide] of sides(100)) assert.ok(Math.abs(long - 0.8) < 1e-9 && Math.abs(wide - 0.8) < 1e-9, `${long} by ${wide}`);
  const centres = (scale: number) => carsAt(city, 12, 14, scale).map((car) => [Math.round((car.x0 + car.x1) * 500), Math.round((car.y0 + car.y1) * 500)]);
  assert.deepEqual(centres(1), centres(100));
});
