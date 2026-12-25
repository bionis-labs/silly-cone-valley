import { clamp } from "./colour.ts";
import type { Desk, FloorView, StateKind } from "./floormodel.ts";
import { animates, phaseOf, poseFor } from "./floorpose.ts";
import { roomLabel, type Pack } from "./pack.ts";
import { project, SQUASH, type Camera, type Layout } from "./floorscene.ts";

export const PAN_MS = 240;
export const MAX_GLOWS = 8;

export type Arrival = { personaId: string; kind: "needs_you" | "coned_off" };

export const kindsOf = (view: FloorView): Map<string, StateKind> => new Map(view.desks.map((desk) => [desk.personaId, desk.state.kind]));

export function arrivalsOf(before: ReadonlyMap<string, StateKind> | null, view: FloorView): Arrival[] {
  if (before === null) return [];
  return view.desks.flatMap((desk) => {
    const kind = desk.state.kind;
    return (kind === "needs_you" || kind === "coned_off") && before.get(desk.personaId) !== kind ? [{ personaId: desk.personaId, kind }] : [];
  });
}

const nobody: ReadonlySet<string> = new Set();

export const animating = (view: FloorView, still: { has: (id: string) => boolean } = nobody): boolean => view.desks.some((desk) => desk.at !== null && animates(desk.state.kind) && !still.has(desk.personaId));

export function frameKey(view: FloorView, pack: Pack, tick: number, still: { has: (id: string) => boolean } = nobody): string {
  const poses: string[] = [];
  let sparkling = false;
  for (const desk of view.desks) {
    const kind = desk.state.kind;
    if (desk.at === null || !animates(kind) || still.has(desk.personaId)) continue;
    poses.push(poseFor(kind, pack.art.states[kind].pose, phaseOf(pack, desk.seat), tick));
    sparkling ||= kind === "done";
  }
  return sparkling ? `${poses.join(",")}|${tick}` : poses.join(",");
}

export const loopWanted = (on: { motion: boolean; animating: boolean; walking: boolean; visible: boolean }): boolean => on.motion && (on.animating || on.walking) && on.visible;

export const walkText = (pack: Pack, desk: Desk): string => `Walking to ${desk.atWarRoom ? `the ${roomLabel(pack, desk.room)}` : "their desk"}`;

export const motionOn = (preferred: boolean, reduced: boolean): boolean => preferred && !reduced;

const easeOut = (t: number): number => 1 - (1 - t) ** 3;

export const glideMix = (elapsed: number): number => (elapsed >= PAN_MS ? 1 : easeOut(clamp(elapsed / PAN_MS, 0, 1)));

export function cameraAt(from: Camera, to: Camera, elapsed: number): Camera {
  if (elapsed >= PAN_MS) return to;
  const e = glideMix(elapsed);
  return { x: from.x + (to.x - from.x) * e, y: from.y + (to.y - from.y) * e, k: from.k + (to.k - from.k) * e, r: from.r + (to.r - from.r) * e };
}

export const GLOW_SIZE = 100;

export function glowAt(layout: Layout, at: [number, number]): { x: number; y: number; sx: number; sy: number } {
  const [x, y] = project(layout, at[0] + 1, at[1] + 0.1);
  return { x, y, sx: (2 * layout.scale * 2.05) / GLOW_SIZE, sy: (2 * layout.scale * 1.4 * SQUASH) / GLOW_SIZE };
}
