import { mix } from "./colour.ts";
import type { Theme } from "./pack.ts";

export type SkyPhase = "night" | "dawn" | "day" | "golden" | "dusk";

export type SkyBody = { kind: "sun" | "moon"; across: number; height: number };

export type Sky = {
  step: number;
  phase: SkyPhase;
  top: string;
  bottom: string;
  glow: string | null;
  glowAmount: number;
  stars: number;
  body: SkyBody | null;
  key: string;
};

export const SKY_STEP_MINUTES = 10;

const DAY_MINUTES = 24 * 60;
const MS_PER_STEP = SKY_STEP_MINUTES * 60_000;

type Keyframe = { at: number; top: string; bottom: string; glow: string | null; glowAmount: number; stars: number };

const at = (hours: number, minutes = 0) => hours * 60 + minutes;

const KEYFRAMES: readonly Keyframe[] = [
  { at: at(0), top: "#050a1c", bottom: "#0f1c40", glow: null, glowAmount: 0, stars: 1 },
  { at: at(5), top: "#060c20", bottom: "#142450", glow: null, glowAmount: 0, stars: 1 },
  { at: at(6), top: "#3a4a8c", bottom: "#f2a07a", glow: "#ff9a5a", glowAmount: 0.6, stars: 0.3 },
  { at: at(7, 30), top: "#5aa8f0", bottom: "#cfe8ff", glow: null, glowAmount: 0, stars: 0 },
  { at: at(12), top: "#4a9aec", bottom: "#dff0ff", glow: null, glowAmount: 0, stars: 0 },
  { at: at(16, 30), top: "#5aa4ea", bottom: "#d6eaff", glow: null, glowAmount: 0, stars: 0 },
  { at: at(18), top: "#6a8cd0", bottom: "#ffc680", glow: "#ffb050", glowAmount: 0.7, stars: 0 },
  { at: at(19, 30), top: "#2c2f6a", bottom: "#e0707a", glow: "#ff7a60", glowAmount: 0.5, stars: 0.25 },
  { at: at(20, 30), top: "#0c1330", bottom: "#26356e", glow: null, glowAmount: 0, stars: 0.8 },
  { at: at(21, 30), top: "#070d24", bottom: "#101e46", glow: null, glowAmount: 0, stars: 1 },
  { at: DAY_MINUTES, top: "#050a1c", bottom: "#0f1c40", glow: null, glowAmount: 0, stars: 1 },
];

const PHASES: readonly [number, SkyPhase][] = [
  [at(5), "night"],
  [at(7, 30), "dawn"],
  [at(17, 30), "day"],
  [at(19, 15), "golden"],
  [at(21), "dusk"],
  [DAY_MINUTES, "night"],
];

const SUN_UP = at(5, 45);
const SUN_DOWN = at(19, 15);

const phaseAt = (minute: number): SkyPhase => PHASES.find(([until]) => minute < until)?.[1] ?? "night";

const between = (minute: number): [Keyframe, Keyframe, number] => {
  const next = KEYFRAMES.findIndex((frame) => frame.at > minute);
  const from = KEYFRAMES[Math.max(0, next - 1)];
  const to = KEYFRAMES[Math.max(1, next)];
  return [from, to, (minute - from.at) / (to.at - from.at)];
};

const bodyAt = (minute: number): SkyBody | null => {
  const sun = minute >= SUN_UP && minute < SUN_DOWN;
  const start = sun ? SUN_UP : SUN_DOWN;
  const length = sun ? SUN_DOWN - SUN_UP : DAY_MINUTES - SUN_DOWN + SUN_UP;
  const travelled = (minute >= start ? minute - start : minute + DAY_MINUTES - start) / length;
  return { kind: sun ? "sun" : "moon", across: travelled, height: Math.sin(Math.PI * travelled) };
};

export function stepOf(ms: number): number {
  const date = new Date(ms);
  return Math.floor((date.getHours() * 60 + date.getMinutes()) / SKY_STEP_MINUTES);
}

export function skyOf(ms: number): Sky {
  const step = stepOf(ms);
  const minute = step * SKY_STEP_MINUTES;
  const [from, to, amount] = between(minute);
  const glow = from.glow !== null && to.glow !== null ? mix(from.glow, to.glow, amount) : (from.glow ?? to.glow);
  const fromGlow = from.glow === null ? 0 : from.glowAmount;
  const toGlow = to.glow === null ? 0 : to.glowAmount;
  return {
    step,
    phase: phaseAt(minute),
    top: mix(from.top, to.top, amount),
    bottom: mix(from.bottom, to.bottom, amount),
    glow,
    glowAmount: fromGlow + (toGlow - fromGlow) * amount,
    stars: from.stars + (to.stars - from.stars) * amount,
    body: bodyAt(minute),
    key: `sky${step}`,
  };
}

export function skyDueIn(ms: number): number {
  const date = new Date(ms);
  return MS_PER_STEP - ((date.getMinutes() % SKY_STEP_MINUTES) * 60_000 + date.getSeconds() * 1000 + date.getMilliseconds());
}

const luminance = (hex: string): number => {
  const n = Number.parseInt(hex.slice(1), 16);
  return (0.299 * (n >> 16) + 0.587 * ((n >> 8) & 255) + 0.114 * (n & 255)) / 255;
};

export function skyForTheme(sky: Sky, theme: Theme): Sky {
  const bright = luminance(sky.top) > 0.3;
  if (theme === "night" && bright) return { ...sky, top: mix(sky.top, "#0b1226", 0.45), bottom: mix(sky.bottom, "#0b1226", 0.45), glowAmount: sky.glowAmount * 0.6 };
  if (theme === "day" && luminance(sky.top) < 0.2) return { ...sky, top: mix(sky.top, "#4a6aa8", 0.25), bottom: mix(sky.bottom, "#4a6aa8", 0.25) };
  return sky;
}

export const SKY_WORDS: Record<SkyPhase, string> = { night: "night", dawn: "dawn", day: "daytime", golden: "golden hour", dusk: "dusk" };
