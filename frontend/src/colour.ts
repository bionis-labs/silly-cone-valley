export const clamp = (value: number, low: number, high: number): number => Math.min(high, Math.max(low, value));

type Rgb = [number, number, number];

const hexRgb = (hex: string): Rgb => {
  const digits = hex.replace("#", "");
  return [parseInt(digits.slice(0, 2), 16), parseInt(digits.slice(2, 4), 16), parseInt(digits.slice(4, 6), 16)];
};

const rgbHex = ([r, g, b]: Rgb): string => `#${[r, g, b].map((part) => clamp(Math.round(part), 0, 255).toString(16).padStart(2, "0")).join("")}`;

const mixed = new Map<string, string>();

export function mix(from: string, to: string, amount: number): string {
  const key = `${from}${to}${amount}`;
  const known = mixed.get(key);
  if (known !== undefined) return known;
  const a = hexRgb(from);
  const b = hexRgb(to);
  const result = rgbHex([a[0] + (b[0] - a[0]) * amount, a[1] + (b[1] - a[1]) * amount, a[2] + (b[2] - a[2]) * amount]);
  mixed.set(key, result);
  return result;
}

export const lighten = (colour: string, amount: number): string => mix(colour, "#ffffff", amount);
export const darken = (colour: string, amount: number): string => mix(colour, "#000000", amount);

export function rgba(hex: string, alpha: number): string {
  const [r, g, b] = hexRgb(hex);
  return `rgba(${r},${g},${b},${alpha})`;
}

export function mulberry(seed: number): () => number {
  let state = seed;
  return () => {
    state |= 0;
    state = (state + 0x6d2b79f5) | 0;
    let t = Math.imul(state ^ (state >>> 15), 1 | state);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

export type Hex = string & { readonly brand: "Hex" };

const hexPattern = /^#[0-9a-f]{6}$/;

export function parseHex(value: unknown): Hex | null {
  if (typeof value !== "string") return null;
  const lower = value.trim().toLowerCase();
  return hexPattern.test(lower) ? (lower as Hex) : null;
}

function hexConstant(value: string): Hex {
  const parsed = parseHex(value);
  if (parsed === null) throw new Error(`not a colour: ${value}`);
  return parsed;
}

export type Lch = { readonly l: number; readonly c: number; readonly h: number };

const toLinear = (part: number): number => (part <= 0.04045 ? part / 12.92 : ((part + 0.055) / 1.055) ** 2.4);
const toGamma = (part: number): number => (part <= 0.0031308 ? 12.92 * part : 1.055 * part ** (1 / 2.4) - 0.055);
const linearRgb = (hex: Hex): Rgb => hexRgb(hex).map((part) => toLinear(part / 255)) as Rgb;

function linearToLab([r, g, b]: Rgb): Rgb {
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  return [
    0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s,
    1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s,
    0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s,
  ];
}

function labToLinear([lightness, a, b]: Rgb): Rgb {
  const l = (lightness + 0.3963377774 * a + 0.2158037573 * b) ** 3;
  const m = (lightness - 0.1055613458 * a - 0.0638541728 * b) ** 3;
  const s = (lightness - 0.0894841775 * a - 1.291485548 * b) ** 3;
  return [
    4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
    -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
    -0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s,
  ];
}

export function lchOf(hex: Hex): Lch {
  const [l, a, b] = linearToLab(linearRgb(hex));
  const degrees = (Math.atan2(b, a) * 180) / Math.PI;
  return { l, c: Math.hypot(a, b), h: degrees < 0 ? degrees + 360 : degrees };
}

const lchToLinear = (l: number, c: number, h: number): Rgb => labToLinear([l, c * Math.cos((h * Math.PI) / 180), c * Math.sin((h * Math.PI) / 180)]);
const inGamut = (rgb: Rgb): boolean => rgb.every((part) => part >= -1e-4 && part <= 1 + 1e-4);

export function fromLch(lightness: number, chroma: number, hue: number): Hex {
  const l = clamp(lightness, 0, 1);
  const c = Math.max(0, chroma);
  let linear = lchToLinear(l, c, hue);
  if (!inGamut(linear)) {
    let low = 0;
    let high = c;
    for (let i = 0; i < 22; i++) {
      const middle = (low + high) / 2;
      if (inGamut(lchToLinear(l, middle, hue))) low = middle;
      else high = middle;
    }
    linear = lchToLinear(l, low, hue);
  }
  return rgbHex(linear.map((part) => toGamma(clamp(part, 0, 1)) * 255) as Rgb) as Hex;
}

export function luminance(hex: Hex): number {
  const [r, g, b] = linearRgb(hex);
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

export function contrast(a: Hex, b: Hex): number {
  const x = luminance(a);
  const y = luminance(b);
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}

export function distance(a: Hex, b: Hex): number {
  const [l1, a1, b1] = linearToLab(linearRgb(a));
  const [l2, a2, b2] = linearToLab(linearRgb(b));
  return Math.hypot(l1 - l2, a1 - a2, b1 - b2);
}

type Direction = 1 | -1;

function solve(start: number, c: number, h: number, against: readonly Hex[], target: number, direction: Direction): number {
  const passes = (l: number): boolean => against.every((ground) => contrast(fromLch(l, c, h), ground) >= target);
  if (passes(start)) return start;
  const end = direction > 0 ? 1 : 0;
  if (!passes(end)) return end;
  let failing = start;
  let passing: number = end;
  for (let i = 0; i < 26; i++) {
    const middle = (failing + passing) / 2;
    if (passes(middle)) passing = middle;
    else failing = middle;
  }
  return passing;
}

const solved = (seed: Lch, against: readonly Hex[], target: number, direction: Direction): Hex =>
  fromLch(solve(seed.l, seed.c, seed.h, against, target, direction), seed.c, seed.h);

export type Theme = "night" | "day";

export const tokenNames = [
  "bg",
  "rail",
  "surface",
  "raised",
  "sunken",
  "hover",
  "selected",
  "line",
  "lineStrong",
  "text",
  "text2",
  "muted",
  "primary",
  "primaryFill",
  "onPrimary",
  "accent",
  "focus",
  "surfaceLo",
  "primaryLo",
] as const;

export type TokenName = (typeof tokenNames)[number];
export type Tokens = Readonly<Record<TokenName, Hex>>;

export const cssToken: Readonly<Record<TokenName, string>> = {
  bg: "bg",
  rail: "rail",
  surface: "surface",
  raised: "raised",
  sunken: "sunken",
  hover: "hover",
  selected: "selected",
  line: "border",
  lineStrong: "border-strong",
  text: "text",
  text2: "text-2",
  muted: "muted",
  primary: "primary",
  primaryFill: "primary-fill",
  onPrimary: "on-primary",
  accent: "accent",
  focus: "focus",
  surfaceLo: "surface-lo",
  primaryLo: "primary-lo",
};

type Step = readonly [lightness: number, chroma: number];
type Ramp = "bg" | "rail" | "surface" | "raised" | "sunken" | "hover" | "line" | "lineStrong" | "text" | "text2" | "muted" | "surfaceLo";

const ladders: Record<Theme, Record<Ramp, Step>> = {
  night: {
    bg: [0.15, 0.44],
    rail: [0.122, 0.4],
    surface: [0.185, 0.72],
    raised: [0.221, 0.865],
    sunken: [0.15, 0.44],
    hover: [0.283, 1.21],
    line: [0.293, 1.05],
    lineStrong: [0.525, 1.42],
    text: [0.95, 0.5],
    text2: [0.778, 1.06],
    muted: [0.67, 1.23],
    surfaceLo: [0.1, 0.5],
  },
  day: {
    bg: [0.977, 0.18],
    rail: [0.93, 0.5],
    surface: [1, 0],
    raised: [1, 0],
    sunken: [0.951, 0.33],
    hover: [0.958, 0.31],
    line: [0.864, 0.63],
    lineStrong: [0.626, 1.04],
    text: [0.237, 1.02],
    text2: [0.432, 1.15],
    muted: [0.521, 1.02],
    surfaceLo: [0.85, 0.75],
  },
};

const neutralTint = 0.3;
const neutralCap = 0.065;
const achromatic = 0.03;
const white = hexConstant("#ffffff");

export const staticDanger: Readonly<Record<Theme, Hex>> = { night: hexConstant("#ff6a4d"), day: hexConstant("#8a0700") };

type Fill = { readonly fill: Hex; readonly on: Hex; readonly moved: number; readonly score: number };

function fillPair(seed: Lch, ink: Hex, theme: Theme, surfaces: readonly Hex[]): Fill {
  const outward: Direction = theme === "night" ? 1 : -1;
  const options = [white, ink].map((on): Fill => {
    const away: Direction = luminance(on) > 0.5 ? -1 : 1;
    const labelled = solve(seed.l, seed.c, seed.h, [on], 4.5, away);
    const l = solve(labelled, seed.c, seed.h, surfaces, 3, outward);
    const fill = fromLch(l, seed.c, seed.h);
    const score = Math.min(contrast(fill, on) / 4.5, ...surfaces.map((surface) => contrast(fill, surface) / 3));
    return { fill, on, moved: Math.abs(l - seed.l), score };
  });
  const passing = options.filter((option) => option.score >= 1).sort((a, b) => a.moved - b.moved);
  return passing.find((option) => option.on === white && option.moved < 0.09) ?? passing[0] ?? [...options].sort((a, b) => b.score - a.score)[0];
}

const lighterOrDarker = (now: Hex, picked: number): string => (lchOf(now).l > picked ? "lighter" : "darker");

export type Derived = { readonly tokens: Tokens; readonly notes: readonly string[] };

export function deriveWithNotes(primary: Hex, accent: Hex, theme: Theme): Derived {
  const night = theme === "night";
  const up: Direction = night ? 1 : -1;
  const p = lchOf(primary);
  const a = lchOf(accent);
  const plainPrimary = p.c < achromatic;
  const plainAccent = a.c < achromatic;
  const hue = plainPrimary ? (plainAccent ? 0 : a.h) : p.h;
  const tint = plainPrimary ? 0 : Math.min(p.c * neutralTint, neutralCap);
  const ladder = ladders[theme];
  const step = (ramp: Ramp): Lch => ({ l: ladder[ramp][0], c: tint * ladder[ramp][1], h: hue });
  const neutral = (ramp: Ramp): Hex => fromLch(ladder[ramp][0], tint * ladder[ramp][1], hue);

  const bg = neutral("bg");
  const rail = neutral("rail");
  const surface = neutral("surface");
  const raised = neutral("raised");
  const sunken = neutral("sunken");
  const hover = neutral("hover");
  const selected = night ? fromLch(0.3, Math.min(p.c * 0.38, 0.065), p.h) : fromLch(0.931, Math.min(p.c * 0.17, 0.04), p.h);
  const grounds = [bg, rail, surface, raised, sunken, hover];

  const primarySeed: Lch = plainPrimary ? { l: night ? 0.93 : 0.22, c: 0, h: hue } : p;
  const fill = fillPair(primarySeed, fromLch(0.17, tint * 0.4, hue), theme, [bg, surface, raised, sunken]);
  const accentSeed: Lch = plainAccent ? { l: night ? 0.95 : 0.25, c: 0, h: hue } : a;
  const accentMark = solved(accentSeed, [bg, rail, surface, raised, sunken], 3, up);
  const filled = lchOf(fill.fill);

  const notes: string[] = [];
  if (fill.moved > 0.03) notes.push(`The button colour is ${lighterOrDarker(fill.fill, primarySeed.l)} than the one you picked, so its label and its edge stay readable.`);
  if (Math.abs(lchOf(accentMark).l - accentSeed.l) > 0.04) notes.push(`The accent is ${lighterOrDarker(accentMark, accentSeed.l)} than the one you picked, so it stands out on every panel.`);

  const tokens: Tokens = {
    bg,
    rail,
    surface,
    raised,
    sunken,
    hover,
    selected,
    line: neutral("line"),
    lineStrong: solved(step("lineStrong"), [bg, surface, raised, sunken], 3, up),
    text: solved(step("text"), [...grounds, selected], 4.5, up),
    text2: solved(step("text2"), [...grounds, selected], 4.5, up),
    muted: solved(step("muted"), [...grounds, selected], 4.5, up),
    primary: solved(primarySeed, [...grounds, selected], 4.5, up),
    primaryFill: fill.fill,
    onPrimary: fill.on,
    accent: accentMark,
    focus: solved(accentSeed, [...grounds, selected], 3, up),
    surfaceLo: neutral("surfaceLo"),
    primaryLo: fromLch(filled.l - 0.13, filled.c, filled.h),
  };
  return { tokens, notes };
}

export const derive = (primary: Hex, accent: Hex, theme: Theme): Tokens => deriveWithNotes(primary, accent, theme).tokens;

export type Reading = { readonly label: string; readonly fg: Hex; readonly bg: Hex; readonly min: number; readonly ratio: number };

export function readout(tokens: Tokens, theme: Theme): Reading[] {
  const rows: [string, Hex, Hex, number][] = [
    ["Text on the page", tokens.text, tokens.bg, 4.5],
    ["Text on a selected row", tokens.text, tokens.selected, 4.5],
    ["Secondary text on a panel", tokens.text2, tokens.surface, 4.5],
    ["Menu labels on the rail", tokens.text2, tokens.rail, 4.5],
    ["Muted text on a panel", tokens.muted, tokens.surface, 4.5],
    ["Muted text in an input", tokens.muted, tokens.sunken, 4.5],
    ["Button label", tokens.onPrimary, tokens.primaryFill, 4.5],
    ["Button edge on a panel", tokens.primaryFill, tokens.surface, 3],
    ["Link on a panel", tokens.primary, tokens.surface, 4.5],
    ["Link on a selected row", tokens.primary, tokens.selected, 4.5],
    ["Accent mark on the rail", tokens.accent, tokens.rail, 3],
    ["Accent mark on a panel", tokens.accent, tokens.surface, 3],
    ["Focus ring on the page", tokens.focus, tokens.bg, 3],
    ["Control border on a panel", tokens.lineStrong, tokens.surface, 3],
    ["Error text on a panel", staticDanger[theme], tokens.surface, 4.5],
  ];
  return rows.map(([label, fg, bg, min]) => ({ label, fg, bg, min, ratio: contrast(fg, bg) }));
}

export type Preset = { readonly id: string; readonly name: string; readonly primary: Hex; readonly accent: Hex };

export const presets: readonly Preset[] = [
  { id: "blue", name: "Blue", primary: hexConstant("#1f6fc9"), accent: hexConstant("#3be3ff") },
  { id: "violet", name: "Violet", primary: hexConstant("#7c5cff"), accent: hexConstant("#ffb48c") },
  { id: "purple", name: "Purple", primary: hexConstant("#a23bd6"), accent: hexConstant("#d8b4fe") },
  { id: "black", name: "Plain black", primary: hexConstant("#111214"), accent: hexConstant("#f2f2f2") },
  { id: "graphite", name: "Graphite", primary: hexConstant("#2a2833"), accent: hexConstant("#8b7bff") },
  { id: "laguna", name: "Laguna", primary: hexConstant("#236263"), accent: hexConstant("#e26d2d") },
];

export const blue = presets[0];

export const presetOf = (primary: Hex, accent: Hex): Preset | null => presets.find((preset) => preset.primary === primary && preset.accent === accent) ?? null;
