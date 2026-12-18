import type { Facing, Waypoint } from "./floorpath.ts";
import type { Target } from "./floorwalker.ts";
import type { LeisureSpot } from "./pack.ts";
import type { Pose } from "./voxel.js";

export const IDLE_MIN = 45;
export const IDLE_MAX = 150;
export const STAY_MIN = 30;
export const STAY_MAX = 120;
export const PLAY_TICKS = 4;
export const LONE_WAIT = 45;
export const PULL = 3;
export const FRIDAY_PULL = 3;
export const FRIDAY = 5;

export const isFriday = (ms: number): boolean => new Date(ms).getDay() === FRIDAY;

export type Rng = () => number;
export type Entry =
  | { phase: "waiting"; at: number; back: boolean }
  | { phase: "going"; spot: string; stay: number }
  | { phase: "there"; spot: string; until: number };
export type Life = ReadonlyMap<string, Entry>;
export type Person = { id: string; idle: boolean };
export type Away = { spot: LeisureSpot; there: boolean };
export type Rest = { pos: Waypoint; facing: Facing; pose: Pose };

export const calm: Life = new Map();

export function seeded(seed: number): Rng {
  let state = seed >>> 0;
  return () => {
    state = (state + 0x6d2b79f5) >>> 0;
    let t = state;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

const between = (rng: Rng, low: number, high: number): number => low + rng() * (high - low);

const waiting = (now: number, rng: Rng, back = false): Entry => ({ phase: "waiting", at: now + between(rng, IDLE_MIN, IDLE_MAX), back });

const spotOf = (entry: Entry): string | null => (entry.phase === "waiting" ? null : entry.spot);

const sameEntry = (a: Entry | undefined, b: Entry | undefined): boolean => a !== undefined && b !== undefined && JSON.stringify(a) === JSON.stringify(b);

const sameLife = (a: Life, b: Life): boolean => a.size === b.size && [...a].every(([id, entry]) => sameEntry(entry, b.get(id)));

const pullOf = (spot: LeisureSpot, alone: boolean, friday: boolean): number => (spot.circle !== undefined ? (alone ? PULL : 1) : friday && spot.activity === "play" ? FRIDAY_PULL : 1);

function pickFrom(spots: readonly LeisureSpot[], taken: ReadonlySet<string>, closed: boolean, friday: boolean): LeisureSpot[] {
  const free = spots.filter((spot) => !taken.has(spot.id) && !(closed && spot.circle !== undefined));
  const alone = !closed && spots.filter((spot) => spot.circle !== undefined && taken.has(spot.id)).length === 1;
  return free.flatMap((spot) => Array.from({ length: pullOf(spot, alone, friday) }, () => spot));
}

export function stepLife(life: Life, now: number, people: readonly Person[], spots: readonly LeisureSpot[], rng: Rng, closed = false, friday = false): Life {
  const sorted = [...people].sort((a, b) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));
  const next = new Map<string, Entry>();
  const taken = new Set<string>();
  for (const { id, idle } of sorted) {
    const entry = life.get(id);
    const spot = idle && entry !== undefined ? spotOf(entry) : null;
    if (spot !== null) taken.add(spot);
  }
  for (const { id, idle } of sorted) {
    if (!idle) continue;
    const entry = life.get(id);
    if (entry === undefined) next.set(id, waiting(now, rng));
    else if (entry.phase === "going") next.set(id, entry);
    else if (entry.phase === "there") next.set(id, now >= entry.until ? waiting(now, rng, true) : entry);
    else if (now < entry.at) next.set(id, entry);
    else {
      const free = pickFrom(spots, taken, closed, friday);
      if (free.length === 0) next.set(id, waiting(now, rng));
      else {
        const spot = free[Math.min(free.length - 1, Math.floor(rng() * free.length))];
        taken.add(spot.id);
        next.set(id, { phase: "going", spot: spot.id, stay: between(rng, STAY_MIN, STAY_MAX) });
      }
    }
  }
  return sameLife(life, next) ? life : next;
}

export function dispatch(life: Life, id: string, spot: string, rng: Rng): Life {
  const next = new Map(life);
  next.set(id, { phase: "going", spot, stay: between(rng, STAY_MIN, STAY_MAX) });
  return next;
}

export function arrive(life: Life, arrived: ReadonlySet<string>, now: number): Life {
  let next: Map<string, Entry> | null = null;
  for (const [id, entry] of life) {
    if (entry.phase !== "going" || !arrived.has(id)) continue;
    next ??= new Map(life);
    next.set(id, { phase: "there", spot: entry.spot, until: now + entry.stay });
  }
  return next ?? life;
}

export function capLone(life: Life, arrived: ReadonlySet<string>, spots: readonly LeisureSpot[], now: number): Life {
  const here = [...circleOf(awayOf(life, spots)).keys()];
  if (here.length !== 1 || !arrived.has(here[0])) return life;
  const entry = life.get(here[0]);
  return entry?.phase === "there" && entry.until > now + LONE_WAIT ? stayUntil(life, here, now + LONE_WAIT) : life;
}

export function release(life: Life, ids: Iterable<string>): Life {
  let next: Map<string, Entry> | null = null;
  for (const id of ids) {
    if (!life.has(id)) continue;
    next ??= new Map(life);
    next.delete(id);
  }
  return next ?? life;
}

export function stayUntil(life: Life, ids: Iterable<string>, until: number): Life {
  let next: Map<string, Entry> | null = null;
  for (const id of ids) {
    const entry = life.get(id);
    if (entry === undefined || entry.phase !== "there") continue;
    next ??= new Map(life);
    next.set(id, { phase: "there", spot: entry.spot, until });
  }
  return next ?? life;
}

export function sendBack(life: Life, ids: Iterable<string>, now: number, rng: Rng): Life {
  let next: Map<string, Entry> | null = null;
  for (const id of ids) {
    if (life.get(id)?.phase !== "there") continue;
    next ??= new Map(life);
    next.set(id, waiting(now, rng, true));
  }
  return next ?? life;
}

export function wanderers(life: Life): Set<string> {
  const out = new Set<string>();
  for (const [id, entry] of life) if (entry.phase === "going" || (entry.phase === "waiting" && entry.back)) out.add(id);
  return out;
}

export function awayOf(life: Life, spots: readonly LeisureSpot[]): Map<string, Away> {
  const away = new Map<string, Away>();
  for (const [id, entry] of life) {
    if (entry.phase === "waiting") continue;
    const spot = spots.find((candidate) => candidate.id === entry.spot);
    if (spot !== undefined) away.set(id, { spot, there: entry.phase === "there" });
  }
  return away;
}

export function deadlineOf(life: Life): number | null {
  let soonest: number | null = null;
  for (const entry of life.values()) {
    const due = entry.phase === "waiting" ? entry.at : entry.phase === "there" ? entry.until : null;
    if (due !== null && (soonest === null || due < soonest)) soonest = due;
  }
  return soonest;
}

export const spotTarget = (spot: LeisureSpot): Target => ({ place: spot.at, facing: spot.facing, seated: spot.activity === "sit" || spot.activity === "nap", lounge: spot.activity === "sit" });

export function poseAt(spot: LeisureSpot, tick: number, partnered = true): Pose {
  if (spot.activity === "nap") return "sleep";
  if (spot.activity !== "play" || !partnered) return "still";
  return (Math.floor(tick / PLAY_TICKS) + (spot.facing >> 1)) & 1 ? "wave1" : "wave0";
}

const partnered = (spot: LeisureSpot, occupied: ReadonlySet<string>): boolean => spot.mate !== undefined && occupied.has(spot.mate);

const occupiedBy = (away: ReadonlyMap<string, Away>): Set<string> => new Set([...away.values()].flatMap(({ spot, there }) => (there ? [spot.id] : [])));

export function restsOf(away: ReadonlyMap<string, Away>, tick: number): Map<string, Rest> {
  const occupied = occupiedBy(away);
  const out = new Map<string, Rest>();
  for (const [id, { spot, there }] of away) if (there) out.set(id, { pos: spot.at, facing: spot.facing, pose: poseAt(spot, tick, partnered(spot, occupied)) });
  return out;
}

export function playing(away: ReadonlyMap<string, Away>): boolean {
  const occupied = occupiedBy(away);
  return [...away.values()].some(({ spot, there }) => there && spot.activity === "play" && partnered(spot, occupied));
}

// shortcut: one circle on the floor, group the people by spot.circle when a second one is added
export function circleOf(away: ReadonlyMap<string, Away>): Map<string, Waypoint> {
  const here = new Map<string, Waypoint>();
  for (const [id, { spot, there }] of away) if (there && spot.circle !== undefined) here.set(id, spot.at);
  return here;
}

export const goingText = (spot: LeisureSpot): string => `Walking to ${spot.where}`;

export const breakText = (spot: LeisureSpot): string => `Taking a break at ${spot.where}`;
