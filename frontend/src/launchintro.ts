import { TEXT_ROWS } from "./logocells.ts";

export const DURATION_MS = 1500;
export const FRAME_MS = 33;

export type Slab = { readonly z: number; readonly lift: number };

export type Sparkle = { readonly x: number; readonly y: number; readonly arm: number };

export type IntroFrame = { readonly slabs: readonly Slab[]; readonly squash: number; readonly sparkle: Sparkle | null; readonly textColumns: number; readonly alpha: number };

export type TextCell = { readonly x: number; readonly y: number; readonly hyphen: boolean };

export type Voxel = { readonly x: number; readonly y: number; readonly front: boolean };

export const PLAN = 12;
export const DIAMETERS: readonly number[] = [2, 4, 4, 6, 8, 8, 10, 10, 12, 12];
export const LAYERS = DIAMETERS.length;
export const BAND_LAYERS: readonly number[] = [3, 4];
export const CAP_FROM = 8;
export const Y_SQUASH = 3 / 8;
export const Z_STEP = 3 / 4;

export const TEXT_COLUMNS = TEXT_ROWS[0].length;
export const TEXT_HEIGHT = TEXT_ROWS.length;

export const TEXT_CELLS: readonly TextCell[] = TEXT_ROWS.flatMap((row, y) => [...row].flatMap((letter, x) => (letter === "t" || letter === "h" ? [{ x, y, hyphen: letter === "h" }] : [])));

const inLayer = (z: number, x: number, y: number): boolean => z >= 0 && z < LAYERS && (x + 0.5 - PLAN / 2) ** 2 + (y + 0.5 - PLAN / 2) ** 2 <= (DIAMETERS[z] / 2) ** 2;

export const VOXELS: readonly (readonly Voxel[])[] = DIAMETERS.map((_, z) =>
  Array.from({ length: PLAN * PLAN }, (__, index) => ({ x: index % PLAN, y: Math.floor(index / PLAN) }))
    .filter(({ x, y }) => inLayer(z, x, y))
    .map(({ x, y }) => ({ x, y, front: !inLayer(z, x, y + 1) })),
);

const DROP_CELLS = 10;
const LAYER_STEP_MS = 50;
const FALL_MS = 150;
const LANDED_AT = (LAYERS - 1) * LAYER_STEP_MS + FALL_MS;
const SQUASH_STEPS: readonly (readonly [number, number])[] = [[45, 0.6], [90, 0.85]];
const SPARKLE_AT = LANDED_AT + 90;
const SPARKLE_STEP_MS = 60;
const SPARKLE_ARMS = [0, 1, 2, 0];
const SPARKLE_CELL = { x: PLAN + 0.5, y: 0.5 } as const;
const TEXT_AT = LANDED_AT + 70;
const TEXT_STEP_MS = 6;
const FADE_AT = 1300;

const clamp01 = (value: number): number => Math.min(1, Math.max(0, value));

const easeOut = (progress: number): number => 1 - (1 - progress) ** 2;

const fallOffset = (t: number, start: number): number | null => (t < start ? null : DROP_CELLS * (1 - easeOut(clamp01((t - start) / FALL_MS))));

function squashAt(t: number): number {
  const since = t - LANDED_AT;
  if (since < 0) return 1;
  for (const [until, scale] of SQUASH_STEPS) if (since < until) return scale;
  return 1;
}

function sparkleAt(t: number): Sparkle | null {
  const index = Math.floor((t - SPARKLE_AT) / SPARKLE_STEP_MS);
  return index < 0 || index >= SPARKLE_ARMS.length ? null : { ...SPARKLE_CELL, arm: SPARKLE_ARMS[index] };
}

export function introFrame(t: number): IntroFrame {
  const slabs: Slab[] = [];
  for (let z = 0; z < LAYERS; z++) {
    const lift = fallOffset(t, z * LAYER_STEP_MS);
    if (lift !== null) slabs.push({ z, lift: Math.round(lift) });
  }
  const textColumns = Math.min(TEXT_COLUMNS, Math.max(0, Math.floor((t - TEXT_AT) / TEXT_STEP_MS) + 1));
  const alpha = 1 - clamp01((t - FADE_AT) / (DURATION_MS - FADE_AT));
  return { slabs, squash: squashAt(t), sparkle: sparkleAt(t), textColumns, alpha };
}

export const stillCone = (): IntroFrame => introFrame(LANDED_AT + 90);

export type Layout = { readonly cell: number; readonly voxel: number; readonly coneLeft: number; readonly coneTop: number; readonly textLeft: number; readonly textTop: number };

export function layoutOf(width: number, height: number): Layout {
  const ratio = 2;
  const fit = Math.min((height * 0.62) / (PLAN * ratio + 2 + TEXT_HEIGHT), (width * 0.6) / TEXT_COLUMNS);
  const cell = Math.max(2, 2 * Math.floor(fit / 2));
  const voxel = Math.max(8, 8 * Math.round((cell * ratio) / 8));
  const stack = PLAN * voxel + 2 * cell + TEXT_HEIGHT * cell;
  const coneTop = Math.floor((height - stack) / 2);
  return { cell, voxel, coneLeft: Math.floor((width - PLAN * voxel) / 2), coneTop, textLeft: Math.floor((width - TEXT_COLUMNS * cell) / 2), textTop: coneTop + PLAN * voxel + 2 * cell };
}

export type IntroSurface = { paint(frame: IntroFrame): void; remove(): void };

export type IntroHost = {
  allowed(): boolean;
  visible(): boolean;
  onVisible(run: () => void): () => void;
  seen(): boolean;
  markSeen(): void;
  now(): number;
  next(run: (now: number) => void): number;
  stop(id: number): void;
  show(): IntroSurface;
  onSkip(run: () => void): () => void;
};

export function playIntro(host: IntroHost): (() => void) | null {
  if (host.seen() || !host.allowed()) return null;
  if (!host.visible()) {
    const unwait = host.onVisible(() => {
      unwait();
      playIntro(host);
    });
    return unwait;
  }
  host.markSeen();
  const surface = host.show();
  const start = host.now();
  let last = start;
  let id = 0;
  let over = false;
  let unskip = (): void => undefined;
  const finish = () => {
    if (over) return;
    over = true;
    host.stop(id);
    unskip();
    surface.remove();
  };
  const tick = (now: number) => {
    if (over) return;
    if (now - start >= DURATION_MS) return finish();
    if (now - last >= FRAME_MS - 3) {
      last = now;
      surface.paint(introFrame(now - start));
    }
    id = host.next(tick);
  };
  surface.paint(introFrame(0));
  unskip = host.onSkip(finish);
  id = host.next(tick);
  return finish;
}
