import type { AnyEvent } from "./events.ts";
import { breakerTitle } from "./feed.ts";
import { doingOf, shownName } from "./floordoing.ts";
import { interruptLabel } from "./format.ts";

export type Verb = "read" | "edit" | "shell" | "tests" | "web" | "other" | "denied";
export type RunNote = { readonly seq: number; readonly at: number; readonly text: string; readonly problem: boolean };
export type Outcome = "running" | "done" | "failed";
export type CallDetail = { readonly tool: string; readonly input: string; output: string };
export type Column = { readonly seq: number; readonly at: number; readonly kind: Verb | "gap"; readonly repeat: number; readonly label: string; outcome: Outcome };

export const VERBS: readonly Verb[] = ["read", "edit", "shell", "tests", "web", "other", "denied"];
export const GAP_MS = 60_000;
export const MAX_COLUMNS = 600;

const reading = new Set(["Read", "Grep", "Glob", "mcp__scv__memory_recall", "mcp__scv__records_read", "mcp__scv__history_search", "mcp__scv__history_read", "mcp__scv__commit_read", "mcp__scv__review_diff", "mcp__scv__review_context", "mcp__scv__projects_read", "mcp__scv__app_read"]);
const editing = new Set(["Edit", "MultiEdit", "Write", "NotebookEdit"]);
const browsing = new Set(["WebSearch", "WebFetch", "mcp__scv__web_fetch"]);

export function verbOf(tool: string, input: string): Verb {
  if (reading.has(tool)) return "read";
  if (editing.has(tool)) return "edit";
  if (browsing.has(tool)) return "web";
  if (tool === "Bash") return doingOf(tool, input)?.[0]?.text === "Running tests" ? "tests" : "shell";
  return "other";
}

export function labelOf(tool: string, input: string): string {
  const parts = doingOf(tool, input);
  return parts === null ? shownName(tool.replace(/^mcp__[^_]+__/, "").replace(/_/g, " ")) : parts.map((part) => part.text).join("");
}

function noteOf(event: AnyEvent): RunNote | null {
  const at = Date.parse(event.at);
  const base = { seq: event.seq, at: Number.isNaN(at) ? 0 : at };
  switch (event.type) {
    case "run.interrupted":
      return { ...base, text: `Run interrupted: ${interruptLabel(event.data.reason)}`, problem: true };
    case "run.turn.interrupted":
      return { ...base, text: event.data.escalated ? "Interrupt forced the process to stop" : "You interrupted the turn", problem: false };
    case "run.turn.completed":
      return event.data.is_error && !event.data.terminal_reason.startsWith("aborted") ? { ...base, text: "The turn ended with an error", problem: true } : null;
    case "run.breaker_tripped":
      return { ...base, text: [breakerTitle(event.data.action, event.data.enforced), event.data.detail].filter((part) => part !== "").join(": "), problem: true };
    default:
      return null;
  }
}

export class Barcode {
  readonly columns: Column[] = [];
  readonly notes: RunNote[] = [];
  private uses = new Map<string, Column>();
  private details = new Map<number, CallDetail>();
  private lastSeq = 0;
  private loaded = false;
  private pending: AnyEvent[] = [];
  private previous: { key: string; at: number; repeat: number } | null = null;

  get isLoaded() {
    return this.loaded;
  }

  detailOf(column: Column): CallDetail | undefined {
    return this.details.get(column.seq);
  }

  load(history: AnyEvent[]) {
    for (const event of history) this.take(event);
    this.loaded = true;
    const waiting = this.pending;
    this.pending = [];
    for (const event of waiting) this.take(event);
  }

  add(event: AnyEvent): boolean {
    if (!this.loaded) {
      if (event.type === "tool.requested" || event.type === "tool.completed" || noteOf(event) !== null) this.pending.push(event);
      return false;
    }
    return this.take(event);
  }

  private take(event: AnyEvent): boolean {
    const note = noteOf(event);
    if (note !== null) {
      if (this.notes.some((known) => known.seq === note.seq)) return false;
      this.notes.push(note);
      return true;
    }
    if (event.type === "tool.completed") return this.finish(event.data.tool_use_id, event.data.is_error, event.data.preview);
    if (event.type !== "tool.requested" || event.seq <= this.lastSeq) return false;
    this.lastSeq = event.seq;
    const { tool, input, input_hash: hash, verdict } = event.data;
    if (verdict === "ask") return false;
    const stamp = Date.parse(event.at);
    const at = Number.isNaN(stamp) ? (this.previous?.at ?? 0) : stamp;
    const key = `${tool}\u0000${hash}`;
    const repeat = this.previous?.key === key ? this.previous.repeat + 1 : 1;
    if (this.previous !== null && at - this.previous.at >= GAP_MS) this.columns.push({ seq: event.seq, at, kind: "gap", repeat: 1, label: "", outcome: "done" });
    const denied = verdict === "deny";
    const column: Column = { seq: event.seq, at, kind: denied ? "denied" : verbOf(tool, input), repeat, label: labelOf(tool, input), outcome: denied ? "failed" : "running" };
    this.columns.push(column);
    this.uses.set(event.data.tool_use_id, column);
    this.details.set(event.seq, { tool, input, output: "" });
    this.previous = { key, at, repeat };
    return true;
  }

  private finish(useId: string, failed: boolean, output: string): boolean {
    const column = this.uses.get(useId);
    if (column === undefined || column.outcome !== "running") return false;
    column.outcome = failed ? "failed" : "done";
    const detail = this.details.get(column.seq);
    if (detail !== undefined) detail.output = output;
    return true;
  }
}

export type Tally = { calls: number; counts: Record<Verb, number>; longestRepeat: number };

export function tallyOf(columns: readonly Column[]): Tally {
  const counts: Record<Verb, number> = { read: 0, edit: 0, shell: 0, tests: 0, web: 0, other: 0, denied: 0 };
  let calls = 0;
  let longestRepeat = 0;
  for (const column of columns) {
    if (column.kind === "gap") continue;
    calls++;
    counts[column.kind]++;
    longestRepeat = Math.max(longestRepeat, column.repeat);
  }
  return { calls, counts, longestRepeat };
}

const words: Record<Verb, readonly [string, string]> = {
  read: ["read", "reads"],
  edit: ["edit", "edits"],
  shell: ["shell", "shell"],
  tests: ["test", "tests"],
  web: ["web call", "web calls"],
  other: ["other", "other"],
  denied: ["denied", "denied"],
};

export type Part = { verb: Verb | null; text: string };

export function partsOf(columns: readonly Column[]): Part[] {
  const { calls, counts, longestRepeat } = tallyOf(columns);
  if (calls === 0) return [{ verb: null, text: "No tool calls yet" }];
  const parts: Part[] = [{ verb: null, text: `${calls} ${calls === 1 ? "call" : "calls"}` }];
  for (const verb of VERBS) if (counts[verb] > 0) parts.push({ verb, text: `${counts[verb]} ${words[verb][counts[verb] === 1 ? 0 : 1]}` });
  if (longestRepeat >= 2) parts.push({ verb: null, text: `longest repeat ${longestRepeat}` });
  return parts;
}

export const summaryOf = (columns: readonly Column[]): string => partsOf(columns).map((part) => part.text).join(", ");

export const shownColumns = (columns: readonly Column[]): readonly Column[] => (columns.length > MAX_COLUMNS ? columns.slice(columns.length - MAX_COLUMNS) : columns);

export const COLUMN_WIDTH = 7;
export const COLUMN_GAP = 1;
export const COLUMN_PITCH = COLUMN_WIDTH + COLUMN_GAP;
export const TRACK_PAD = 6;
export const KEY_COLUMNS = 6;

export const trackWidth = (count: number): number => (count <= 0 ? 0 : TRACK_PAD * 2 + count * COLUMN_PITCH - COLUMN_GAP);
export const maxOffset = (count: number, viewport: number): number => Math.max(0, trackWidth(count) - viewport);
export const clampOffset = (offset: number, count: number, viewport: number): number => Math.min(Math.max(offset, 0), maxOffset(count, viewport));
export const atEnd = (offset: number, count: number, viewport: number): boolean => offset >= maxOffset(count, viewport) - 0.5;
export const dragOffset = (start: { offset: number; x: number }, x: number, count: number, viewport: number): number => clampOffset(start.offset - (x - start.x), count, viewport);
export const followOffset = (following: boolean, offset: number, count: number, viewport: number): number => (following ? maxOffset(count, viewport) : clampOffset(offset, count, viewport));
export const trimmedOffset = (offset: number, removed: number): number => offset - removed * COLUMN_PITCH;

export function keyOffset(key: string, offset: number, count: number, viewport: number): number | null {
  const step = KEY_COLUMNS * COLUMN_PITCH;
  if (key === "ArrowLeft") return clampOffset(offset - step, count, viewport);
  if (key === "ArrowRight") return clampOffset(offset + step, count, viewport);
  if (key === "Home") return 0;
  if (key === "End") return maxOffset(count, viewport);
  return null;
}
