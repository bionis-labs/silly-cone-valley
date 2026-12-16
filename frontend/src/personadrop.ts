import type { Persona, Task } from "./api.ts";
import { legalMoves } from "./board.ts";

export type Drop = { ok: true } | { ok: false; reason: string };

export function dropVerdict(task: Task, persona: Persona, busy: boolean): Drop {
  if (!legalMoves(task).has("start")) return { ok: false, reason: `${task.title} can't be started now.` };
  const role = task.role === "" ? "builder" : task.role;
  if (persona.role !== role) return { ok: false, reason: `${persona.name} is a ${persona.role}. This task needs a ${role}.` };
  if (busy) return { ok: false, reason: `${persona.name} is busy.` };
  return { ok: true };
}

export const startedText = (persona: Persona, task: Task): string => `${persona.name} started ${task.title}.`;
