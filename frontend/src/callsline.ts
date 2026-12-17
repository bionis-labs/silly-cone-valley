import type { Column } from "./runbarcode.ts";

export const MAX_DOTS = 40;
export const MAX_CALL_RUNS = 6;

export type Anchor = { seq: number; runId: string };
export type Placed<T extends { seq: number } = Column> = { index: number; before: boolean; key: string; runId: string; calls: T[] };

export function placeCalls<T extends { seq: number; kind?: string }>(anchors: readonly (Anchor | null)[], callsOf: (runId: string) => readonly T[]): Placed<T>[] {
  const byRun = new Map<string, number[]>();
  anchors.forEach((anchor, index) => {
    if (anchor !== null) byRun.set(anchor.runId, [...(byRun.get(anchor.runId) ?? []), index]);
  });
  const groups = new Map<string, Placed<T>>();
  for (const [runId, indexes] of byRun) {
    for (const call of callsOf(runId)) {
      if (call.kind === "gap") continue;
      const behind = indexes.filter((index) => (anchors[index] as Anchor).seq < call.seq);
      const before = behind.length === 0;
      const index = before ? indexes[0] : behind[behind.length - 1];
      const key = `${runId}:${before ? "before" : "after"}:${(anchors[index] as Anchor).seq}`;
      const group = groups.get(key);
      if (group) group.calls.push(call);
      else groups.set(key, { index, before, key, runId, calls: [call] });
    }
  }
  return [...groups.values()].sort((a, b) => a.index - b.index);
}

const runsOf = (anchors: readonly (Anchor | null)[]): string[] => {
  const runs: string[] = [];
  for (const anchor of anchors) if (anchor !== null && !runs.includes(anchor.runId)) runs.push(anchor.runId);
  return runs;
};

export const recentRuns = (anchors: readonly (Anchor | null)[]): string[] => runsOf(anchors).slice(-MAX_CALL_RUNS);

export const skippedRuns = (anchors: readonly (Anchor | null)[]): number => Math.max(0, runsOf(anchors).length - MAX_CALL_RUNS);

export const skippedText = "Tool calls from earlier runs are not shown here.";

export function callsText(calls: readonly Column[]): string {
  const failed = calls.filter((call) => call.outcome === "failed" && call.kind !== "denied").length;
  const denied = calls.filter((call) => call.kind === "denied").length;
  const parts = [`${calls.length} ${calls.length === 1 ? "tool call" : "tool calls"}`];
  if (failed > 0) parts.push(`${failed} failed`);
  if (denied > 0) parts.push(`${denied} denied`);
  return parts.join(", ");
}

export function stateText(call: Column): string {
  if (call.kind === "denied") return "Denied";
  if (call.outcome === "failed") return "Failed";
  return call.outcome === "done" ? "Done" : "Running";
}
