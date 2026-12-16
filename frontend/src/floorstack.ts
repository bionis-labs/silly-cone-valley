import { HIGH_AT, type Level, type Reading } from "./floorusage.ts";
import { build } from "./floormodels.ts";
import type { Pack } from "./pack.ts";
import type { VoxelModel } from "./voxel.js";

export const BOXES = 10;
export const BOX_HEIGHT = 2;
export const STACK_WIDTH = 13;
export const STACK_DEPTH = 12;
const LID_HEIGHT = 5;
export const STACK_HEIGHT = 1 + BOXES * BOX_HEIGHT + LID_HEIGHT;

export const CARDBOARD = "#f7ecd2";
export const INK = "#141a33";
const PALLET = ["#8a5f3c", "#a8774a"];

export type StackColours = Record<Level, string>;

export function stackColours(pack: Pack): StackColours {
  const tones = pack.art.tones;
  return { low: tones.working.day, mid: tones.working.day, high: tones.frozen.day, full: tones.needs.day };
}

export function boxesOf(reading: Reading): number {
  if (reading.kind === "unknown" || reading.fraction <= 0) return 0;
  if (reading.fraction >= 1) return BOXES;
  return Math.min(Math.max(Math.round(reading.fraction * BOXES), 1), BOXES - 1);
}

export const limitReached = (reading: Reading): boolean => reading.kind === "known" && (reading.fraction >= 1 || reading.status === "rejected");

const built = new Map<string, VoxelModel>();

export function stackModel(reading: Reading, colours: StackColours): VoxelModel {
  const boxes = boxesOf(reading);
  const open = limitReached(reading);
  const side = reading.kind === "known" ? colours[open ? "full" : reading.level] : colours.low;
  const key = `${boxes} ${open} ${side}`;
  const known = built.get(key);
  if (known) return known;
  const top = boxes * BOX_HEIGHT;
  const model = build(STACK_WIDTH, STACK_DEPTH, STACK_HEIGHT, (x, y, z) => {
    if (z === 0) return PALLET[x % 2];
    const box = Math.floor((z - 1) / BOX_HEIGHT);
    if (box < boxes) {
      const shift = box % 2;
      if (x < shift || x >= STACK_WIDTH - 1 + shift) return undefined;
      if ((z - 1) % BOX_HEIGHT === 0) return side;
      return box === boxes - 1 && !open && (x - shift - 5.5) ** 2 + (y - 5.5) ** 2 <= 14 ? side : CARDBOARD;
    }
    if (!open || boxes === 0 || y !== 0 || z > top + LID_HEIGHT) return undefined;
    const shift = (boxes - 1) % 2;
    return x < shift || x >= STACK_WIDTH - 1 + shift ? undefined : z === top + LID_HEIGHT ? side : CARDBOARD;
  });
  built.set(key, model);
  return model;
}

export const QUESTION = [
  "...OOOOO...",
  "..OcccccO..",
  ".OccOOOccO.",
  "OccOcccOccO",
  "OccccccOccO",
  "OcccccOcccO",
  "OccccOccccO",
  "OcccccccccO",
  ".OcccOcccO.",
  "..OcccccO..",
  "...OOOOO...",
];

export const WARNING = [
  ".....O.....",
  "....OFO....",
  "....OFO....",
  "...OFIFO...",
  "..OFFIFFO..",
  "..OFFIFFO..",
  ".OFFFFFFFO.",
  ".OFFFIFFFO.",
  "OOOOOOOOOOO",
];

function sprite(ctx: CanvasRenderingContext2D, x: number, y: number, cell: number, rows: readonly string[], colours: Record<string, string>) {
  const left = x - (rows[0].length * cell) / 2;
  const top = y - (rows.length * cell) / 2;
  rows.forEach((row, r) => {
    let start = 0;
    for (let c = 1; c <= row.length; c++) {
      if (c < row.length && row[c] === row[start]) continue;
      const colour = colours[row[start]];
      if (colour !== undefined) {
        const x0 = Math.round(left + start * cell);
        const y0 = Math.round(top + r * cell);
        ctx.fillStyle = colour;
        ctx.fillRect(x0, y0, Math.round(left + c * cell) - x0, Math.round(top + (r + 1) * cell) - y0);
      }
      start = c;
    }
  });
}

export function markHeight(reading: Reading): number {
  return 1 + boxesOf(reading) * BOX_HEIGHT + (limitReached(reading) ? LID_HEIGHT : 0);
}

export function paintStackMark(ctx: CanvasRenderingContext2D, x: number, y: number, S: number, reading: Reading, colours: StackColours) {
  const warn = reading.kind === "known" && (reading.fraction >= HIGH_AT || limitReached(reading));
  if (!warn && reading.kind === "known") return;
  const cell = Math.max(2, Math.round(S * 0.1));
  const at = y - S * 1.1;
  if (reading.kind === "unknown") sprite(ctx, x, at, cell, QUESTION, { O: INK, c: CARDBOARD });
  else sprite(ctx, x, at, cell, WARNING, { O: INK, I: INK, F: colours[limitReached(reading) ? "full" : reading.level] });
}
