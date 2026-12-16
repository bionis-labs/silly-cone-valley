import type { Entrance } from "./floorcast.ts";
import type { Waypoint } from "./floorpath.ts";
import type { Target } from "./floorwalker.ts";

export const DRILL_STAY = 20;
export const DRILL_MAX = 8;
export const DRILL_TEXT = "Walking out for the fire drill";
export const DRILL_NOTE = " People nearby walked out for a drill.";

const GAP = 1;
const SIDE = 0.45;
const ROOM = 0.8;

export type Drill = { since: number; ids: readonly string[] };

export function startDrill(current: Drill | null, now: number, calm: readonly string[]): Drill | null {
  if (current !== null && now < current.since + DRILL_STAY) return null;
  const ids = [...calm].sort().slice(0, DRILL_MAX);
  return ids.length === 0 ? null : { since: now, ids };
}

export const drillOver = (drill: Drill, now: number): boolean => now >= drill.since + DRILL_STAY;

export const drillEnd = (drill: Drill): number => drill.since + DRILL_STAY;

export function spotsOf(entrance: Entrance, count: number): Waypoint[] {
  const [x, y] = entrance.place;
  return Array.from({ length: count }, (_, k): Waypoint => [x + ROOM + GAP * Math.floor(k / 2), y + (k % 2 === 0 ? -SIDE : SIDE)]);
}

export function drillTargets(drill: Drill | null, now: number, entrance: Entrance): ReadonlyMap<string, Target> {
  if (drill === null || drillOver(drill, now)) return new Map();
  const spots = spotsOf(entrance, drill.ids.length);
  return new Map(drill.ids.map((id, k) => [id, { place: spots[k], facing: entrance.outward, seated: false }]));
}
