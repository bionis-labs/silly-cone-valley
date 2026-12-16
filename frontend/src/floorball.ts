import { build } from "./floormodels.ts";
import type { VoxelModel } from "./voxel.js";

export type BallState = "blue" | "yellow" | "open";

export const BALL_BLUE = "#2a4ec7";
export const BALL_YELLOW = "#f2b72b";
export const BALL_GOLD = "#b8841a";
export const BALL_SPINS = 8;
export const CLOSED_SIZE = 5;
export const OPEN_SIZE = 9;
export const BALL_HEIGHT = 5;

const toward = (centre: number, at: number): number => at + 0.5 - centre;

function closed(body: string, cap: string): VoxelModel {
  return build(CLOSED_SIZE, CLOSED_SIZE, BALL_HEIGHT, (x, y, z) => {
    const dx = toward(CLOSED_SIZE / 2, x);
    const dy = toward(CLOSED_SIZE / 2, y);
    const dz = toward(BALL_HEIGHT / 2, z);
    if (dx * dx + dy * dy + dz * dz > 5.6) return undefined;
    if (z === 2) return BALL_GOLD;
    if (z === 4) return x === 2 && y === 2 ? cap : body;
    return body;
  });
}

const TAU = Math.PI * 2;

export function openFrame(spin: number): VoxelModel {
  const turn = (spin / BALL_SPINS) * Math.PI;
  const middle = OPEN_SIZE / 2;
  return build(OPEN_SIZE, OPEN_SIZE, BALL_HEIGHT, (x, y, z) => {
    const dx = toward(middle, x);
    const dy = toward(middle, y);
    const r = Math.hypot(dx, dy);
    if (r <= 0.9) return z >= 1 && z <= 3 ? BALL_GOLD : undefined;
    const angle = Math.atan2(dy, dx) - turn;
    const reach = 1.3 + 3.1 * Math.abs(Math.cos(2 * angle)) ** 1.4;
    if (r > reach) return undefined;
    const petal = Math.round((((angle % TAU) + TAU) % TAU) / (Math.PI / 2)) % 4;
    const blue = petal % 2 === 0;
    const inside = r <= 2.4 ? z >= 1 && z <= 3 : blue ? z === 1 || z === 2 : z === 2 || z === 3;
    return inside ? (blue ? BALL_BLUE : BALL_YELLOW) : undefined;
  });
}

const models = {
  blue: closed(BALL_BLUE, BALL_YELLOW),
  yellow: closed(BALL_YELLOW, BALL_BLUE),
  open: Array.from({ length: BALL_SPINS }, (_, spin) => openFrame(spin)),
};

export const ballModel = (state: BallState, spin = 0): VoxelModel => (state === "open" ? models.open[((Math.round(spin) % BALL_SPINS) + BALL_SPINS) % BALL_SPINS] : models[state]);

export const ballSize = (state: BallState): number => (state === "open" ? OPEN_SIZE : CLOSED_SIZE);
