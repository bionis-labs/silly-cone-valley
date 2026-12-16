import { clamp } from "./colour.ts";
import { SHIP_MS } from "./floorcelebrate.ts";
import { seeded } from "./flooridle.ts";
import type { Rect } from "./pack.ts";

export const CONFETTI_MAX = 120;
export const FADE_MS = 1000;
export const COLOURS = ["#ff4d6d", "#ffd23f", "#3bceac", "#4aa8ff", "#b084ff", "#ff9f1c"] as const;

export type Piece = { x: number; y: number; z0: number; fall: number; delay: number; sway: number; rate: number; phase: number; size: number; colour: number };
export type Placed = { x: number; y: number; z: number; alpha: number; size: number; colour: number };

export function seedOf(id: string): number {
  let hash = 0x811c9dc5;
  for (let i = 0; i < id.length; i++) hash = Math.imul(hash ^ id.charCodeAt(i), 0x01000193) >>> 0;
  return hash;
}

const INSET = 0.5;

export function confettiOf(id: string, rects: readonly Rect[]): Piece[] {
  const rng = seeded(seedOf(id));
  const total = rects.reduce((sum, rect) => sum + rect.w * rect.h, 0);
  return Array.from({ length: CONFETTI_MAX }, () => {
    let pick = rng() * total;
    const rect = rects.find((candidate) => (pick -= candidate.w * candidate.h) < 0) ?? rects[rects.length - 1];
    return {
      x: rect.x + INSET + rng() * (rect.w - 2 * INSET),
      y: rect.y + INSET + rng() * (rect.h - 2 * INSET),
      z0: 22 + rng() * 8,
      fall: 11 + rng() * 4,
      delay: rng() * 0.9,
      sway: 0.15 + rng() * 0.35,
      rate: 1.5 + rng() * 2,
      phase: rng() * Math.PI * 2,
      size: 1.4 + rng() * 1.2,
      colour: Math.floor(rng() * COLOURS.length),
    };
  });
}

export const blank = (): Placed => ({ x: 0, y: 0, z: 0, alpha: 0, size: 0, colour: 0 });

export function placeAt(piece: Piece, age: number, out: Placed): boolean {
  const t = age - piece.delay;
  if (t < 0) return false;
  const air = Math.min(t, piece.z0 / piece.fall);
  out.x = piece.x + piece.sway * Math.sin(piece.phase + piece.rate * air);
  out.y = piece.y;
  out.z = Math.max(0, piece.z0 - piece.fall * t);
  out.alpha = clamp((SHIP_MS / 1000 - age) / (FADE_MS / 1000), 0, 1);
  out.size = piece.size;
  out.colour = piece.colour;
  return out.alpha > 0;
}
