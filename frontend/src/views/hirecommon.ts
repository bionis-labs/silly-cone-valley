import { hirePersona, messageOf } from "../api.ts";
import { announce, keepFocus } from "../dom.ts";
import { toast } from "./ui.ts";
import type { HireEntry } from "../hiremodel.ts";
import type { Store } from "../store.ts";
import { snoozeTriggerId } from "./snooze.ts";
import { workingOf } from "./working.ts";

export async function hireWith(store: Store, id: string, desk?: string): Promise<void> {
  store.hired(await hirePersona(id, undefined, desk));
}

export async function hireOne(store: Store, entry: HireEntry): Promise<string> {
  const working = workingOf(store);
  if (working.has(entry.id)) return "";
  working.add([entry.id]);
  try {
    await hireWith(store, entry.id);
    toast(entry.announce);
    return "";
  } catch (error) {
    const text = messageOf(error);
    announce(text);
    return text;
  } finally {
    working.remove([entry.id]);
  }
}

export function redraw(list: HTMLElement, buttons: () => HTMLElement[], update: () => void, fallback: () => HTMLElement | null) {
  const active = document.activeElement as HTMLElement | null;
  const snoozeId = snoozeTriggerId(active);
  const inside = list.contains(active);
  const index = Math.max(0, buttons().indexOf(active as HTMLElement));
  keepFocus(list, update);
  if (!inside || list.contains(document.activeElement as HTMLElement | null)) return;
  if (snoozeId !== null) {
    ([...list.querySelectorAll<HTMLElement>("button")].find((button) => button.id === snoozeId) ?? fallback())?.focus({ preventScroll: true });
    return;
  }
  const now = buttons();
  (now[Math.min(index, now.length - 1)] ?? fallback())?.focus({ preventScroll: true });
}
