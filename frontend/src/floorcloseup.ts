import { darken, lighten, mix } from "./colour.ts";
import { modelsOf, type Models } from "./floormodels.ts";
import { canvasKit, INK, paintGlow, sleepInk, speechBubble, TAPE, type MakeCanvas } from "./floorpaint.ts";
import type { StateKind } from "./floormodel.ts";
import { slotsOf, propModels, PROP_BASE } from "./floorprops.ts";
import { paintNameplate } from "./floornameplate.ts";
import { blueTint, tintArt, type Tint } from "./floortint.ts";
import { ringOf } from "./floorscene.ts";
import type { PropId } from "./deskmodel.ts";
import { type Pack, type RoomId, type Theme } from "./pack.ts";
import { charVox, type Look, type Pose, type VoxelModel } from "./voxel.js";

export const SHOT_WIDTH = 48;
export const SHOT_DEPTH = 40;
export const SHOT_WALL = 22;
export const SHOT_SLAB = 6;

const RESTING_PULSE = 0.5;

export type Station = { personaId: string; look: Look; title: string; props: string[]; state: StateKind; room: RoomId | null; away: boolean };
export type ShotInput = { pack: Pack; station: Station; theme: Theme; width: number; height: number; dpr: number; tint?: Tint };
export type Shot = { draw: (ctx: CanvasRenderingContext2D, input: ShotInput) => void };

export type Spot = { x: number; y: number; z: number };

export const SPOTS = {
  chair: { x: 21, y: 10.2, z: 0 },
  figure: { x: 20, y: 10.1, z: 0 },
  desk: { x: 16, y: 17.6, z: 0 },
  monitor: { x: 20, y: 21, z: 6 },
  cone: { x: 31.4, y: 20.2, z: 6 },
} satisfies Record<string, Spot>;

export function scaleOf(width: number, height: number): number {
  return Math.min((width * 0.94) / (SHOT_WIDTH + SHOT_DEPTH), (height - 8) / ((SHOT_WIDTH + SHOT_DEPTH) * 0.55 + (SHOT_WALL + SHOT_SLAB) * 1.1));
}

type Sprite = { canvas: HTMLCanvasElement; offX: number; offY: number; w: number; h: number };
type Baked = { key: string; back: HTMLCanvasElement; front: HTMLCanvasElement };
type Kit = { theme: Theme; tint: Tint; pack: Pack; models: Models; props: Record<PropId, VoxelModel>; scale: string; sprites: Map<VoxelModel, Sprite>; glows: Map<string, HTMLCanvasElement> };

const occupied = (m: VoxelModel, i: number, j: number, z: number) => z >= 0 && z < m.hd && j >= 0 && j < m.dd && i >= 0 && i < m.wd && m.vox[z][j][i] !== null;

function bakeSprite(surface: ReturnType<typeof canvasKit>["surface"], context: ReturnType<typeof canvasKit>["context"], model: VoxelModel, a: number, dpr: number): Sprite {
  const b = a * 1.1;
  const w = (model.wd + model.dd) * a + 2;
  const h = (model.wd + model.dd) * a * 0.5 + model.hd * b + 3;
  const offX = model.dd * a + 1;
  const offY = model.hd * b + 1;
  const canvas = surface(w * dpr, h * dpr);
  const x = context(canvas);
  x.scale(dpr, dpr);
  const P = (X: number, Y: number, Z: number): [number, number] => [offX + (X - Y) * a, offY + (X + Y) * a * 0.5 - Z * b];
  const quad = (points: [number, number][], colour: string) => {
    x.beginPath();
    x.moveTo(points[0][0], points[0][1]);
    for (let i = 1; i < 4; i++) x.lineTo(points[i][0], points[i][1]);
    x.closePath();
    x.fillStyle = colour;
    x.fill();
    x.strokeStyle = colour;
    x.lineWidth = 0.6;
    x.stroke();
  };
  for (let z = 0; z < model.hd; z++)
    for (let j = 0; j < model.dd; j++)
      for (let i = 0; i < model.wd; i++) {
        const colour = model.vox[z][j][i];
        if (colour === null) continue;
        if (!occupied(model, i, j, z + 1)) quad([P(i, j, z + 1), P(i + 1, j, z + 1), P(i + 1, j + 1, z + 1), P(i, j + 1, z + 1)], lighten(colour, 0.16));
        if (!occupied(model, i, j + 1, z)) quad([P(i, j + 1, z + 1), P(i + 1, j + 1, z + 1), P(i + 1, j + 1, z), P(i, j + 1, z)], colour);
        if (!occupied(model, i + 1, j, z)) quad([P(i + 1, j, z + 1), P(i + 1, j + 1, z + 1), P(i + 1, j + 1, z), P(i + 1, j, z)], darken(colour, 0.28));
      }
  return { canvas, offX, offY, w, h };
}


export function createShot(make: MakeCanvas): Shot {
  let kit: Kit | null = null;
  let baked: Baked | null = null;
  const figures = new Map<string, VoxelModel>();

  const { surface, context } = canvasKit(make);

  function sprite(current: Kit, model: VoxelModel, a: number, dpr: number): Sprite {
    const scale = `${a.toFixed(2)}|${dpr}`;
    if (current.scale !== scale) {
      current.sprites.clear();
      current.scale = scale;
    }
    const known = current.sprites.get(model);
    if (known) return known;
    const made = bakeSprite(surface, context, model, a, dpr);
    current.sprites.set(model, made);
    return made;
  }

  function glow(current: Kit, colour: string): HTMLCanvasElement {
    const known = current.glows.get(colour);
    if (known) return known;
    const canvas = surface(64, 64);
    paintGlow(context(canvas), colour);
    current.glows.set(colour, canvas);
    return canvas;
  }

  function figure(input: ShotInput, pose: Pose): VoxelModel {
    const { look } = input.station;
    const key = `${input.station.personaId}|${pose}|${JSON.stringify(look)}`;
    const known = figures.get(key);
    if (known) return known;
    const made = charVox(look, pose, pose.endsWith("1") ? 1 : 0);
    figures.set(key, made);
    return made;
  }

  function bake(current: Kit, input: ShotInput, a: number): Baked {
    const { station, theme, width, height, dpr } = input;
    const { pack, tint } = current;
    const key = [station.room, theme, tint.key, a.toFixed(2), dpr, width, height].join("|");
    if (baked !== null && baked.key === key) return baked;
    const night = theme === "night";
    const palette = pack.art.palette[theme];
    const b = a * 1.1;
    const offX = SHOT_DEPTH * a + 2;
    const offY = SHOT_WALL * b + 2;
    const P = (X: number, Y: number, Z: number): [number, number] => [offX + (X - Y) * a, offY + (X + Y) * a * 0.5 - Z * b];
    const layer = () => {
      const canvas = surface(width * dpr, height * dpr);
      const g = context(canvas);
      g.scale(dpr, dpr);
      return { canvas, g };
    };
    const { canvas: back, g } = layer();
    const poly = (points: [number, number][], fill: string | CanvasGradient, stroke?: string | CanvasGradient) => {
      g.beginPath();
      g.moveTo(points[0][0], points[0][1]);
      for (const point of points.slice(1)) g.lineTo(point[0], point[1]);
      g.closePath();
      g.fillStyle = fill;
      g.fill();
      g.strokeStyle = stroke ?? fill;
      g.lineWidth = 0.7;
      g.lineJoin = "round";
      g.stroke();
    };
    const floor = pack.art.floors.find((candidate) => candidate.room === station.room);
    const [fa, fb] = floor ? floor[theme] : pack.art.ground[theme];
    for (let l = SHOT_SLAB; l >= 1; l--) {
      const colour = mix(palette.slab0, palette.slab1, (l / SHOT_SLAB) ** 2);
      poly([P(0, SHOT_DEPTH, -l + 1), P(SHOT_WIDTH, SHOT_DEPTH, -l + 1), P(SHOT_WIDTH, SHOT_DEPTH, -l), P(0, SHOT_DEPTH, -l)], darken(colour, 0));
      poly([P(SHOT_WIDTH, 0, -l + 1), P(SHOT_WIDTH, SHOT_DEPTH, -l + 1), P(SHOT_WIDTH, SHOT_DEPTH, -l), P(SHOT_WIDTH, 0, -l)], darken(colour, 0.3));
    }
    for (let j = 0; j < SHOT_DEPTH / 8; j++) for (let i = 0; i < SHOT_WIDTH / 8; i++) poly([P(i * 8, j * 8, 0), P(i * 8 + 8, j * 8, 0), P(i * 8 + 8, j * 8 + 8, 0), P(i * 8, j * 8 + 8, 0)], (i + j) & 1 ? fb : fa);
    const mat = tint.primary(night ? "#3d4f86" : "#b8cae6");
    poly([P(10, 8, 0), P(38, 8, 0), P(38, 32, 0), P(10, 32, 0)], tint.primary(night ? "#2b3a6a" : "#d9e5f6"), mat);
    poly([P(12, 10, 0), P(36, 10, 0), P(36, 30, 0), P(12, 30, 0)], tint.primary(night ? "#33467c" : "#e8f0fb"), mat);
    poly([P(0, 0, 0), P(SHOT_WIDTH, 0, 0), P(SHOT_WIDTH, 0, SHOT_WALL), P(0, 0, SHOT_WALL)], palette.wall, palette.wallLo);
    poly([P(0, 0, 0), P(0, SHOT_DEPTH, 0), P(0, SHOT_DEPTH, SHOT_WALL), P(0, 0, SHOT_WALL)], darken(palette.wall, 0.16), palette.wallLo);
    poly([P(0, 0, 0), P(SHOT_WIDTH, 0, 0), P(SHOT_WIDTH, 0, 2), P(0, 0, 2)], palette.wallLo);
    poly([P(0, 0, 0), P(0, SHOT_DEPTH, 0), P(0, SHOT_DEPTH, 2), P(0, 0, 2)], darken(palette.wallLo, 0.15));
    poly([P(0, 0, SHOT_WALL), P(SHOT_WIDTH, 0, SHOT_WALL), P(SHOT_WIDTH, 0, SHOT_WALL - 1), P(0, 0, SHOT_WALL - 1)], palette.cap);
    poly([P(0, 0, SHOT_WALL), P(0, SHOT_DEPTH, SHOT_WALL), P(0, SHOT_DEPTH, SHOT_WALL - 1), P(0, 0, SHOT_WALL - 1)], darken(palette.cap, 0.12));
    const sky = g.createLinearGradient(...P(14, 0, 18), ...P(14, 0, 8));
    sky.addColorStop(0, tint.primary(night ? "#0a1436" : "#8fd0ff"));
    sky.addColorStop(1, tint.primary(night ? "#27408a" : "#e4f4ff"));
    poly([P(10, 0, 19), P(30, 0, 19), P(30, 0, 8), P(10, 0, 8)], palette.frame);
    poly([P(11, 0, 18), P(29, 0, 18), P(29, 0, 9), P(11, 0, 9)], sky);
    poly([P(19.4, 0, 18), P(20.6, 0, 18), P(20.6, 0, 9), P(19.4, 0, 9)], palette.frame);
    poly([P(0, 8, 17), P(0, 32, 17), P(0, 32, 8), P(0, 8, 8)], palette.frame);
    poly([P(0, 9, 16), P(0, 31, 16), P(0, 31, 9), P(0, 9, 9)], "#f7f9ff");
    const sticky = ["#ffd24a", "#ff8ab0", "#7ad6ff", "#a6e68a"];
    for (let k = 0; k < 8; k++) {
      const top = 15 - Math.floor(k / 4) * 3.4;
      const left = 10 + (k % 4) * 5;
      poly([P(0, left, top), P(0, left + 3.6, top), P(0, left + 3.6, top - 2), P(0, left, top - 2)], sticky[k % 4]);
    }
    const put = (target: CanvasRenderingContext2D, model: VoxelModel, x: number, y: number, z: number) => {
      const s = sprite(current, model, a, dpr);
      const p = P(x, y, z);
      target.drawImage(s.canvas, p[0] - s.offX, p[1] - s.offY, s.w, s.h);
    };
    put(g, current.models.plant, 39, 4, 0);
    put(g, current.models.lamp, 3, 33, 0);
    put(g, current.models.crate, 5, 5, 0);
    put(g, current.models.crate, 11, 4, 0);
    put(g, current.models.crate, 7.5, 6, 6);
    put(g, current.models.chair, SPOTS.chair.x, SPOTS.chair.y, 0);
    const { canvas: front, g: fg } = layer();
    put(fg, current.models.desk, SPOTS.desk.x, SPOTS.desk.y, 0);
    baked = { key, back, front };
    return baked;
  }

  function draw(c: CanvasRenderingContext2D, input: ShotInput) {
    const { station, theme, width, height, dpr } = input;
    const tint = input.tint ?? blueTint;
    if (kit === null || kit.theme !== theme || kit.tint.key !== tint.key) {
      const art = tintArt(input.pack.art, tint);
      kit = { theme, tint, pack: { ...input.pack, art }, models: modelsOf(art, theme, tint), props: propModels(), scale: "", sprites: new Map(), glows: new Map() };
      baked = null;
    }
    const current = kit;
    const { pack } = current;
    const night = theme === "night";
    const a = scaleOf(width, height);
    const b = a * 1.1;
    const { back, front } = bake(current, input, a);
    const art = pack.art.states[station.state];
    const P = (X: number, Y: number, Z: number): [number, number] => [SHOT_DEPTH * a + 2 + (X - Y) * a, SHOT_WALL * b + 2 + (X + Y) * a * 0.5 - Z * b];
    c.setTransform(1, 0, 0, 1, 0, 0);
    c.clearRect(0, 0, width * dpr, height * dpr);
    const naturalWidth = (SHOT_WIDTH + SHOT_DEPTH) * a + 4;
    const naturalHeight = (SHOT_WIDTH + SHOT_DEPTH) * a * 0.5 + (SHOT_WALL + SHOT_SLAB) * b + 4;
    c.setTransform(dpr, 0, 0, dpr, Math.max(0, (width - naturalWidth) / 2) * dpr, Math.max(0, (height - naturalHeight) / 2) * dpr);
    c.drawImage(back, 0, 0, width, height);
    const put = (model: VoxelModel, spot: Spot) => {
      const s = sprite(current, model, a, dpr);
      const p = P(spot.x, spot.y, spot.z);
      c.drawImage(s.canvas, p[0] - s.offX, p[1] - s.offY, s.w, s.h);
    };
    const blob = (colour: string, rx: number, ry: number, alpha: number) => {
      c.globalAlpha = alpha;
      c.drawImage(glow(current, colour), -rx, -ry, rx * 2, ry * 2);
      c.globalAlpha = 1;
    };
    const lit = station.state === "working" || station.state === "needs_you";
    if (lit) {
      const at = P(24, 17, 0);
      c.save();
      c.globalCompositeOperation = night ? "lighter" : "source-over";
      c.translate(at[0], at[1]);
      c.scale(1, 0.5);
      blob(ringOf(pack, station.state, theme), a * 16, a * 16, night ? 0.35 : 0.14);
      c.restore();
    }
    if (station.state === "needs_you") {
      const at = P(24, 19, 0);
      c.save();
      c.translate(at[0], at[1]);
      c.scale(1, 0.5);
      blob(ringOf(pack, "needs_you", theme), a * (18 + RESTING_PULSE * 3), a * (18 + RESTING_PULSE * 3), 0.4 + RESTING_PULSE * 0.15);
      c.restore();
    }
    if (!station.away) put(figure(input, art.pose), SPOTS.figure);
    c.drawImage(front, 0, 0, width, height);
    put(current.models.monitors[art.tone], SPOTS.monitor);
    for (const slot of slotsOf(station.props, [SPOTS.desk.x / 8, SPOTS.desk.y / 8]).sort((p, q) => p.x + p.y - (q.x + q.y))) {
      put(current.props[slot.id], { x: slot.x * 8, y: slot.y * 8, z: PROP_BASE });
    }
    if (station.title !== "") {
      const front = P(SPOTS.desk.x + 8, SPOTS.desk.y + 8.4, 3);
      c.save();
      c.setTransform(dpr, 0, 0, dpr, Math.max(0, (width - naturalWidth) / 2) * dpr, Math.max(0, (height - naturalHeight) / 2) * dpr);
      paintNameplate(c, station.title, front[0], front[1], width * 0.8, a * 18, night, tint);
      c.restore();
    }
    const head = P(SPOTS.figure.x + 4, SPOTS.figure.y + 3, 20);
    if (station.state === "coned_off") {
      put(current.models.cone, SPOTS.cone);
      c.save();
      c.lineWidth = 4;
      c.strokeStyle = INK;
      const edges: [number, number, number, number][] = [[6, 34, 44, 34], [44, 34, 44, 6]];
      for (const [x0, y0, x1, y1] of edges) {
        c.beginPath();
        const q0 = P(x0, y0, 5);
        const q1 = P(x1, y1, 5);
        c.moveTo(q0[0], q0[1]);
        c.lineTo(q1[0], q1[1]);
        c.stroke();
      }
      c.setLineDash([6, 6]);
      c.strokeStyle = TAPE;
      for (const [x0, y0, x1, y1] of edges) {
        c.beginPath();
        const q0 = P(x0, y0, 5);
        const q1 = P(x1, y1, 5);
        c.moveTo(q0[0], q0[1]);
        c.lineTo(q1[0], q1[1]);
        c.stroke();
      }
      c.restore();
    }
    if (station.state === "needs_you" && !station.away) {
      const bx = head[0] + a * 4;
      const by = head[1] - a * 7;
      const w = a * 7;
      const h = a * 6;
      speechBubble(c, ringOf(pack, "needs_you", theme), bx, by, w, h);
    }
    if (station.state === "idle" && !station.away) {
      c.save();
      c.strokeStyle = sleepInk(night);
      c.lineWidth = Math.max(1, a * 0.4);
      c.lineJoin = "round";
      c.lineCap = "round";
      const size = a * 1.4;
      for (let i = 0; i < 3; i++) {
        const u = i / 3;
        const x = head[0] + a * 5 + u * a * 5;
        const y = head[1] - a * 2 - u * a * 9;
        c.globalAlpha = Math.sin(u * Math.PI);
        c.beginPath();
        c.moveTo(x, y - size);
        c.lineTo(x + size, y - size);
        c.lineTo(x, y);
        c.lineTo(x + size, y);
        c.stroke();
      }
      c.restore();
    }
  }

  return { draw };
}
