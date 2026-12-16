import { clamp } from "./colour.ts";

export type Box = { x: number; y: number; w: number; h: number };
export type Size = { w: number; h: number };
export type Side = "right" | "left" | "below" | "above";
export type Placed = { x: number; y: number; side: Side; covers: boolean };

export const POPUP_GAP = 14;
export const POPUP_MARGIN = 8;

const SIDES: readonly Side[] = ["right", "left", "below", "above"];

function spot(side: Side, anchor: Box, size: Size, stage: Size, gap = POPUP_GAP): { x: number; y: number } {
  const middleY = clamp(anchor.y + anchor.h / 2 - size.h / 2, POPUP_MARGIN, Math.max(POPUP_MARGIN, stage.h - size.h - POPUP_MARGIN));
  const middleX = clamp(anchor.x + anchor.w / 2 - size.w / 2, POPUP_MARGIN, Math.max(POPUP_MARGIN, stage.w - size.w - POPUP_MARGIN));
  switch (side) {
    case "right":
      return { x: anchor.x + anchor.w + gap, y: middleY };
    case "left":
      return { x: anchor.x - gap - size.w, y: middleY };
    case "below":
      return { x: middleX, y: anchor.y + anchor.h + gap };
    case "above":
      return { x: middleX, y: anchor.y - gap - size.h };
  }
}

const inside = (at: { x: number; y: number }, size: Size, stage: Size): boolean =>
  at.x >= POPUP_MARGIN && at.y >= POPUP_MARGIN && at.x + size.w <= stage.w - POPUP_MARGIN && at.y + size.h <= stage.h - POPUP_MARGIN;

const overlaps = (at: { x: number; y: number }, size: Size, anchor: Box): boolean => at.x < anchor.x + anchor.w && at.x + size.w > anchor.x && at.y < anchor.y + anchor.h && at.y + size.h > anchor.y;

const room = (side: Side, anchor: Box, stage: Size): number => {
  switch (side) {
    case "right":
      return stage.w - (anchor.x + anchor.w);
    case "left":
      return anchor.x;
    case "below":
      return stage.h - (anchor.y + anchor.h);
    case "above":
      return anchor.y;
  }
};

export const SIGN_CLEAR = 24;

const grown = (box: Box, by: number): Box => ({ x: box.x - by, y: box.y - by, w: box.w + 2 * by, h: box.h + 2 * by });

export function placeSign(room: Box, size: Size, stage: Size, avoid: readonly Box[]): { x: number; y: number } | null {
  const x0 = Math.max(room.x, 0);
  const y0 = Math.max(room.y, 0);
  const x1 = Math.min(room.x + room.w, stage.w);
  const y1 = Math.min(room.y + room.h, stage.h);
  if (x1 - x0 < size.w / 2 || y1 - y0 < size.h / 2) return null;
  const x = clamp(x0 + (x1 - x0 - size.w) / 2, POPUP_MARGIN, Math.max(POPUP_MARGIN, stage.w - size.w - POPUP_MARGIN));
  const lowest = Math.max(POPUP_MARGIN, stage.h - size.h - POPUP_MARGIN);
  const ys = [...[0.3, 0.7, 0.5].map((part) => clamp(y0 + (y1 - y0 - size.h) * part, POPUP_MARGIN, lowest)), POPUP_MARGIN, lowest];
  const y = ys.find((candidate) => avoid.every((box) => !overlaps({ x, y: candidate }, size, grown(box, SIGN_CLEAR))));
  return y === undefined ? null : { x, y };
}

export function placePopup(anchor: Box, size: Size, stage: Size, gap = POPUP_GAP): Placed {
  for (const side of SIDES) {
    const at = spot(side, anchor, size, stage, gap);
    if (inside(at, size, stage)) return { ...at, side, covers: false };
  }
  const side = [...SIDES].sort((a, b) => room(b, anchor, stage) - room(a, anchor, stage))[0];
  const at = spot(side, anchor, size, stage, gap);
  const x = clamp(at.x, POPUP_MARGIN, Math.max(POPUP_MARGIN, stage.w - size.w - POPUP_MARGIN));
  const y = clamp(at.y, POPUP_MARGIN, Math.max(POPUP_MARGIN, stage.h - size.h - POPUP_MARGIN));
  return { x, y, side, covers: overlaps({ x, y }, size, anchor) };
}
