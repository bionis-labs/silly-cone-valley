import { BAND_LAYERS, CAP_FROM, DIAMETERS, LAYERS, PLAN } from "./launchintro.ts";
import { build } from "./floormodels.ts";
import { STACK_DEPTH, STACK_HEIGHT, STACK_WIDTH } from "./floorstack.ts";
import { blueTint, type Tint } from "./floortint.ts";
import type { FixtureId, Theme } from "./pack.ts";
import type { VoxelModel } from "./voxel.js";

export const FIXTURE_SIZES: Record<FixtureId, [number, number, number]> = { cone: [10, 10, 10], console: [6, 4, 3], lamp: [4, 4, 18], stack: [STACK_WIDTH, STACK_DEPTH, STACK_HEIGHT] };

export type FixtureLook = "lit" | "dim";

export type StillFixtureId = Exclude<FixtureId, "stack">;

export type FixtureModels = Record<StillFixtureId, Record<FixtureLook, VoxelModel>>;

const round = (x: number, y: number, size: number, radius: number): boolean => (x + 0.5 - size / 2) ** 2 + (y + 0.5 - size / 2) ** 2 <= radius * radius;

const KEYS = ["#ff52d9", "#ffc857", "#25b583", "#3be3ff"];

function cone(lit: boolean): VoxelModel {
  const [wd, dd, hd] = FIXTURE_SIZES.cone;
  const body = lit ? "#ff8a1f" : "#c4692f";
  const top = lit ? "#ff9d43" : "#d0824f";
  const band = lit ? "#ffffff" : "#d3cdc1";
  return build(wd, dd, hd, (x, y, z) => {
    const layer = Math.floor((z * LAYERS) / hd);
    if (!round(x, y, wd, (DIAMETERS[layer] * wd) / PLAN / 2)) return undefined;
    if (BAND_LAYERS.includes(layer)) return band;
    return layer >= CAP_FROM ? top : body;
  });
}

function desk(lit: boolean, tint: Tint): VoxelModel {
  const [wd, dd, hd] = FIXTURE_SIZES.console;
  return build(wd, dd, hd, (x, y, z) => {
    if (z < 2) return z === 1 && y === 0 && x > 0 && x < wd - 1 ? tint.accent(lit ? "#3be3ff" : "#2a4a66") : tint.primary("#2a3150");
    if (y === 2 && x > 0 && x < wd - 1) return lit ? KEYS[x - 1] : tint.primary("#4a5272");
    return y === 0 && x > 0 && x < wd - 1 ? tint.primary("#232a45") : undefined;
  });
}

function lamp(lit: boolean, tint: Tint): VoxelModel {
  const [wd, dd, hd] = FIXTURE_SIZES.lamp;
  return build(wd, dd, hd, (x, y, z) => {
    if (z === 0) return round(x, y, wd, 2) ? tint.primary("#3a3f55") : undefined;
    if (z < 12) return (x === 1 || x === 2) && (y === 1 || y === 2) ? tint.primary("#9aa0b4") : undefined;
    const radius = z === 12 ? 1.5 : z === hd - 1 ? 1.5 : 2.05;
    if (!round(x, y, wd, radius)) return undefined;
    if (!lit) return z === hd - 1 ? "#e4ddcb" : "#cfc7b2";
    return z === 12 ? "#fff6d6" : z === hd - 1 ? "#ffe7a8" : "#ffd98a";
  });
}

export function fixtureModels(tint: Tint = blueTint): FixtureModels {
  return {
    cone: { lit: cone(true), dim: cone(false) },
    console: { lit: desk(true, tint), dim: desk(false, tint) },
    lamp: { lit: lamp(true, tint), dim: lamp(false, tint) },
  };
}

export const fixtureLook = (id: StillFixtureId, theme: Theme, waiting: number): FixtureLook => {
  switch (id) {
    case "cone":
      return waiting > 0 ? "lit" : "dim";
    case "lamp":
      return theme === "night" ? "lit" : "dim";
    case "console":
      return "lit";
  }
};
