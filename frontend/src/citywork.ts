import type { CityWork } from "./citysites.ts";

export const ASK_EVERY_MS = 3000;
export const IDLE_ASK_MS = 60_000;

export function needsRescan(before: CityWork | null, after: CityWork): boolean {
  return after.roots.some((root) => {
    const was = before?.roots.find((known) => known.id === root.id);
    if (was === undefined) return false;
    if (was.commit !== "" || root.commit !== "") return was.commit !== "" && root.commit !== "" && was.commit !== root.commit;
    const stands = new Set(root.sites.map((site) => site.path));
    return was.sites.some((site) => !stands.has(site.path));
  });
}

function carried(before: CityWork | null, after: CityWork): CityWork {
  return {
    roots: after.roots.map((root) => {
      const was = before?.roots.find((known) => known.id === root.id);
      if (root.commit !== "" || was === undefined) return root;
      const open = new Set(root.sites.map((site) => site.path));
      return { ...root, commit: was.commit, sites: [...root.sites, ...was.sites.filter((site) => site.phase === "done" && !open.has(site.path))] };
    }),
  };
}

export type CityWorkEnv = { ask(): Promise<CityWork | null>; now(): number; later(run: () => void, ms: number): () => void; open(): boolean; got(work: CityWork): void };

export function followCityWork(env: CityWorkEnv): { poke(): void; stop(): void } {
  let cancel = () => {};
  let last = -Infinity;
  let known: CityWork | null = null;
  let busy = false;
  let wanted = false;
  let stopped = false;

  function arm(ms: number) {
    cancel();
    cancel = env.later(run, ms);
  }

  async function run() {
    if (stopped || busy || !env.open()) return;
    cancel();
    busy = true;
    wanted = false;
    last = env.now();
    const answer = await env.ask().catch(() => null);
    busy = false;
    if (stopped) return;
    if (answer !== null) {
      known = carried(known, answer);
      env.got(known);
    }
    if (wanted) poke();
    else if (answer === null || known?.roots.some((root) => root.sites.length > 0)) arm(IDLE_ASK_MS);
  }

  function poke() {
    if (stopped) return;
    wanted = true;
    if (busy) return;
    const wait = last + ASK_EVERY_MS - env.now();
    if (wait <= 0) void run();
    else arm(wait);
  }

  void run();
  return {
    poke,
    stop() {
      stopped = true;
      cancel();
    },
  };
}
