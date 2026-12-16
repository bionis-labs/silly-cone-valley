import { clamp } from "./colour.ts";

export type Grid = { cols: number; rows: number };
export type Cam = { k: number; x: number; y: number };
export type View = { s: number; ox: number; oy: number };

export const ZOOM_MAX = 8;
export const LEGIBLE = 7;

export const fitScale = (grid: Grid, w: number, h: number): number => Math.max(0.5, Math.min(w / grid.cols, h / grid.rows));

export const zoomable = (grid: Grid, w: number, h: number): boolean => fitScale(grid, w, h) < LEGIBLE;

export const fitCam = (grid: Grid): Cam => ({ k: 1, x: grid.cols / 2, y: grid.rows / 2 });

export function viewOf(grid: Grid, w: number, h: number, cam: Cam): View {
  const s = fitScale(grid, w, h) * cam.k;
  return { s, ox: w / 2 - cam.x * s, oy: h / 2 - cam.y * s };
}

function within(centre: number, extent: number, span: number): number {
  const half = span / 2;
  return extent <= span ? extent / 2 : clamp(centre, half, extent - half);
}

export function clampCam(grid: Grid, w: number, h: number, cam: Cam): Cam {
  const k = clamp(cam.k, 1, ZOOM_MAX);
  if (k <= 1 || !zoomable(grid, w, h)) return fitCam(grid);
  const s = fitScale(grid, w, h) * k;
  return { k, x: within(cam.x, grid.cols, w / s), y: within(cam.y, grid.rows, h / s) };
}

export const unproject = (view: View, px: number, py: number): [number, number] => [(px - view.ox) / view.s, (py - view.oy) / view.s];

export function zoomAt(grid: Grid, w: number, h: number, cam: Cam, factor: number, px: number, py: number): Cam {
  const [bx, by] = unproject(viewOf(grid, w, h, cam), px, py);
  const next = { ...cam, k: clamp(cam.k * factor, 1, ZOOM_MAX) };
  const [ax, ay] = unproject(viewOf(grid, w, h, next), px, py);
  return clampCam(grid, w, h, { ...next, x: next.x + bx - ax, y: next.y + by - ay });
}

export function panBy(grid: Grid, w: number, h: number, cam: Cam, dx: number, dy: number): Cam {
  const s = fitScale(grid, w, h) * cam.k;
  return clampCam(grid, w, h, { ...cam, x: cam.x - dx / s, y: cam.y - dy / s });
}

export const centreOn = (grid: Grid, w: number, h: number, cam: Cam, x: number, y: number): Cam => clampCam(grid, w, h, { ...cam, x, y });
