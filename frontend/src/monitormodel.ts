import { stateText } from "./callsline.ts";
import type { Column } from "./runbarcode.ts";

export const MAX_ROWS = 200;

export const callsOf = (columns: readonly Column[]): Column[] => columns.filter((column) => column.kind !== "gap").slice(-MAX_ROWS);

export const monitorLabel = (name: string, calls: readonly Column[] | null): string => (calls === null ? `${name}'s monitor, nothing running` : `${name}'s monitor, the calls in their current run`);

export const idleText = (calls: readonly Column[] | null): string => (calls === null ? "Nothing running." : "No calls yet.");

export const stateOf = (call: Column): string => {
  const state = call.outcome === "done" && call.kind !== "denied" ? "" : stateText(call);
  return call.repeat > 1 ? [state, `×${call.repeat}`].filter((part) => part !== "").join(" ") : state;
};
