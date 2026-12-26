import { darken, lighten } from "./colour.ts";
import { blueTint, type Tint } from "./floortint.ts";
import type { Art, Monitor, Theme } from "./pack.ts";
import type { Voxel, VoxelModel } from "./voxel.js";

export type Fn = (x: number, y: number, z: number) => Voxel | undefined;

export function build(wd: number, dd: number, hd: number, fn: Fn): VoxelModel {
  const vox: Voxel[][][] = Array.from({ length: hd }, () => Array.from({ length: dd }, () => new Array<Voxel>(wd).fill(null)));
  for (let z = 0; z < hd; z++) for (let y = 0; y < dd; y++) for (let x = 0; x < wd; x++) vox[z][y][x] = fn(x, y, z) || null;
  return { wd, dd, hd, vox };
}

const disc = (i: number, j: number, wd: number, dd: number, radius: number): boolean => (i + 0.5 - wd / 2) ** 2 + (j + 0.5 - dd / 2) ** 2 <= radius * radius;

export type ModelName = "desk" | "chair" | "chairS" | "chairW" | "chairE" | "cone" | "beanSmall" | "beanV" | "plant" | "lamp" | "crate" | "fridge" | "serve" | "neon" | "stoolW" | "stool" | "bench" | "pend" | "pong" | "pod" | "sofaD" | "arcade" | "womb" | "diamond" | "ottoman" | "globe" | "sidelamp" | "folder";

export const SIZES: Record<ModelName, [number, number, number]> = {
  desk: [16, 8, 8],
  chair: [6, 6, 8],
  chairS: [6, 6, 8],
  chairW: [6, 6, 8],
  chairE: [6, 6, 8],
  cone: [6, 6, 8],
  beanSmall: [12, 12, 5],
  beanV: [10, 10, 5],
  plant: [7, 7, 11],
  lamp: [4, 4, 16],
  crate: [6, 6, 6],
  fridge: [5, 5, 14],
  serve: [8, 8, 14],
  neon: [13, 1, 8],
  stoolW: [4, 4, 6],
  stool: [4, 4, 4],
  bench: [4, 24, 8],
  pend: [6, 6, 10],
  pong: [20, 11, 5],
  pod: [16, 8, 7],
  sofaD: [18, 7, 6],
  arcade: [6, 6, 15],
  womb: [14, 14, 9],
  diamond: [12, 12, 8],
  ottoman: [10, 10, 4],
  globe: [10, 4, 18],
  sidelamp: [6, 6, 11],
  folder: [4, 3, 1],
};

export type Models = Record<ModelName, VoxelModel> & { monitors: Record<Monitor, VoxelModel>; table: (wd: number, dd: number, fit: number) => VoxelModel };

function monitor(kind: Monitor, frame: number, colour: string, ink: string): VoxelModel {
  return build(8, 2, 8, (x, y, z) => {
    if (z === 0) return x > 1 && x < 6 ? ink : null;
    if (z === 1 || z === 2) return x > 2 && x < 5 && y === 1 ? ink : null;
    if (y === 1) return z === 5 && (x === 3 || x === 4) ? (kind === "idle" ? "#3a4668" : colour) : ink;
    if (x === 0 || x === 7 || z === 3 || z === 7) return ink;
    switch (kind) {
      case "idle":
        return z === 5 && x > 1 && x < 5 ? "#16203a" : "#0b1020";
      case "working": {
        const length = [4, 5, 3][z - 4];
        const offset = (frame + z) % 2;
        return x - 1 < length - offset + 1 ? (x === 1 + (frame % 2) && z === 6 ? lighten(colour, 0.5) : colour) : darken(colour, 0.62);
      }
      case "needs":
        if (frame === 1) return darken(colour, 0.55);
        return (x === 3 || x === 4) && z !== 5 ? "#ffffff" : colour;
      case "frozen":
        return (x + z + frame) % 2 ? colour : darken(colour, 0.55);
      case "done":
        return [[4, 4, 5], [4, 5, 6], [5, 6, 6]][z - 4].includes(x) ? colour : darken(colour, 0.62);
    }
  });
}

const LETTERS: Record<string, string[]> = { E: ["111", "100", "110", "100", "111"], A: ["010", "101", "111", "101", "101"], T: ["111", "010", "010", "010", "010"] };

export function modelsOf(art: Art, theme: Theme, tint: Tint = blueTint): Models {
  const cool = tint.primary;
  const palette = art.palette[theme];
  const night = theme === "night";
  const tones = themeTones(art.tones, theme);
  const ink = palette.frame;
  const desk = build(16, 8, 8, (x, y, z) => {
    if (z <= 3) return (x < 2 || x > 13) && (y < 2 || y > 5) ? palette.deskLo : null;
    if (z === 4) return x > 0 && x < 15 && y > 0 && y < 7 ? darken(palette.desk, 0.45) : null;
    if (z === 5) {
      if (x >= 4 && x <= 11 && y >= 1 && y <= 2) return cool("#2a3050");
      return y === 7 ? palette.deskHi : x === 0 || x === 15 ? palette.deskHi : palette.desk;
    }
    if (z === 6) {
      if (x >= 12 && x <= 13 && y >= 2 && y <= 3) return "#f4f1ea";
      if (x >= 11 && x <= 13 && y >= 5 && y <= 6) return "#fffdf5";
      return null;
    }
    if (z === 7 && x >= 12 && x <= 13 && y >= 2 && y <= 3) return "#f4f1ea";
    return null;
  });
  const folder = build(4, 3, 1, (x, y) => (y === 0 && x > 1 ? "#f4f1ea" : "#e3c48a"));
  const chair = build(6, 6, 8, (x, y, z) => {
    if (z <= 1) return (x === 2 || x === 3) && (y === 2 || y === 3) ? ink : null;
    if (z <= 3) return (x > 0 && x < 5 && y > 0 && y < 5) || (x === 0 && y > 0 && y < 5) ? palette.chair : null;
    return y === 0 && x > 0 && x < 5 ? darken(palette.chair, 0.15) : null;
  });
  const chairBacked = (back: "S" | "W" | "E") =>
    build(6, 6, 8, (x, y, z) => {
      if (z <= 1) return (x === 2 || x === 3) && (y === 2 || y === 3) ? ink : null;
      if (z <= 3) return x > 0 && x < 5 && y > 0 && y < 5 ? palette.chair : null;
      const on = back === "S" ? y === 5 : back === "W" ? x === 0 : x === 5;
      const inside = back === "S" ? x > 0 && x < 5 : y > 0 && y < 5;
      return on && inside ? darken(palette.chair, 0.15) : null;
    });
  const cone = build(6, 6, 8, (x, y, z) => {
    const radius = [3, 3, 2.6, 2.2, 1.8, 1.4, 1, 0.6][z];
    return disc(x, y, 6, 6, radius) ? (z === 3 || z === 4 ? "#ffffff" : "#ff8a1f") : null;
  });
  const beanOf = (wd: number, dd: number, low: string, high: string) => build(wd, dd, 5, (x, y, z) => (disc(x, y, wd, dd, Math.min(wd, dd) / 2 - z * 0.9) ? (z === 4 ? high : low) : null));
  const plant = build(7, 7, 11, (x, y, z) => {
    if (z <= 2) return disc(x, y, 7, 7, 2.9 - z * 0.1) ? "#c76a4a" : null;
    const radius = z < 5 ? 1.4 : z < 9 ? 3.4 - Math.abs(z - 7) * 0.4 : 1.8;
    return disc(x, y, 7, 7, radius) ? (z % 2 ? "#3f9a5a" : "#58b874") : null;
  });
  const serve = build(8, 8, 14, (x, y, z) => {
    if (z < 9) return x > 0 && x < 7 && y > 0 && y < 7 ? (z < 2 ? cool("#8e93aa") : "#f3e9d8") : null;
    return disc(x, y, 8, 8, 3.4 - (z - 9) * 0.6) ? "#ff9fc2" : null;
  });
  const lamp = build(4, 4, 16, (x, y, z) => {
    if (z < 11) return (x === 1 || x === 2) && (y === 1 || y === 2) ? ink : z === 0 ? ink : null;
    return "#ffd98a";
  });
  const crate = build(6, 6, 6, (x, y, z) => (x === 0 || x === 5 || y === 0 || y === 5 || z === 0 || z === 5 ? "#a8774a" : "#8a5f3a"));
  const stool = build(4, 4, 4, (x, y, z) => (z === 3 ? (disc(x, y, 4, 4, 2) ? cool("#8a96c0") : null) : (x === 1 || x === 2) && (y === 1 || y === 2) ? ink : null));
  const pod = build(16, 8, 7, (x, y, z) => {
    if (z < 2) return x > 0 && x < 15 ? cool("#6f84c4") : null;
    const rx = (x - 7.5) / 8;
    const rz = (z - 1) / 6;
    if (rx * rx + rz * rz > 1) return null;
    if (y === 7 && z > 2 && z < 6 && x > 2 && x < 13) return cool("#bfe4ff");
    return cool(z > 4 ? "#a7b7e6" : "#8da0dc");
  });
  const stoolW = build(4, 4, 6, (x, y, z) => (z === 5 ? (disc(x, y, 4, 4, 2) ? (night ? "#a8743f" : "#c98e52") : null) : (x === 0 || x === 3) && (y === 0 || y === 3) ? "#6e4a2a" : null));
  const bench = build(4, 24, 8, (x, y, z) => {
    if (z < 2) return x < 3 && (y < 2 || y > 21) ? ink : null;
    if (z < 4) return x < 3 ? cool((x + y) % 4 < 2 ? "#3d58d0" : "#8aa4f2") : null;
    return x === 3 ? cool(y % 4 < 2 ? "#3d58d0" : "#6f8aea") : null;
  });
  const pend = build(6, 6, 10, (x, y, z) => {
    if (z <= 1) return disc(x, y, 6, 6, 1.4) ? (night ? "#fff0b8" : "#ffe9a0") : null;
    if (z === 2) {
      const d2 = (x + 0.5 - 3) ** 2 + (y + 0.5 - 3) ** 2;
      return d2 <= 8.4 && d2 >= 4.8 ? "#f4efe4" : null;
    }
    return (x === 2 || x === 3) && (y === 2 || y === 3) ? cool("#7a8196") : null;
  });
  const sofa = (low: string, high: string) =>
    build(18, 7, 6, (x, y, z) => {
      if (z < 2) return (x < 2 || x > 15) && (y < 2 || y > 5) ? ink : null;
      if (z < 4) return y >= 1 ? (z === 3 && y > 1 && x > 1 && x < 16 ? high : low) : null;
      return y <= 1 || x < 2 || x > 15 ? low : null;
    });
  const arcade = build(6, 6, 15, (x, y, z) => {
    if (y === 0 && z < 3) return null;
    if (z < 3) return cool("#26305a");
    if (z < 6) return y === 5 ? ["#ff9440", "#e5532d", "#3a6fd8"][z - 3] : "#eef1f8";
    if (z < 8) return y >= 4 ? cool("#161b30") : "#eef1f8";
    if (z < 13) return y === 5 && x > 0 && x < 5 && z > 8 ? (z === 10 && x === 2 ? "#ffd24a" : "#5a3cc8") : "#eef1f8";
    return "#ff52d9";
  });
  const neon = build(13, 1, 8, (x, _y, z) => {
    if (x === 0 || x === 12 || z === 0 || z === 7) return "#1a1d2e";
    const row = 6 - z;
    const offset = x >= 9 ? 9 : x >= 5 ? 5 : 1;
    const letter = offset === 9 ? "T" : offset === 5 ? "A" : "E";
    const column = x - offset;
    if (row < 0 || row > 4 || column < 0 || column > 2 || x === 4 || x === 8) return "#2a2236";
    return LETTERS[letter][row][column] === "1" ? (night ? "#ff5a82" : "#e03a62") : "#2a2236";
  });
  const pong = build(20, 11, 5, (x, y, z) => {
    if (z < 3) return (x < 2 || x > 17) && (y < 2 || y > 8) ? cool("#bfc6d8") : null;
    if (z === 3) return x === 0 || x === 19 || y === 0 || y === 10 || y === 5 ? "#f4f4f4" : night ? "#2a8f8a" : "#3ab5ae";
    return z === 4 && y === 5 && x % 2 === 0 ? "#f4f4f4" : null;
  });
  const fridge = build(5, 5, 14, (x, y, z) => cool(y === 4 && x === 3 && z > 3 && z < 9 ? "#43485c" : "#cfd7e6"));
  const womb = build(14, 14, 9, (x, y, z) => {
    if (z <= 1) return disc(x, y, 14, 14, 3) ? cool("#141a33") : null;
    if (z === 2) return disc(x, y, 14, 14, 6.8) ? cool("#26346a") : null;
    if (z === 3) return disc(x, y, 14, 14, 6.8) ? cool(disc(x, y, 14, 14, 5) ? "#4a5aa0" : "#26346a") : null;
    return disc(x, y, 14, 14, 6.8) && !disc(x, y, 14, 14, 5.4) && y < 8 ? cool(z === 8 ? "#34448a" : "#26346a") : null;
  });
  const diamond = build(12, 12, 8, (x, y, z) => {
    const r = Math.abs(x - 5.5) + Math.abs(y - 5.5);
    if (z <= 1) return ((x === 5 || x === 6) && (y === 0 || y === 11)) || ((y === 5 || y === 6) && (x === 0 || x === 11)) ? cool("#8d93a8") : null;
    if (z === 2) return r > 4.6 && r < 6.2 ? cool("#b9bfd0") : null;
    if (z === 3) return r < 4.6 ? "#e0d8c0" : r < 6.2 ? cool("#b9bfd0") : null;
    return r > 4.6 && r < 6.2 && y < 6 ? cool("#b9bfd0") : null;
  });
  const ottoman = build(10, 10, 4, (x, y, z) => {
    if (z <= 2) return (x === 0 || x === 9) && (y === 0 || y === 9) ? cool("#4a4f66") : cool("#6d7387");
    if (x >= 2 && x <= 5 && y >= 3 && y <= 7) return y === 5 ? "#c8574a" : "#f2efe6";
    return cool("#868ca0");
  });
  const globe = build(10, 4, 18, (x, y, z) => {
    if (z === 0) return x < 4 && y > 0 && y < 3 ? cool("#9aa0b4") : null;
    const d2 = (x + 0.5 - 8.5) ** 2 + (y + 0.5 - 2) ** 2 + (z + 0.5 - 8) ** 2;
    if (d2 <= 3.2) return "#fff6d0";
    if (z <= 11) return (x === 1 || x === 2) && (y === 1 || y === 2) ? cool("#c9ced9") : null;
    if (z === 12) return x >= 1 && x <= 8 && (y === 1 || y === 2) ? cool("#c9ced9") : null;
    return null;
  });
  const sidelamp = build(6, 6, 11, (x, y, z) => {
    if (z <= 1) return (x === 2 || x === 3) && (y === 2 || y === 3) ? "#6e4a2a" : null;
    if (z === 2) return disc(x, y, 6, 6, 2.8) ? "#a8743f" : null;
    if (z <= 6) return (x === 2 || x === 3) && (y === 2 || y === 3) ? cool("#2a2f45") : null;
    return disc(x, y, 6, 6, z === 7 ? 1.6 : z === 8 ? 2.2 : z === 9 ? 1.8 : 0.5) && z <= 9 ? "#ff9a3c" : null;
  });
  const kinds: Monitor[] = ["working", "needs", "frozen", "idle", "done"];
  const monitors = Object.fromEntries(kinds.map((kind) => [kind, monitor(kind, 0, tones[kind], ink)])) as Record<Monitor, VoxelModel>;
  const tables = new Map<string, VoxelModel>();
  const table = (wd: number, dd: number, fit: number): VoxelModel => {
    const key = `${wd}x${dd}/${fit}`;
    const known = tables.get(key);
    if (known) return known;
    const top = art.tables[fit][theme];
    const made = build(wd, dd, 5, (x, y, z) => (z === 4 ? (x === 0 || y === 0 || x === wd - 1 || y === dd - 1 ? lighten(top, 0.14) : top) : z < 4 && (x < 2 || x >= wd - 2) && (y < 2 || y >= dd - 2) ? palette.deskLo : null));
    tables.set(key, made);
    return made;
  };
  return {
    desk,
    folder,
    chair,
    chairS: chairBacked("S"),
    chairW: chairBacked("W"),
    chairE: chairBacked("E"),
    cone,
    beanSmall: beanOf(12, 12, "#e0705c", "#f08c78"),
    beanV: beanOf(10, 10, "#7466c8", "#9488e0"),
    plant,
    lamp,
    crate,
    fridge,
    serve,
    neon,
    stoolW,
    stool,
    bench,
    pend,
    pong,
    pod,
    sofaD: sofa(cool(night ? "#4a4f66" : "#5a6078"), cool(night ? "#5d6382" : "#737a98")),
    arcade,
    womb,
    diamond,
    ottoman,
    globe,
    sidelamp,
    monitors,
    table,
  };
}

const themeTones = (tones: Record<Monitor, Record<Theme, string>>, theme: Theme): Record<Monitor, string> => ({
  working: tones.working[theme],
  needs: tones.needs[theme],
  frozen: tones.frozen[theme],
  idle: tones.idle[theme],
  done: tones.done[theme],
});
