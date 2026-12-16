import { stampAfter, type Stamp } from "./stampmodel.ts";

export type Row = { readonly key: string; readonly look: string };

export type MarkKind = "arrived" | "changed";

export type Mark = { readonly kind: MarkKind; readonly elapsed: number; readonly stamp?: Stamp };

export type Seen = {
  readonly since: number;
  readonly rows: ReadonlyMap<string, string>;
  readonly marks: ReadonlyMap<string, { readonly kind: MarkKind; readonly at: number; readonly stamp?: Stamp }>;
};

export const ARRIVAL_MS = 900;
export const STAMP_MS = 1200;
export const SETTLE_MS = 2000;

const holdOf = (stamp: Stamp | undefined): number => (stamp === undefined ? ARRIVAL_MS : STAMP_MS);

export function arrivalsOf(seen: Seen | null, rows: readonly Row[], now: number): { seen: Seen; marks: (Mark | null)[] } {
  const since = seen?.since ?? now;
  const settled = now - since >= SETTLE_MS;
  const marks = rows.map(({ key, look }): Mark | null => {
    if (key === "" || seen === null) return null;
    const held = seen.marks.get(key);
    if (held !== undefined && now - held.at < holdOf(held.stamp)) return { kind: held.kind, elapsed: now - held.at, ...(held.stamp === undefined ? {} : { stamp: held.stamp }) };
    if (!settled) return null;
    const before = seen.rows.get(key);
    if (before === undefined) return { kind: "arrived", elapsed: 0 };
    if (before === look) return null;
    const stamp = stampAfter(before, look);
    return { kind: "changed", elapsed: 0, ...(stamp === null ? {} : { stamp }) };
  });
  const keyed = rows.flatMap((row, index) => (row.key === "" ? [] : [{ row, mark: marks[index] }]));
  return {
    seen: {
      since,
      rows: new Map(keyed.map(({ row }) => [row.key, row.look])),
      marks: new Map(keyed.flatMap(({ row, mark }) => (mark === null ? [] : [[row.key, { kind: mark.kind, at: now - mark.elapsed, ...(mark.stamp === undefined ? {} : { stamp: mark.stamp }) }] as const]))),
    },
    marks,
  };
}

type Memory = WeakMap<Element, Map<string, Seen>>;

const sharedMemory: Memory = new WeakMap();

const isElement = (node: unknown): node is HTMLElement => typeof (node as Element | null)?.getAttribute === "function";

function keyOf(row: HTMLElement): string {
  const own = row.getAttribute("id") || row.getAttribute("data-key") || row.getAttribute("data-approval");
  if (own) return own;
  const link = row.querySelector("a")?.getAttribute("href");
  if (link) return link;
  const named = [...row.querySelectorAll("[id]")].find(isElement);
  return named?.getAttribute("id") ?? "";
}

const lookOf = (row: HTMLElement): string =>
  [...row.querySelectorAll("[data-tone]")]
    .filter(isElement)
    .map((node) => `${node.getAttribute("data-tone")}:${node.textContent ?? ""}`)
    .join("|");

const stampOn = (row: HTMLElement): HTMLElement | undefined => [...row.children].filter(isElement).find((child) => child.getAttribute("class") === "stamp");

function setStamp(row: HTMLElement, stamp: Stamp | undefined) {
  const shown = stampOn(row);
  if (stamp === undefined) {
    shown?.remove();
    return;
  }
  if (shown?.getAttribute("data-word") === stamp.word) return;
  shown?.remove();
  const node = document.createElement("span");
  node.setAttribute("class", "stamp");
  node.setAttribute("data-word", stamp.word);
  node.setAttribute("data-stamp-tone", stamp.tone);
  node.setAttribute("aria-hidden", "true");
  node.textContent = stamp.word;
  row.append(node);
}

function paint(row: HTMLElement, mark: Mark | null) {
  if (mark === null) {
    setStamp(row, undefined);
    if (row.getAttribute("data-arrived") === null) return;
    row.removeAttribute("data-arrived");
    row.style.animationDelay = "";
    return;
  }
  setStamp(row, mark.stamp);
  if (row.getAttribute("data-arrived") === mark.kind) return;
  row.setAttribute("data-arrived", mark.kind);
  row.style.animationDelay = mark.elapsed > 0 ? `${-Math.round(mark.elapsed)}ms` : "";
}

export function markArrivals(root: HTMLElement, now: number, memory: Memory = sharedMemory) {
  const containers = [...(root.getAttribute("data-arrivals") === null ? [] : [root]), ...[...root.querySelectorAll("[data-arrivals]")].filter(isElement)];
  if (containers.length === 0) return;
  const groups = new Map<string, HTMLElement[]>();
  for (const container of containers) {
    const group = container.getAttribute("data-arrivals") ?? "";
    groups.set(group, [...(groups.get(group) ?? []), container]);
  }
  const held = memory.get(root) ?? new Map<string, Seen>();
  memory.set(root, held);
  for (const [group, members] of groups) {
    const rows = members.flatMap((container) => [...container.children].filter(isElement));
    const { seen, marks } = arrivalsOf(held.get(group) ?? null, rows.map((row) => ({ key: keyOf(row), look: lookOf(row) })), now);
    held.set(group, seen);
    rows.forEach((row, index) => paint(row, marks[index]));
  }
}
