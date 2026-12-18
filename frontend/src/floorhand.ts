import { clamp } from "./colour.ts";
import type { DeskTarget } from "./deskmove.ts";
import type { Waypoint } from "./floorpath.ts";
import type { Layout } from "./floorscene.ts";
import { seatTarget } from "./floorwalker.ts";

export const HAND_STATES = ["point-auto", "hover-pointer", "click", "grab", "hand-open", "zoom-inspect"] as const;
export type HandState = (typeof HAND_STATES)[number];

export type Point = { x: number; y: number };
export type Matrix = readonly [number, number, number, number, number, number];

export const HAND_ART = 32;
export const HAND_SCALE = 2;
export const HOTSPOT: Point = { x: 2, y: 0 };
export const GRIP: Point = { x: 14, y: 22 };
export const HEAD_VOXELS = 16;
export const RISE_MS = 160;
export const FALL_MS = 300;
export const SWING_PER_PX = 0.03;
export const SWING_LIMIT = 0.5;
export const SWING_EASE = 0.18;
export const SPEED_KEPT = 0.8;
export const WIGGLE_RATE = 13;
export const WIGGLE_ANGLE = 0.045;
export const STILL = 1e-3;

export type HandInput = { carrying: boolean; dragging: boolean; shift: boolean; opening: boolean; pressed: boolean; over: boolean };

export function handState({ carrying, dragging, shift, opening, pressed, over }: HandInput): HandState {
  if (carrying || dragging) return "grab";
  if (shift) return "zoom-inspect";
  if (opening) return "hand-open";
  if (pressed) return "click";
  return over ? "hover-pointer" : "point-auto";
}

export const spriteAt = (pointer: Point): Point => ({ x: Math.round(pointer.x - HOTSPOT.x * HAND_SCALE), y: Math.round(pointer.y - HOTSPOT.y * HAND_SCALE) });

export const gripOf = (pointer: Point): Point => ({ x: pointer.x + (GRIP.x - HOTSPOT.x) * HAND_SCALE, y: pointer.y + (GRIP.y - HOTSPOT.y) * HAND_SCALE });

export const hangOf = (layout: Layout, pointer: Point): Point => {
  const grip = gripOf(pointer);
  return { x: grip.x, y: grip.y + HEAD_VOXELS * layout.voxel };
};

const between = (a: Point, b: Point, k: number): Point => ({ x: a.x + (b.x - a.x) * k, y: a.y + (b.y - a.y) * k });
const easeOut = (k: number): number => 1 - (1 - k) * (1 - k);
const easeIn = (k: number): number => k * k;

export const swingStep = (swing: number, speed: number): number => swing + (clamp(-speed * SWING_PER_PX, -SWING_LIMIT, SWING_LIMIT) - swing) * SWING_EASE;

export const wiggleAt = (seconds: number): number => Math.sin(seconds * WIGGLE_RATE) * WIGGLE_ANGLE;

export type Held = { layout: Layout; pointer: Point; from: Point | null; ms: number; motion: boolean; swing: number; seconds: number };
export type HeldPose = { feet: Point; pivot: Point; person: number; hand: number; rising: boolean };

export function heldPose({ layout, pointer, from, ms, motion, swing, seconds }: Held): HeldPose {
  const hang = hangOf(layout, pointer);
  const pivot = gripOf(pointer);
  if (!motion) return { feet: hang, pivot, person: 0, hand: 0, rising: false };
  if (from !== null && ms < RISE_MS) return { feet: between(from, hang, easeOut(clamp(ms / RISE_MS, 0, 1))), pivot, person: 0, hand: 0, rising: true };
  return { feet: hang, pivot, person: swing + wiggleAt(seconds), hand: swing, rising: false };
}

export type Falling = { from: Point; pivot: Point; turn: number; to: Point; ms: number; motion: boolean };
export type FallPose = { feet: Point; pivot: Point; turn: number; shadow: number };

export function fallPose({ from, pivot, turn, to, ms, motion }: Falling): FallPose {
  const k = motion ? easeIn(clamp(ms / FALL_MS, 0, 1)) : 1;
  const feet = between(from, to, k);
  return { feet, pivot: { x: pivot.x + feet.x - from.x, y: pivot.y + feet.y - from.y }, turn: turn * (1 - k), shadow: 0.4 * (1 - k) };
}

export const shadowOf = (layout: Layout, k: number): { rx: number; ry: number; alpha: number } => ({ rx: layout.scale * 0.45 * (1 - 0.23 * k), ry: layout.scale * 0.22 * (1 - 0.25 * k), alpha: 0.34 - 0.12 * k });

export const HOME_SHADOW = 0.6;
export const DROP_SHADOW = 0.3;

export function landsAt(target: DeskTarget | null, home: Waypoint | null, floor: Waypoint | null = null): Waypoint | null {
  if (target === null) return floor ?? home;
  if (target.verdict !== "free" && target.verdict !== "swap") return home;
  return seatTarget(target.desk.at).place;
}

export const apply = ([a, b, c, d, e, f]: Matrix, x: number, y: number): [number, number] => [a * x + c * y + e, b * x + d * y + f];

export function turnAbout(pivot: Point, angle: number, [a, b, c, d, e, f]: Matrix): Matrix {
  const cos = Math.cos(angle);
  const sin = Math.sin(angle);
  return [cos * a - sin * b, sin * a + cos * b, cos * c - sin * d, sin * c + cos * d, cos * (e - pivot.x) - sin * (f - pivot.y) + pivot.x, sin * (e - pivot.x) + cos * (f - pivot.y) + pivot.y];
}
