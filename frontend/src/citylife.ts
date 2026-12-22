import type { City } from "./citymodel.ts";
import { hash32 } from "./cityshape.ts";

export type Car = { x0: number; y0: number; x1: number; y1: number; tone: number; warm: boolean };
type Lane = { x0: number; y0: number; x1: number; y1: number; length: number; seed: number };

export const CAR_SPEED = 2.4;
export const MAX_CARS = 14;
const CAR_SIZE = 0.8;
const QUIET_CARS = 3;
const CARS_PER_WORKER = 2;
const SPREAD = (Math.sqrt(5) - 1) / 2;

const lanes = new WeakMap<City, Lane[]>();

export function lanesOf(city: City): Lane[] {
  const known = lanes.get(city);
  if (known !== undefined) return known;
  const found: Lane[] = [];
  for (const district of city.districts) {
    if (district.depth > 2 || district.files === 0) continue;
    const r = district.rect;
    if (r.w < 10 || r.d < 10) continue;
    const length = 2 * (r.w + r.d + 2);
    found.push({ x0: r.x - 0.5, y0: r.y - 0.5, x1: r.x + r.w + 0.5, y1: r.y + r.d + 0.5, length, seed: hash32(district.path) });
  }
  found.sort((a, b) => a.seed - b.seed);
  const kept = found.slice(0, MAX_CARS);
  lanes.set(city, kept);
  return kept;
}

function along(lane: Lane, travelled: number): [number, number] {
  const w = lane.x1 - lane.x0;
  const d = lane.y1 - lane.y0;
  let u = ((travelled % lane.length) + lane.length) % lane.length;
  if (u < w) return [lane.x0 + u, lane.y0];
  u -= w;
  if (u < d) return [lane.x1, lane.y0 + u];
  u -= d;
  if (u < w) return [lane.x1 - u, lane.y1];
  u -= w;
  return [lane.x0, lane.y1 - u];
}

export const carCount = (working: number, lanes: number): number => (lanes === 0 ? 0 : Math.min(MAX_CARS, QUIET_CARS + CARS_PER_WORKER * working));

export function carsAt(city: City, seconds: number, count: number): Car[] {
  const roads = lanesOf(city);
  return Array.from({ length: roads.length === 0 ? 0 : count }, (_, i) => {
    const lane = roads[i % roads.length];
    const turn = Math.floor(i / roads.length);
    const [x, y] = along(lane, seconds * CAR_SPEED + (((lane.seed % 1000) / 1000 + turn * SPREAD) % 1) * lane.length);
    const half = CAR_SIZE / 2;
    return { x0: x - half, y0: y - half, x1: x + half, y1: y + half, tone: (lane.seed >>> 4) + turn, warm: ((lane.seed >>> 9) + turn) % 5 === 0 };
  });
}
