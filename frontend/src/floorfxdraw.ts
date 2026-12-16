import { blank, COLOURS, placeAt, type Piece } from "./floorconfetti.ts";
import { build } from "./floormodels.ts";
import { INK } from "./floorpaint.ts";
import { FIGURE_HEIGHT, project, type Layout } from "./floorscene.ts";
import type { Waypoint } from "./floorpath.ts";
import type { VoxelModel } from "./voxel.js";

export type DrawEffects = { confetti: { pieces: readonly Piece[]; age: number } | null; notices: readonly Waypoint[]; touched: ReadonlySet<string> };

export const SIREN_SIZE: [number, number, number] = [4, 4, 4];
export const SIREN_GLOW = "#ff3b30";

const disc = (i: number, j: number, radius: number): boolean => (i + 0.5 - 2) ** 2 + (j + 0.5 - 2) ** 2 <= radius * radius;

export function sirenModel(): VoxelModel {
  return build(SIREN_SIZE[0], SIREN_SIZE[1], SIREN_SIZE[2], (x, y, z) => {
    if (z <= 1) return disc(x, y, z === 0 ? 2.1 : 1.9) ? "#f4f1ea" : undefined;
    if (z === 2) return disc(x, y, 1.9) ? "#e5282a" : undefined;
    return disc(x, y, 1.3) ? (x === 1 && y === 1 ? "#ff8a80" : "#e5282a") : undefined;
  });
}

const scratch = blank();

export function paintConfetti(ctx: CanvasRenderingContext2D, layout: Layout, pieces: readonly Piece[], age: number) {
  ctx.save();
  for (const piece of pieces) {
    if (!placeAt(piece, age, scratch)) continue;
    const [x, y] = project(layout, scratch.x, scratch.y, scratch.z);
    const size = layout.voxel * scratch.size;
    ctx.globalAlpha = scratch.alpha;
    ctx.fillStyle = COLOURS[scratch.colour];
    ctx.fillRect(x - size / 2, y - size * 0.3, size, size * 0.6);
  }
  ctx.restore();
}

export function paintNotice(ctx: CanvasRenderingContext2D, layout: Layout, at: Waypoint) {
  const [headX, y] = project(layout, at[0], at[1], FIGURE_HEIGHT + 2);
  const w = Math.max(9, layout.scale * 0.32);
  const x = headX + Math.max(w + 6, layout.scale * 0.55);
  const h = w * 1.7;
  ctx.save();
  ctx.fillStyle = "#fff3c4";
  ctx.strokeStyle = INK;
  ctx.lineWidth = Math.max(1, w * 0.12);
  ctx.fillRect(x - w / 2, y - h, w, h);
  ctx.strokeRect(x - w / 2, y - h, w, h);
  ctx.fillStyle = INK;
  ctx.fillRect(x - w * 0.1, y - h * 0.82, w * 0.2, h * 0.42);
  ctx.fillRect(x - w * 0.1, y - h * 0.28, w * 0.2, w * 0.2);
  ctx.restore();
}

export function paintEffects(ctx: CanvasRenderingContext2D, layout: Layout, effects: DrawEffects) {
  if (effects.confetti !== null) paintConfetti(ctx, layout, effects.confetti.pieces, effects.confetti.age);
  for (const spot of effects.notices) paintNotice(ctx, layout, spot);
}
