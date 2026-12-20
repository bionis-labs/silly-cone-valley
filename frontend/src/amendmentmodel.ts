import type { AmendInput, Goal, GoalAmendment, GoalTask, TaskState } from "./api.ts";
import { goalTitle } from "./goalmodel.ts";

const unstarted: TaskState[] = ["draft", "ready", "deferred", "frozen"];

export const amendable = (goal: Goal): boolean => goal.state === "running" || goal.state === "ready_to_ship";

export const canEditBrief = (goal: Goal): boolean => amendable(goal) && !goal.amendment;

export const canDropTask = (goal: Goal, task: Pick<GoalTask, "state" | "key">): boolean =>
  goal.state === "running" && !goal.amendment && task.key !== "" && unstarted.includes(task.state) && goal.plan.items.some((item) => item.key === task.key);

export const dropInput = (task: Pick<GoalTask, "key" | "title">): AmendInput => ({ reason: `Dropped “${task.title}”`, drop: [task.key] });

export const briefInput = (brief: string): AmendInput => ({ reason: "Brief edited", brief: brief.trim() });

export function briefProblem(goal: Goal, draft: string): string {
  if (draft.trim() === "") return "Write the new brief.";
  if (draft.trim() === goal.brief.trim()) return "The brief has not changed.";
  return "";
}

export type AmendmentLine = { kind: "add" | "drop" | "brief"; text: string };

export function amendmentLines(amendment: GoalAmendment): AmendmentLine[] {
  const lines: AmendmentLine[] = [];
  for (const item of amendment.added) lines.push({ kind: "add", text: item.title });
  for (const item of amendment.dropped) lines.push({ kind: "drop", text: item.title });
  if (amendment.brief !== "") lines.push({ kind: "brief", text: goalTitle(amendment.brief) });
  return lines;
}

export const amendmentHeading = (held: boolean): string => (held ? "Change approved automatically" : "A change to the plan");

export function amendmentSummary(amendment: GoalAmendment): string {
  const parts: string[] = [];
  if (amendment.added.length > 0) parts.push(amendment.added.length === 1 ? "1 task added" : `${amendment.added.length} tasks added`);
  if (amendment.dropped.length > 0) parts.push(amendment.dropped.length === 1 ? "1 task dropped" : `${amendment.dropped.length} tasks dropped`);
  if (amendment.brief !== "") parts.push("new brief");
  return parts.join(", ");
}
