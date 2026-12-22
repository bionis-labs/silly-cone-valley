import type { SnoozeChoice } from "./api.ts";
import { minutesOfDay, timeText } from "./notifymodel.ts";

export const snoozeChoices: { choice: SnoozeChoice; label: string }[] = [
  { choice: "hour", label: "1 hour" },
  { choice: "four_hours", label: "4 hours" },
  { choice: "tomorrow", label: "Tomorrow" },
];

export function hides(snoozes: ReadonlyMap<string, string>, key: string, nowMs: number): boolean {
  const until = snoozes.get(key);
  return until !== undefined && Date.parse(until) > nowMs;
}

export function nextWakeMs(snoozes: ReadonlyMap<string, string>, nowMs: number): number | null {
  const ahead = [...snoozes.values()].map((until) => Date.parse(until)).filter((wake) => wake > nowMs);
  return ahead.length === 0 ? null : Math.min(...ahead);
}

function wakeMoment(untilIso: string, now: Date): { tomorrow: boolean; time: string } {
  const until = new Date(untilIso);
  return { tomorrow: until.toDateString() !== now.toDateString(), time: timeText(minutesOfDay(until)) };
}

export function wakeLine(untilIso: string, now: Date): string {
  const { tomorrow, time } = wakeMoment(untilIso, now);
  return `Wakes ${tomorrow ? "tomorrow " : ""}at ${time}`;
}

export function snoozedLine(untilIso: string, now: Date): string {
  const { tomorrow, time } = wakeMoment(untilIso, now);
  return `Snoozed until ${tomorrow ? "tomorrow at " : ""}${time}.`;
}

const snoozableKey = /^(?:(?:approval|confirmation|ask|task|room|hire|suggestion|note):.+|goal:.+:(?:plan|plan_failed|answered|ship|cancel_open|amendment))$/;

export const snoozable = (key: string): boolean => snoozableKey.test(key);

export function refusalLine(prefix: string, reason: string): string {
  const trimmed = reason.trim().replace(/[.\s]+$/, "");
  const sentence = trimmed === "" ? "" : ` ${trimmed.charAt(0).toUpperCase()}${trimmed.slice(1)}.`;
  return `${prefix}.${sentence}`;
}

const kindWords: Record<string, string> = { approval: "request", confirmation: "confirmation", ask: "question", goal: "goal", task: "task", room: "war room", hire: "hire", suggestion: "goal suggestion", note: "note" };

export function snoozeAriaLabel(key: string, about: string): string {
  const named = about.trim();
  return `Snooze ${named === "" ? (kindWords[key.slice(0, key.indexOf(":"))] ?? "item") : named}`;
}

export const wakeAriaLabel = (label: string): string => `Wake now: ${label.trim() === "" ? "item" : label.trim()}`;
