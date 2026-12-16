import type { Goal, Task } from "./api.ts";

export type TaskLink = { id: string; title: string };
export type PlanPlace = { step: number; of: number; waitsFor: TaskLink[]; neededBy: TaskLink[] };

const linkOf = (task: Task): TaskLink => ({ id: task.id, title: task.title });

export function planPlaceOf(task: Task, goal: Goal | undefined, tasks: readonly Task[]): PlanPlace | null {
  const byId = new Map(tasks.map((other) => [other.id, other]));
  const waitsFor = task.deps.flatMap((id) => {
    const other = byId.get(id);
    return other === undefined ? [] : [linkOf(other)];
  });
  const neededBy = tasks.filter((other) => other.deps.includes(task.id)).map(linkOf);
  const index = goal === undefined ? -1 : goal.plan.items.findIndex((item) => item.task_id === task.id);
  if (index < 0 && waitsFor.length === 0 && neededBy.length === 0) return null;
  return { step: index < 0 ? 0 : index + 1, of: goal?.plan.items.length ?? 0, waitsFor, neededBy };
}

export function placeLine(place: PlanPlace): string {
  return place.step === 0 ? "" : `Step ${place.step} of ${place.of} in the goal's plan.`;
}
