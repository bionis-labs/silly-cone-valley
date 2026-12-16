import type { Usage } from "./api.ts";
import { clockTime, tokens } from "./format.ts";
import { usedText, windowsOf, type Level, type Reading } from "./floorusage.ts";

export type Meter = {
  readonly key: string;
  readonly label: string;
  readonly known: boolean;
  readonly fraction: number;
  readonly level: Level | "unknown";
  readonly share: string;
  readonly reset: string;
  readonly cue: string;
  readonly words: string;
};

function resetText(reading: Reading, now: number): string {
  if (reading.kind === "unknown") return { reset: "Reset since the last report", unnumbered: "No percentage reported", none: "The Claude CLI has not reported it yet" }[reading.why];
  return reading.resetsAt === null ? "No reset time reported" : `Resets at ${clockTime(reading.resetsAt, now)}`;
}

function cueOf(reading: Reading): string {
  if (reading.kind === "unknown") return "";
  if (reading.level === "full" || reading.status === "rejected") return "Limit reached";
  return reading.level === "high" ? "Nearly used" : "";
}

function meterOf(reading: Reading, now: number): Meter {
  const known = reading.kind === "known";
  return {
    key: reading.window,
    label: reading.label,
    known,
    fraction: reading.kind === "known" ? reading.fraction : 0,
    level: reading.kind === "known" ? reading.level : "unknown",
    share: known ? usedText(reading) : reading.kind === "unknown" && reading.why === "unnumbered" ? "Within the limit" : "Unknown",
    reset: resetText(reading, now),
    cue: cueOf(reading),
    words: reading.words,
  };
}

export function metersOf(usage: Usage | null | undefined, now: number): Meter[] {
  if (!usage || !Array.isArray(usage.windows) || usage.windows.length === 0) return [];
  const { fiveHour, weekly, extra } = windowsOf(usage, now);
  return [fiveHour, weekly, ...extra].map((reading) => meterOf(reading, now));
}

export function highestShare(meters: readonly Meter[]): number | null {
  const known = meters.filter((meter) => meter.known);
  return known.length === 0 ? null : Math.round(Math.max(...known.map((meter) => meter.fraction)) * 100);
}

export type UsageRow = { readonly personaId: string; readonly cells: readonly { readonly label: string; readonly text: string }[] };

export const usageColumns = ["Person", "Runs", "Turns", "Tokens in / out", "Cache read / write", "Conversation size"] as const;

export function usageRowOf(row: Usage["personas"][number], name: string): UsageRow {
  const values = [String(row.runs), String(row.turns), `${tokens(row.input_tokens)} / ${tokens(row.output_tokens)}`, `${tokens(row.cache_read_tokens)} / ${tokens(row.cache_write_tokens)}`, tokens(row.context_tokens)];
  return { personaId: row.persona_id, cells: [{ label: usageColumns[0], text: name }, ...values.map((text, index) => ({ label: usageColumns[index + 1], text }))] };
}
