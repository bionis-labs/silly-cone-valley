import { entranceOf } from "./floorcast.ts";
import type { Rng } from "./flooridle.ts";
import type { PetPose } from "./floorpet.ts";
import type { Facing, PathFinder, Waypoint } from "./floorpath.ts";
import type { Walking } from "./floorwalker.ts";
import { PROP_BASE } from "./floorprops.ts";
import { CELL, type Walk } from "./floorwalk.ts";
import { roomLabel, type Pack, type RoomId } from "./pack.ts";

export const SLEEP_MIN = 120;
export const SLEEP_MAX = 300;
export const VISIT_MIN = 20;
export const VISIT_MAX = 90;
export const VISITS_MAX = 2;
export const PETTED_SECONDS = 2;
export const SPOT_PITCH = 1.5;
export const DESK_END = 1.75;
export const STAND_OUT = 2.4;
export const DESK_Z = PROP_BASE;
export const ROAMING: readonly RoomId[] = ["stealth-garage", "conjoined-triangles", "soft-serve"];
export const NAPPING: RoomId = "conjoined-triangles";

export type PetDesk = { id: string; name: string; at: readonly [number, number]; since: number | null };
export type Place = { id: string; at: Waypoint; z: number; facing: Facing; stand: Waypoint; here: string; to: string; owner: string | null };
export type Ground = { spots: readonly Place[]; nap: Place | null; stand: (seat: readonly [number, number]) => Waypoint | null };
export type Phase =
  | { phase: "rest"; place: Place; pose: PetPose; sleeping: boolean; until: number; visits: number }
  | { phase: "go"; place: Place; sleeping: boolean; visits: number };
export type PetState = Phase | { phase: "pet"; then: Phase; until: number };
export type PetFrame = { pos: Waypoint; z: number; facing: Facing; heading?: number; pose: PetPose; petted: boolean };

const between = (rng: Rng, low: number, high: number): number => low + rng() * (high - low);

const reachedAt = (walk: Walk, point: Waypoint): boolean => {
  const i = Math.floor(point[0] / CELL);
  const j = Math.floor(point[1] / CELL);
  const { nx, ny } = walk.grid;
  return i >= 0 && j >= 0 && i < nx && j < ny && walk.reached[j * nx + i] === 1 && walk.grid.free[j * nx + i] === 1;
};

const floorPlace = (id: string, at: Waypoint, label: string): Place => ({ id, at, z: 0, facing: 0, stand: at, here: `in the ${label}`, to: `the ${label}`, owner: null });

function spotsIn(pack: Pack, walk: Walk, id: RoomId): Place[] {
  const { rect } = pack.rooms.find((room) => room.id === id)!;
  const label = roomLabel(pack, id);
  const out: Place[] = [];
  for (let y = rect.y + SPOT_PITCH / 2; y < rect.y + rect.h; y += SPOT_PITCH) {
    for (let x = rect.x + SPOT_PITCH / 2; x < rect.x + rect.w; x += SPOT_PITCH) if (reachedAt(walk, [x, y])) out.push(floorPlace(`${id}:${x.toFixed(2)},${y.toFixed(2)}`, [x, y], label));
  }
  return out;
}

export function groundOf(pack: Pack, walk: Walk, finder: Pick<PathFinder, "snap" | "approachOf">): Ground {
  const entrance = entranceOf(pack);
  const inward: Waypoint = [entrance.place[0] + (entrance.inward === 3 ? 1.5 : entrance.inward === 1 ? -1.5 : 0), entrance.place[1] + (entrance.inward === 0 ? 1.5 : entrance.inward === 2 ? -1.5 : 0)];
  const door = reachedAt(walk, inward) ? [floorPlace("entrance", inward, "entrance")] : [];
  const spots = [...ROAMING.flatMap((id) => spotsIn(pack, walk, id)), ...door];
  const lounge = pack.rooms.find((room) => room.id === NAPPING)!.rect;
  const middle: Waypoint = [lounge.x + lounge.w / 2, lounge.y + lounge.h / 2];
  const nearest = spots.filter((spot) => spot.id.startsWith(`${NAPPING}:`)).sort((a, b) => Math.hypot(a.at[0] - middle[0], a.at[1] - middle[1]) - Math.hypot(b.at[0] - middle[0], b.at[1] - middle[1]) || (a.id < b.id ? -1 : 1))[0];
  const stand = (seat: readonly [number, number]): Waypoint | null => {
    for (const candidate of [[seat[0] + STAND_OUT, seat[1] + 0.5], [seat[0] + STAND_OUT, seat[1] - 0.3]] as const) {
      const snapped = finder.snap(candidate, 0.5);
      if (snapped !== null && reachedAt(walk, snapped)) return snapped;
    }
    const chair = finder.approachOf([seat[0] + 1, seat[1] - 0.5], 0);
    return chair !== null && reachedAt(walk, chair) ? chair : null;
  };
  return { spots, nap: nearest === undefined ? null : { ...nearest, id: "nap", here: nearest.here }, stand };
}

export function deskPlace(desk: PetDesk, ground: Ground): Place | null {
  const stand = ground.stand(desk.at);
  if (stand === null) return null;
  const owner = isolated(desk.name);
  return { id: `desk:${desk.id}`, at: [desk.at[0] + DESK_END, desk.at[1] + 0.5], z: DESK_Z, facing: 0, stand, here: `at ${owner}'s desk`, to: `${owner}'s desk`, owner: desk.id };
}

const isolated = (name: string): string => `\u2068${name.replace(/[\u202A-\u202E\u2066-\u2069\u200E\u200F\u061C]/g, "")}\u2069`;

const bySince = (a: PetDesk, b: PetDesk): number => (a.since === b.since ? (a.id < b.id ? -1 : a.id > b.id ? 1 : 0) : a.since === null ? 1 : b.since === null ? -1 : a.since - b.since);

export function sleepPlace(desks: readonly PetDesk[], ground: Ground, current: Place | null): Place | null {
  const kept = current === null ? undefined : desks.find((desk) => `desk:${desk.id}` === current.id);
  if (kept !== undefined) return deskPlace(kept, ground) ?? ground.nap;
  for (const desk of [...desks].sort(bySince)) {
    const place = deskPlace(desk, ground);
    if (place !== null) return place;
  }
  return ground.nap;
}

const restAt = (place: Place, pose: PetPose, sleeping: boolean, visits: number, now: number, rng: Rng): Phase => ({ phase: "rest", place, pose, sleeping, until: now + (sleeping ? between(rng, SLEEP_MIN, SLEEP_MAX) : between(rng, VISIT_MIN, VISIT_MAX)), visits });

export function begin(desks: readonly PetDesk[], ground: Ground, now: number, rng: Rng): PetState | null {
  const place = sleepPlace(desks, ground, null);
  return place === null ? null : restAt(place, "sleep", true, 0, now, rng);
}

const baseOf = (state: PetState): Phase => (state.phase === "pet" ? state.then : state);

const placeOf = (state: PetState): Place => baseOf(state).place;

const stillValid = (place: Place, desks: readonly PetDesk[], ground: Ground): boolean => (place.owner === null ? sleepPlace(desks, ground, null)?.id === place.id : desks.some((desk) => desk.id === place.owner));

function pickSpot(ground: Ground, from: Place, rng: Rng): Place | null {
  const free = ground.spots.filter((spot) => spot.id !== from.id);
  return free.length === 0 ? null : free[Math.min(free.length - 1, Math.floor(rng() * free.length))];
}

function leave(phase: Phase, desks: readonly PetDesk[], ground: Ground, rng: Rng): Phase {
  const visits = phase.sleeping ? 1 + Math.floor(rng() * VISITS_MAX) : phase.visits;
  const spot = visits > 0 ? pickSpot(ground, phase.place, rng) : null;
  if (spot !== null) return { phase: "go", place: spot, sleeping: false, visits: visits - 1 };
  return { phase: "go", place: sleepPlace(desks, ground, null) ?? phase.place, sleeping: true, visits: 0 };
}

export function stepPet(state: PetState, now: number, desks: readonly PetDesk[], ground: Ground, rng: Rng): PetState {
  if (state.phase === "pet") return now >= state.until ? stepPet(state.then, now, desks, ground, rng) : state;
  if (state.sleeping && !stillValid(state.place, desks, ground)) {
    const home = sleepPlace(desks, ground, null);
    return home === null || home.id === state.place.id ? state : { phase: "go", place: home, sleeping: true, visits: 0 };
  }
  if (state.phase === "rest" && now >= state.until) return leave(state, desks, ground, rng);
  if (state.sleeping && state.place.owner !== null) {
    const owner = desks.find((desk) => `desk:${desk.id}` === state.place.id);
    const place = owner === undefined ? null : deskPlace(owner, ground);
    if (place !== null && place.here !== state.place.here) return { ...state, place };
  }
  return state;
}

export function arrive(state: PetState, now: number, rng: Rng): PetState {
  if (state.phase === "pet") return { ...state, then: arrive(state.then, now, rng) as Phase };
  if (state.phase !== "go") return state;
  const pose: PetPose = state.sleeping ? "sleep" : rng() < 0.7 ? "sit" : "stand";
  return restAt(state.place, pose, state.sleeping, state.visits, now, rng);
}

export const pat = (state: PetState, now: number): PetState => (state.phase === "pet" ? state : { phase: "pet", then: state, until: now + PETTED_SECONDS });

export const deadlineOf = (state: PetState): number | null => (state.phase === "pet" ? state.until : state.phase === "rest" ? state.until : null);

export const goingOf = (state: PetState): Place | null => (baseOf(state).phase === "go" ? placeOf(state) : null);

export const settledOf = (state: PetState): boolean => state.phase === "rest";

export const sleepingOf = (state: PetState): boolean => baseOf(state).sleeping;

export const pettedOf = (state: PetState): boolean => state.phase === "pet";

export function frameOf(state: PetState, walking: Walking | undefined, last: Waypoint): PetFrame {
  const phase = baseOf(state);
  const petted = state.phase === "pet";
  if (phase.phase === "rest") return { pos: phase.place.at, z: phase.place.z, facing: phase.place.facing, pose: petted ? "petted" : phase.pose, petted };
  const pos = walking?.pos ?? last;
  const heading = walking?.heading;
  const stand = { pos, z: 0, facing: (walking?.facing ?? 0) as Facing, ...(heading === undefined ? {} : { heading }) };
  return { ...stand, pose: petted ? "petted" : walking?.pose === "walk1" ? "walk1" : walking?.pose === "walk0" ? "walk0" : "stand", petted };
}

export function wordsOf(state: PetState): string {
  if (state.phase === "pet") return "purring";
  if (state.phase === "go") return `walking to ${state.place.to}`;
  return state.pose === "sleep" ? `asleep ${state.place.here}` : state.pose === "sit" ? `sitting ${state.place.here}` : `standing ${state.place.here}`;
}

export function restingWords(desks: readonly PetDesk[], ground: Ground): string {
  const place = sleepPlace(desks, ground, null);
  return place === null ? "" : `asleep ${place.here}`;
}
