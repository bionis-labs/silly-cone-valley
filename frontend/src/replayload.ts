import type { TaskPage } from "./api.ts";
import { decodeEvents } from "./events.ts";
import type { TaskFacts } from "./replaymodel.ts";

export const FETCH_CAP = 4;

export type Wanted = { taskId: string; room: string; version: string };
export type Progress = { done: number; total: number; failed: number };

export type ReplayLoader = {
  sync: (wanted: readonly Wanted[]) => void;
  facts: () => TaskFacts[];
  progress: () => Progress;
  destroy: () => void;
};

type Entry = { room: string; version: string; loaded: { version: string; facts: TaskFacts } | null; failed: string | null; inflight: boolean };

export function createReplayLoader(env: { fetch: (taskId: string) => Promise<TaskPage>; changed: () => void; cap?: number }): ReplayLoader {
  const cap = env.cap ?? FETCH_CAP;
  const entries = new Map<string, Entry>();
  let running = 0;
  let closed = false;

  const stale = (entry: Entry) => entry.loaded?.version !== entry.version && entry.failed !== entry.version && !entry.inflight;

  async function load(taskId: string, entry: Entry) {
    const version = entry.version;
    entry.inflight = true;
    running++;
    try {
      const page = await env.fetch(taskId);
      entry.loaded = { version, facts: { room: entry.room, taskId, events: decodeEvents(page.events), receipts: page.receipts } };
      entry.failed = null;
    } catch {
      entry.failed = version;
    }
    entry.inflight = false;
    running--;
    if (closed) return;
    env.changed();
    pump();
  }

  function pump() {
    if (closed) return;
    for (const [taskId, entry] of entries) {
      if (running >= cap) return;
      if (stale(entry)) void load(taskId, entry);
    }
  }

  return {
    sync(wanted) {
      const keep = new Set(wanted.map((item) => item.taskId));
      for (const taskId of [...entries.keys()]) if (!keep.has(taskId)) entries.delete(taskId);
      for (const item of wanted) {
        const known = entries.get(item.taskId);
        if (known === undefined) entries.set(item.taskId, { room: item.room, version: item.version, loaded: null, failed: null, inflight: false });
        else {
          known.room = item.room;
          known.version = item.version;
        }
      }
      pump();
    },
    facts: () => [...entries.values()].flatMap((entry) => (entry.loaded === null ? [] : [entry.loaded.facts])),
    progress() {
      const all = [...entries.values()];
      return { total: all.length, done: all.filter((entry) => entry.loaded !== null || entry.failed !== null).length, failed: all.filter((entry) => entry.loaded === null && entry.failed !== null).length };
    },
    destroy() {
      closed = true;
      entries.clear();
    },
  };
}
