import { blue, fromLch, lchOf, parseHex, type Hex } from "./colour.ts";
import type { Art, Pair, Palette, Theme, Tone } from "./pack.ts";

export type Recolour = (colour: string) => string;
export type Tint = { readonly key: string; readonly primary: Recolour; readonly accent: Recolour; readonly wash: Recolour };

const WASH = 0.14;
const WASH_CHROMA = 0.09;
const CHROMA_CAP = 1.3;
const TINTS_KEPT = 64;

const same: Recolour = (colour) => colour;
const radians = (degrees: number): number => (degrees * Math.PI) / 180;

function hexOf(colour: string): Hex {
  const parsed = parseHex(colour);
  if (parsed === null) throw new Error(`not a colour: ${colour}`);
  return parsed;
}

function remembered(recolour: (hex: Hex) => string): Recolour {
  const known = new Map<string, string>();
  return (colour) => {
    const found = known.get(colour) ?? recolour(hexOf(colour));
    known.set(colour, found);
    return found;
  };
}

function follow(picked: Hex, reference: Hex): Recolour {
  if (picked === reference) return same;
  const chosen = lchOf(picked);
  const today = lchOf(reference);
  const scale = Math.min(CHROMA_CAP, chosen.c / today.c);
  const turn = chosen.h - today.h;
  return remembered((hex) => {
    const { l, c, h } = lchOf(hex);
    return fromLch(l, c * scale, h + turn);
  });
}

function washTowards(primary: Hex): Recolour {
  if (primary === blue.primary) return same;
  const chosen = lchOf(primary);
  const chroma = Math.min(chosen.c * 0.5, WASH_CHROMA);
  const towardA = chroma * Math.cos(radians(chosen.h)) * WASH;
  const towardB = chroma * Math.sin(radians(chosen.h)) * WASH;
  return remembered((hex) => {
    const { l, c, h } = lchOf(hex);
    const a = c * Math.cos(radians(h)) * (1 - WASH) + towardA;
    const b = c * Math.sin(radians(h)) * (1 - WASH) + towardB;
    return fromLch(l, Math.hypot(a, b), (Math.atan2(b, a) * 180) / Math.PI);
  });
}

const tints = new Map<string, Tint>();

export function tintOf(primary: Hex, accent: Hex): Tint {
  const key = `${primary}${accent}`;
  const known = tints.get(key);
  if (known !== undefined) return known;
  const made: Tint = { key, primary: follow(primary, blue.primary), accent: follow(accent, blue.accent), wash: washTowards(primary) };
  if (tints.size >= TINTS_KEPT) tints.clear();
  tints.set(key, made);
  return made;
}

export const blueTint: Tint = tintOf(blue.primary, blue.accent);

const pair = (recolour: Recolour, [a, b]: Pair): Pair => [recolour(a), recolour(b)];
const tone = (recolour: Recolour, { night, day }: Tone): Tone => ({ night: recolour(night), day: recolour(day) });
const both = <T>(make: (theme: Theme) => T): Record<Theme, T> => ({ night: make("night"), day: make("day") });

function palette(tint: Tint, p: Palette): Palette {
  const { primary, accent, wash } = tint;
  return {
    wall: primary(p.wall),
    wallHi: primary(p.wallHi),
    wallLo: primary(p.wallLo),
    cap: primary(p.cap),
    glass: accent(p.glass),
    frame: primary(p.frame),
    desk: primary(p.desk),
    deskHi: primary(p.deskHi),
    deskLo: primary(p.deskLo),
    chair: primary(p.chair),
    slab0: wash(p.slab0),
    slab1: wash(p.slab1),
    foil: primary(p.foil),
    foilHi: primary(p.foilHi),
  };
}

export function tintArt(art: Art, tint: Tint): Art {
  const { primary, wash } = tint;
  const kept = art.wash;
  const at = (washed: readonly number[], index: number): Recolour => (washed.includes(index) ? wash : primary);
  return {
    ...art,
    palette: both((theme) => palette(tint, art.palette[theme])),
    ground: both((theme) => pair(primary, art.ground[theme])),
    floors: art.floors.map((floor) => {
      const recolour = kept.rooms.includes(floor.room) ? wash : primary;
      return { ...floor, night: pair(recolour, floor.night), day: pair(recolour, floor.day) };
    }),
    walks: art.walks.map((walk) => ({ ...walk, night: pair(primary, walk.night), day: pair(primary, walk.day), kerb: tone(primary, walk.kerb) })),
    shades: { brick: both((theme) => pair(wash, art.shades.brick[theme])), navy: both((theme) => pair(primary, art.shades.navy[theme])) },
    tables: art.tables.map((table, index) => tone(at(kept.tables, index), table)),
    rug: { ...art.rug, night: [primary(art.rug.night[0]), wash(art.rug.night[1])], day: [primary(art.rug.day[0]), wash(art.rug.day[1])] },
  };
}

export const BACKDROP: Record<Theme, [string, string, string]> = { day: ["#ffffff", "#dbe8f6", "#bfd3ea"], night: ["#111c3a", "#070c1c", "#04060e"] };

export const backdropOf = (tint: Tint): [string, string][] => (["day", "night"] as const).flatMap((theme) => BACKDROP[theme].map((colour, step): [string, string] => [`--${theme}-stage-${step}`, tint.primary(colour)]));
