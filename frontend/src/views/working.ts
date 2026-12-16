import type { Store } from "../store.ts";

export type Working = { has: (id: string) => boolean; ids: () => string[]; add: (ids: string[]) => void; remove: (ids: string[]) => void; subscribe: (listener: () => void) => () => void };

const known = new WeakMap<Store, Working>();

export function workingOf(store: Store): Working {
  const found = known.get(store);
  if (found !== undefined) return found;
  const ids = new Set<string>();
  const listeners = new Set<() => void>();
  const tell = () => listeners.forEach((listener) => listener());
  const made: Working = {
    has: (id) => ids.has(id),
    ids: () => [...ids],
    add: (list) => {
      for (const id of list) ids.add(id);
      tell();
    },
    remove: (list) => {
      for (const id of list) ids.delete(id);
      tell();
    },
    subscribe: (listener) => {
      listeners.add(listener);
      return () => void listeners.delete(listener);
    },
  };
  known.set(store, made);
  return made;
}
