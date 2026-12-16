import type { StateKind } from "./floormodel.ts";
import { deskSpots, type Pack, type Seat } from "./pack.ts";
import type { Pose } from "./voxel.js";

export const TICK_MS = 1000 / 12;
export const FIGURE_FRAME_MS = 500;

const FLIP_TICKS: Partial<Record<StateKind, readonly [number, Pose, Pose]>> = {
  working: [2, "work0", "work1"],
  needs_you: [4, "wave0", "wave1"],
  done: [5, "done0", "done1"],
};

export const animates = (kind: StateKind): boolean => kind in FLIP_TICKS;

const hash = (a: number, b: number): number => {
  const x = Math.sin(a * 127.1 + b * 311.7) * 43758.5453;
  return x - Math.floor(x);
};

export const phaseOf = (pack: Pack, seat: Seat | null): number => Math.floor(hash(Math.max(0, deskSpots(pack).findIndex((at) => seat !== null && at[0] === seat.at[0] && at[1] === seat.at[1])), 3) * 6.28);

export function poseFor(kind: StateKind, rest: Pose, phase: number, tick: number): Pose {
  const flip = FLIP_TICKS[kind];
  if (flip === undefined) return rest;
  return (Math.floor(tick / flip[0]) + phase) & 1 ? flip[2] : flip[1];
}
