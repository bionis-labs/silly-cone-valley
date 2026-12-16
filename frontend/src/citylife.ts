import type { City } from "./citymodel.ts";
import { hash32 } from "./cityshape.ts";

export type Car = { x0: number; y0: number; x1: number; y1: number; tone: number; warm: boolean };
type Lane = { x0: number; y0: number; x1: number; y1: number; length: number; cars: number; seed: number };

export const CAR_SPEED = 2.4;
export const MAX_CARS = 14;
const CAR_SIZE = 0.8;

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
    found.push({ x0: r.x - 0.5, y0: r.y - 0.5, x1: r.x + r.w + 0.5, y1: r.y + r.d + 0.5, length, cars: length > 120 ? 2 : 1, seed: hash32(district.path) });
  }
  found.sort((a, b) => a.seed - b.seed);
  let budget = MAX_CARS;
  const kept = found.filter((lane) => {
    if (budget <= 0) return false;
    budget -= lane.cars;
    return true;
  });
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

export function carsAt(city: City, seconds: number): Car[] {
  const out: Car[] = [];
  for (const lane of lanesOf(city)) {
    for (let i = 0; i < lane.cars; i++) {
      const [x, y] = along(lane, seconds * CAR_SPEED + ((lane.seed % 1000) / 1000) * lane.length + (i * lane.length) / lane.cars);
      const half = CAR_SIZE / 2;
      out.push({ x0: x - half, y0: y - half, x1: x + half, y1: y + half, tone: (lane.seed >>> 4) + i, warm: ((lane.seed >>> 9) + i) % 5 === 0 });
    }
  }
  return out;
}
