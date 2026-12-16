import { lcsOps } from "../worddiff.ts";

export function seeded(seed: number): () => number {
  let state = seed >>> 0;
  return () => {
    state = (state + 0x6d2b79f5) >>> 0;
    let mixed = Math.imul(state ^ (state >>> 15), 1 | state);
    mixed = (mixed + Math.imul(mixed ^ (mixed >>> 7), 61 | mixed)) ^ mixed;
    return ((mixed ^ (mixed >>> 14)) >>> 0) / 4294967296;
  };
}

export const pick = <T>(random: () => number, items: readonly T[]): T => items[Math.floor(random() * items.length)];

type Entry = { sign: " " | "-" | "+"; text: string; oldAt: number; newAt: number };

export function unifiedDiff(path: string, before: string[], after: string[], context = 3): string {
  const ops = lcsOps(before, after, 10_000_000)!;
  const entries: Entry[] = [];
  let oldAt = 0;
  let newAt = 0;
  for (const op of ops) {
    if (op === "same") entries.push({ sign: " ", text: before[oldAt], oldAt: oldAt++, newAt: newAt++ });
    else if (op === "del") entries.push({ sign: "-", text: before[oldAt], oldAt: oldAt++, newAt });
    else entries.push({ sign: "+", text: after[newAt], oldAt, newAt: newAt++ });
  }
  const keep = entries.map((_, at) => entries.some((entry, other) => entry.sign !== " " && Math.abs(other - at) <= context));
  const out = [`diff --git a/${path} b/${path}`, `--- a/${path}`, `+++ b/${path}`];
  let at = 0;
  while (at < entries.length) {
    if (!keep[at]) {
      at++;
      continue;
    }
    const first = at;
    while (at < entries.length && keep[at]) at++;
    const body = entries.slice(first, at);
    const oldCount = body.filter((entry) => entry.sign !== "+").length;
    const newCount = body.filter((entry) => entry.sign !== "-").length;
    out.push(`@@ -${oldCount === 0 ? body[0].oldAt : body[0].oldAt + 1},${oldCount} +${newCount === 0 ? body[0].newAt : body[0].newAt + 1},${newCount} @@`);
    out.push(...body.map((entry) => `${entry.sign}${entry.text}`));
  }
  return `${out.join("\n")}\n`;
}
