import { clamp } from "./colour.ts";
import type { Box, Size } from "./floorpopover.ts";

export const MENU_GAP = 4;
export const MENU_MARGIN = 8;

export type MenuSide = "below" | "above";
export type MenuSpot = { x: number; y: number; side: MenuSide };

export function placeMenu(anchor: Box, size: Size, viewport: Size): MenuSpot {
  const belowAt = anchor.y + anchor.h + MENU_GAP;
  const aboveAt = anchor.y - MENU_GAP - size.h;
  const lowest = Math.max(MENU_MARGIN, viewport.h - size.h - MENU_MARGIN);
  const fitsBelow = belowAt + size.h <= viewport.h - MENU_MARGIN;
  const fitsAbove = aboveAt >= MENU_MARGIN;
  const roomBelow = viewport.h - (anchor.y + anchor.h);
  const roomAbove = anchor.y;
  const side: MenuSide = fitsBelow ? "below" : fitsAbove ? "above" : roomBelow >= roomAbove ? "below" : "above";
  const y = clamp(side === "below" ? belowAt : aboveAt, MENU_MARGIN, lowest);
  const startAt = anchor.x + size.w > viewport.w - MENU_MARGIN ? anchor.x + anchor.w - size.w : anchor.x;
  const x = clamp(startAt, MENU_MARGIN, Math.max(MENU_MARGIN, viewport.w - size.w - MENU_MARGIN));
  return { x, y, side };
}
