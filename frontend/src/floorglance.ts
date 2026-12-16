import type { Show } from "./floorcelebrate.ts";
import type { Desk, FloorView } from "./floormodel.ts";
import { SIREN_SIZE } from "./floorfxdraw.ts";
import { SIZES } from "./floormodels.ts";
import { facingOf, type Facing, type Waypoint } from "./floorpath.ts";
import { figureFoot, footOf, rectOf, type Scene, type SceneObject } from "./floorscene.ts";
import type { Pack, RoomId } from "./pack.ts";
import type { Pose } from "./voxel.js";

export const GLANCE_RADIUS = 16;
export const MAX_GLANCERS = 8;
export const SIREN_RADIUS = 9;
export const MAX_LOOKERS = 3;
export const CHEER_FLIP_MS = 500;
export const CHEER_ROOMS: readonly RoomId[] = ["pitch-deck", "stealth-garage"];
export const DESK_TOP = 6;

export const figureSpot = (at: readonly [number, number]): Waypoint => [at[0] + 1, at[1] - 0.5];
export const sirenSpot = (at: readonly [number, number]): Waypoint => [at[0] + 2.3, at[1] + 0.7];

export const cheerPose = (age: number, phase: number): Pose => ((Math.floor(age / CHEER_FLIP_MS) + phase) & 1 ? "done1" : "done0");

const sitting = (desk: Desk, busy: ReadonlySet<string>): desk is Desk & { at: [number, number] } => desk.at !== null && !desk.atWarRoom && !busy.has(desk.personaId);

const byDistance = (a: { id: string; distance: number }, b: { id: string; distance: number }): number => a.distance - b.distance || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0);

function nearest(view: FloorView, busy: ReadonlySet<string>, target: Waypoint, radius: number, limit: number, wanted: (desk: Desk) => boolean): Map<string, Facing> {
  return new Map(
    view.desks
      .flatMap((desk) => {
        if (!sitting(desk, busy) || !wanted(desk)) return [];
        const spot = figureSpot(desk.at);
        const distance = Math.hypot(spot[0] - target[0], spot[1] - target[1]);
        return distance <= radius ? [{ id: desk.personaId, distance, facing: facingOf(spot, target) }] : [];
      })
      .sort(byDistance)
      .slice(0, limit)
      .map(({ id, facing }) => [id, facing] as const),
  );
}

export const fishbowlCentre = (pack: Pack): Waypoint => {
  const { x, y, w, h } = rectOf(pack, "fishbowl");
  return [x + w / 2, y + h / 2];
};

export function glancers(view: FloorView, pack: Pack, away: ReadonlySet<string>, busy: ReadonlySet<string>): Map<string, Facing> {
  return nearest(view, busy, fishbowlCentre(pack), GLANCE_RADIUS, MAX_GLANCERS, (desk) => desk.room === "stealth-garage" && !away.has(desk.personaId) && !asksForAttention(desk));
}

export function lookers(view: FloorView, spot: Waypoint, subject: string, busy: ReadonlySet<string>): Map<string, Facing> {
  return nearest(view, busy, spot, SIREN_RADIUS, MAX_LOOKERS, (desk) => desk.personaId !== subject);
}

const asksForAttention = (desk: Desk): boolean => desk.state.kind === "needs_you" || desk.state.kind === "coned_off";

export const cheerers = (view: FloorView, busy: ReadonlySet<string>): Set<string> =>
  new Set(view.desks.filter((desk) => sitting(desk, busy) && desk.room !== null && CHEER_ROOMS.includes(desk.room) && !asksForAttention(desk)).map((desk) => desk.personaId));

export type SirenAt = { id: string; personaId: string; at: Waypoint; zb: number };

export type Plan = { turns: ReadonlyMap<string, Facing>; cheer: ReadonlySet<string>; sirens: SirenAt[]; notices: Waypoint[]; touched: ReadonlySet<string>; age: number };

export const quiet: Plan = { turns: new Map(), cheer: new Set(), sirens: [], notices: [], touched: new Set(), age: 0 };

export function planFx(pack: Pack, view: FloorView, show: Show, busy: ReadonlySet<string>): Plan {
  const turns = new Map<string, Facing>();
  const notices: Waypoint[] = [];
  const sirens: SirenAt[] = [];
  if (show.heads !== null) {
    for (const [id, facing] of glancers(view, pack, new Set(show.heads.away), busy)) {
      turns.set(id, facing);
      const desk = view.desks.find((candidate) => candidate.personaId === id);
      if (desk !== undefined && desk.at !== null) notices.push(figureSpot(desk.at));
    }
  }
  for (const siren of show.sirens) {
    const desk = view.desks.find((candidate) => candidate.personaId === siren.personaId);
    if (desk === undefined || desk.at === null || desk.atWarRoom) continue;
    const at = sirenSpot(desk.at);
    sirens.push({ id: siren.id, personaId: siren.personaId, at, zb: desk.state.kind === "coned_off" ? DESK_TOP + SIZES.cone[2] : DESK_TOP });
    for (const [id, facing] of lookers(view, at, siren.personaId, busy)) turns.set(id, facing);
  }
  const cheer = show.ship === null ? new Set<string>() : cheerers(view, busy);
  return { turns, cheer, sirens, notices, touched: new Set([...turns.keys(), ...cheer]), age: show.ship?.age ?? 0 };
}

export const planned = (plan: Plan): boolean => plan.turns.size > 0 || plan.cheer.size > 0 || plan.sirens.length > 0;

export function withEffects(scene: Scene, plan: Plan): Scene {
  if (!planned(plan)) return scene;
  const objects = scene.objects.map((object): SceneObject => {
    if (object.kind !== "figure" || object.personaId === null) return object;
    const facing = plan.turns.get(object.personaId);
    const cheering = plan.cheer.has(object.personaId);
    if (facing === undefined && !cheering) return object;
    return {
      ...object,
      ...(facing === undefined ? {} : { facing, foot: figureFoot(object.x, object.y, facing) }),
      ...(cheering ? { state: null, pose: cheerPose(plan.age, object.phase) } : {}),
    };
  });
  const lamps = plan.sirens.map(({ at: [x, y], zb }): SceneObject => ({ kind: "siren", x, y, zb, kx: x, ky: y, bias: 0.9, foot: footOf(x, y, SIREN_SIZE[0], SIREN_SIZE[1]), low: zb, high: zb + SIREN_SIZE[2] }));
  return { ...scene, objects: [...objects, ...lamps] };
}
