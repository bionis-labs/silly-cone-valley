import type { Task } from "./api.ts";

export type Held = { readonly tasks: number; readonly people: readonly string[] };

type Waiting = Pick<Task, "id" | "deps" | "state" | "persona_id">;

const finished = new Set(["done", "cancelled", "deferred"]);

export function holdsUp(personaId: string, taskId: string, tasks: readonly Waiting[]): Held {
  const open = tasks.filter((task) => !finished.has(task.state));
  const held = new Map(open.filter((task) => task.id === taskId).map((task) => [task.id, task]));
  let before = -1;
  while (held.size > 0 && held.size !== before) {
    before = held.size;
    for (const task of open) if (!held.has(task.id) && task.deps.some((dep) => held.has(dep))) held.set(task.id, task);
  }
  const people = [personaId, ...[...held.values()].map((task) => task.persona_id)].filter((id, at, all) => id !== "" && all.indexOf(id) === at);
  return { tasks: held.size, people };
}

const listOf = (parts: readonly string[]): string => (parts.length < 2 ? (parts[0] ?? "") : `${parts.slice(0, -1).join(", ")} and ${parts[parts.length - 1]}`);

const NAMED_PEOPLE = 2;

export function holdsText(held: Held, nameOf: (personaId: string) => string): string {
  const names = held.people.slice(0, NAMED_PEOPLE).map(nameOf);
  const rest = held.people.length - names.length;
  const parts = [held.tasks === 0 ? "" : `${held.tasks} ${held.tasks === 1 ? "task" : "tasks"}`, ...names, rest > 0 ? `${rest} more ${rest === 1 ? "person" : "people"}` : ""].filter((part) => part !== "");
  return parts.length === 0 ? "" : `Holds up ${listOf(parts)}.`;
}
