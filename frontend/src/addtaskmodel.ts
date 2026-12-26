import type { AmendInput, Goal, PlanItem } from "./api.ts";
import { amendable } from "./amendmentmodel.ts";
import { kindRoles, type TaskKindName } from "./kindroles.ts";

export type AddTaskDraft = { title: string; objective: string; kind: TaskKindName; after: string };

const maxKey = 32;
const maxTitle = 120;
const maxObjective = 50000;
const maxCriterion = 2000;
const reviewReason = "Added by the owner.";

const clip = (text: string, most: number): string => [...text.trim()].slice(0, most).join("");

const trimHyphens = (text: string): string => text.replace(/^-+|-+$/g, "");

function slug(title: string): string {
  const words = title.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase().replace(/[^a-z0-9]+/g, "-");
  return trimHyphens(words) || "task";
}

export function keyOf(title: string, taken: string[]): string {
  const base = slug(title);
  for (let n = 1; ; n++) {
    const suffix = n === 1 ? "" : `-${n}`;
    const key = trimHyphens(base.slice(0, maxKey - suffix.length)) + suffix;
    if (!taken.includes(key)) return key;
  }
}

export function roleFor(kind: TaskKindName, onFloor: string[]): string {
  const roles = kindRoles[kind];
  return roles.find((role) => onFloor.includes(role)) ?? roles[0]!;
}

export const canAddTask = (goal: Goal): boolean => amendable(goal);

export const afterChoices = (goal: Goal): PlanItem[] => goal.plan.items.filter((item) => !goal.tasks.some((task) => task.key === item.key && task.state === "cancelled"));

export function addTaskProblem(goal: Goal, draft: AddTaskDraft): string {
  if (draft.title.trim() === "") return "Write the task's title.";
  if (draft.objective.trim() === "") return "Write what to do.";
  if (draft.after !== "" && !afterChoices(goal).some((item) => item.key === draft.after)) return "Pick a task that is in the plan.";
  return "";
}

export function addTaskInput(goal: Goal, draft: AddTaskDraft, onFloor: string[]): AmendInput {
  const title = clip(draft.title, maxTitle);
  const objective = clip(draft.objective, maxObjective);
  const taken = [...goal.plan.items.map((item) => item.key), ...(goal.amendment?.added ?? []).map((item) => item.key), ...goal.tasks.map((task) => task.key)];
  return {
    reason: "Task added",
    add: [
      {
        key: keyOf(title, taken), title, objective, criteria: [clip(objective, maxCriterion)], kind: draft.kind, role: roleFor(draft.kind, onFloor), size: "M", review: "full", review_reason: reviewReason,
        ...(draft.after === "" ? {} : { depends_on: [draft.after] }),
      },
    ],
  };
}
