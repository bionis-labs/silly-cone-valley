import { blue, cssToken, derive, parseHex, tokenNames, type Hex, type Theme as ColourTheme, type Tokens } from "./colour.ts";
import { backdropOf, tintOf } from "./floortint.ts";
import { isCatColour, isDogColour, petKinds, petNameProblem, type CatColour, type DogColour, type PetKind } from "./petmodel.ts";

export const themes = ["system", "night", "daylight"] as const;
export const motions = ["system", "reduced", "full"] as const;
export const floorViews = ["automatic", "map", "list"] as const;
export const textSizes = [80, 90, 100, 110, 125, 150, 175, 200] as const;

export type Theme = (typeof themes)[number];
export type Motion = (typeof motions)[number];
export type FloorView = (typeof floorViews)[number];
export type TextSize = (typeof textSizes)[number];

export type Prefs = { theme: Theme; motion: Motion; textSize: TextSize; shortcuts: boolean; hands: boolean; floorView: FloorView; dockPersona: string; dockSeq: number; lastSeen: number; primary: Hex; accent: Hex; paletteHistory: string[]; foldedCards: string[]; openCalls: string[]; pet: PetKind; catColour: CatColour; dogColour: DogColour; petName: string };

export const defaults: Prefs = { theme: "system", motion: "system", textSize: 100, shortcuts: true, hands: true, floorView: "automatic", dockPersona: "", dockSeq: 0, lastSeen: 0, primary: blue.primary, accent: blue.accent, paletteHistory: [], foldedCards: [], openCalls: [], pet: "cat", catColour: "orange", dogColour: "golden", petName: "" };

export function toggled(list: readonly string[], id: string, on: boolean): string[] {
  const rest = list.filter((other) => other !== id);
  return (on ? [...rest, id] : rest).slice(-KEPT_IDS);
}

export const storageKey = "scv.preferences";

export type StorageLike = { getItem: (key: string) => string | null; setItem: (key: string, value: string) => void };

const oneOf = <T extends string | number>(allowed: readonly T[], value: unknown, fallback: T): T => allowed.find((candidate) => candidate === value) ?? fallback;

const changed = (prefs: Prefs): Partial<Prefs> => Object.fromEntries(Object.entries(prefs).filter(([name, value]) => JSON.stringify(value) !== JSON.stringify(defaults[name as keyof Prefs])));

export function parsePrefs(raw: string | null): Prefs {
  let found: unknown;
  try {
    found = raw === null ? null : JSON.parse(raw);
  } catch {
    return defaults;
  }
  if (typeof found !== "object" || found === null) return defaults;
  const stored = found as Record<string, unknown>;
  return {
    theme: oneOf(themes, stored.theme, defaults.theme),
    motion: oneOf(motions, stored.motion, defaults.motion),
    textSize: oneOf(textSizes, stored.textSize, defaults.textSize),
    shortcuts: typeof stored.shortcuts === "boolean" ? stored.shortcuts : defaults.shortcuts,
    hands: typeof stored.hands === "boolean" ? stored.hands : defaults.hands,
    floorView: oneOf(floorViews, stored.floorView, defaults.floorView),
    dockPersona: typeof stored.dockPersona === "string" && stored.dockPersona.length <= 200 ? stored.dockPersona : defaults.dockPersona,
    dockSeq: typeof stored.dockSeq === "number" && Number.isSafeInteger(stored.dockSeq) && stored.dockSeq >= 0 ? stored.dockSeq : defaults.dockSeq,
    lastSeen: typeof stored.lastSeen === "number" && Number.isSafeInteger(stored.lastSeen) && stored.lastSeen >= 0 ? stored.lastSeen : defaults.lastSeen,
    primary: parseHex(stored.primary) ?? defaults.primary,
    accent: parseHex(stored.accent) ?? defaults.accent,
    paletteHistory: Array.isArray(stored.paletteHistory) ? stored.paletteHistory.filter((id): id is string => typeof id === "string" && id.length > 0 && id.length <= 200).slice(0, 20) : defaults.paletteHistory,
    foldedCards: idList(stored.foldedCards, defaults.foldedCards),
    openCalls: idList(stored.openCalls, defaults.openCalls),
    pet: oneOf(petKinds, stored.pet, defaults.pet),
    catColour: isCatColour(stored.catColour) ? stored.catColour : defaults.catColour,
    dogColour: isDogColour(stored.dogColour) ? stored.dogColour : defaults.dogColour,
    petName: typeof stored.petName === "string" && petNameProblem(stored.petName) === null ? stored.petName : defaults.petName,
  };
}

const KEPT_IDS = 100;

const idList = (value: unknown, fallback: string[]): string[] => (Array.isArray(value) ? value.filter((id): id is string => typeof id === "string" && id.length > 0 && id.length <= 200).slice(-KEPT_IDS) : fallback);

export const motionLocked = (motion: Motion, systemReduced: boolean): boolean => systemReduced && motion === "system";

export const motionAllowed = (motion: Motion, systemReduced: boolean): boolean => motion === "full" || (motion === "system" && !systemReduced);

export const nightOn = (theme: Theme, systemDark: boolean): boolean => theme === "night" || (theme === "system" && systemDark);

export function steppedTextSize(size: TextSize, way: 1 | -1): TextSize {
  const next = textSizes[textSizes.indexOf(size) + way];
  return next ?? size;
}

export type PrefStore = { get: () => Prefs; set: (patch: Partial<Prefs>) => void; reload: () => void; subscribe: (listener: (prefs: Prefs) => void) => () => void };

export function createPrefs(storage: () => StorageLike | undefined): PrefStore {
  let current: Prefs | null = null;
  const listeners = new Set<(prefs: Prefs) => void>();

  function stored(): Prefs | null {
    try {
      const found = storage();
      return found === undefined ? null : parsePrefs(found.getItem(storageKey));
    } catch {
      return null;
    }
  }

  const get = (): Prefs => (current ??= stored() ?? defaults);

  const tell = (next: Prefs) => {
    for (const listener of listeners) listener(next);
  };

  return {
    get,
    set(patch) {
      current = parsePrefs(JSON.stringify({ ...(stored() ?? get()), ...patch }));
      try {
        storage()?.setItem(storageKey, JSON.stringify(changed(current)));
      } catch {
        // shortcut: a refused write keeps the choice for this page only, upgrade by telling the owner it will not last
      }
      tell(current);
    },
    reload() {
      current = stored() ?? current ?? defaults;
      tell(current);
    },
    subscribe(listener) {
      listeners.add(listener);
      return () => void listeners.delete(listener);
    },
  };
}

export type RootLike = { setAttribute: (name: string, value: string) => void; removeAttribute: (name: string) => void; style: { setProperty: (name: string, value: string) => void } };

const themeAttribute: Record<Theme, string | null> = { system: null, night: "dark", daylight: "light" };

export type RootState = { attributes: { "data-theme": string | null; "data-motion": string | null }; properties: Record<string, string> };

const derived = new Map<string, Tokens>();

function tokensFor(primary: Hex, accent: Hex, theme: ColourTheme): Tokens {
  const key = `${primary}${accent}${theme}`;
  const known = derived.get(key);
  if (known !== undefined) return known;
  const tokens = derive(primary, accent, theme);
  derived.set(key, tokens);
  return tokens;
}

export function rootState(prefs: Prefs): RootState {
  const properties: Record<string, string> = { "--text-scale": String(prefs.textSize / 100) };
  for (const theme of ["day", "night"] as const) {
    const tokens = tokensFor(prefs.primary, prefs.accent, theme);
    for (const name of tokenNames) properties[`--${theme}-${cssToken[name]}`] = tokens[name];
  }
  for (const [name, colour] of backdropOf(tintOf(prefs.primary, prefs.accent))) properties[name] = colour;
  return { attributes: { "data-theme": themeAttribute[prefs.theme], "data-motion": prefs.motion === "system" ? null : prefs.motion }, properties };
}

function applyState(root: RootLike, state: RootState) {
  for (const [name, value] of Object.entries(state.attributes)) {
    if (value === null) root.removeAttribute(name);
    else root.setAttribute(name, value);
  }
  for (const [name, value] of Object.entries(state.properties)) root.style.setProperty(name, value);
}

export const applyPrefs = (root: RootLike, prefs: Prefs): void => applyState(root, rootState(prefs));

export const bootKey = "scv.boot";

export const keepBoot =
  (storage: () => StorageLike | undefined) =>
  (state: RootState): void => {
    try {
      storage()?.setItem(bootKey, JSON.stringify(state));
    } catch {
      return;
    }
  };

function browserStorage(): StorageLike | undefined {
  try {
    return globalThis.localStorage;
  } catch {
    return undefined;
  }
}

export type DraftStore = StorageLike & { removeItem: (key: string) => void };

const unkeptDrafts = new Map<string, string>();
const memoryDrafts: DraftStore = { getItem: (key) => unkeptDrafts.get(key) ?? null, setItem: (key, value) => void unkeptDrafts.set(key, value), removeItem: (key) => void unkeptDrafts.delete(key) };

export function draftStorage(): DraftStore {
  return (browserStorage() as DraftStore | undefined) ?? memoryDrafts;
}

const introKey = "scv.intro";

function sessionStore(): StorageLike | undefined {
  try {
    return globalThis.sessionStorage;
  } catch {
    return undefined;
  }
}

export const introSeen = (storage: () => StorageLike | undefined = sessionStore): boolean => {
  try {
    return storage()?.getItem(introKey) != null;
  } catch {
    return false;
  }
};

export const markIntroSeen = (storage: () => StorageLike | undefined = sessionStore): void => {
  try {
    storage()?.setItem(introKey, "1");
  } catch {
    return;
  }
};

export const sitePrefs: PrefStore = createPrefs(browserStorage);

const conversationFromKey = "scv.conversationFrom";

function conversationStarts(): Record<string, number> {
  try {
    const stored = JSON.parse(browserStorage()?.getItem(conversationFromKey) ?? "{}");
    return stored !== null && typeof stored === "object" ? stored : {};
  } catch {
    return {};
  }
}

export function conversationFrom(personaId: string): number {
  const at = conversationStarts()[personaId];
  return typeof at === "number" ? at : 0;
}

export function startConversationAfter(personaId: string, seq: number) {
  try {
    browserStorage()?.setItem(conversationFromKey, JSON.stringify({ ...conversationStarts(), [personaId]: seq }));
  } catch {
    return;
  }
}

export type StorageEvents = { addEventListener: (type: "storage", listener: (event: { key: string | null }) => void) => void };

export function startPrefs(store: PrefStore = sitePrefs, root: RootLike = document.documentElement, events: StorageEvents = window, boot: (state: RootState) => void = keepBoot(browserStorage)) {
  let shown = "";
  const apply = (prefs: Prefs) => {
    const state = rootState(prefs);
    const key = JSON.stringify(state);
    if (key === shown) return;
    shown = key;
    applyState(root, state);
    boot(state);
  };
  apply(store.get());
  store.subscribe(apply);
  events.addEventListener("storage", (event) => {
    if (event.key === null || event.key === storageKey) store.reload();
  });
}
