import assert from "node:assert/strict";
import { test } from "node:test";

import { clientOrigin, deskAt, deskCentre, deskCorners, figureAt, unproject } from "./floorgrab.ts";
import { FIGURE_HEIGHT, fitCamera, layoutOf, planOf, project } from "./floorscene.ts";
import { showPack } from "./pack.ts";

const plan = planOf(showPack);
const layoutAt = (r: number, k = 1) => layoutOf(plan, 1000, 700, { ...fitCamera(plan, r), k });

test("unproject is the inverse of project on the floor at every quarter turn and zoom", () => {
  for (const r of [0, 1, 2, 3]) {
    for (const k of [1, 2.2]) {
      const layout = layoutAt(r, k);
      for (const [x, y] of [[3, 4], [20.5, 13.1], [30, 2], [1, 26]]) {
        const [px, py] = project(layout, x, y);
        const [ux, uy] = unproject(layout, px, py);
        assert.ok(Math.abs(ux - x) < 1e-9 && Math.abs(uy - y) < 1e-9, `r${r} k${k} ${x},${y} came back as ${ux},${uy}`);
      }
    }
  }
});

test("every desk finds itself from its centre and from the corners of its slot, at every rotation, and nothing else does", () => {
  for (const r of [0, 1, 2, 3]) {
    const layout = layoutAt(r);
    for (const desk of showPack.desks) {
      const [cx, cy] = deskCentre(desk);
      assert.equal(deskAt(showPack, cx, cy)?.id, desk.id);
      for (const [px, py] of deskCorners(layout, desk)) {
        const [x, y] = unproject(layout, px, py);
        assert.equal(deskAt(showPack, (x + cx) / 2, (y + cy) / 2)?.id, desk.id, `${desk.id} at r${r}`);
      }
    }
  }
  assert.equal(deskAt(showPack, 5, 5), null);
  assert.equal(deskAt(showPack, 12.5, 6.1), null, "the aisle between two bullpen rows is no desk");
});

test("the mark of a desk is the desk and its chair: two tiles across and two deep, in the projected corners", () => {
  const layout = layoutAt(0);
  const desk = showPack.desks[1];
  const corners = deskCorners(layout, desk);
  const [x0, y0] = project(layout, desk.at[0], desk.at[1] - 1);
  const [x1, y1] = project(layout, desk.at[0] + 2, desk.at[1] + 1);
  assert.deepEqual(corners[0].map(Math.round), [x0, y0].map(Math.round));
  assert.deepEqual(corners[2].map(Math.round), [x1, y1].map(Math.round));
});

test("a figure is found by its body, the front one wins where two overlap, and the empty floor finds nobody", () => {
  const layout = layoutAt(0, 2);
  const standing = [
    { id: "back", x: 14, y: 8.5 },
    { id: "front", x: 14, y: 8.9 },
  ];
  const [fx, feet] = project(layout, 14, 8.9);
  const [, head] = project(layout, 14, 8.9, FIGURE_HEIGHT);
  assert.equal(figureAt(layout, standing, fx, (feet + head) / 2), "front");
  assert.equal(figureAt(layout, standing, fx, head - 30), null);
  assert.equal(figureAt(layout, standing, fx + 200, feet), null);
  assert.equal(figureAt(layout, [], fx, feet), null);
});

test("the stage's origin is where its content starts: the corner of its box plus its border", () => {
  assert.deepEqual(clientOrigin({ getBoundingClientRect: () => ({ left: 241, top: 111.5 }), clientLeft: 1, clientTop: 2 }), { x: 242, y: 113.5 });
});
