import { awayOf, returned, type Away, type AwayInput } from "./awaymodel.ts";
import type { PrefStore } from "./prefs.ts";

export const HEARTBEAT_MS = 60_000;

export type AwayEnv = {
  now: () => number;
  visible: () => boolean;
  listen: (type: "visibilitychange" | "pagehide", listener: () => void) => void;
  every: (ms: number, run: () => void) => () => void;
  read: () => Omit<AwayInput, "since" | "until"> | null;
};

export type AwayWatch = {
  current: () => Away | null;
  dismiss: () => void;
  claimToast: () => Away | null;
  claimAnnouncement: () => string | null;
  refresh: () => void;
  subscribe: (listener: () => void) => () => void;
};

export function startAway(prefs: PrefStore, env: AwayEnv): AwayWatch {
  let since: number | null = null;
  let away: Away | null = null;
  let dismissed = false;
  let toasted = false;
  let announced = false;
  let beat: (() => void) | null = null;
  const listeners = new Set<() => void>();
  const tell = () => {
    for (const listener of listeners) listener();
  };

  function refresh() {
    if (since === null) return;
    const facts = env.read();
    if (facts === null) return;
    const found = awayOf({ ...facts, since, until: env.now() });
    since = null;
    away = found.lines.length > 0 ? found : null;
    tell();
  }

  function begin(from: number) {
    since = from;
    away = null;
    dismissed = toasted = announced = false;
    refresh();
  }

  const stamp = () => prefs.set({ lastSeen: env.now() });

  function check() {
    const seen = prefs.get().lastSeen;
    if (returned(seen, env.now())) begin(seen);
  }

  function touch() {
    check();
    stamp();
  }

  function follow(initial: boolean) {
    if (env.visible()) {
      touch();
      beat ??= env.every(HEARTBEAT_MS, touch);
      return;
    }
    beat?.();
    beat = null;
    if (initial) check();
    stamp();
  }

  env.listen("visibilitychange", () => follow(false));
  env.listen("pagehide", stamp);
  follow(true);

  const shown = (): Away | null => (dismissed ? null : away);
  return {
    current: shown,
    dismiss() {
      if (dismissed) return;
      dismissed = true;
      tell();
    },
    claimToast() {
      const found = shown();
      if (found === null || toasted) return null;
      toasted = true;
      return found;
    },
    claimAnnouncement() {
      const found = shown();
      if (found === null || announced) return null;
      announced = true;
      return `While you were away. ${found.text}`;
    },
    refresh,
    subscribe(listener) {
      listeners.add(listener);
      return () => void listeners.delete(listener);
    },
  };
}
