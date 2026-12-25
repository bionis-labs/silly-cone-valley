import type { FloorView, NeedReason } from "./floormodel.ts";
import { GLYPH_ROWS } from "./monitorfont.ts";
import { textHeight, textWidth } from "./pixeltext.ts";
import type { Target } from "./floorwalker.ts";
import type { Pack } from "./pack.ts";

export const QUEUE_WAIT = 60_000;
export const QUEUE_TEXT = "Waiting at your door";
export const QUEUE_GOING = "Walking to your door";
const QUEUE_SIZE = 5;

type Waiter = { id: string; since: number };

function waitersOf(view: FloorView, away: ReadonlySet<string>): Waiter[] {
  return view.desks.flatMap((desk) => {
    const since = desk.needs.filter((need) => !need.coned).map((need) => need.since);
    const out = since.length === 0 || !desk.waitsOnly || desk.warRooms.length > 0 || desk.seat === null || away.has(desk.personaId);
    return out ? [] : [{ id: desk.personaId, since: Math.min(...since) }];
  });
}

export function lineOf(view: FloorView, now: number, away: ReadonlySet<string>, inLine: ReadonlySet<string>): string[] {
  return waitersOf(view, away)
    .filter((waiter) => inLine.has(waiter.id) || now - waiter.since >= QUEUE_WAIT)
    .sort((a, b) => a.since - b.since || (a.id < b.id ? -1 : 1))
    .slice(0, QUEUE_SIZE)
    .map((waiter) => waiter.id);
}

export function nextDue(view: FloorView, now: number, away: ReadonlySet<string>): number | null {
  const due = waitersOf(view, away).map((waiter) => waiter.since + QUEUE_WAIT).filter((at) => at > now);
  return due.length === 0 ? null : Math.min(...due);
}

export function doorWords(view: FloorView, line: readonly string[]): Map<string, NeedReason> {
  return new Map(
    line.flatMap((id) => {
      const oldest = view.desks.find((desk) => desk.personaId === id)?.needs.filter((need) => !need.coned).sort((a, b) => a.since - b.since)[0];
      return oldest === undefined ? [] : [[id, oldest.reason] as const];
    }),
  );
}

export function queueTargets(pack: Pack, line: readonly string[]): ReadonlyMap<string, Target> {
  return new Map(line.slice(0, pack.queue.length).map((id, i) => [id, { ...pack.queue[i], seated: false }]));
}

const WORD_HIGH = 9;
const WORD_PIXELS_PER_SCALE = 0.04;
const WORD_PIXEL_MAX = 2;

export type WordBubble = { word: string; pixel: number; w: number; h: number };

export function wordBubbleOf(word: string, scale: number, dpr: number): WordBubble | null {
  const pixel = Math.floor(Math.min(scale * WORD_PIXELS_PER_SCALE, WORD_PIXEL_MAX) * dpr) / dpr;
  if (pixel * GLYPH_ROWS < WORD_HIGH) return null;
  return { word, pixel, w: textWidth(word, pixel) + 8 * pixel, h: textHeight(pixel) + 6 * pixel };
}

const BESIDE_RIGHT = 1.3;
const BESIDE_LEFT = 0.7;
const BESIDE_DOWN = 0.6;

export function besideSpot(index: number, spot: { x: number; y: number }, width: number, scale: number): { x: number; y: number } {
  const [side, clear] = index % 2 === 0 ? [1, BESIDE_RIGHT] : [-1, BESIDE_LEFT];
  return { x: spot.x + side * (width / 2 + scale * clear), y: spot.y + scale * BESIDE_DOWN };
}

export type Stacked = { x: number; y: number; w: number; h: number };

export function risen(units: readonly Stacked[], gap: number): number[] {
  const placed: Stacked[] = [];
  return units.map((unit) => {
    let { y } = unit;
    for (;;) {
      const under = placed.find((other) => Math.abs(other.x - unit.x) < (other.w + unit.w) / 2 && y > other.y - other.h - gap && y - unit.h - gap < other.y);
      if (under === undefined) break;
      y = under.y - under.h - gap;
    }
    placed.push({ ...unit, y });
    return y;
  });
}
