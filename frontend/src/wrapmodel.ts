export type WrapDay = { date: string; verified: number; shipped: number; starts: number };

export type WrapShipment = { goal: string; title: string; tasks: number; published: boolean };

export type WrapLeaders = { count: number; personas: string[] };

export type RoomEnding = "agreed" | "owner_decided" | "escalated" | "closed" | "open";

export type WrapRoom = { id: string; kind: string; topic: string; parties: string[]; ending: RoomEnding };

export type WrapLongest = { streak: number; players: string[]; at: string; thisWeek: boolean };

export type WrapDecision = { id: string; title: string };

export type Wrap = {
  week: string;
  start: string;
  end: string;
  previous: string;
  next: string;
  current: boolean;
  partial: boolean;
  days: WrapDay[];
  verified: number;
  shipments: WrapShipment[];
  biggestGoal: string;
  busiest: WrapLeaders;
  reviewers: WrapLeaders;
  rooms: WrapRoom[];
  longest: WrapLongest | null;
  decisions: WrapDecision[];
};

export type Names = (personaId: string) => string;

const ENDINGS: readonly string[] = ["agreed", "owner_decided", "escalated", "closed", "open"];

const MONTHS = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];

const WEEKDAYS = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];

const record = (value: unknown): value is Record<string, unknown> => typeof value === "object" && value !== null && !Array.isArray(value);

const counted = (value: unknown): value is number => typeof value === "number" && Number.isInteger(value) && value >= 0;

const texts = (value: unknown): value is string[] => Array.isArray(value) && value.every((item) => typeof item === "string");

const dateText = (value: unknown): value is string => typeof value === "string" && /^\d{4}-\d{2}-\d{2}$/.test(value);

function dayOf(raw: unknown): WrapDay | null {
  if (!record(raw) || !dateText(raw.date) || !counted(raw.verified) || !counted(raw.shipped) || !counted(raw.starts)) return null;
  return { date: raw.date, verified: raw.verified, shipped: raw.shipped, starts: raw.starts };
}

function shipmentOf(raw: unknown): WrapShipment | null {
  if (!record(raw) || typeof raw.goal !== "string" || typeof raw.title !== "string" || !counted(raw.tasks) || typeof raw.published !== "boolean") return null;
  return { goal: raw.goal, title: raw.title, tasks: raw.tasks, published: raw.published };
}

function leadersOf(raw: unknown): WrapLeaders | null {
  if (!record(raw) || !counted(raw.count) || !texts(raw.personas)) return null;
  return { count: raw.count, personas: raw.personas };
}

function roomOf(raw: unknown): WrapRoom | null {
  if (!record(raw) || typeof raw.id !== "string" || typeof raw.kind !== "string" || typeof raw.topic !== "string" || !texts(raw.parties) || typeof raw.ending !== "string" || !ENDINGS.includes(raw.ending)) return null;
  return { id: raw.id, kind: raw.kind, topic: raw.topic, parties: raw.parties, ending: raw.ending as RoomEnding };
}

function decisionOf(raw: unknown): WrapDecision | null {
  return record(raw) && typeof raw.id === "string" && typeof raw.title === "string" ? { id: raw.id, title: raw.title } : null;
}

function longestOf(raw: unknown): WrapLongest | null | undefined {
  if (raw === null) return null;
  if (!record(raw) || !counted(raw.streak) || !texts(raw.players) || typeof raw.at !== "string" || typeof raw.this_week !== "boolean") return undefined;
  return { streak: raw.streak, players: raw.players, at: raw.at, thisWeek: raw.this_week };
}

function listOf<T>(raw: unknown, read: (item: unknown) => T | null): T[] | null {
  if (!Array.isArray(raw)) return null;
  const items = raw.map(read);
  return items.includes(null) ? null : (items as T[]);
}

export function parseWrap(raw: unknown): Wrap | null {
  if (!record(raw) || typeof raw.week !== "string" || !dateText(raw.start) || !dateText(raw.end) || typeof raw.previous !== "string" || typeof raw.next !== "string") return null;
  if (typeof raw.current !== "boolean" || typeof raw.partial !== "boolean" || !counted(raw.verified) || typeof raw.biggest_goal !== "string") return null;
  const days = listOf(raw.days, dayOf);
  const shipments = listOf(raw.shipments, shipmentOf);
  const rooms = listOf(raw.rooms, roomOf);
  const decisions = listOf(raw.decisions, decisionOf);
  const busiest = leadersOf(raw.busiest);
  const reviewers = leadersOf(raw.reviewers);
  const longest = longestOf(raw.longest);
  if (days === null || days.length !== 7 || shipments === null || rooms === null || decisions === null || busiest === null || reviewers === null || longest === undefined) return null;
  return {
    week: raw.week, start: raw.start, end: raw.end, previous: raw.previous, next: raw.next, current: raw.current, partial: raw.partial, days, verified: raw.verified, shipments,
    biggestGoal: raw.biggest_goal, busiest, reviewers, rooms, longest, decisions,
  };
}

const parts = (date: string): { year: number; month: number; day: number } => ({ year: Number(date.slice(0, 4)), month: Number(date.slice(5, 7)), day: Number(date.slice(8, 10)) });

const weekdayOf = (date: string): string => {
  const { year, month, day } = parts(date);
  return WEEKDAYS[new Date(Date.UTC(year, month - 1, day)).getUTCDay()] ?? "";
};

const monthOf = (date: string): string => MONTHS[parts(date).month - 1] ?? "";

export function rangeLabel(start: string, end: string): string {
  const from = parts(start);
  const to = parts(end);
  if (from.year !== to.year) return `${from.day} ${monthOf(start)} ${from.year} to ${to.day} ${monthOf(end)} ${to.year}`;
  if (from.month !== to.month) return `${from.day} ${monthOf(start)} to ${to.day} ${monthOf(end)} ${to.year}`;
  return `${from.day} to ${to.day} ${monthOf(end)} ${to.year}`;
}

export const dayLabel = (date: string): string => `${weekdayOf(date).slice(0, 3)} ${parts(date).day}`;

export const longDayLabel = (date: string): string => `${weekdayOf(date)} ${parts(date).day} ${monthOf(date)}`;

export function dateOfStamp(stamp: string): string {
  const at = new Date(stamp);
  if (Number.isNaN(at.getTime())) return "";
  return `${at.getDate()} ${MONTHS[at.getMonth()] ?? ""} ${at.getFullYear()}`;
}

export const weekTitle = (wrap: Wrap): string => (wrap.current ? `This week so far, ${rangeLabel(wrap.start, wrap.end)}` : rangeLabel(wrap.start, wrap.end));

const plural = (count: number, one: string, many = `${one}s`): string => `${count} ${count === 1 ? one : many}`;

const spoken = (names: string[]): string => (names.length <= 1 ? (names[0] ?? "") : `${names.slice(0, -1).join(", ")} and ${names[names.length - 1]}`);

export const goalsShipped = (wrap: Wrap): number => wrap.shipments.length;

export const headNumbers = (wrap: Wrap): { label: string; value: number }[] => [
  { label: "Goals shipped", value: goalsShipped(wrap) },
  { label: "Tasks verified", value: wrap.verified },
  { label: "War rooms", value: wrap.rooms.length },
];

export const isQuiet = (wrap: Wrap): boolean =>
  wrap.verified === 0 && wrap.shipments.length === 0 && wrap.rooms.length === 0 && wrap.decisions.length === 0 && wrap.days.every((day) => day.starts === 0) && wrap.busiest.personas.length === 0;

export const quietText = (wrap: Wrap): string => `Nothing was shipped, verified, argued out or decided from ${rangeLabel(wrap.start, wrap.end)}.`;

export type Bar = { date: string; label: string; value: number; percent: number; spoken: string };

export function barsOf(days: readonly WrapDay[]): Bar[] {
  const most = Math.max(0, ...days.map((day) => day.starts));
  return days.map((day) => {
    const facts = [plural(day.starts, "task run") + " started", plural(day.verified, "task") + " verified", plural(day.shipped, "goal") + " shipped"];
    return {
      date: day.date,
      label: dayLabel(day.date),
      value: day.starts,
      percent: day.starts === 0 || most === 0 ? 0 : Math.max(6, Math.round((day.starts / most) * 100)),
      spoken: `${longDayLabel(day.date)}: ${facts.join(", ")}.`,
    };
  });
}

export function busiestLine(leaders: WrapLeaders, nameOf: Names): string | null {
  if (leaders.personas.length === 0) return null;
  const names = leaders.personas.map(nameOf);
  const runs = plural(leaders.count, "task run");
  return names.length === 1 ? `${names[0]} started the most: ${runs}.` : `${spoken(names)} tied for the most: ${runs} each.`;
}

export function reviewerLine(leaders: WrapLeaders, nameOf: Names): string | null {
  if (leaders.personas.length === 0) return null;
  const names = leaders.personas.map(nameOf);
  const reviews = plural(leaders.count, "review");
  return names.length === 1 ? `${names[0]} gave the most review verdicts: ${reviews}.` : `${spoken(names)} tied for the most review verdicts: ${reviews} each.`;
}

export const busiestHow = "Busiest is counted by task runs started in the week. Reviews are counted by who gave the verdict.";

export function biggestOf(wrap: Wrap): WrapShipment | null {
  return wrap.shipments.find((shipment) => shipment.goal === wrap.biggestGoal) ?? null;
}

export const shipmentLine = (shipment: WrapShipment): string => {
  const title = shipment.title === "" ? "A goal that is no longer listed" : shipment.title;
  return `${title}, ${plural(shipment.tasks, "task")}${shipment.published ? ", published to Records" : ""}`;
};

const TRIGGERS: Record<string, string> = { review_pingpong: "Review ping-pong", work_block: "Blocked work", merge_conflict: "Merge conflict", owner: "Opened by you" };

export const triggerLabel = (kind: string): string => TRIGGERS[kind] ?? "War room";

const ENDING_WORDS: Record<RoomEnding, string> = { agreed: "agreed", owner_decided: "decided by you", escalated: "escalated to you", closed: "closed", open: "still open at the end of the week" };

export const endingLabel = (ending: RoomEnding): string => ENDING_WORDS[ending];

export function roomsSummary(rooms: readonly WrapRoom[]): string {
  if (rooms.length === 0) return "";
  const counts = ENDINGS.map((ending) => ({ ending: ending as RoomEnding, count: rooms.filter((room) => room.ending === ending).length })).filter((entry) => entry.count > 0);
  return `${plural(rooms.length, "war room")} opened: ${counts.map((entry) => `${entry.count} ${ENDING_WORDS[entry.ending]}`).join(", ")}.`;
}

export const roomTitle = (room: WrapRoom): string => (room.topic === "" ? triggerLabel(room.kind) : room.topic);

export function longestLine(longest: WrapLongest, nameOf: Names): string {
  const throws = plural(longest.streak, "blue throw");
  const who = spoken(longest.players.map(nameOf));
  const date = dateOfStamp(longest.at);
  return longest.thisWeek ? `The longest game on the board was played this week: ${throws}, with ${who}.` : `The board's longest game, from ${date}: ${throws}, with ${who}.`;
}

export const longestLabel = (longest: WrapLongest): string => (longest.thisWeek ? "Longest game, played this week" : "Longest game on the board, all time");

export const fileNameOf = (wrap: Wrap): string => `silly-cone-valley-wrap-${wrap.week}.html`;

export type PageContext = { nameOf: Names; bustOf: (personaId: string) => string | null; tokens: Readonly<Record<string, string>> };

export const PAGE_TOKENS = ["--bg", "--surface", "--raised", "--sunken", "--border", "--border-strong", "--text", "--text-2", "--muted", "--primary", "--primary-fill", "--on-primary", "--accent", "--working", "--success", "--signal", "--sans", "--mono"] as const;

const BLUE_DAY: Readonly<Record<string, string>> = {
  "--bg": "#f4f8fd", "--surface": "#ffffff", "--raised": "#ffffff", "--sunken": "#e8f0fa", "--border": "#c5d4e6", "--border-strong": "#748aa6", "--text": "#0d1f35", "--text-2": "#3c526e", "--muted": "#566a85",
  "--primary": "#1668c2", "--primary-fill": "#1f6fc9", "--on-primary": "#ffffff", "--accent": "#0092a7", "--working": "#1a68bd", "--success": "#1a7a4b", "--signal": "#b51c79",
  "--sans": "system-ui, -apple-system, 'Segoe UI', 'Noto Sans', sans-serif", "--mono": "ui-monospace, 'SF Mono', Consolas, monospace",
};

export function tokensFrom(read: (name: string) => string): Record<string, string> {
  return Object.fromEntries(PAGE_TOKENS.map((name) => [name, read(name).trim() === "" ? (BLUE_DAY[name] ?? "") : read(name).trim()]));
}

const escapeHtml = (text: string): string => text.replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c] ?? c);

const safeToken = (value: string): string => value.replace(/[^\w\s#,.()%'"-]/g, "").replace(/url\s*\(/gi, "");

const PAGE_STYLE =
  "*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--text);font:1rem/1.5 var(--sans)}main{max-width:48rem;margin:0 auto;padding:2rem 1.25rem 3rem}" +
  "h1{margin:0;font-size:1.75rem;line-height:1.2}h2{margin:2rem 0 .75rem;font-size:1.125rem}p{margin:.25rem 0}.range{color:var(--text-2);margin-bottom:1rem}" +
  ".numbers{display:flex;flex-wrap:wrap;gap:.75rem;margin:1rem 0;padding:0;list-style:none}.number{flex:1 1 9rem;padding:.75rem 1rem;background:var(--raised);border:1px solid var(--border);border-radius:2px}" +
  ".number strong{display:block;font-size:2rem;line-height:1.1;color:var(--primary);font-variant-numeric:tabular-nums}.number span{color:var(--text-2)}" +
  ".bars{display:grid;grid-template-columns:repeat(7,1fr);gap:.5rem;align-items:end;height:9rem;margin:0;padding:0;list-style:none}.bars li{display:flex;flex-direction:column;justify-content:flex-end;height:100%;text-align:center}" +
  ".bar{display:block;background:var(--primary-fill);border:1px solid var(--primary);min-height:2px}.bar[data-zero]{background:none;border-style:dashed;border-color:var(--border-strong)}.bars small{display:block;color:var(--text-2);margin-top:.25rem}" +
  "ul.list{margin:0;padding:0;list-style:none}ul.list li{padding:.5rem 0;border-top:1px solid var(--border)}.who{display:flex;align-items:center;gap:.75rem}.who img{width:48px;height:48px;image-rendering:pixelated}" +
  ".note{color:var(--muted);font-size:.875rem}.tag{display:inline-block;padding:0 .4rem;border:1px solid var(--border-strong);border-radius:2px;font-size:.8125rem;color:var(--text-2)}";

function tokenBlock(tokens: Readonly<Record<string, string>>): string {
  return `:root{${PAGE_TOKENS.map((name) => `${name}:${safeToken(tokens[name] ?? BLUE_DAY[name] ?? "")}`).join(";")}}`;
}

function personLine(id: string, text: string, ctx: PageContext): string {
  const face = ctx.bustOf(id);
  return `<div class="who">${face === null ? "" : `<img alt="" src="${escapeHtml(face)}">`}<p>${escapeHtml(text)}</p></div>`;
}

export function pageHtml(wrap: Wrap, ctx: PageContext): string {
  const bars = barsOf(wrap.days);
  const out: string[] = [];
  out.push(`<h1>Weekly wrap</h1><p class="range">${escapeHtml(weekTitle(wrap))}</p>`);
  out.push(`<ul class="numbers">${headNumbers(wrap).map((n) => `<li class="number"><strong>${n.value}</strong><span>${escapeHtml(n.label)}</span></li>`).join("")}</ul>`);
  if (isQuiet(wrap)) {
    out.push(`<p>${escapeHtml(quietText(wrap))}</p>`);
  } else {
    out.push(`<h2>Task runs started, by day</h2><ul class="bars">${bars.map((b) => `<li title="${escapeHtml(b.spoken)}"><span class="bar"${b.value === 0 ? " data-zero" : ""} style="height:${b.percent}%" role="img" aria-label="${escapeHtml(b.spoken)}"></span><small>${escapeHtml(b.label)}<br>${b.value}</small></li>`).join("")}</ul>`);
    if (wrap.shipments.length > 0) {
      const biggest = biggestOf(wrap);
      out.push(`<h2>Shipped</h2><ul class="list">${wrap.shipments.map((s) => `<li>${escapeHtml(shipmentLine(s))}${s === biggest && wrap.shipments.length > 1 ? ' <span class="tag">Biggest</span>' : ""}</li>`).join("")}</ul>`);
    }
    const busy = busiestLine(wrap.busiest, ctx.nameOf);
    const review = reviewerLine(wrap.reviewers, ctx.nameOf);
    if (busy !== null || review !== null) {
      out.push("<h2>People</h2>");
      if (busy !== null) out.push(personLine(wrap.busiest.personas[0] ?? "", busy, ctx));
      if (review !== null) out.push(personLine(wrap.reviewers.personas[0] ?? "", review, ctx));
      out.push(`<p class="note">${escapeHtml(busiestHow)}</p>`);
    }
    if (wrap.rooms.length > 0) {
      out.push(`<h2>War rooms</h2><p>${escapeHtml(roomsSummary(wrap.rooms))}</p><ul class="list">${wrap.rooms.map((r) => `<li>${escapeHtml(roomTitle(r))} <span class="tag">${escapeHtml(endingLabel(r.ending))}</span></li>`).join("")}</ul>`);
    }
    if (wrap.decisions.length > 0) out.push(`<h2>Decisions</h2><ul class="list">${wrap.decisions.map((d) => `<li>${escapeHtml(d.title)}</li>`).join("")}</ul>`);
  }
  if (wrap.longest !== null) out.push(`<h2>Always Blue</h2><p>${escapeHtml(longestLine(wrap.longest, ctx.nameOf))}</p>`);
  return `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escapeHtml(`Weekly wrap, ${rangeLabel(wrap.start, wrap.end)}`)}</title><style>${tokenBlock(ctx.tokens)}${PAGE_STYLE}</style></head><body><main>${out.join("")}</main></body></html>`;
}
