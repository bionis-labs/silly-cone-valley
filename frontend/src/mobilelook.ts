import { parseHex } from "./colour.ts";
import type { Appearance } from "./api.ts";
import { themes, type PrefStore, type Prefs } from "./prefs.ts";

export type LookEngine = { readonly connection: string; subscribe: (listener: () => void) => () => void };

export function lookOf(look: Appearance): Pick<Prefs, "primary" | "accent" | "theme"> | null {
  const primary = parseHex(look.primary);
  const accent = parseHex(look.accent);
  const theme = themes.find((candidate) => candidate === look.theme);
  return look.set && primary !== null && accent !== null && theme !== undefined ? { primary, accent, theme } : null;
}

export function startRemoteLook(engine: LookEngine, prefs: PrefStore, fetchLook: () => Promise<Appearance>) {
  let wasLive = false;
  engine.subscribe(() => {
    const live = engine.connection === "live";
    if (live && !wasLive) {
      fetchLook()
        .then((look) => {
          const taken = lookOf(look);
          if (taken !== null) prefs.set(taken);
        })
        .catch(console.error);
    }
    wasLive = live;
  });
}
