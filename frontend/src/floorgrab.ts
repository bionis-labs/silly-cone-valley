import { hangOf, type Point } from "./floorhand.ts";
import { FIGURE_HEIGHT, FOLD, inCircle, project, SQUASH, type Layout } from "./floorscene.ts";
import type { LeisureSpot, Pack, PackDesk } from "./pack.ts";

export const GRAB_SLOP = 4;
export const HOLD_MS = 500;
export const HOLD_SLOP = 8;

export const AIR_VOXELS = 5;
export const SPOT_REACH = 1.1;

const DESK_REACH_X = 1.25;
const DESK_REACH_Y = 1.3;

export const clientOrigin = (stage: { getBoundingClientRect: () => { left: number; top: number }; clientLeft: number; clientTop: number }) => {
  const { left, top } = stage.getBoundingClientRect();
  return { x: left + stage.clientLeft, y: top + stage.clientTop };
};

export function unproject(layout: Layout, px: number, py: number): [number, number] {
  const across = px - layout.w / 2;
  const down = (py - layout.h / 2 - FOLD - layout.offset) / SQUASH;
  const dx = across * layout.c + down * layout.s;
  const dy = -across * layout.s + down * layout.c;
  return [layout.cam.x + dx / layout.scale, layout.cam.y + dy / layout.scale];
}

export const deskCentre = (desk: PackDesk): [number, number] => [desk.at[0] + 1, desk.at[1]];

export function deskAt(pack: Pack, x: number, y: number): PackDesk | null {
  let best: { desk: PackDesk; score: number } | null = null;
  for (const desk of pack.desks) {
    const [cx, cy] = deskCentre(desk);
    const score = Math.max(Math.abs(x - cx) / DESK_REACH_X, Math.abs(y - cy) / DESK_REACH_Y);
    if (score <= 1 && (best === null || score < best.score)) best = { desk, score };
  }
  return best?.desk ?? null;
}

export function deskCorners(layout: Layout, desk: PackDesk): [number, number][] {
  const [cx, cy] = deskCentre(desk);
  const rx = DESK_REACH_X - 0.25;
  const ry = DESK_REACH_Y - 0.3;
  return [
    project(layout, cx - rx, cy - ry),
    project(layout, cx + rx, cy - ry),
    project(layout, cx + rx, cy + ry),
    project(layout, cx - rx, cy + ry),
  ];
}

export type Standing = { id: string; x: number; y: number };

export function figureAt(layout: Layout, standing: Standing[], px: number, py: number): string | null {
  const half = 4.5 * layout.voxel + GRAB_SLOP;
  let best: { id: string; feet: number } | null = null;
  for (const { id, x, y } of standing) {
    const [fx, feet] = project(layout, x, y);
    const [, head] = project(layout, x, y, FIGURE_HEIGHT);
    if (Math.abs(px - fx) > half || py < head - GRAB_SLOP || py > feet + GRAB_SLOP) continue;
    if (best === null || feet > best.feet) best = { id, feet };
  }
  return best?.id ?? null;
}

export function groundUnder(layout: Layout, pointer: Point): [number, number] {
  const feet = hangOf(layout, pointer);
  return unproject(layout, feet.x, feet.y + AIR_VOXELS * layout.lift);
}

export function pointerAbove(layout: Layout, ground: Point): Point {
  const offset = hangOf(layout, { x: 0, y: 0 });
  return { x: ground.x - offset.x, y: ground.y - AIR_VOXELS * layout.lift - offset.y };
}

export function spotAt(pack: Pack, x: number, y: number, free: (spot: LeisureSpot) => boolean): LeisureSpot | null {
  const circle = inCircle(pack, x, y);
  const near = pack.leisure
    .map((spot) => ({ spot, away: Math.hypot(spot.at[0] - x, spot.at[1] - y) }))
    .filter(({ spot, away }) => (circle ? spot.circle !== undefined : spot.circle === undefined && away <= SPOT_REACH));
  near.sort((a, b) => Number(free(b.spot)) - Number(free(a.spot)) || a.away - b.away);
  return near[0]?.spot ?? null;
}
