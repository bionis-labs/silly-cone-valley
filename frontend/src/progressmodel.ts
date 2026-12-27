import type { Task } from "./api.ts";
import type { LinePart } from "./floormodel.ts";
import { visible } from "./format.ts";
import type { PixelIcon } from "./pixelart.ts";

export const PROGRESS_MS = 600_000;
export const NOW_LIMIT = 40;

export type ProgressState = "pending" | "doing" | "done" | "blocked";
export type ProgressItem = { text: string; state: ProgressState };
export type Progress = { runId: string; at: string; items: ProgressItem[] };
export type ProgressFacts = { lists: readonly Progress[]; conversations: ReadonlyMap<string, Progress>; tasks: ReadonlyMap<string, Progress> };

const stateWords: Record<ProgressState, string> = { pending: "To do", doing: "Doing", done: "Done", blocked: "Blocked" };

export const progressIcons: Record<ProgressState, PixelIcon> = { pending: "ring", doing: "play", done: "check", blocked: "ban" };

export const stateWordOf = (state: ProgressState): string => stateWords[state];

const isState = (value: unknown): value is ProgressState => typeof value === "string" && Object.hasOwn(stateWords, value);

const isRecord = (value: unknown): value is Record<string, unknown> => typeof value === "object" && value !== null && !Array.isArray(value);

export function parseItems(raw: unknown): ProgressItem[] | null {
  if (!Array.isArray(raw) || raw.length === 0) return null;
  const items: ProgressItem[] = [];
  for (const item of raw) {
    if (!isRecord(item) || typeof item.text !== "string" || !isState(item.state)) return null;
    items.push({ text: item.text, state: item.state });
  }
  return items;
}

export function parseProgress(raw: unknown): Progress | null {
  if (!isRecord(raw) || typeof raw.run_id !== "string" || typeof raw.at !== "string" || Number.isNaN(Date.parse(raw.at))) return null;
  const items = parseItems(raw.items);
  return items === null ? null : { runId: raw.run_id, at: raw.at, items };
}

const timeOf = (progress: Progress): number => Date.parse(progress.at);

const newest = (lists: readonly Progress[]): Progress | null => lists.reduce<Progress | null>((best, list) => (best === null || timeOf(list) > timeOf(best) ? list : best), null);

export function currentList(facts: ProgressFacts, personaId: string, runIds: ReadonlySet<string>, taskId: string | null): Progress | null {
  return newest(facts.lists.filter((list) => runIds.has(list.runId))) ?? (taskId === null ? undefined : facts.tasks.get(taskId)) ?? facts.conversations.get(personaId) ?? null;
}

export const settled = (list: Progress): Progress => ({ ...list, items: list.items.map((item) => (item.state === "doing" ? { ...item, state: "done" } : item)) });

export const closed = (list: Progress): Progress => ({ ...list, items: list.items.map((item) => (item.state === "blocked" ? item : { ...item, state: "done" })) });

const handedIn: ReadonlySet<string> = new Set(["verifying", "changes_requested", "verified", "done"]);

export function progressOfTask(task: Pick<Task, "state" | "attempts" | "run_id" | "progress">): Progress | null {
  const list = parseProgress(task.progress);
  if (list === null) return null;
  if (handedIn.has(task.state)) return closed(list);
  return task.state === "active" && task.attempts > 1 && task.run_id !== list.runId ? null : list;
}

const fresh = (list: Progress, now: number): boolean => now - timeOf(list) < PROGRESS_MS;

const doingItem = (list: Progress): ProgressItem | undefined => list.items.find((item) => item.state === "doing");

export function doingNow(lists: readonly Progress[], runIds: ReadonlySet<string>, now: number): string | null {
  const list = newest(lists.filter((candidate) => runIds.has(candidate.runId)));
  if (list === null || !fresh(list, now)) return null;
  return doingItem(list)?.text ?? null;
}

export function progressDue(lists: readonly Progress[], now: number): number | null {
  const live = lists.filter((list) => fresh(list, now) && doingItem(list) !== undefined);
  return live.length === 0 ? null : Math.min(...live.map((list) => timeOf(list) + PROGRESS_MS));
}

const countOf = (list: Progress, state: ProgressState): number => list.items.filter((item) => item.state === state).length;

export function countText(list: Progress): string {
  const blocked = countOf(list, "blocked");
  return `${countOf(list, "done")} of ${list.items.length} done${blocked === 0 ? "" : `, ${blocked} blocked`}`;
}

export function summaryParts(list: Progress): LinePart[] {
  const doing = doingItem(list);
  const count = `Progress: ${countText(list)}`;
  return doing === undefined ? [{ kind: "app", text: count }] : [{ kind: "app", text: `${count}, doing: ` }, { kind: "model", text: visible(doing.text) }];
}

export const summaryText = (list: Progress): string => summaryParts(list).map((part) => part.text).join("");
