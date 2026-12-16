import { doorsOfPack } from "./flooroffice.ts";
import { facingOf, type Facing, type Waypoint } from "./floorpath.ts";
import { placed, type Target, type WalkState } from "./floorwalker.ts";
import type { Look } from "./voxel.js";
import type { Pack } from "./pack.ts";

export type Entrance = { place: Waypoint; inward: Facing; outward: Facing };
export type Crowd = { joined: ReadonlySet<string>; left: ReadonlySet<string> };

export function entranceOf(pack: Pack): Entrance {
  const { a, b, inward: through } = doorsOfPack(pack).entrance;
  const inward = facingOf([0, 0], through);
  return { place: [(a[0] + b[0]) / 2, (a[1] + b[1]) / 2], inward, outward: ((inward + 2) % 4) as Facing };
}

export const exitTarget = (entrance: Entrance): Target => ({ place: entrance.place, facing: entrance.outward, seated: true });

export function enter(state: WalkState, id: string, entrance: Entrance): WalkState {
  const goal: Target = { place: entrance.place, facing: entrance.inward, seated: true };
  return { ...state, figures: new Map(state.figures).set(id, placed(goal)) };
}

export function crowdOf(before: ReadonlySet<string> | null, now: ReadonlySet<string>): Crowd {
  if (before === null) return { joined: new Set(), left: new Set() };
  return { joined: new Set([...now].filter((id) => !before.has(id))), left: new Set([...before].filter((id) => !now.has(id))) };
}

export function reap(state: WalkState, leaving: ReadonlySet<string>): { state: WalkState; gone: string[] } {
  const gone = [...leaving].filter((id) => {
    const figure = state.figures.get(id);
    return figure === undefined || figure.walk === null;
  });
  if (gone.length === 0) return { state, gone };
  const figures = new Map(state.figures);
  for (const id of gone) figures.delete(id);
  return { state: { ...state, figures }, gone };
}

export type Admission = { state: WalkState; ghosts: ReadonlyMap<string, Look> };

export function admit(state: WalkState, crowd: Crowd, ghosts: ReadonlyMap<string, Look>, looks: ReadonlyMap<string, Look>, held: ReadonlySet<string>, entrance: Entrance): Admission {
  const kept = new Map(ghosts);
  let next = state;
  for (const id of crowd.joined) {
    if (kept.delete(id) || next.figures.has(id) || held.has(id)) continue;
    next = enter(next, id, entrance);
  }
  for (const id of crowd.left) {
    const look = looks.get(id);
    if (look !== undefined && next.figures.has(id)) kept.set(id, look);
  }
  return { state: next, ghosts: kept };
}
