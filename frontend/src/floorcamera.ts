import { clamp } from "./colour.ts";
import { unproject } from "./floorgrab.ts";
import { FIGURE_HEIGHT, fitCamera, layoutOf, offStage, project, RAISE_MAX, RAISE_MIN, SQUASH, type Camera, type Layout, type Plan } from "./floorscene.ts";

export const ZOOM_MIN = 1;
export const ZOOM_MAX = 3.6;
export const ZOOM_STEP = 1.4;
export const WHEEL_RATE = 0.0015;
export const LINE_PIXELS = 16;
export const TURN_PIXELS = 220;

export function clampCamera(plan: Plan, cam: Camera): Camera {
  const k = clamp(cam.k, ZOOM_MIN, ZOOM_MAX);
  if (k <= ZOOM_MIN) return fitCamera(plan, cam.r);
  return { x: clamp(cam.x, 0, plan.w), y: clamp(cam.y, 0, plan.h), k, r: cam.r };
}

export const zoomCamera = (plan: Plan, cam: Camera, factor: number): Camera => clampCamera(plan, { ...cam, k: cam.k * factor });

export function zoomAt(plan: Plan, layout: Layout, factor: number, px: number, py: number): Camera {
  const next = zoomCamera(plan, layout.cam, factor);
  if (next.k <= ZOOM_MIN) return next;
  const [wx, wy] = unproject(layout, px, py);
  const moved = layoutOf(plan, layout.w, layout.h, next);
  const [qx, qy] = project(moved, wx, wy);
  return panCamera(plan, moved, px - qx, py - qy);
}

export const wheelFactor = (deltaY: number, lines: boolean): number => clamp(Math.exp(-(lines ? deltaY * LINE_PIXELS : deltaY) * WHEEL_RATE), 1 / ZOOM_STEP, ZOOM_STEP);

export const dragTurn = (from: number, dx: number): number => from + dx / TURN_PIXELS;

export const snapTurn = (r: number): number => Math.round(r);

export function panCamera(plan: Plan, layout: Layout, dx: number, dy: number): Camera {
  const across = dx / layout.scale;
  const down = dy / (layout.scale * SQUASH);
  const moveX = across * layout.c + down * layout.s;
  const moveY = -across * layout.s + down * layout.c;
  return clampCamera(plan, { ...layout.cam, x: layout.cam.x - moveX, y: layout.cam.y - moveY });
}

export const sameCamera = (a: Camera, b: Camera): boolean => a.x === b.x && a.y === b.y && a.k === b.k && a.r === b.r;

export const turnCamera = (cam: Camera, quarters: number): Camera => ({ ...cam, r: cam.r + quarters });

export const SIDEWAYS = 3;
export const BEARING_MARGIN = 0.05;

export type Bearing = 0 | typeof SIDEWAYS;

export function bearingOf(plan: Plan, w: number, h: number, was: Bearing | null = null): Bearing {
  const fit = (r: number) => layoutOf(plan, w, h, fitCamera(plan, r)).base;
  const gain = Math.min(h / w, fit(SIDEWAYS) / fit(0));
  return gain > (was === 0 ? 1 + BEARING_MARGIN : 1) ? SIDEWAYS : 0;
}

export const bearingCamera = (plan: Plan, from: number, bearing: Bearing): Camera => fitCamera(plan, bearing + 4 * Math.round((from - bearing) / 4) || 0);

export const FACES = ["top", "right", "bottom", "left"] as const;

export const degreesOf = (r: number): number => (((Math.round(r) % 4) + 4) % 4) * 90;

export const faceOf = (r: number): (typeof FACES)[number] => FACES[degreesOf(r) / 90];

const FACE_WORDS = { top: "at the top", right: "on the right", bottom: "at the bottom", left: "on the left" } as const;

export const faceText = (r: number): string => FACE_WORDS[faceOf(r)];

export function seenAt(layout: Layout, at: [number, number]): boolean {
  const [x, y] = project(layout, at[0] + 1, at[1] - 0.5, FIGURE_HEIGHT);
  return !offStage("card", x, y - RAISE_MAX, layout) && !offStage("card", x, y - RAISE_MIN, layout);
}

export const centreCamera = (plan: Plan, layout: Layout, x: number, y: number): Camera => clampCamera(plan, { ...layout.cam, x, y });

export function revealCamera(plan: Plan, layout: Layout, at: [number, number]): Camera {
  return seenAt(layout, at) ? layout.cam : centreCamera(plan, layout, at[0] + 1, at[1]);
}
