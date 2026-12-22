import { pathOf, type City, type Rect } from "./citymodel.ts";
import { shapeOf, type Part, type Shape } from "./cityshape.ts";
import { mix, mulberry } from "./colour.ts";
import { skyForTheme, skyOf } from "./floorsky.ts";
import { grey } from "./floorskydraw.ts";
import { CLOUDY, type Conditions, type WeatherKind } from "./floorweather.ts";

export type Drop = { x: number; y: number; size: number };
export type Air = { drops: Drop[]; flakes: Drop[]; fog: number; veil: number; shadows: Rect[]; snowy: boolean };
export type Face = { nx: number; ny: number; x: number; y: number; width: number; z0: number; z1: number };
export type SkyColours = { top: string; bottom: string; glow: string | null; glowAmount: number };

const SIGNS = 10;
const signsMemo = new WeakMap<City, number[]>();

export function signsOf(city: City): number[] {
  let known = signsMemo.get(city);
  if (known === undefined) {
    const ranked = [...city.buildings].sort((a, b) => shapeOf(b).top - shapeOf(a).top || (pathOf(a) < pathOf(b) ? -1 : 1));
    known = ranked.slice(0, SIGNS).map((building) => building.id);
    signsMemo.set(city, known);
  }
  return known;
}

export function signText(name: string, room: number): string {
  const letters = [...name];
  if (letters.length <= room) return name;
  return room < 2 ? "" : `${letters.slice(0, room - 1).join("")}…`;
}

export function signFace(shape: Shape, s: number, c: number): Face | null {
  const sides = [[1, 0], [-1, 0], [0, 1], [0, -1]].filter(([nx, ny]) => nx * s + ny * c > 1e-6);
  sides.sort(([ax, ay], [bx, by]) => ax * c - ay * s - (bx * c - by * s));
  const broad = shape.parts.filter((part) => part.x1 - part.x0 >= 2 && part.y1 - part.y0 >= 2);
  const mast = Math.max(0, ...broad.map((part) => part.z1));
  let best: Face | null = null;
  let flush = 0;
  for (const [nx, ny] of sides) {
    const widthOf = (part: Part) => (nx === 0 ? part.x1 - part.x0 : part.y1 - part.y0);
    const planeOf = (part: Part) => (nx > 0 ? part.x1 : nx < 0 ? -part.x0 : ny > 0 ? part.y1 : -part.y0);
    const wide = shape.parts.filter((part) => widthOf(part) >= 2);
    const outermost = Math.max(...wide.map(planeOf));
    const wall = wide.filter((part) => planeOf(part) === outermost).sort((a, b) => a.z0 - b.z0 || widthOf(b) - widthOf(a));
    if (wall.length === 0) continue;
    const [foot] = wall;
    const height = Math.max(...wall.map((part) => part.z1)) - foot.z0;
    if (best !== null && height <= flush) continue;
    flush = height;
    const x = nx === 0 ? (foot.x0 + foot.x1) / 2 : nx > 0 ? foot.x1 : foot.x0;
    const y = ny === 0 ? (foot.y0 + foot.y1) / 2 : ny > 0 ? foot.y1 : foot.y0;
    best = { nx, ny, x, y, width: widthOf(foot), z0: foot.z0, z1: Math.max(mast, foot.z1) };
  }
  return best;
}

const fraction = (value: number): number => value - Math.floor(value);

function falling(seed: number, count: number, seconds: number, speed: number, drift: number, sway: number): Drop[] {
  const random = mulberry(seed);
  return Array.from({ length: count }, () => {
    const [x, y, size] = [random(), random(), 0.5 + random() * 0.5];
    const fallen = seconds * speed * size;
    return { x: fraction(x + fallen * drift + Math.sin(fallen * 18 + x * 40) * sway), y: fraction(y + fallen), size };
  });
}

const SHADOWS: Partial<Record<WeatherKind, number>> = { partly_cloudy: 3, cloudy: 6 };

function shadowsAt(count: number, seconds: number): Rect[] {
  const random = mulberry(29);
  return Array.from({ length: count }, (_, i) => {
    const [along, w, d] = [(i + random() * 0.6) / count, 0.2 + random() * 0.16, 0.16 + random() * 0.14];
    return { x: fraction(along + seconds * 0.012) * (1 + w) - w, y: random() * (1 - d), w, d };
  });
}

export function airOf(conditions: Conditions | null, seconds: number, motion: boolean): Air {
  const kind = conditions?.kind;
  const t = motion ? seconds : 0;
  const storm = kind === "storm";
  return {
    drops: storm || kind === "rain" ? falling(61, storm ? 520 : 300, t, storm ? 1.5 : 1.1, -0.18, 0).map((drop) => ({ ...drop, size: storm ? drop.size * 1.4 : drop.size })) : [],
    flakes: kind === "snow" ? falling(67, 420, t, 0.09, -0.1, 0.004) : [],
    fog: kind === "fog" ? 1 : 0,
    veil: storm ? 1 : kind === "rain" || kind === "snow" ? 0.6 : 0,
    shadows: shadowsAt(kind === undefined ? 0 : (SHADOWS[kind] ?? 0), t),
    snowy: kind === "snow",
  };
}

export const airMoves = (kind: WeatherKind | undefined): boolean => kind !== undefined && CLOUDY.has(kind);

export function skyColoursOf(ms: number, night: boolean, kind: WeatherKind | null, recolour: (colour: string) => string): SkyColours {
  const sky = skyForTheme(skyOf(ms), night ? "night" : "day");
  const covered = kind !== null && kind !== "clear" && kind !== "partly_cloudy";
  const under = (colour: string) => recolour(covered ? mix(grey(colour, kind), "#0b1226", sky.stars * 0.6) : grey(colour, kind));
  return {
    top: under(sky.top),
    bottom: under(sky.bottom),
    glow: sky.glow,
    glowAmount: sky.glowAmount * (covered ? 0.25 : 0.55),
  };
}
