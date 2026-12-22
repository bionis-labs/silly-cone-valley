import { clamp } from "./colour.ts";
import { MARGIN, SLAB_DEPTH, SQUASH_RATIO, type City } from "./citymodel.ts";

export type CityCamera = { x: number; y: number; k: number; r: number };
export type CityLayout = { w: number; h: number; cam: CityCamera; c: number; s: number; scale: number; lift: number; shift: number };

export const CITY_ZOOM_MIN = 1;
export const CITY_ZOOM_MAX = 14;

const ISO = Math.PI / 4;
const HALF = Math.SQRT1_2;
export const LIFT = 0.866;

export function fitScale(city: City, w: number, h: number): number {
  const span = city.world.w + city.world.d + 2 * MARGIN;
  const across = span * HALF;
  const down = span * HALF * SQUASH_RATIO + (city.tallest + SLAB_DEPTH) * LIFT;
  return Math.max(0.5, Math.min((w * 0.92) / across, (h * 0.9) / down));
}

export function layoutOf(city: City, w: number, h: number, cam: CityCamera): CityLayout {
  const angle = (cam.r * Math.PI) / 2 + ISO;
  const scale = fitScale(city, w, h) * cam.k;
  const lift = scale * LIFT;
  return { w, h, cam, c: Math.cos(angle), s: Math.sin(angle), scale, lift, shift: ((city.tallest - SLAB_DEPTH) * lift) / 2 };
}

export function fitCamera(city: City, r = 0): CityCamera {
  return { x: city.world.w / 2, y: city.world.d / 2, k: 1, r };
}

export function clampCamera(city: City, cam: CityCamera): CityCamera {
  const k = clamp(cam.k, CITY_ZOOM_MIN, CITY_ZOOM_MAX);
  if (k <= CITY_ZOOM_MIN) return fitCamera(city, cam.r);
  return { x: clamp(cam.x, 0, city.world.w), y: clamp(cam.y, 0, city.world.d), k, r: cam.r };
}

export function project(layout: CityLayout, x: number, y: number, z = 0): [number, number] {
  const dx = x - layout.cam.x;
  const dy = y - layout.cam.y;
  return [layout.w / 2 + (dx * layout.c - dy * layout.s) * layout.scale, layout.h / 2 + layout.shift + (dx * layout.s + dy * layout.c) * layout.scale * SQUASH_RATIO - z * layout.lift];
}

export function unproject(layout: CityLayout, px: number, py: number): [number, number] {
  const rx = (px - layout.w / 2) / layout.scale;
  const ry = (py - layout.h / 2 - layout.shift) / (layout.scale * SQUASH_RATIO);
  return [layout.cam.x + rx * layout.c + ry * layout.s, layout.cam.y - rx * layout.s + ry * layout.c];
}

export function zoomAt(city: City, layout: CityLayout, factor: number, px: number, py: number): CityCamera {
  const [bx, by] = unproject(layout, px, py);
  const next = layoutOf(city, layout.w, layout.h, { ...layout.cam, k: clamp(layout.cam.k * factor, CITY_ZOOM_MIN, CITY_ZOOM_MAX) });
  const [ax, ay] = unproject(next, px, py);
  return clampCamera(city, { ...next.cam, x: next.cam.x + bx - ax, y: next.cam.y + by - ay });
}

export function panBy(city: City, layout: CityLayout, dx: number, dy: number): CityCamera {
  const [ax, ay] = unproject(layout, layout.w / 2, layout.h / 2);
  const [bx, by] = unproject(layout, layout.w / 2 - dx, layout.h / 2 - dy);
  return clampCamera(city, { ...layout.cam, x: layout.cam.x + (bx - ax), y: layout.cam.y + (by - ay) });
}

export const centreOn = (city: City, cam: CityCamera, x: number, y: number): CityCamera => clampCamera(city, { ...cam, x, y, k: Math.max(cam.k, 3) });
