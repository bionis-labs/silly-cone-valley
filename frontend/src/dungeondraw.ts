import { mix } from "./colour.ts";
import type { View } from "./dungeoncamera.ts";
import { cellsOf, EXIT_ID, type Dungeon, type Room } from "./dungeonlayout.ts";
import type { RoomState, RoomView } from "./dungeonstate.ts";
import { pixelIcons, type PixelIcon } from "./pixelart.ts";

export type Palette = {
  night: boolean;
  bg: string;
  text: string;
  quiet: string;
  line: string;
  waiting: string;
  dark: string;
  darkMark: string;
  cleared: string;
  lit: string;
  litCore: string;
  corridor: string;
  corridorLit: string;
  working: string;
  signal: string;
  warning: string;
  danger: string;
  success: string;
};

export type Surface = {
  ctx: CanvasRenderingContext2D;
  dungeon: Dungeon;
  views: ReadonlyMap<string, RoomView>;
  palette: Palette;
  view: View;
  ratio: number;
};

export type Box = { x: number; y: number; w: number; h: number };
export type Marked = { hover: string | null; selected: string | null };

const paletteMemo = new Map<string, Palette>();

export function readPalette(style: { getPropertyValue: (name: string) => string }, night: boolean): Palette {
  const get = (name: string, fallback: string) => style.getPropertyValue(name).trim() || fallback;
  const bg = get("--sunken", night ? "#0a121c" : "#eaf0f8");
  const text = get("--text", night ? "#e6eef8" : "#0d1f35");
  const muted = get("--muted", "#566a85");
  const line = get("--border-strong", "#748aa6");
  const working = get("--working", "#0092a7");
  const signal = get("--signal", "#c2410c");
  const warning = get("--warning", "#a16207");
  const danger = get("--danger", "#c0262d");
  const success = get("--success", "#2e8f4e");
  const glow = night ? "#ffd479" : "#ffe7a6";
  const key = [night, bg, text, muted, line, working, signal, warning, danger, success].join("|");
  const known = paletteMemo.get(key);
  if (known !== undefined) return known;
  const made: Palette = {
    night,
    bg,
    text,
    quiet: mix(muted, bg, night ? 0.4 : 0.25),
    line,
    waiting: mix(bg, line, night ? 0.22 : 0.2),
    dark: night ? mix(bg, "#000000", 0.55) : mix(bg, text, 0.62),
    darkMark: night ? mix(bg, line, 0.4) : mix(text, bg, 0.7),
    cleared: mix(bg, line, night ? 0.1 : 0.08),
    lit: mix(bg, glow, night ? 0.42 : 0.6),
    litCore: mix(bg, glow, night ? 0.62 : 0.85),
    corridor: mix(bg, line, night ? 0.32 : 0.3),
    corridorLit: mix(bg, working, night ? 0.55 : 0.5),
    working,
    signal,
    warning,
    danger,
    success,
  };
  if (paletteMemo.size > 8) paletteMemo.clear();
  paletteMemo.set(key, made);
  return made;
}

export const boxOf = (view: View, room: Room, ratio: number): Box => {
  const snap = (value: number) => Math.round(value * ratio) / ratio;
  const x = snap(view.ox + room.col * view.s);
  const y = snap(view.oy + room.row * view.s);
  return { x, y, w: snap(view.ox + (room.col + room.w) * view.s) - x, h: snap(view.oy + (room.row + room.h) * view.s) - y };
};

export function roomAt(dungeon: Dungeon, view: View, ratio: number, x: number, y: number): string | null {
  const hit = dungeon.rooms.find((room) => {
    const box = boxOf(view, room, ratio);
    return x >= box.x && x < box.x + box.w && y >= box.y && y < box.y + box.h;
  });
  return hit?.id ?? null;
}

export function glyph(ctx: CanvasRenderingContext2D, name: PixelIcon, x: number, y: number, unit: number, colour: string, ratio: number) {
  const snap = (value: number) => Math.round(value * ratio) / ratio;
  ctx.fillStyle = colour;
  pixelIcons[name].forEach((row, cy) => {
    for (let cx = 0; cx < row.length; cx++) {
      if (row[cx] !== "#") continue;
      let run = 1;
      while (row[cx + run] === "#") run++;
      const left = snap(x + cx * unit);
      const top = snap(y + cy * unit);
      ctx.fillRect(left, top, snap(x + (cx + run) * unit) - left, snap(y + (cy + 1) * unit) - top);
      cx += run - 1;
    }
  });
}

type Look = { floor: string; wall: string; core: string | null; kind: string; badge: { icon: PixelIcon; colour: string } | null; ring: boolean };

function lookOf(state: RoomState, p: Palette): Look {
  switch (state) {
    case "undiscovered": return { floor: p.dark, wall: p.line, core: null, kind: p.darkMark, badge: { icon: "question", colour: p.darkMark }, ring: false };
    case "waiting": return { floor: p.waiting, wall: p.line, core: null, kind: p.quiet, badge: null, ring: false };
    case "ready": return { floor: p.lit, wall: p.line, core: p.litCore, kind: p.text, badge: null, ring: false };
    case "working": return { floor: p.lit, wall: p.working, core: p.litCore, kind: p.text, badge: null, ring: true };
    case "checking": return { floor: p.lit, wall: p.working, core: p.litCore, kind: p.text, badge: { icon: "monitor", colour: p.working }, ring: true };
    case "sent_back": return { floor: p.lit, wall: p.warning, core: null, kind: p.text, badge: { icon: "alert", colour: p.warning }, ring: true };
    case "needs_you": return { floor: p.lit, wall: p.signal, core: p.litCore, kind: p.text, badge: { icon: "bang", colour: p.signal }, ring: true };
    case "frozen": return { floor: mix(p.bg, p.danger, 0.18), wall: p.danger, core: null, kind: p.quiet, badge: { icon: "close", colour: p.danger }, ring: true };
    case "cleared": return { floor: p.cleared, wall: mix(p.line, p.bg, 0.5), core: null, kind: p.quiet, badge: { icon: "check", colour: mix(p.success, p.bg, 0.35) }, ring: false };
    case "cancelled": return { floor: p.cleared, wall: mix(p.line, p.bg, 0.5), core: null, kind: p.quiet, badge: { icon: "close", colour: p.quiet }, ring: false };
    case "closed": return { floor: p.waiting, wall: p.line, core: null, kind: p.quiet, badge: null, ring: false };
    case "open": return { floor: p.lit, wall: p.signal, core: p.litCore, kind: p.signal, badge: null, ring: true };
    case "done": return { floor: p.cleared, wall: p.success, core: null, kind: p.success, badge: null, ring: false };
  }
}

const kindIcon: Record<string, PixelIcon> = { code: "kindCode", document: "kindDocument", research: "kindResearch" };

function exitIcon(state: RoomState): PixelIcon {
  if (state === "open") return "doorOpen";
  return state === "done" ? "goals" : "doorClosed";
}

export function renderStill(surface: Surface) {
  const { ctx, dungeon, views, palette: p, view, ratio } = surface;
  const snap = (value: number) => Math.round(value * ratio) / ratio;
  const width = ctx.canvas.width / ratio;
  const height = ctx.canvas.height / ratio;
  ctx.clearRect(0, 0, width, height);
  ctx.fillStyle = p.bg;
  ctx.fillRect(0, 0, width, height);
  const cell = (x: number, y: number, colour: string) => {
    const left = snap(view.ox + x * view.s);
    const top = snap(view.oy + y * view.s);
    ctx.fillStyle = colour;
    ctx.fillRect(left, top, snap(view.ox + (x + 1) * view.s) - left, snap(view.oy + (y + 1) * view.s) - top);
  };
  const corridorColour = (from: string) => (views.get(from)?.state === "cleared" ? p.corridorLit : p.corridor);
  for (const corridor of dungeon.corridors) {
    const colour = corridorColour(corridor.from);
    for (const step of cellsOf(corridor)) cell(step.x, step.y, colour);
  }
  const unit = view.s / 4;
  for (const room of dungeon.rooms) {
    const state = views.get(room.id)?.state ?? "undiscovered";
    const look = lookOf(state, p);
    const box = boxOf(view, room, ratio);
    const wall = Math.max(1, Math.round((view.s / 5) * ratio) / ratio);
    ctx.fillStyle = look.wall;
    ctx.fillRect(box.x, box.y, box.w, box.h);
    ctx.fillStyle = look.floor;
    ctx.fillRect(box.x + wall, box.y + wall, box.w - 2 * wall, box.h - 2 * wall);
    if (look.core !== null) {
      ctx.fillStyle = look.core;
      ctx.fillRect(snap(box.x + 3 * unit), snap(box.y + 3 * unit), snap(box.w - 6 * unit), snap(box.h - 6 * unit));
    }
    if (views.get(room.id)?.warRoom === true) {
      ctx.strokeStyle = p.signal;
      ctx.lineWidth = wall;
      ctx.strokeRect(snap(box.x + 2 * wall), snap(box.y + 2 * wall), snap(box.w - 4 * wall), snap(box.h - 4 * wall));
      if (unit >= 0.8) glyph(ctx, "chat", box.x + 2.5 * unit, box.y + 14.5 * unit, unit * 0.7, p.signal, ratio);
    }
    if (unit < 0.8) continue;
    const kind = views.get(room.id)?.kind ?? "code";
    if (room.id === EXIT_ID) glyph(ctx, exitIcon(state), box.x + 10 * unit, box.y + 6 * unit, unit, look.kind, ratio);
    else glyph(ctx, kindIcon[kind] ?? "kindCode", box.x + 2 * unit, box.y + 2 * unit, unit, look.kind, ratio);
    if (look.badge !== null) glyph(ctx, look.badge.icon, box.x + 18 * unit, box.y + 2 * unit, unit, look.badge.colour, ratio);
  }
  for (const corridor of dungeon.corridors) {
    const colour = corridorColour(corridor.from);
    const cells = cellsOf(corridor);
    for (const step of [cells[0], cells[cells.length - 1]]) cell(step.x, step.y, colour);
  }
}

export function renderOverlay(surface: Surface, marked: Marked, persons: ReadonlyMap<string, CanvasImageSource & { width: number; height: number }>) {
  const { ctx, dungeon, views, view, palette: p, ratio } = surface;
  const unit = view.s / 4;
  ctx.imageSmoothingEnabled = false;
  for (const room of dungeon.rooms) {
    const person = persons.get(room.id);
    if (person === undefined || unit < 1.2) continue;
    const box = boxOf(view, room, ratio);
    const high = 18 * unit;
    const wide = Math.round((person.width / person.height) * high);
    ctx.drawImage(person, Math.round(box.x + 22 * unit - wide / 2), Math.round(box.y + box.h - high - 1.5 * unit), wide, Math.round(high));
  }
  for (const id of new Set([marked.selected, marked.hover])) {
    const room = dungeon.rooms.find((candidate) => candidate.id === id);
    if (room === undefined || !views.has(room.id)) continue;
    const box = boxOf(view, room, ratio);
    const pad = Math.max(2, Math.round(view.s / 3));
    ctx.strokeStyle = p.text;
    ctx.lineWidth = 2;
    ctx.strokeRect(box.x - pad, box.y - pad, box.w + 2 * pad, box.h + 2 * pad);
  }
}
