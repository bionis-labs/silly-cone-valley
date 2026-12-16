import { createPrefs, storageKey, type Prefs, type RootLike, type StorageLike } from "../prefs.ts";

export type MemoryStorage = StorageLike & { values: Map<string, string> };

export function memoryStorage(initial: Record<string, string> = {}): MemoryStorage {
  const values = new Map(Object.entries(initial));
  return { values, getItem: (key) => values.get(key) ?? null, setItem: (key, value) => void values.set(key, value) };
}

export const throwingStorage: StorageLike = {
  getItem: () => {
    throw new Error("storage is blocked");
  },
  setItem: () => {
    throw new Error("storage is blocked");
  },
};

export function memoryPrefs(initial: Partial<Prefs> = {}) {
  const storage = memoryStorage(Object.keys(initial).length === 0 ? {} : { [storageKey]: JSON.stringify(initial) });
  return { storage, prefs: createPrefs(() => storage) };
}

export function fakeRoot(): RootLike & { attributes: Map<string, string>; properties: Map<string, string> } {
  const attributes = new Map<string, string>();
  const properties = new Map<string, string>();
  return {
    attributes,
    properties,
    setAttribute: (name, value) => void attributes.set(name, value),
    removeAttribute: (name) => void attributes.delete(name),
    style: { setProperty: (name, value) => void properties.set(name, value) },
  };
}
