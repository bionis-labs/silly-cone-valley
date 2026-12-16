import { isDockShortcut, type KeyLike } from "./dockmodel.ts";
import type { Held } from "./holdsmodel.ts";

export type TriageKind = "request" | "confirm" | "ask";

export type TriageItem = { readonly id: string; readonly kind: TriageKind; readonly personaId: string; readonly at: number; readonly held: Held | null };

const weightOf = (item: TriageItem): number => (item.held === null ? 0 : item.held.tasks + item.held.people.length);

export const orderTriage = (items: readonly TriageItem[]): TriageItem[] => [...items].sort((a, b) => weightOf(b) - weightOf(a) || a.at - b.at || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));

export type Place = { readonly id: string; readonly number: number; readonly of: number };

export function placeOf(order: readonly TriageItem[], currentId: string, lastIndex: number): Place | null {
  if (order.length === 0) return null;
  const found = order.findIndex((item) => item.id === currentId);
  const at = found >= 0 ? found : Math.min(lastIndex, order.length - 1);
  return { id: order[at].id, number: at + 1, of: order.length };
}

export const skipTo = (order: readonly TriageItem[], currentId: string): string => {
  const at = order.findIndex((item) => item.id === currentId);
  return order.length === 0 ? "" : order[(at + 1) % order.length].id;
};

export const placeText = (place: Place): string => `${place.number} of ${place.of}`;

export type TriageKey = "toggle" | "allow" | "deny" | "skip";

const keys: Readonly<Record<string, TriageKey>> = { t: "toggle", a: "allow", d: "deny", s: "skip" };

export function triageKey(event: KeyLike, shortcuts: boolean, modalOpen: boolean): TriageKey | null {
  const { ctrlKey, metaKey, altKey, defaultPrevented, repeat, target } = event;
  if (!isDockShortcut({ key: "C", ctrlKey, metaKey, altKey, defaultPrevented, repeat, target }, shortcuts, modalOpen)) return null;
  const found = event.key.length === 1 ? keys[event.key.toLowerCase()] : undefined;
  return found ?? null;
}

export const clearedNow = (before: number | null, now: number): boolean => before !== null && before > 0 && now === 0;

export function hintOf(kind: TriageKind, plan: boolean): string {
  if (kind === "request") return "A allows once. D denies. S skips. A request that pushes or publishes opens its confirmation first.";
  if (kind === "confirm") return "A opens the confirmation. It never allows by itself. S skips.";
  return plan ? "S skips. Read the plan, then choose Approve plan or Send back." : "1 to 5 choose an option. Enter sends the chosen answers. S skips.";
}

export const restText = (count: number): string => (count === 0 ? "" : count === 1 ? "1 more thing in the Inbox needs a page of its own." : `${count} more things in the Inbox need a page of their own.`);
