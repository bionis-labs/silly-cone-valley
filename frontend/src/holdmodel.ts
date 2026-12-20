import type { AutoApproval, Goal, PlanCheck, TaskKind } from "./api.ts";
import { goalTitle } from "./goalmodel.ts";

export const defaultAutoApproval: AutoApproval = { on: true, max_items: 12, max_size: "L", kinds: ["code", "document", "research"], hold_seconds: 30 };

export const longestHold = 3600;

export const sizes = ["S", "M", "L"] as const;

export const kinds: TaskKind[] = ["code", "document", "research"];

export function heldUntil(goal: Goal): string | null {
  return goal.state === "proposed" ? (goal.auto_approval?.held_until ?? null) : null;
}

export const approvedAutomatically = (goal: Goal): boolean => goal.auto_approval?.approved_by === "engine";

export function secondsLeft(until: string, now: number): number {
  return Math.max(0, Math.ceil((Date.parse(until) - now) / 1000));
}

export type HoldVerb = "start" | "apply";

const holdWords: Record<HoldVerb, { now: string; later: string }> = { start: { now: "Starting now", later: "Starts in" }, apply: { now: "Applying now", later: "Applies in" } };

export function countdownText(seconds: number, verb: HoldVerb = "start"): string {
  if (seconds <= 0) return holdWords[verb].now;
  return `${holdWords[verb].later} ${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
}

export function amendmentHeldUntil(goal: Goal): string | null {
  return goal.amendment ? (goal.auto_approval?.held_until ?? null) : null;
}

const quoted = (goal: { brief: string }) => `“${goalTitle(goal.brief)}”`;

export type Notice = { goal: Goal; kind: "held"; until: string } | { goal: Goal; kind: "approved"; note: string };

export function holdNotices(goals: Goal[]): Notice[] {
  const out: Notice[] = [];
  for (const goal of goals) {
    const until = heldUntil(goal);
    if (until !== null) out.push({ goal, kind: "held", until });
    else if (goal.state === "running" && approvedAutomatically(goal)) out.push({ goal, kind: "approved", note: goal.auto_approval.note });
  }
  return out;
}

export function noticeText(notice: Notice): string {
  return notice.kind === "held" ? `Plan for ${quoted(notice.goal)} will start when its hold ends.` : `Plan for ${quoted(notice.goal)} was approved automatically. Its tasks are running.`;
}

export function holdTransitions(before: Goal[] | null, after: Goal[]): string[] {
  if (before === null) return [];
  const earlier = new Map(before.map((goal) => [goal.id, goal]));
  const out: string[] = [];
  for (const goal of after) {
    const prev = earlier.get(goal.id);
    const amendmentWasHeld = prev !== undefined && amendmentHeldUntil(prev) !== null;
    const amendmentIsHeld = amendmentHeldUntil(goal) !== null;
    if (amendmentIsHeld && !amendmentWasHeld) out.push(`A change to ${quoted(goal)} qualified for auto-approval. It applies when its hold ends unless you stop it.`);
    else if (amendmentWasHeld && !amendmentIsHeld && !goal.amendment) out.push(`The change to ${quoted(goal)} was applied.`);
    else if (amendmentWasHeld && !amendmentIsHeld && goal.amendment) out.push(`Auto-approval stopped for the change to ${quoted(goal)}. It waits for you.`);
    const wasHeld = prev !== undefined && heldUntil(prev) !== null;
    const isHeld = heldUntil(goal) !== null;
    if (isHeld && !wasHeld) out.push(`Plan for ${quoted(goal)} qualified for auto-approval. It starts when its hold ends unless you stop it.`);
    else if (wasHeld && !isHeld && goal.state === "running" && approvedAutomatically(goal)) out.push(`Plan for ${quoted(goal)} was approved automatically. Its tasks are starting.`);
    else if (wasHeld && !isHeld && goal.state === "proposed") out.push(`Auto-approval stopped for ${quoted(goal)}. The plan waits for you.`);
  }
  return out;
}

function listed(items: string[]): string {
  return items.length < 2 ? (items[0] ?? "") : `${items.slice(0, -1).join(", ")} and ${items.at(-1)}`;
}

export function sizesUpTo(size: string): string {
  const upTo = sizes.slice(0, sizes.indexOf(size as (typeof sizes)[number]) + 1);
  return upTo.length < 2 ? (upTo[0] ?? size) : `${upTo.slice(0, -1).join(", ")} or ${upTo.at(-1)}`;
}

export const kindsFor = (research: boolean): TaskKind[] => (research ? kinds : kinds.filter((kind) => kind !== "research"));

export function settingsSummary(a: AutoApproval, research = true): string {
  if (!a.on) return "Off. Every plan waits for you.";
  const count = a.max_items === 1 ? "1 task" : `up to ${a.max_items} tasks`;
  const shown = a.kinds.filter((kind) => kindsFor(research).includes(kind as TaskKind));
  return `On. Plans of ${count}, each size ${sizesUpTo(a.max_size)}, with only ${listed(shown)} tasks, ${holdText(a.hold_seconds)}.`;
}

export function holdText(seconds: number): string {
  if (seconds === 0) return "start at once";
  return seconds === 1 ? "start after a 1 second hold" : `start after a ${seconds} second hold`;
}

export function savedText(saved: AutoApproval, endedHolds: number, research = true): string {
  const ended = saved.on || endedHolds === 0 ? "" : endedHolds === 1 ? " The plan that was about to start waits for you too." : ` The ${endedHolds} plans that were about to start wait for you too.`;
  return `Saved. ${settingsSummary(saved, research)}${ended}`;
}

export function lastCheckText(check: PlanCheck | null): string | null {
  if (check === null) return null;
  const plan = `The latest plan, ${quoted(check)},`;
  if (!check.qualified) return `${plan} waited for you: ${check.reason}.`;
  if (check.approved_by === "engine") return `${plan} qualified and was approved automatically.`;
  if (check.held) return `${plan} qualified and starts when its hold ends, unless you stop it.`;
  if (check.state === "proposed" && check.approved_by === "") return `${plan} qualified, but its hold was stopped, so it waits for you.`;
  return `${plan} qualified, and you decided it yourself.`;
}

export type SettingsForm = { on: boolean; maxItems: string; maxSize: string; kinds: string[]; hold: string };

export function parseSettings(form: SettingsForm): { settings: AutoApproval } | { problem: string; field: "max-items" | "max-size" | "kinds" | "hold" } {
  const items = Number(form.maxItems.trim());
  if (form.maxItems.trim() === "" || !Number.isInteger(items) || items < 1 || items > 30) return { problem: "Enter a whole number of tasks from 1 to 30.", field: "max-items" };
  if (!sizes.includes(form.maxSize as (typeof sizes)[number])) return { problem: "Pick the largest size: S, M or L.", field: "max-size" };
  const chosen = kinds.filter((kind) => form.kinds.includes(kind));
  if (chosen.length === 0) {
    const problem = form.on ? "Pick at least one kind of task, or turn auto-approval off." : "Pick at least one kind of task, so the limits are ready when you turn auto-approval on.";
    return { problem, field: "kinds" };
  }
  const hold = Number(form.hold.trim());
  if (form.hold.trim() === "" || !Number.isInteger(hold) || hold < 0 || hold > longestHold) return { problem: `Enter a whole number of seconds from 0 to ${longestHold}.`, field: "hold" };
  return { settings: { on: form.on, max_items: items, max_size: form.maxSize, kinds: chosen, hold_seconds: hold } };
}
