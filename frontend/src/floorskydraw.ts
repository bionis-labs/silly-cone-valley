import { mix, mulberry, rgba } from "./colour.ts";
import type { Sky } from "./floorsky.ts";
import { cloudCount, type Conditions, type WeatherKind } from "./floorweather.ts";
import type { Tint } from "./floortint.ts";

export type SkyKit = {
  g: CanvasRenderingContext2D;
  ppv: number;
  X: (tile: number) => number;
  Z: (voxel: number) => number;
  tint: Tint;
  sky: Sky;
  conditions: Conditions | null;
  bays: [number, number][];
};

const GLASS_TOP = 8.8;
const GLASS_HEIGHT = 6.6;
const GREY: Partial<Record<WeatherKind, [string, number]>> = {
  partly_cloudy: ["#9fb0c8", 0.12],
  cloudy: ["#8d98ab", 0.5],
  rain: ["#6f7a8e", 0.6],
  storm: ["#3a4054", 0.75],
  snow: ["#b4bccb", 0.55],
  fog: ["#a9b2c0", 0.7],
};
const CLOUD_SHAPES: readonly (readonly [number, number][])[] = [
  [[2, 2], [1, 4], [0, 6], [1, 4]],
  [[3, 3], [1, 6], [0, 8], [2, 5]],
  [[1, 3], [0, 5], [1, 3]],
];
const CLOUD_LEVELS = [1.1, 2.4, 3.6, 1.8, 3.0];
const BOLT: readonly [number, number][] = [[0, 0], [-1, 2], [1, 4], [-1, 6], [0, 8]];

export const grey = (colour: string, kind: WeatherKind | null): string => {
  const entry = kind === null ? undefined : GREY[kind];
  return entry === undefined ? colour : mix(colour, entry[0], entry[1]);
};

const cloudColour = (kind: WeatherKind, sky: Sky): string => {
  const day = kind === "storm" ? "#59627a" : kind === "rain" ? "#aab4c4" : "#ffffff";
  const lit = sky.glow === null ? day : mix(day, sky.glow, sky.glowAmount * 0.35);
  return mix(lit, "#18224a", Math.min(0.75, sky.stars * 0.7));
};

function paintClouds(kit: SkyKit, kind: WeatherKind, drift: number, x0: number, y0: number, width: number) {
  const { g, ppv, sky } = kit;
  const count = cloudCount(kind);
  if (count === 0) return;
  const cell = ppv * 0.7;
  const span = width + 12 * cell;
  const random = mulberry(41);
  const colour = cloudColour(kind, sky);
  const shade = mix(colour, "#6a7690", 0.35);
  for (let i = 0; i < count; i++) {
    const shape = CLOUD_SHAPES[Math.floor(random() * CLOUD_SHAPES.length)];
    const home = ((i + 0.5 + (random() - 0.5) * 0.4) / count) * span;
    const along = (((home + drift * cell) % span) + span) % span - 10 * cell;
    const top = y0 + ppv * (CLOUD_LEVELS[i % CLOUD_LEVELS.length] * 0.5 + 0.2);
    shape.forEach(([indent, cells], row) => {
      g.fillStyle = row === shape.length - 1 ? shade : colour;
      g.fillRect(Math.round(x0 + along + indent * cell), Math.round(top + row * cell), cells * cell, cell);
    });
  }
}

function paintRain(kit: SkyKit, x: number, y: number, width: number, height: number, bay: number, heavy: boolean) {
  const { g } = kit;
  const random = mulberry(97 + bay);
  g.fillStyle = rgba(heavy ? "#c4d2ea" : "#d4e2f4", heavy ? 0.7 : 0.6);
  for (let i = 0; i < (heavy ? 22 : 15); i++) {
    const px = Math.round(x + random() * (width - 6));
    const py = Math.round(y + height * 0.3 + random() * (height * 0.62));
    g.fillRect(px + 1, py, 2, 4);
    g.fillRect(px, py + 4, 2, 3);
  }
}

function paintSnow(kit: SkyKit, x: number, y: number, width: number, height: number, bay: number) {
  const { g } = kit;
  const random = mulberry(151 + bay);
  g.fillStyle = "rgba(255,255,255,0.92)";
  for (let i = 0; i < 20; i++) {
    const size = random() < 0.35 ? 4 : 3;
    g.fillRect(Math.round(x + random() * (width - size)), Math.round(y + height * 0.2 + random() * (height * 0.74)), size, size);
  }
}

function paintFog(kit: SkyKit, x: number, y: number, width: number, height: number) {
  const { g } = kit;
  const band = g.createLinearGradient(0, y + height * 0.35, 0, y + height);
  band.addColorStop(0, "rgba(232,238,246,0)");
  band.addColorStop(0.55, `rgba(232,238,246,${0.5 - kit.sky.stars * 0.3})`);
  band.addColorStop(1, `rgba(232,238,246,${0.72 - kit.sky.stars * 0.4})`);
  g.fillStyle = band;
  g.fillRect(x, y + height * 0.35, width, height * 0.65);
}

function paintBody(kit: SkyKit, bay: number, x: number, y: number, width: number, height: number, hidden: number) {
  const { g, sky, ppv, bays } = kit;
  const body = sky.body;
  if (body === null || hidden >= 1) return;
  const along = body.across * bays.length;
  if (Math.floor(along) !== bay) return;
  const cell = Math.round(ppv * 0.6);
  const cx = Math.round(x + (along - bay) * (width - 5 * cell) + 2.5 * cell);
  const cy = Math.round(y + height - ppv * 1.6 - body.height * (height - ppv * 3.2));
  g.save();
  g.globalAlpha = 1 - hidden;
  const sun = body.kind === "sun";
  g.fillStyle = rgba(sun ? "#ffe27a" : "#dfe8ff", 0.22);
  g.fillRect(cx - 3.5 * cell, cy - 3.5 * cell, 7 * cell, 7 * cell);
  g.fillStyle = sun ? "#ffe27a" : "#eef3ff";
  g.fillRect(cx - 1.5 * cell, cy - 2.5 * cell, 3 * cell, 5 * cell);
  g.fillRect(cx - 2.5 * cell, cy - 1.5 * cell, 5 * cell, 3 * cell);
  if (!sun) {
    g.fillStyle = mix(kit.tint.primary(sky.top), kit.tint.primary(sky.bottom), 0.5);
    g.fillRect(cx - 0.5 * cell, cy - 2.5 * cell, 2 * cell, 2 * cell);
    g.fillRect(cx + 0.5 * cell, cy - 1.5 * cell, 2 * cell, 3 * cell);
  }
  g.restore();
}

function paintFlash(kit: SkyKit, bay: number, x: number, y: number, width: number, height: number) {
  const { g, ppv, conditions } = kit;
  if (conditions === null || !conditions.flash) return;
  g.fillStyle = "rgba(255,255,255,0.4)";
  g.fillRect(x, y, width, height);
  if (Math.floor(conditions.drift / 7) % kit.bays.length !== bay) return;
  const cell = ppv / 2;
  g.fillStyle = "#fff7c0";
  for (let i = 0; i < BOLT.length; i++) g.fillRect(Math.round(x + width * 0.5 + BOLT[i][0] * cell * 1.5), Math.round(y + ppv * 1.4 + i * cell * 1.2), 2 * cell, 1.6 * cell);
}

export function paintBay(kit: SkyKit, bay: number): void {
  const { g, ppv, X, Z, tint, sky, conditions, bays } = kit;
  const [a, b] = bays[bay];
  const x = X(a);
  const width = X(b - a);
  const y = Z(GLASS_TOP);
  const height = ppv * GLASS_HEIGHT;
  const kind = conditions === null ? null : conditions.kind;
  const covered = kind === "cloudy" || kind === "rain" || kind === "storm" || kind === "snow" || kind === "fog";
  const gradient = g.createLinearGradient(0, y, 0, y + height);
  gradient.addColorStop(0, tint.primary(grey(sky.top, kind)));
  gradient.addColorStop(1, tint.primary(grey(sky.bottom, kind)));
  g.fillStyle = gradient;
  g.fillRect(x, y, width, height);
  if (sky.glow !== null && sky.glowAmount > 0) {
    const glow = g.createLinearGradient(0, y + height * 0.35, 0, y + height);
    glow.addColorStop(0, rgba(sky.glow, 0));
    glow.addColorStop(1, rgba(sky.glow, sky.glowAmount * (covered ? 0.25 : 0.55)));
    g.fillStyle = glow;
    g.fillRect(x, y + height * 0.35, width, height * 0.65);
  }
  g.save();
  g.beginPath();
  g.rect(x, y, width, height);
  g.clip();
  const stars = covered ? 0 : sky.stars;
  if (stars > 0.15) {
    const random = mulberry(8 + bay);
    g.fillStyle = tint.primary("#cfe4ff");
    for (let i = 0; i < Math.round(stars * 7); i++) g.fillRect(x + random() * width, y + random() * ppv * 3.2, 2, 2);
  }
  paintBody(kit, bay, x, y, width, height, kind === "cloudy" ? 0.5 : kind === "rain" || kind === "storm" || kind === "snow" || kind === "fog" ? 1 : kind === "partly_cloudy" ? 0.15 : 0);
  if (conditions === null) {
    if (sky.stars < 0.5) {
      g.fillStyle = `rgba(255,255,255,${0.85 * (1 - sky.stars)})`;
      g.beginPath();
      g.ellipse(x + X(0.7), Z(7), 18, 6, 0, 0, 6.3);
      g.fill();
    }
  } else {
    const span = X(bays[bays.length - 1][1]) - X(bays[0][0]);
    paintClouds({ ...kit, g }, conditions.kind, conditions.drift, X(bays[0][0]), y, span);
    if (conditions.kind === "rain" || conditions.kind === "storm") paintRain(kit, x, y, width, height, bay, conditions.kind === "storm");
    if (conditions.kind === "snow") paintSnow(kit, x, y, width, height, bay);
    if (conditions.kind === "fog") paintFog(kit, x, y, width, height);
    paintFlash(kit, bay, x, y, width, height);
  }
  g.restore();
}

export function paintWallGlow(kit: SkyKit, w: number, bx0: number, bx1: number, height: number): void {
  const { g, X, sky } = kit;
  if (sky.glow === null || sky.glowAmount < 0.2) return;
  g.fillStyle = rgba(sky.glow, sky.glowAmount * 0.14);
  g.fillRect(0, 0, X(bx0), height);
  g.fillRect(X(bx1 - 0.4), 0, X(w - bx1 + 0.4), height);
}
