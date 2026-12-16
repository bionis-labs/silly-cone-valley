import { knownProps, maxProps, type PropId } from "./deskmodel.ts";
import { build } from "./floormodels.ts";
import type { VoxelModel } from "./voxel.js";

export const PROP_WIDTH = 3;
export const PROP_DEPTH = 2;
export const PROP_BASE = 6;

export const PROP_HEIGHT: Record<PropId, number> = { plant: 5, mug: 2, lamp: 7, figurine: 5, frame: 4, stickers: 1, books: 3 };

export const DESK_SLOTS: readonly (readonly [number, number])[] = [
  [1, 5],
  [1, 2],
  [4, 6],
  [8, 6],
];

export type PropSlot = { id: PropId; x: number; y: number };

export function slotsOf(ids: readonly string[] | undefined, seat: readonly [number, number]): PropSlot[] {
  const [tx, ty] = seat;
  return knownProps(ids)
    .slice(0, maxProps)
    .map((id, index) => {
      const [sx, sy] = DESK_SLOTS[index];
      return { id, x: tx + (sx + PROP_WIDTH / 2) / 8, y: ty + (sy + PROP_DEPTH / 2) / 8 };
    });
}

const tile = (wd: number, dd: number, hd: number, colour: (x: number, y: number, z: number) => string | undefined): VoxelModel => build(wd, dd, hd, colour);

const SHEET = ["#ffd24a", "#ff8ab0", "#7ad6ff", "#a6e68a", "#ff8a1f", "#b08cff"];

export function propModels(): Record<PropId, VoxelModel> {
  return {
    plant: tile(PROP_WIDTH, PROP_DEPTH, PROP_HEIGHT.plant, (x, y, z) => {
      if (z <= 1) return "#c76a4a";
      if (z === 2) return x === 1 && y === 1 ? "#3f9a5a" : undefined;
      if (z === 3) return (x === 0 && y === 0) || (x === 2 && y === 1) ? undefined : "#58b874";
      return x === 1 ? "#3f9a5a" : undefined;
    }),
    mug: tile(PROP_WIDTH, PROP_DEPTH, PROP_HEIGHT.mug, (x, y, z) => {
      if (x === 2) return y === 0 && z === 0 ? "#e8504a" : undefined;
      if (z === 0) return "#e8504a";
      return y === 1 ? "#5a3522" : "#e8504a";
    }),
    lamp: tile(PROP_WIDTH, PROP_DEPTH, PROP_HEIGHT.lamp, (x, y, z) => {
      if (z === 0) return x < 2 ? "#3a3f55" : undefined;
      if (z <= 4) return x === 0 && y === 0 ? "#9aa0b4" : undefined;
      return z === 5 ? "#ffd98a" : x < 2 ? "#fff0b8" : undefined;
    }),
    figurine: tile(PROP_WIDTH, PROP_DEPTH, PROP_HEIGHT.figurine, (x, y, z) => {
      if (z === 0) return "#8a96c0";
      if (x !== 1 || y !== 1) return undefined;
      return ["", "#4aa8ff", "#4aa8ff", "#f2c9a0", "#2b2b2b"][z];
    }),
    frame: tile(PROP_WIDTH, PROP_DEPTH, PROP_HEIGHT.frame, (x, y, z) => {
      if (y === 0) return x === 1 && z >= 1 && z <= 2 ? "#4a3220" : undefined;
      if (z === 0) return "#6e4a2a";
      return z === 2 && x === 1 ? "#ffd24a" : "#a8774a";
    }),
    stickers: tile(PROP_WIDTH, PROP_DEPTH, PROP_HEIGHT.stickers, (x, y) => SHEET[y * PROP_WIDTH + x]),
    books: tile(PROP_WIDTH, PROP_DEPTH, PROP_HEIGHT.books, (x, _y, z) => {
      if (z === 0) return "#3d58d0";
      if (z === 1) return "#e5532d";
      return x < 2 ? "#f2efe6" : undefined;
    }),
  };
}

const ELLIPSIS = "…";

const segmenter = typeof Intl.Segmenter === "function" ? new Intl.Segmenter(undefined, { granularity: "grapheme" }) : null;

const clustersOf = (text: string): string[] => (segmenter === null ? [...text] : Array.from(segmenter.segment(text), (part) => part.segment));

export function fitText(measure: (text: string) => number, text: string, width: number): string {
  if (width <= 0) return "";
  if (measure(text) <= width) return text;
  const chars = clustersOf(text);
  let low = 0;
  let high = chars.length;
  while (low < high) {
    const middle = Math.ceil((low + high) / 2);
    if (measure(chars.slice(0, middle).join("").trimEnd() + ELLIPSIS) <= width) low = middle;
    else high = middle - 1;
  }
  const cut = chars.slice(0, low).join("").trimEnd();
  return measure(cut + ELLIPSIS) <= width ? cut + ELLIPSIS : "";
}
