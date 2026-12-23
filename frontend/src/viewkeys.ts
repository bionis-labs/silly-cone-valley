import type { Goal, Task } from "./api.ts";
import { isActive } from "./format.ts";
import type { Store } from "./store.ts";

export function taskViewKey(store: Store, task: Task | undefined): string {
  return JSON.stringify([
    store.roster,
    store.runById(task?.run_id ?? "")?.state ?? "",
    [...new Set([...store.runs.filter(isActive).map((run) => run.persona_id), ...store.tasks.filter((other) => other.state === "active").map((other) => other.persona_id)])].sort(),
    store.goalById(task?.goal_id ?? "")?.brief ?? null,
    store.sharesOfTask(task?.id ?? "").map((share) => share.id),
    store.projectNameOf(task?.project_id ?? ""),
    (store.rooms ?? []).filter((room) => room.task_id === (task?.id ?? "")).map((room) => [room.id, room.state, room.topic, room.attempt]),
  ]);
}

export function goalViewKey(store: Store, goal: Goal | undefined): string {
  const id = goal?.id ?? "";
  return JSON.stringify([
    store.roster,
    store.tasks.filter((t) => t.goal_id === id).map((t) => [t.id, t.state, t.persona_id]),
    (goal?.tasks ?? []).map((t) => store.sharesOfTask(t.task_id).map((share) => share.id)),
    store.projectNameOf(goal?.project_id ?? ""),
  ]);
}
