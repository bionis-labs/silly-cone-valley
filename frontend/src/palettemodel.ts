import type { PixelIcon } from "./pixelart.ts";

export const PALETTE_GROUPS = ["Recent", "Actions", "Go to", "People", "Projects", "Goals", "Tasks", "Rooms", "Settings", "Chats"] as const;
export type PaletteGroup = (typeof PALETTE_GROUPS)[number];

export type PaletteItem = {
  id: string;
  label: string;
  hint: string;
  keywords?: string;
  group: PaletteGroup;
  icon: PixelIcon;
  preview: string;
  chord?: string;
  run: () => void;
};

export const PALETTE_LIMIT = 12;
export const HISTORY_LIMIT = 20;
export const RECENT_SHOWN = 5;

export type Mode = "all" | "actions" | "people" | "work" | "goal";

export type Parsed = { mode: Mode; text: string };

export function parseQuery(raw: string): Parsed {
  const text = raw.trimStart();
  if (/^goal:/i.test(text)) return { mode: "goal", text: text.slice(5).trim() };
  const first = text.charAt(0);
  const rest = text.slice(1).trim();
  if (first === ">") return { mode: "actions", text: rest };
  if (first === "@") return { mode: "people", text: rest };
  if (first === "#") return { mode: "work", text: rest };
  return { mode: "all", text: text.trim() };
}

const modeGroups: Record<Mode, readonly PaletteGroup[] | null> = {
  all: null,
  actions: ["Actions", "Go to", "Settings"],
  people: ["People"],
  work: ["Goals", "Tasks"],
  goal: [],
};

const words = (text: string): string[] => text.toLowerCase().split(/[^\p{L}\p{N}]+/u).filter((word) => word !== "");

const FUZZY_MIN_TOKEN = 2;

export type Fuzzy = { points: number; at: number[] };

export function fuzzy(text: string, token: string): Fuzzy | null {
  const lower = text.toLowerCase();
  const at: number[] = [];
  let from = 0;
  let gaps = 0;
  for (const letter of token) {
    const found = lower.indexOf(letter, from);
    if (found < 0) return null;
    if (at.length > 0) gaps += found - at[at.length - 1]! - 1;
    for (let k = 0; k < letter.length; k++) at.push(found + k);
    from = found + letter.length;
  }
  if (gaps > token.length) return null;
  const first = at[0] ?? 0;
  const boundary = first === 0 || /[^\p{L}\p{N}]/u.test(lower.charAt(first - 1)) ? 2 : 0;
  return { points: Math.max(1, 8 + boundary - gaps - Math.floor(first / 4)), at };
}

function tokenPoints(item: PaletteItem, token: string): { points: number; at: number[] } | null {
  const label = item.label.toLowerCase();
  const exact = label.indexOf(token);
  const span = (start: number) => Array.from({ length: token.length }, (_, k) => start + k);
  if (exact === 0) return { points: 40, at: span(0) };
  if (exact > 0) {
    const wordStart = /[^\p{L}\p{N}]/u.test(label.charAt(exact - 1));
    return { points: wordStart ? 30 : 20, at: span(exact) };
  }
  const rest = `${item.hint} ${item.keywords ?? ""}`.toLowerCase();
  if (rest.includes(token)) return { points: words(rest).some((word) => word.startsWith(token)) ? 12 : 8, at: [] };
  if (token.length < FUZZY_MIN_TOKEN) return null;
  const loose = fuzzy(item.label, token);
  return loose === null ? null : { points: loose.points, at: loose.at };
}

export type Match = { item: PaletteItem; points: number; marks: number[] };

export function matchItem(item: PaletteItem, tokens: string[]): Match | null {
  let points = 0;
  const marks = new Set<number>();
  for (const token of tokens) {
    const found = tokenPoints(item, token);
    if (found === null) return null;
    points += found.points;
    for (const index of found.at) marks.add(index);
  }
  return { item, points, marks: [...marks].sort((a, b) => a - b) };
}

export const boostOf = (history: readonly string[], id: string): number => {
  const place = history.indexOf(id);
  return place < 0 ? 0 : Math.max(1, 6 - Math.floor(place / 4));
};

export function recordPick(history: readonly string[], id: string): string[] {
  return [id, ...history.filter((other) => other !== id)].slice(0, HISTORY_LIMIT);
}

export type Row = { item: PaletteItem; marks: number[]; group: PaletteGroup };
export type Section = { group: PaletteGroup; rows: Row[] };
export type Results = { parsed: Parsed; rows: Row[]; sections: Section[]; more: number; total: number };

export const sectionsOf = (rows: Row[]): Section[] => {
  const sections: Section[] = [];
  for (const group of PALETTE_GROUPS) {
    const own = rows.filter((row) => row.group === group);
    if (own.length > 0) sections.push({ group, rows: own });
  }
  return sections;
};

const ordered = (sections: Section[]): Row[] => sections.flatMap((section) => section.rows);

export function search(items: readonly PaletteItem[], raw: string, history: readonly string[], limit = PALETTE_LIMIT, browse = false): Results {
  const parsed = parseQuery(raw);
  const allowed = modeGroups[parsed.mode];
  const pool = items.filter((item) => item.group !== "Recent" && (allowed === null || allowed.includes(item.group)));
  const tokens = words(parsed.text);
  if (tokens.length === 0) {
    const byId = new Map(pool.map((item) => [item.id, item]));
    const recent = parsed.mode === "all" ? history.map((id) => byId.get(id)).filter((item): item is PaletteItem => item !== undefined).slice(0, RECENT_SHOWN) : [];
    const seen = new Set(recent.map((item) => item.id));
    const rest = pool.filter((item) => !seen.has(item.id) && (browse || parsed.mode !== "all" || item.group === "Actions" || item.group === "Go to"));
    const recentRows: Row[] = recent.map((item) => ({ item, marks: [], group: "Recent" }));
    const restRows: Row[] = rest.map((item) => ({ item, marks: [], group: item.group }));
    const total = recentRows.length + restRows.length;
    const sections = sectionsOf([...recentRows, ...restRows.slice(0, Math.max(0, limit - recentRows.length))]);
    const rows = ordered(sections);
    return { parsed, rows, sections, more: total - rows.length, total };
  }
  const matches = pool.flatMap((item) => {
    const found = matchItem(item, tokens);
    return found === null ? [] : [{ ...found, points: found.points + boostOf(history, item.id) }];
  });
  const index = new Map(pool.map((item, place) => [item.id, place]));
  matches.sort((a, b) => b.points - a.points || index.get(a.item.id)! - index.get(b.item.id)!);
  const kept = matches.slice(0, limit);
  const sections = sectionsOf(kept.map((match) => ({ item: match.item, marks: match.marks, group: match.item.group })));
  const rows = ordered(sections);
  return { parsed, rows, sections, more: matches.length - kept.length, total: matches.length };
}

export const wantsGoal = (results: Results): boolean => results.parsed.text !== "" && (results.parsed.mode === "goal" || (results.parsed.mode === "all" && results.total === 0));

export function jumpGroup(rows: readonly Row[], at: number, way: 1 | -1): number {
  if (rows.length === 0) return 0;
  const groups: number[] = [];
  rows.forEach((row, index) => {
    if (index === 0 || row.group !== rows[index - 1]!.group) groups.push(index);
  });
  const current = groups.filter((start) => start <= at).length - 1;
  return groups[(current + way + groups.length) % groups.length]!;
}

export function stepRow(count: number, at: number, to: "next" | "previous" | "first" | "last"): number {
  if (count === 0) return 0;
  if (to === "first") return 0;
  if (to === "last") return count - 1;
  return (at + (to === "next" ? 1 : -1) + count) % count;
}

export function pieces(label: string, marks: readonly number[]): { text: string; hit: boolean }[] {
  const hit = new Set(marks);
  const out: { text: string; hit: boolean }[] = [];
  for (let index = 0; index < label.length; index++) {
    const on = hit.has(index);
    const last = out[out.length - 1];
    if (last !== undefined && last.hit === on) last.text += label.charAt(index);
    else out.push({ text: label.charAt(index), hit: on });
  }
  return out;
}

export const resultsText = (count: number, more = 0): string => {
  const base = count === 0 ? "No matching result" : count === 1 ? "1 result" : `${count} results`;
  return more > 0 ? `${base}, ${more} more` : base;
};

export const moreText = (more: number): string => `and ${more} more`;

export const clip = (text: string, length: number): string => {
  const flat = text.replace(/\s+/g, " ").trim();
  return flat.length <= length ? flat : `${flat.slice(0, length - 1).trimEnd()}…`;
};

export const isPaletteKey = (event: { key: string; metaKey: boolean; ctrlKey: boolean; altKey: boolean; shiftKey: boolean }): boolean => event.key.toLowerCase() === "k" && (event.metaKey || event.ctrlKey) && !event.altKey && !event.shiftKey;
