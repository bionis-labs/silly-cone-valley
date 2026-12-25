import { clamp, darken, lighten, mix, mulberry, rgba } from "./colour.ts";
import { ballModel } from "./floorball.ts";
import type { PropId } from "./deskmodel.ts";
import { modelsOf, type Models } from "./floormodels.ts";
import { paintNameplate, plateSpot } from "./floornameplate.ts";
import { drawPixelText } from "./pixeltext.ts";
import type { WordBubble } from "./floorqueue.ts";
import { petModel, sizeOf, type PetPose } from "./floorpet.ts";
import { paintHeart } from "./floorpetdraw.ts";
import { propModels } from "./floorprops.ts";
import { fixtureLook, fixtureModels, type FixtureModels } from "./floorfixtures.ts";
import { paintEffects, SIREN_GLOW, sirenModel, type DrawEffects } from "./floorfxdraw.ts";
import { phaseOf, poseFor, TICK_MS } from "./floorpose.ts";
import {
  ATLAS_PAD,
  ATLAS_SCALE,
  BAND_HEIGHT,
  FIGURE_HEIGHT,
  FLOOR_PIXELS_PER_TILE,
  LIFT_RATIO,
  SLAB_DEPTH,
  SQUASH,
  VOXELS_PER_TILE,
  baysOf,
  circleOf,
  CIRCLE_RADIUS,
  project,
  drawOrder,
  facing,
  lodOf,
  ringOf,
  type Layout,
  type Scene,
  type SceneObject,
  type Wall,
  wallFoot,
} from "./floorscene.ts";
import { emptyStack, type UsageStack } from "./floorusage.ts";
import { markHeight, paintStackMark, stackColours, stackModel } from "./floorstack.ts";
import { blueTint, tintArt, type Tint } from "./floortint.ts";
import { paintBay, paintWallGlow, type SkyKit } from "./floorskydraw.ts";
import { conditionsKey, type Conditions } from "./floorweather.ts";
import { skyForTheme, type Sky } from "./floorsky.ts";
import { boardOf, NOTE_COLOURS, placeNotes, type Board, type WallView } from "./floorwall.ts";
import { bubbleShape, canvasKit, INK, MARK_RISE, paintGlow, sleepInk, speechBubble, TAPE, type MakeCanvas } from "./floorpaint.ts";
import type { Art, FloorPattern, Pack, Pair, Palette, PropModel, Rect, RoomId, Side, Theme, WallKind } from "./pack.ts";
import { charVox, type Look, type Pose, type VoxelModel } from "./voxel.js";
import { ownerVox, type OwnerPose } from "./voxelowner.ts";
import { quarterOf, turnModel } from "./voxelturn.ts";
import type { Animal, PetColour } from "./petmodel.ts";
import { turnAbout, type Point } from "./floorhand.ts";

export type DrawInput = { pack: Pack; scene: Scene; layout: Layout; theme: Theme; dpr: number; tick: number; motion: boolean; wall?: WallView; sky?: Sky; conditions?: Conditions | null; usage?: UsageStack; effects?: DrawEffects; waiting?: number; tint?: Tint; outline?: string | null; door?: ReadonlyMap<string, DoorBubble> };
export type DoorBubble = WordBubble & { x: number; y: number };
export type Atlas = { canvas: HTMLCanvasElement; has: boolean[] };
export type Stand = { personaId: string | null; look: Look; dpr: number; x: number; y: number; voxel: number; heading: number };
export type Hang = { personaId: string; look: Look; layout: Layout; dpr: number; feet: Point; turn: number; pivot: Point };

const CRISP_AT = 2;
const RING_STEPS = 48;
const SQUARE = 1e-6;
const OUTLINE_WIDTH = 3;
const OUTLINE_STEPS = [[1, 0], [-1, 0], [0, 1], [0, -1], [1, 1], [1, -1], [-1, 1], [-1, -1]] as const;

type Patch = { room: RoomId | null; r: Rect; pattern: FloorPattern; tone: Pair; kerb?: { tone: string; edge: Side } };

const KERB = 0.16;

const SHADOW: Partial<Record<PropModel, [number, number]>> = {
  plant: [0.45, 0.35],
  lamp: [0.3, 0.22],
  pod: [1.2, 0.7],
  beanSmall: [0.7, 0.55],
  beanV: [0.6, 0.5],
  serve: [0.6, 0.5],
  stool: [0.3, 0.25],
  stoolW: [0.3, 0.25],
  sofaD: [1.3, 0.7],
  arcade: [0.5, 0.4],
  pong: [1.5, 0.9],
  fridge: [0.4, 0.35],
  bench: [0.4, 1.7],
  chair: [0.35, 0.3],
  desk: [1.2, 0.7],
  womb: [1, 0.8],
  diamond: [0.8, 0.6],
  ottoman: [0.7, 0.55],
  globe: [0.7, 0.4],
  sidelamp: [0.5, 0.4],
};

export type WallStyle = { glass: boolean; tint: string | null; brick: boolean; shades: [string, string] };

export function wallStyleOf(art: Art, theme: Theme, kind: WallKind): WallStyle {
  const palette = art.palette[theme];
  switch (kind) {
    case "glass":
      return { glass: true, tint: null, brick: false, shades: [palette.wallLo, palette.wallHi] };
    case "gV":
    case "gB":
    case "gG":
      return { glass: true, tint: art.tints[kind], brick: false, shades: [palette.wallLo, palette.wallHi] };
    case "brick":
      return { glass: false, tint: null, brick: true, shades: art.shades.brick[theme] };
    case "navy":
      return { glass: false, tint: null, brick: false, shades: art.shades.navy[theme] };
    case "low":
      return { glass: false, tint: null, brick: false, shades: [palette.wallLo, palette.wallHi] };
  }
}

export function wallFill(style: WallStyle, palette: Palette, theme: Theme, layer: number, height: number): string {
  const night = theme === "night";
  const top = layer === height - 1;
  if (style.glass) {
    if (layer <= 1 || top) {
      if (top) return style.tint ? mix(style.tint, "#ffffff", 0.35) : palette.foilHi;
      return style.tint ? darken(style.tint, 0.55) : palette.frame;
    }
    if (style.tint) return rgba(style.tint, night ? 0.24 : 0.32);
    return night ? rgba(palette.glass, 0.12) : "rgba(255,255,255,0.22)";
  }
  if (style.brick) return top ? lighten(style.shades[1], 0.18) : layer % 2 ? style.shades[0] : style.shades[1];
  return top ? lighten(style.shades[1], 0.18) : mix(style.shades[0], style.shades[1], layer / Math.max(1, height - 1));
}

export type Layer = { fill: string; path: [number, number][] };

export function wallLayers(piece: Wall, art: Art, theme: Theme, layout: Layout): Layer[] {
  const style = wallStyleOf(art, theme, piece.kind);
  const palette = art.palette[theme];
  const { x0, y0, x1, y1 } = wallFoot(piece);
  return Array.from({ length: piece.height }, (_, z) => ({
    fill: wallFill(style, palette, theme, z, piece.height),
    path: [project(layout, x0, y0, z), project(layout, x1, y0, z), project(layout, x1, y1, z), project(layout, x0, y1, z)],
  }));
}

export const FIGURES_KEPT = 512;

export type Drawer = {
  draw: (ctx: CanvasRenderingContext2D, input: DrawInput) => void;
  figure: (personaId: string | null, look: Look, pose: Pose, turns?: number) => VoxelModel;
  owner: (look: Look, pose: OwnerPose, turns?: number) => VoxelModel;
  pet: (animal: Animal, colour: PetColour, pose: PetPose, turns?: number) => VoxelModel;
  hang: (ctx: CanvasRenderingContext2D, input: Hang) => void;
  stand: (ctx: CanvasRenderingContext2D, input: Stand) => void;
  atlasOf: (model: VoxelModel) => Atlas;
  models: () => Models | null;
};

type Assets = { theme: Theme; tint: Tint; pack: Pack; models: Models; props: Record<PropId, VoxelModel>; fixtures: FixtureModels; siren: VoxelModel; atlases: Map<VoxelModel, Atlas>; glows: Map<string, HTMLCanvasElement>; floorKey: string; floor: HTMLCanvasElement | null; band: HTMLCanvasElement | null; bandKey: string };

export function createDrawer(make: MakeCanvas): Drawer {
  let assets: Assets | null = null;
  const figures = new Map<string, VoxelModel>();
  const figureAtlases = new Map<VoxelModel, Atlas>();
  const silhouettes = new WeakMap<Atlas, Map<string, Atlas>>();

  const { surface, context } = canvasKit(make);

  const occupied = (m: VoxelModel, i: number, j: number, z: number) => z >= 0 && z < m.hd && j >= 0 && j < m.dd && i >= 0 && i < m.wd && m.vox[z][j][i] !== null;

  function bakeAtlas(model: VoxelModel): Atlas {
    const aw = model.wd * ATLAS_SCALE;
    const ah = model.dd * ATLAS_SCALE;
    const cw = aw + 2 * ATLAS_PAD;
    const canvas = surface(cw * model.hd, ah + 2 * ATLAS_PAD);
    const ctx = context(canvas);
    const has: boolean[] = [];
    for (let z = 0; z < model.hd; z++) {
      let any = false;
      for (let j = 0; j < model.dd; j++)
        for (let i = 0; i < model.wd; i++) {
          let colour = model.vox[z][j][i];
          if (colour === null) continue;
          if (!occupied(model, i, j, z + 1)) colour = lighten(colour, 0.1);
          else if (!occupied(model, i, j + 1, z)) colour = darken(colour, 0.16);
          ctx.fillStyle = colour;
          ctx.fillRect(z * cw + ATLAS_PAD + i * ATLAS_SCALE, ATLAS_PAD + j * ATLAS_SCALE, ATLAS_SCALE, ATLAS_SCALE);
          any = true;
        }
      has[z] = any;
    }
    return { canvas, has };
  }

  function silhouetteOf(atlas: Atlas, colour: string): Atlas {
    const known = silhouettes.get(atlas) ?? new Map<string, Atlas>();
    silhouettes.set(atlas, known);
    const kept = known.get(colour);
    if (kept) return kept;
    const canvas = surface(atlas.canvas.width, atlas.canvas.height);
    const ctx = context(canvas);
    ctx.drawImage(atlas.canvas, 0, 0);
    ctx.globalCompositeOperation = "source-in";
    ctx.fillStyle = colour;
    ctx.fillRect(0, 0, canvas.width, canvas.height);
    const made = { canvas, has: atlas.has };
    known.set(colour, made);
    return made;
  }

  function atlasOf(model: VoxelModel): Atlas {
    const known = figureAtlases.get(model) ?? assets?.atlases.get(model);
    if (known) return known;
    const baked = bakeAtlas(model);
    (assets ? assets.atlases : figureAtlases).set(model, baked);
    return baked;
  }

  function kept(key: string, make: () => VoxelModel): VoxelModel {
    const known = figures.get(key);
    if (known) {
      figures.delete(key);
      figures.set(key, known);
      return known;
    }
    const model = make();
    figures.set(key, model);
    figureAtlases.set(model, bakeAtlas(model));
    if (figures.size > FIGURES_KEPT) {
      const [oldest, gone] = figures.entries().next().value!;
      figures.delete(oldest);
      figureAtlases.delete(gone);
    }
    return model;
  }

  function figure(personaId: string | null, look: Look, pose: Pose, turns = 0): VoxelModel {
    const quarter = quarterOf(turns);
    return kept(`${personaId ?? "owner"}|${pose}|${quarter}|${JSON.stringify(look)}`, () => (quarter === 0 ? charVox(look, pose, pose.endsWith("1") ? 1 : 0) : turnModel(figure(personaId, look, pose), quarter)));
  }

  function owner(look: Look, pose: OwnerPose, turns = 0): VoxelModel {
    const quarter = quarterOf(turns);
    return kept(`owner|${pose}|${quarter}|${JSON.stringify(look)}`, () => (quarter === 0 ? ownerVox(look, pose) : turnModel(owner(look, pose), quarter)));
  }

  function pet(animal: Animal, colour: PetColour, pose: PetPose, turns = 0): VoxelModel {
    const quarter = quarterOf(turns);
    return kept(`pet|${animal}|${colour}|${pose}|${quarter}`, () => (quarter === 0 ? petModel(animal, colour, pose) : turnModel(pet(animal, colour, pose), quarter)));
  }

  function hang(ctx: CanvasRenderingContext2D, { personaId, look, layout, dpr, feet, turn, pivot }: Hang) {
    const m = figure(personaId, look, "still");
    const atlas = atlasOf(m);
    const k = layout.voxel / ATLAS_SCALE;
    const aw = m.wd * ATLAS_SCALE;
    const ah = m.dd * ATLAS_SCALE;
    ctx.imageSmoothingEnabled = dpr * k < CRISP_AT;
    for (let z = 0; z < m.hd; z++) {
      if (!atlas.has[z]) continue;
      const [a, b, c, d, e, f] = turnAbout(pivot, turn, [k * layout.c, k * layout.s * SQUASH, -k * layout.s, k * layout.c * SQUASH, feet.x, feet.y - layout.lift * z]);
      ctx.setTransform(dpr * a, dpr * b, dpr * c, dpr * d, dpr * e, dpr * f);
      ctx.drawImage(atlas.canvas, z * (aw + 2 * ATLAS_PAD) + ATLAS_PAD, ATLAS_PAD, aw, ah, -aw / 2, -ah / 2, aw, ah);
    }
    ctx.imageSmoothingEnabled = true;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  }

  function stand(ctx: CanvasRenderingContext2D, { personaId, look, dpr, x, y, voxel, heading }: Stand) {
    const quarter = Math.round(heading / (Math.PI / 2));
    const rest = heading - quarter * (Math.PI / 2);
    const m = figure(personaId, look, "still", quarter);
    const atlas = atlasOf(m);
    const k = voxel / ATLAS_SCALE;
    const turn = Math.cos(rest);
    const side = Math.sin(rest);
    const aw = m.wd * ATLAS_SCALE;
    const ah = m.dd * ATLAS_SCALE;
    ctx.imageSmoothingEnabled = dpr * k < CRISP_AT;
    for (let z = 0; z < m.hd; z++) {
      if (!atlas.has[z]) continue;
      ctx.setTransform(dpr * k * turn, dpr * k * side * SQUASH, -dpr * k * side, dpr * k * turn * SQUASH, dpr * x, dpr * (y - voxel * LIFT_RATIO * z));
      ctx.drawImage(atlas.canvas, z * (aw + 2 * ATLAS_PAD) + ATLAS_PAD, ATLAS_PAD, aw, ah, -aw / 2, -ah / 2, aw, ah);
    }
    ctx.imageSmoothingEnabled = true;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  }

  function glowOf(current: Assets, colour: string): HTMLCanvasElement {
    const known = current.glows.get(colour);
    if (known) return known;
    const canvas = surface(64, 64);
    paintGlow(context(canvas), colour);
    current.glows.set(colour, canvas);
    return canvas;
  }

  const blob = (ctx: CanvasRenderingContext2D, current: Assets, colour: string, x: number, y: number, rx: number, ry: number, alpha: number) => {
    ctx.globalAlpha = alpha;
    ctx.drawImage(glowOf(current, colour), x - rx, y - ry, rx * 2, ry * 2);
    ctx.globalAlpha = 1;
  };

  function floorTexture({ pack, scene, theme }: DrawInput, tint: Tint): HTMLCanvasElement {
    const { w, h } = scene.plan;
    const night = theme === "night";
    const canvas = surface(w * FLOOR_PIXELS_PER_TILE, h * FLOOR_PIXELS_PER_TILE);
    const g = context(canvas);
    g.scale(FLOOR_PIXELS_PER_TILE, FLOOR_PIXELS_PER_TILE);
    const random = mulberry(21);
    const [ground, speck] = pack.art.ground[theme];
    g.fillStyle = ground;
    g.fillRect(0, 0, w, h);
    for (let i = 0; i < w * h * 0.8; i++) {
      g.fillStyle = speck;
      g.globalAlpha = 0.3 * random();
      g.fillRect(random() * w, random() * h, 0.5 + random() * 2.4, 0.08 + random() * 0.22);
    }
    g.globalAlpha = 1;
    g.strokeStyle = rgba("#000000", night ? 0.2 : 0.07);
    g.lineWidth = 0.02;
    for (let x = 5.333; x < w; x += 5.333) {
      g.beginPath();
      g.moveTo(x, 0);
      g.lineTo(x, h);
      g.stroke();
    }
    for (let y = 6.5; y < h; y += 6.5) {
      g.beginPath();
      g.moveTo(0, y);
      g.lineTo(w, y);
      g.stroke();
    }
    const patches: Patch[] = pack.art.floors.flatMap((floor) => {
      const room = pack.rooms.find((candidate) => candidate.id === floor.room);
      return room ? [{ room: floor.room, r: room.rect, pattern: floor.pattern, tone: floor[theme] }] : [];
    });
    for (const walk of pack.art.walks) patches.push({ room: null, r: walk.rect, pattern: walk.pattern, tone: walk[theme], kerb: { tone: walk.kerb[theme], edge: walk.edge } });
    for (const patch of patches) {
      const { r } = patch;
      const [a, b] = patch.tone;
      g.save();
      g.beginPath();
      g.rect(r.x, r.y, r.w, r.h);
      g.clip();
      g.fillStyle = a;
      g.fillRect(r.x, r.y, r.w, r.h);
      switch (patch.pattern) {
        case "wood":
        case "deck":
          for (let y = r.y; y < r.y + r.h; y += 0.28) {
            let x = r.x - random() * 1.2;
            while (x < r.x + r.w) {
              const length = 1.1 + random() * 1.3;
              g.fillStyle = mix(a, b, random());
              g.fillRect(x + 0.012, y + 0.012, length - 0.024, 0.256);
              x += length;
            }
          }
          break;
        case "carpet":
        case "rug":
        case "felt":
          g.fillStyle = b;
          for (let i = 0; i < r.w * r.h * 9; i++) {
            g.globalAlpha = 0.18 * random();
            g.fillRect(r.x + random() * r.w, r.y + random() * r.h, 0.05, 0.05);
          }
          g.globalAlpha = 1;
          if (patch.pattern === "felt") {
            const gradient = g.createRadialGradient(r.x + r.w / 2, r.y + r.h / 2, 0.5, r.x + r.w / 2, r.y + r.h / 2, r.w * 0.8);
            gradient.addColorStop(0, rgba(b, 0.7));
            gradient.addColorStop(1, rgba(b, 0));
            g.fillStyle = gradient;
            g.fillRect(r.x, r.y, r.w, r.h);
          }
          break;
        case "poly":
          for (let i = 0; i < r.w * r.h * 2.2; i++) {
            g.fillStyle = mix(a, b, random());
            g.globalAlpha = 0.5;
            g.fillRect(r.x + random() * r.w, r.y + random() * r.h, 0.6 + random() * 2.2, 0.1 + random() * 0.3);
          }
          g.globalAlpha = 1;
          g.fillStyle = night ? rgba("#ffffff", 0.05) : rgba("#ffffff", 0.4);
          for (let i = 0; i < 5; i++) {
            const sx = r.x + random() * r.w;
            g.beginPath();
            g.moveTo(sx, r.y);
            g.lineTo(sx + 1.6, r.y);
            g.lineTo(sx + 1.6 - 2.4, r.y + r.h);
            g.lineTo(sx - 2.4, r.y + r.h);
            g.closePath();
            g.fill();
          }
          break;
        case "grid": {
          const line = night ? tint.accent("#3be3ff") : tint.primary("#1f6fc9");
          g.strokeStyle = rgba(line, night ? 0.3 : 0.25);
          g.lineWidth = 0.03;
          for (let i = 0; i <= r.w; i++) {
            g.beginPath();
            g.moveTo(r.x + i, r.y);
            g.lineTo(r.x + i, r.y + r.h);
            g.stroke();
          }
          for (let j = 0; j <= r.h; j++) {
            g.beginPath();
            g.moveTo(r.x, r.y + j);
            g.lineTo(r.x + r.w, r.y + j);
            g.stroke();
          }
          for (let i = 0; i < r.w; i++)
            for (let j = 0; j < r.h; j++)
              if (random() < 0.18) {
                g.fillStyle = rgba(line, 0.16);
                g.fillRect(r.x + i + 0.06, r.y + j + 0.06, 0.88, 0.88);
              }
          break;
        }
        case "foil": {
          const gradient = g.createLinearGradient(r.x, r.y, r.x + r.w, r.y + r.h);
          gradient.addColorStop(0, a);
          gradient.addColorStop(0.45, b);
          gradient.addColorStop(0.55, lighten(b, 0.25));
          gradient.addColorStop(1, a);
          g.fillStyle = gradient;
          g.fillRect(r.x, r.y, r.w, r.h);
          g.strokeStyle = rgba("#ffffff", 0.35);
          g.lineWidth = 0.03;
          for (let k = -r.h; k < r.w; k += 1.2) {
            g.beginPath();
            g.moveTo(r.x + k, r.y);
            g.lineTo(r.x + k + r.h, r.y + r.h);
            g.stroke();
          }
          break;
        }
      }
      if (patch.kerb) {
        g.fillStyle = patch.kerb.tone;
        if (patch.kerb.edge === "E") g.fillRect(r.x + r.w - KERB, r.y, KERB, r.h);
        else g.fillRect(r.x, r.y, r.w, KERB);
      }
      if (patch.room === "conjoined-triangles") {
        const { rect: u } = pack.art.rug;
        const [ra, rb] = pack.art.rug[theme];
        g.fillStyle = ra;
        g.fillRect(u.x, u.y, u.w, u.h);
        g.fillStyle = rb;
        g.fillRect(u.x + 0.18, u.y + 0.18, u.w - 0.36, u.h - 0.36);
        g.fillStyle = ra;
        g.fillRect(u.x + 0.42, u.y + 0.42, u.w - 0.84, u.h - 0.84);
        g.strokeStyle = rgba("#ffffff", 0.18);
        g.lineWidth = 0.03;
        g.setLineDash([0.12, 0.12]);
        g.strokeRect(u.x + 0.3, u.y + 0.3, u.w - 0.6, u.h - 0.6);
        g.setLineDash([]);
      }
      g.restore();
    }
    g.strokeStyle = rgba("#ffffff", night ? 0.06 : 0.35);
    g.lineWidth = 0.025;
    for (const floor of pack.art.floors) {
      const rect = pack.rooms.find((candidate) => candidate.id === floor.room)?.rect;
      if (rect) g.strokeRect(rect.x + 0.02, rect.y + 0.02, rect.w - 0.04, rect.h - 0.04);
    }
    g.fillStyle = night ? rgba("#ffd98a", 0.1) : rgba("#ffffff", 0.4);
    for (const gap of scene.lights) g.fillRect(gap[0], gap[1], gap[2] - gap[0], gap[3] - gap[1]);
    const occlusion = (x: number, y: number, rx: number, ry: number, alpha: number) => {
      g.save();
      g.translate(x, y);
      g.scale(rx, ry);
      const gradient = g.createRadialGradient(0, 0, 0, 0, 0, 1);
      gradient.addColorStop(0, rgba("#000000", alpha));
      gradient.addColorStop(0.6, rgba("#000000", alpha * 0.4));
      gradient.addColorStop(1, rgba("#000000", 0));
      g.fillStyle = gradient;
      g.beginPath();
      g.arc(0, 0, 1, 0, 6.3);
      g.fill();
      g.restore();
    };
    const alpha = night ? 0.55 : 0.3;
    for (const { desk, at } of scene.seats) {
      if (desk.atWarRoom) continue;
      occlusion(at[0] + 1, at[1] + 0.55, 1.35, 0.7, alpha);
      occlusion(at[0] + 1.0, at[1] - 0.45, 0.6, 0.45, alpha);
    }
    for (const [x, y] of scene.spare) {
      occlusion(x + 1, y + 0.5 + 0.1, 1.2, 0.7, alpha);
      occlusion(x + 1, y - 0.55 + 0.1, 0.35, 0.3, alpha);
    }
    for (const spec of pack.art.props) {
      if (spec.model === "pend" || spec.model === "neon" || (spec.model !== "table" && (spec.zb ?? 0) > 3)) continue;
      const size = spec.model === "table" ? [spec.size[0] / 16 + 0.3, spec.size[1] / 16 + 0.4] : (SHADOW[spec.model] ?? [0.5, 0.4]);
      occlusion(spec.at[0], spec.at[1] + 0.1, size[0], size[1], alpha);
    }
    g.globalCompositeOperation = "screen";
    for (const [a, b] of baysOf(scene.plan)) {
      const light = g.createLinearGradient(0, 0, 0, 6.5);
      light.addColorStop(0, night ? rgba(tint.primary("#7fb4ff"), 0.22) : rgba("#ffffff", 0.5));
      light.addColorStop(1, night ? rgba(tint.primary("#7fb4ff"), 0) : rgba("#ffffff", 0));
      g.fillStyle = light;
      g.beginPath();
      g.moveTo(a, 0);
      g.lineTo(b, 0);
      g.lineTo(b + 3.2, 6.5);
      g.lineTo(a + 3.2, 6.5);
      g.closePath();
      g.fill();
    }
    g.globalCompositeOperation = "source-over";
    return canvas;
  }

  function bandTexture({ pack, scene, theme, sky, conditions }: DrawInput, tint: Tint): HTMLCanvasElement {
    const night = theme === "night";
    const palette = pack.art.palette[theme];
    const { w, bx0, bx1 } = scene.plan;
    const ppv = 8;
    const canvas = surface(w * VOXELS_PER_TILE * ppv, BAND_HEIGHT * ppv);
    const g = context(canvas);
    const gradient = g.createLinearGradient(0, 0, 0, canvas.height);
    gradient.addColorStop(0, palette.wallHi);
    gradient.addColorStop(0.7, palette.wall);
    gradient.addColorStop(1, palette.wallLo);
    g.fillStyle = gradient;
    g.fillRect(0, 0, canvas.width, canvas.height);
    const X = (t: number) => t * VOXELS_PER_TILE * ppv;
    const Z = (z: number) => (BAND_HEIGHT - z) * ppv;
    for (const floor of pack.art.floors) {
      const room = pack.rooms.find((candidate) => candidate.id === floor.room);
      if (!room || room.rect.y >= 0.5 || room.id === "stealth-garage") continue;
      g.fillStyle = rgba(floor[theme][1], night ? 0.5 : 0.4);
      g.fillRect(X(room.rect.x), Z(1.8), X(room.rect.w), ppv * 0.6);
    }
    const random = mulberry(8);
    g.fillStyle = palette.frame;
    g.fillRect(X(bx0), Z(9.1), X(bx1 - bx0), ppv * 7.2);
    const bays = baysOf(scene.plan);
    const kit: SkyKit | null = sky === undefined ? null : { g, ppv, X, Z, tint, sky: skyForTheme(sky, theme), conditions: conditions ?? null, bays };
    bays.forEach(([a, b], bay) => {
      if (kit === null) {
        const glass = g.createLinearGradient(0, Z(8.8), 0, Z(2.2));
        glass.addColorStop(0, tint.primary(night ? "#0a1436" : "#8fd0ff"));
        glass.addColorStop(1, tint.primary(night ? "#27408a" : "#e4f4ff"));
        g.fillStyle = glass;
        g.fillRect(X(a), Z(8.8), X(b - a), ppv * 6.6);
        if (night) {
          g.fillStyle = tint.primary("#cfe4ff");
          for (let i = 0; i < 6; i++) g.fillRect(X(a) + random() * X(b - a), Z(8.6) + random() * ppv * 3, 2, 2);
        } else {
          g.fillStyle = "rgba(255,255,255,0.85)";
          g.beginPath();
          g.ellipse(X(a) + X(0.7), Z(7), 18, 6, 0, 0, 6.3);
          g.fill();
        }
      } else paintBay(kit, bay);
      for (let t = 0; t < 4; t++) {
        const tx = X(a) + ((t + 0.5) * X(b - a)) / 4;
        const ty = Z(2.9) + (t % 2) * 3;
        g.fillStyle = night ? "#1b4a35" : "#3a9a5e";
        g.beginPath();
        g.arc(tx, ty, 11 + (t % 3) * 2, 0, 6.3);
        g.fill();
        g.fillStyle = night ? "#2a6a4c" : "#58b874";
        g.beginPath();
        g.arc(tx - 4, ty - 4, 7, 0, 6.3);
        g.fill();
      }
      g.fillStyle = palette.frame;
      g.fillRect(X((a + b) / 2) - 1.5, Z(8.8), 3, ppv * 6.6);
    });
    if (kit !== null) paintWallGlow(kit, w, bx0, bx1, canvas.height);
    const rail = tint.primary(night ? "#7e8dba" : "#c3cfe4");
    g.fillStyle = tint.primary(night ? "#5d6c9a" : "#9eaecb");
    g.fillRect(0, Z(9.9), canvas.width, 5);
    g.fillStyle = rail;
    g.fillRect(0, Z(9.9), canvas.width, 1.5);
    g.fillStyle = tint.primary(night ? "#4a5888" : "#8d9dc0");
    g.fillRect(X(bx0), Z(9.7), X(bx1 - bx0), 7);
    g.fillStyle = rail;
    for (let x = bx0 + 0.2; x < bx1; x += 1.4) g.fillRect(X(x), Z(9.7), 2, 7);
    const board = boardOf(pack);
    if (board) {
      g.fillStyle = "#f7f9ff";
      g.fillRect(X(board.x0), Z(board.top), X(board.width), ppv * board.height);
      g.strokeStyle = palette.frame;
      g.lineWidth = 3;
      g.strokeRect(X(board.x0), Z(board.top), X(board.width), ppv * board.height);
      g.strokeStyle = "#4a3f94";
      g.lineWidth = 2;
      g.beginPath();
      g.moveTo(X(board.left + 2.4), Z(3.4));
      g.bezierCurveTo(X(board.left + 3.5), Z(2.6), X(board.left + 4.5), Z(4.2), X(board.left + 6.7), Z(3));
      g.stroke();
    }
    g.fillStyle = palette.wallLo;
    g.fillRect(0, Z(1.2), canvas.width, ppv * 1.2);
    return canvas;
  }

  function assetsFor(input: DrawInput): Assets {
    const { theme, scene } = input;
    const tint = input.tint ?? blueTint;
    if (!assets || assets.theme !== theme || assets.tint.key !== tint.key) {
      const pack = { ...input.pack, art: tintArt(input.pack.art, tint) };
      assets = { theme, tint, pack, models: modelsOf(pack.art, theme, tint), props: propModels(), fixtures: fixtureModels(tint), siren: sirenModel(), atlases: new Map(), glows: new Map(), floorKey: "", floor: null, band: null, bandKey: "" };
    }
    const tinted = { ...input, pack: assets.pack };
    const key = JSON.stringify([scene.seats.map(({ at }) => at), scene.spare]);
    if (assets.floor === null || assets.floorKey !== key) {
      assets.floor = floorTexture(tinted, tint);
      assets.floorKey = key;
    }
    const bandKey = input.sky === undefined ? "" : `${input.sky.key}|${conditionsKey(input.conditions ?? null)}`;
    if (assets.band === null || assets.bandKey !== bandKey) {
      assets.band = bandTexture(tinted, tint);
      assets.bandKey = bandKey;
    }
    return assets;
  }

  function draw(ctx: CanvasRenderingContext2D, input: DrawInput) {
    const { scene, layout, theme, dpr, tick, motion } = input;
    const current = assetsFor(input);
    const { pack, tint } = current;
    const palette = pack.art.palette[theme];
    const night = theme === "night";
    const S = layout.scale;
    const { w: width, h: height } = scene.plan;
    const at = (x: number, y: number, z = 0) => project(layout, x, y, z);
    const reset = () => ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    const matrix = (x: number, y: number, k: number, heading: number) => {
      const turn = Math.cos(heading);
      const side = Math.sin(heading);
      const c = layout.c * turn - layout.s * side;
      const s = layout.s * turn + layout.c * side;
      ctx.setTransform(dpr * k * c, dpr * k * s * SQUASH, -dpr * k * s, dpr * k * c * SQUASH, dpr * x, dpr * y);
    };
    const quad = (x0: number, y0: number, x1: number, y1: number, z: number) => {
      const a = at(x0, y0, z);
      const b = at(x1, y0, z);
      const d = at(x1, y1, z);
      const e = at(x0, y1, z);
      ctx.beginPath();
      ctx.moveTo(a[0], a[1]);
      ctx.lineTo(b[0], b[1]);
      ctx.lineTo(d[0], d[1]);
      ctx.lineTo(e[0], e[1]);
      ctx.closePath();
    };
    const layer = (model: VoxelModel, atlas: Atlas, z: number, x: number, y: number, k: number, heading: number) => {
      const aw = model.wd * ATLAS_SCALE;
      const ah = model.dd * ATLAS_SCALE;
      matrix(x, y, k, heading);
      ctx.drawImage(atlas.canvas, z * (aw + 2 * ATLAS_PAD) + ATLAS_PAD, ATLAS_PAD, aw, ah, -aw / 2, -ah / 2, aw, ah);
    };
    const model = (m: VoxelModel, atlas: Atlas, x: number, y: number, zb: number, heading = 0, nudge: Point = { x: 0, y: 0 }) => {
      const p = at(x, y);
      const k = layout.voxel / ATLAS_SCALE;
      ctx.imageSmoothingEnabled = dpr * k < CRISP_AT;
      for (let z = 0; z < m.hd; z++) if (atlas.has[z]) layer(m, atlas, z, p[0] + nudge.x, p[1] + nudge.y - layout.lift * (z + zb), k, heading);
      ctx.imageSmoothingEnabled = true;
      reset();
    };
    const assetModel = (m: VoxelModel, x: number, y: number, zb: number, heading = 0) => model(m, atlasOf(m), x, y, zb, heading);
    const ringColour = input.outline === undefined || input.outline === null ? null : tint.primary(night ? "#8ec5ff" : "#1f6fc9");
    const outlined = (m: VoxelModel, x: number, y: number, zb: number, heading: number, ring: boolean) => {
      if (ring && ringColour !== null) {
        const silhouette = silhouetteOf(atlasOf(m), ringColour);
        for (const [dx, dy] of OUTLINE_STEPS) model(m, silhouette, x, y, zb, heading, { x: dx * OUTLINE_WIDTH, y: dy * OUTLINE_WIDTH });
      }
      assetModel(m, x, y, zb, heading);
    };

    reset();
    ctx.clearRect(0, 0, layout.w, layout.h);
    ctx.imageSmoothingEnabled = true;
    ctx.imageSmoothingQuality = "medium";

    const origin = at(width / 2, height / 2, -SLAB_DEPTH);
    const slabW = (width * Math.abs(layout.c) + height * Math.abs(layout.s)) * S * 1.18;
    const slabH = (width * Math.abs(layout.s) + height * Math.abs(layout.c)) * S * SQUASH * 1.18;
    ctx.save();
    ctx.globalAlpha = night ? 0.85 : 0.38;
    ctx.drawImage(glowOf(current, "#000000"), origin[0] - slabW / 2, origin[1] - slabH * 0.4, slabW, slabH);
    ctx.restore();
    for (let l = SLAB_DEPTH; l >= 1; l--) {
      const k = l / SLAB_DEPTH;
      const shade = mix(palette.slab0, palette.slab1, k * k);
      ctx.fillStyle = l % 3 === 0 ? lighten(shade, 0.06) : shade;
      quad(0, 0, width, height, -l);
      ctx.fill();
    }

    const o0 = at(0, 0);
    const kf = (dpr * S) / FLOOR_PIXELS_PER_TILE;
    ctx.setTransform(kf * layout.c, kf * layout.s * SQUASH, -kf * layout.s, kf * layout.c * SQUASH, dpr * o0[0], dpr * o0[1]);
    if (current.floor) ctx.drawImage(current.floor, 0, 0);
    reset();

    for (const { desk, at: home, walking } of scene.seats) {
      const seat = walking ?? home;
      if (desk.state.kind === "needs_you") {
        const q = at(seat[0] + 1.0, seat[1] + 0.1);
        blob(ctx, current, ringOf(pack, "needs_you", theme), q[0], q[1], S * 2.05, S * 1.4 * SQUASH, 0.52);
      }
      if (desk.state.kind === "coned_off" && !desk.atWarRoom) {
        ctx.save();
        quad(home[0] - 0.5, home[1] - 1.3, home[0] + 2.9, home[1] + 1.25, 0);
        ctx.lineJoin = "round";
        ctx.lineWidth = Math.max(2, S * 0.12);
        ctx.strokeStyle = INK;
        ctx.stroke();
        ctx.setLineDash([S * 0.22, S * 0.22]);
        ctx.strokeStyle = TAPE;
        ctx.stroke();
        ctx.restore();
      }
    }

    const middle = circleOf(pack);
    if (middle !== null) {
      ctx.save();
      ctx.beginPath();
      for (let k = 0; k <= RING_STEPS; k++) {
        const angle = (k / RING_STEPS) * Math.PI * 2;
        const p = at(middle[0] + Math.cos(angle) * CIRCLE_RADIUS, middle[1] + Math.sin(angle) * CIRCLE_RADIUS);
        if (k === 0) ctx.moveTo(p[0], p[1]);
        else ctx.lineTo(p[0], p[1]);
      }
      ctx.lineWidth = Math.max(1.5, S * 0.07);
      ctx.setLineDash([S * 0.28, S * 0.2]);
      ctx.strokeStyle = night ? "rgba(140, 186, 255, 0.42)" : "rgba(42, 88, 160, 0.32)";
      ctx.stroke();
      ctx.restore();
    }

    const a0 = at(0, 0);
    const b0 = at(width, 0);
    const band = current.band;
    if (band && facing(layout, "N")) {
      ctx.setTransform((dpr * (b0[0] - a0[0])) / band.width, (dpr * (b0[1] - a0[1])) / band.width, 0, (dpr * layout.lift * BAND_HEIGHT) / band.height, dpr * a0[0], dpr * (a0[1] - layout.lift * BAND_HEIGHT));
      ctx.drawImage(band, 0, 0);
      const board = boardOf(pack);
      if (board && input.wall) drawNotes(board, input.wall, band.height / BAND_HEIGHT);
      reset();
      ctx.fillStyle = palette.cap;
      quad(0, -0.38, width, 0, BAND_HEIGHT);
      ctx.fill();
    }

    function drawNotes(board: Board, wall: WallView, ppv: number) {
      const X = (t: number) => t * VOXELS_PER_TILE * ppv;
      const Z = (z: number) => (BAND_HEIGHT - z) * ppv;
      ctx.lineWidth = 1.2;
      ctx.strokeStyle = "rgba(60, 50, 120, 0.55)";
      for (const note of placeNotes(board, wall.notes)) {
        ctx.fillStyle = NOTE_COLOURS[note.stage];
        ctx.fillRect(X(note.x), Z(note.top), X(note.w), note.h * ppv);
        ctx.strokeRect(X(note.x), Z(note.top), X(note.w), note.h * ppv);
      }
      if (wall.more === 0) return;
      ctx.fillStyle = "#4a3f94";
      for (let k = 0; k < 3; k++) {
        ctx.beginPath();
        ctx.arc(X(board.x0 + board.width - 0.7 + k * 0.18), Z(3.1), ppv * 0.35, 0, 6.3);
        ctx.fill();
      }
    }

    for (const object of drawOrder(layout, scene.objects)) paint(object);
    if (input.effects !== undefined && motion) {
      reset();
      paintEffects(ctx, layout, input.effects);
    }

    if (lodOf(layout.scale) === "card") {
      reset();
      const seated = scene.seats.map(({ at: home }) => home);
      for (const plate of scene.plates) {
        const spot = plateSpot(layout, plate.seat, seated);
        if (spot !== null) paintNameplate(ctx, plate.title, spot.x, spot.y, spot.width, S, night, tint);
      }
    }

    function paint(object: SceneObject) {
      switch (object.kind) {
        case "wall":
          return wall(object.wall);
        case "figure": {
          const shape = (turns?: number): VoxelModel => {
            if (object.personaId === null) return object.pose === "still" ? figure(null, object.look, "still", turns) : owner(object.look, object.pose, turns);
            return figure(object.personaId, object.look, motion && object.state !== null ? poseFor(object.state, object.pose, object.phase, tick) : object.pose, turns);
          };
          const ring = object.personaId !== null && object.personaId === input.outline;
          if (object.heading === undefined) return outlined(shape(object.facing), object.x, object.y, object.zb, 0, ring);
          const quarter = Math.round(object.heading / (Math.PI / 2));
          const rest = object.heading - quarter * (Math.PI / 2);
          return outlined(shape(quarter), object.x, object.y, object.zb, Math.abs(rest) < SQUARE ? 0 : rest, ring);
        }
        case "monitor":
          return assetModel(current.models.monitors[object.tone], object.x, object.y, object.zb);
        case "prop":
          return assetModel(current.props[object.id], object.x, object.y, object.zb);
        case "cone":
          return assetModel(current.models.cone, object.x, object.y, object.zb);
        case "siren":
          return siren(object);
        case "pet":
          return petAt(object);
        case "ball":
          return ball(object);
        case "fixture":
          if (object.id === "stack") return stack(object);
          return assetModel(current.fixtures[object.id][fixtureLook(object.id, theme, input.waiting ?? 0)], object.x, object.y, object.zb);
        case "model":
          return assetModel(current.models[object.model], object.x, object.y, object.zb);
        case "table":
          return assetModel(current.models.table(object.size[0], object.size[1], object.fit), object.x, object.y, object.zb);
      }
    }

    function petAt(object: Extract<SceneObject, { kind: "pet" }>) {
      const { animal, colour, pose, facing, heading, petted } = object.draw;
      const floor = at(object.x, object.y, object.zb);
      blob(ctx, current, "#000000", floor[0], floor[1], S * 0.34, S * 0.17 * SQUASH, night ? 0.5 : 0.3);
      if (heading === undefined) assetModel(pet(animal, colour, pose, facing), object.x, object.y, object.zb);
      else {
        const quarter = Math.round(heading / (Math.PI / 2));
        const rest = heading - quarter * (Math.PI / 2);
        assetModel(pet(animal, colour, pose, quarter), object.x, object.y, object.zb, Math.abs(rest) < SQUARE ? 0 : rest);
      }
      if (!petted) return;
      const top = at(object.x, object.y, object.zb + sizeOf(animal, pose).h + 3);
      paintHeart(ctx, top[0], top[1], S * 0.42);
    }

    function siren(object: Extract<SceneObject, { kind: "siren" }>) {
      const floor = at(object.x, object.y, object.zb);
      blob(ctx, current, SIREN_GLOW, floor[0], floor[1] - S * 0.2, S * 1.1, S * 0.8 * SQUASH, night ? 0.5 : 0.35);
      assetModel(current.siren, object.x, object.y, object.zb);
    }

    function stack(object: Extract<SceneObject, { kind: "fixture" }>) {
      const { shown } = input.usage ?? emptyStack;
      const colours = stackColours(pack);
      assetModel(stackModel(shown, colours), object.x, object.y, object.zb);
      const top = at(object.x, object.y, object.zb + markHeight(shown));
      paintStackMark(ctx, top[0], top[1], S, shown, colours);
    }

    function ball(object: Extract<SceneObject, { kind: "ball" }>) {
      const lift = clamp(object.rise / 14, 0, 1);
      const floor = at(object.x, object.y);
      blob(ctx, current, "#000000", floor[0], floor[1], S * 0.3, S * 0.16 * SQUASH, (night ? 0.5 : 0.3) * (1 - lift * 0.5));
      assetModel(ballModel(object.state, object.spin), object.x, object.y, object.zb);
    }

    function wall(piece: Wall) {
      for (const { fill, path } of wallLayers(piece, pack.art, theme, layout)) {
        ctx.fillStyle = fill;
        ctx.beginPath();
        ctx.moveTo(path[0][0], path[0][1]);
        for (const point of path.slice(1)) ctx.lineTo(point[0], point[1]);
        ctx.closePath();
        ctx.fill();
      }
    }

    for (const { desk, at: home, walking } of scene.seats) {
      const kind = desk.state.kind;
      const seat = walking ?? home;
      if (kind === "idle" && walking === undefined && !(motion && input.effects?.touched.has(desk.personaId))) sleepMarks(seat);
      if (kind === "needs_you" && input.door?.has(desk.personaId) !== true) bubble(seat, ringOf(pack, "needs_you", theme));
      if (kind === "done" && motion) sparkles(seat, phaseOf(pack, desk.seat));
    }

    ctx.globalCompositeOperation = night ? "lighter" : "source-over";
    for (const { desk, at: home, walking } of scene.seats) {
      const kind = desk.state.kind;
      const seat = kind === "needs_you" ? (walking ?? home) : home;
      if (kind !== "needs_you" && (kind !== "working" || desk.atWarRoom)) continue;
      const g = at(seat[0] + 1.0, seat[1] - 0.1, 9);
      blob(ctx, current, ringOf(pack, kind, theme), g[0], g[1], S * 1.4, S * 1.0 * SQUASH, night ? 0.24 : 0.1);
    }
    for (const object of scene.objects) {
      if (object.kind !== "fixture" || object.id === "stack" || fixtureLook(object.id, theme, input.waiting ?? 0) !== "lit") continue;
      if (object.id === "cone") {
        const g = at(object.x, object.y, object.high * 0.6);
        blob(ctx, current, night ? "#ff8a1f" : "#ffb070", g[0], g[1], S * 1.5, S * 1.2 * SQUASH, night ? 0.36 : 0.22);
      } else if (object.id === "lamp") {
        const g = at(object.x, object.y, object.high - 2);
        blob(ctx, current, "#ffb347", g[0], g[1] + S * 0.5 * SQUASH, S * 2.6, S * 2.2 * SQUASH, 0.3);
      } else if (object.id === "console") {
        const g = at(object.x, object.y, object.high);
        blob(ctx, current, tint.accent(night ? "#3be3ff" : "#9feeff"), g[0], g[1], S * 0.9, S * 0.6 * SQUASH, night ? 0.22 : 0.12);
      }
    }
    for (const spec of pack.art.props) {
      if (spec.model === "lamp") {
        const g = at(spec.at[0], spec.at[1], 14);
        blob(ctx, current, night ? "#ffb347" : "#ffe0a8", g[0], g[1] + S * 0.5 * SQUASH, S * 2.6, S * 2.2 * SQUASH, night ? 0.28 : 0.2);
      } else if (spec.model === "pend") {
        const g = at(spec.at[0], spec.at[1], (spec.zb ?? 0) + 1);
        blob(ctx, current, night ? "#ffd98a" : "#fff0c8", g[0], g[1], S * 1.3, S * 1.0 * SQUASH, night ? 0.2 : 0.14);
      } else if (spec.model === "neon") {
        const g = at(spec.at[0], spec.at[1], 12);
        blob(ctx, current, night ? "#ff5a82" : "#ff8aa4", g[0], g[1] + S * 0.4 * SQUASH, S * 2.2, S * 1.4 * SQUASH, night ? 0.3 : 0.16);
      }
    }
    ctx.globalCompositeOperation = "source-over";

    for (const { word, pixel, x, y, w, h: tall } of input.door?.values() ?? []) {
      bubbleShape(ctx, x, y, w, tall);
      drawPixelText(ctx, word, x + w / 2, y + tall / 2, pixel, ringOf(pack, "needs_you", "day"), "#ffffff");
    }

    function bubble(seat: [number, number], colour: string) {
      const head = at(seat[0] + 1.0, seat[1] - 0.5, FIGURE_HEIGHT);
      const bx = head[0] + S * 0.45;
      const by = head[1] - S * MARK_RISE;
      const bw = S * 0.8;
      const bh = S * 0.7;
      speechBubble(ctx, colour, bx, by, bw, bh);
    }

    function sparkles(seat: [number, number], phase: number) {
      ctx.save();
      ctx.fillStyle = pack.art.sparkle[theme];
      for (let i = 0; i < 4; i++) {
        const u = (((tick * TICK_MS) / 1000) * 0.9 + i * 0.27 + phase) % 1;
        const head = at(seat[0] + 1.0 + (i - 1.5) * 0.4, seat[1] - 0.5, 18 + u * 8);
        const r = S * 0.07 * (1 + (i & 1));
        ctx.globalAlpha = Math.sin(u * Math.PI);
        ctx.beginPath();
        ctx.moveTo(head[0], head[1] - r * 2);
        ctx.lineTo(head[0] + r, head[1]);
        ctx.lineTo(head[0], head[1] + r * 2);
        ctx.lineTo(head[0] - r, head[1]);
        ctx.closePath();
        ctx.fill();
      }
      ctx.restore();
    }

    function sleepMarks(seat: [number, number]) {
      const head = at(seat[0] + 1.0, seat[1] - 0.4, 17);
      const size = Math.max(9, S * 0.34) * 0.6;
      ctx.save();
      ctx.strokeStyle = sleepInk(night);
      ctx.lineWidth = Math.max(1, size * 0.22);
      ctx.lineJoin = "round";
      ctx.lineCap = "round";
      for (let i = 0; i < 3; i++) {
        const u = (i + 1) / 4;
        const x = head[0] + S * 0.5 + u * S * 0.5 + i * 4;
        const y = head[1] - S * 0.1 - u * S * 0.9;
        ctx.globalAlpha = Math.sin(u * Math.PI) * 0.9;
        ctx.beginPath();
        ctx.moveTo(x, y - size);
        ctx.lineTo(x + size, y - size);
        ctx.lineTo(x, y);
        ctx.lineTo(x + size, y);
        ctx.stroke();
      }
      ctx.restore();
    }
  }

  return { draw, figure, owner, pet, hang, stand, atlasOf, models: () => assets?.models ?? null };
}
