import { kindRoles } from "./kindroles.ts";
import type { Task } from "./api.ts";

export const roleOf = (task: Pick<Task, "role">): string => task.role || "builder";

export const canMoveRole = (task: Pick<Task, "attempts" | "persona_id" | "run_id">): boolean => task.attempts === 0 && task.persona_id === "" && task.run_id === "";

export const roleChoices = (task: Pick<Task, "kind">): string[] => kindRoles[task.kind];

export const roleToSend = (task: Pick<Task, "role">, chosen: string): { role?: string } => (chosen === roleOf(task) ? {} : { role: chosen });

export const roleNote = (task: Pick<Task, "kind">): string => `A ${task.kind} task can be done by ${roleChoices(task).join(", ")}.`;
