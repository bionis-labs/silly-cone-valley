import assert from "node:assert/strict";
import { test } from "node:test";

import { centreOn, clampCam, fitCam, fitScale, LEGIBLE, panBy, unproject, viewOf, zoomable, zoomAt, ZOOM_MAX } from "./dungeoncamera.ts";

const grid = { cols: 100, rows: 40 };

test("the fit scale puts the whole map in the stage", () => {
  assert.equal(fitScale(grid, 1000, 1000), 10);
  assert.equal(fitScale(grid, 1000, 200), 5);
});

test("a map that is already legible at the fit offers no pan or zoom", () => {
  assert.equal(zoomable(grid, 1000, 1000), false);
  assert.equal(zoomable(grid, 600, 1000), true);
  assert.ok(LEGIBLE > fitScale(grid, 600, 1000));
  const cam = zoomAt(grid, 1000, 1000, fitCam(grid), 2, 300, 300);
  assert.deepEqual(cam, fitCam(grid));
});

test("zooming keeps the point under the pointer still and never goes below the fit", () => {
  const cam = fitCam(grid);
  const before = unproject(viewOf(grid, 600, 300, cam), 450, 100);
  const zoomed = zoomAt(grid, 600, 300, cam, 3, 450, 100);
  assert.ok(zoomed.k > 1);
  const after = unproject(viewOf(grid, 600, 300, zoomed), 450, 100);
  assert.ok(Math.abs(before[0] - after[0]) < 1e-6 && Math.abs(before[1] - after[1]) < 1e-6);
  assert.deepEqual(zoomAt(grid, 600, 300, zoomed, 0.01, 300, 150), fitCam(grid));
  assert.equal(zoomAt(grid, 600, 300, zoomed, 1000, 300, 150).k, ZOOM_MAX);
});

test("a pan stays inside the map", () => {
  const zoomed = zoomAt(grid, 600, 300, fitCam(grid), 4, 300, 150);
  const dragged = panBy(grid, 600, 300, zoomed, 100000, 100000);
  const view = viewOf(grid, 600, 300, dragged);
  assert.ok(Math.abs(view.ox) < 1e-6 && Math.abs(view.oy) < 1e-6);
  const far = panBy(grid, 600, 300, zoomed, -100000, -100000);
  const end = viewOf(grid, 600, 300, far);
  assert.ok(Math.abs(end.ox + grid.cols * end.s - 600) < 1e-6 && Math.abs(end.oy + grid.rows * end.s - 300) < 1e-6);
});

test("centring on a room moves the camera there", () => {
  const zoomed = zoomAt(grid, 600, 300, fitCam(grid), 4, 300, 150);
  const cam = centreOn(grid, 600, 300, zoomed, 80, 20);
  assert.ok(Math.abs(cam.x - 80) < 20);
  assert.deepEqual(clampCam(grid, 600, 300, { k: 0.2, x: 1, y: 1 }), fitCam(grid));
});
