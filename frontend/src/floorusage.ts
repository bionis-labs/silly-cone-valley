import type { Usage } from "./api.ts";
import { clockTime, percent, windowLabel } from "./format.ts";

export const HIGH_AT = 0.8;
export const FIVE_HOUR = "five_hour";
export const WEEKLY = "seven_day";

export type Level = "low" | "mid" | "high" | "full";
type Known = { kind: "known"; window: string; label: string; fraction: number; level: Level; status: string; resetsAt: string | null; seenAt: string };
type Unknown = { kind: "unknown"; window: string; label: string; why: "none" | "reset" | "unnumbered" };
export type Reading = (Known | Unknown) & { words: string };
export type Windows = { fiveHour: Reading; weekly: Reading; extra: Reading[] };
export type UsageStack = { shown: Reading; listed: Reading[] };

export const levelOf = (fraction: number): Level => (fraction >= 1 ? "full" : fraction >= HIGH_AT ? "high" : fraction >= 0.5 ? "mid" : "low");

const worded = (reading: Known | Unknown, now: number): Reading => ({ ...reading, words: readingWords(reading, now) });

const none = (window: string, now: number): Reading => worded({ kind: "unknown", window, label: windowLabel(window), why: "none" }, now);

type Window = Usage["windows"][number];

function readingOf(window: Window, now: number): Reading {
  const label = windowLabel(window.kind);
  const resets = window.resets_at === null ? Number.NaN : Date.parse(window.resets_at);
  if (!Number.isNaN(resets) && resets <= now) return worded({ kind: "unknown", window: window.kind, label, why: "reset" }, now);
  if (typeof window.utilization !== "number" || !Number.isFinite(window.utilization)) {
    return window.status === "allowed" ? worded({ kind: "unknown", window: window.kind, label, why: "unnumbered" }, now) : none(window.kind, now);
  }
  const fraction = Math.min(Math.max(window.utilization, 0), 1);
  return worded({ kind: "known", window: window.kind, label, fraction, level: levelOf(fraction), status: window.status, resetsAt: Number.isNaN(resets) ? null : window.resets_at, seenAt: window.seen_at }, now);
}

const reportedOf = (usage: Usage | null | undefined): Window[] => (Array.isArray(usage?.windows) ? usage.windows : []);

export function windowsOf(usage: Usage | null | undefined, now: number): Windows {
  const windows = reportedOf(usage);
  const one = (kind: string): Reading => {
    const found = windows.find((window) => window.kind === kind);
    return found === undefined ? none(kind, now) : readingOf(found, now);
  };
  return { fiveHour: one(FIVE_HOUR), weekly: one(WEEKLY), extra: windows.filter((window) => window.kind !== FIVE_HOUR && window.kind !== WEEKLY).map((window) => readingOf(window, now)) };
}

export function stackOf(usage: Usage | null | undefined, now: number): UsageStack {
  const { fiveHour, weekly, extra } = windowsOf(usage, now);
  const reported = new Set(reportedOf(usage).map((window) => window.kind));
  const asked = [weekly, fiveHour].filter((reading) => reported.has(reading.window));
  const shown = asked.find((reading) => reading.kind === "known") ?? asked[0] ?? weekly;
  const listed = [...asked, ...extra];
  return { shown, listed: listed.length === 0 ? [shown] : listed };
}

export const emptyStack: UsageStack = stackOf(null, 0);

export function usedText(reading: Known | Unknown): string {
  if (reading.kind === "known") return `${percent(reading.fraction)} used`;
  if (reading.why === "reset") return "reset since the last report";
  return reading.why === "unnumbered" ? "within the limit" : "unknown";
}

function readingWords(reading: Known | Unknown, now: number): string {
  if (reading.kind === "unknown") {
    const why = { none: ", the Claude CLI has not reported it yet", reset: "", unnumbered: ", the Claude CLI reports no percentage" }[reading.why];
    return `${reading.label}: ${usedText(reading)}${why}`;
  }
  const resets = reading.resetsAt === null ? `no reset time reported, last reported at ${clockTime(reading.seenAt, now)}` : `resets at ${clockTime(reading.resetsAt, now)}`;
  return `${reading.label}: ${usedText(reading)}${reading.status === "rejected" ? ", limit reached" : ""}, ${resets}`;
}
