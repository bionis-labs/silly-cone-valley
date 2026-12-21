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

export function wakeLine(untilIso: string, now: Date): string {
  const until = new Date(untilIso);
  const today = until.toDateString() === now.toDateString();
  return `Wakes ${today ? "" : "tomorrow "}at ${timeText(minutesOfDay(until))}`;
}
