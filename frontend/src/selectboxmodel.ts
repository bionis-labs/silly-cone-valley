export type Entry = { index: number; label: string; disabled: boolean; group: string | null };

export type Anchor = { top: number; bottom: number; left: number; width: number };
export type Placement = { top: number; left: number; minWidth: number; maxHeight: number; above: boolean };

const GAP = 2;
const MARGIN = 8;
const MIN_ROOM = 160;

export function entriesOf(select: HTMLSelectElement): Entry[] {
  return Array.from(select.options, (option, index) => {
    const parent = option.parentElement;
    const group = parent instanceof HTMLOptGroupElement ? parent.label : null;
    return { index, label: option.label || option.textContent || "", disabled: option.disabled || (parent instanceof HTMLOptGroupElement && parent.disabled), group };
  });
}

export function step(entries: readonly Entry[], from: number, delta: 1 | -1): number {
  for (let at = from + delta; at >= 0 && at < entries.length; at += delta) {
    if (!entries[at]?.disabled) return at;
  }
  return from;
}

export function edge(entries: readonly Entry[], last: boolean): number {
  const order = entries.map((_, at) => at);
  const found = (last ? order.reverse() : order).find((at) => !entries[at]?.disabled);
  return found ?? -1;
}

export function match(entries: readonly Entry[], typed: string, from: number): number {
  const wanted = typed.toLocaleLowerCase();
  const repeated = wanted.length > 1 && [...wanted].every((letter) => letter === wanted[0]);
  const needle = repeated ? wanted.slice(0, 1) : wanted;
  const start = repeated || wanted.length === 1 ? from + 1 : from;
  const ring = entries.map((_, at) => (start + at) % entries.length);
  return ring.find((at) => !entries[at]?.disabled && entries[at]?.label.toLocaleLowerCase().startsWith(needle)) ?? -1;
}

export function place(anchor: Anchor, height: number, viewport: { width: number; height: number }): Placement {
  const below = viewport.height - anchor.bottom - GAP - MARGIN;
  const over = anchor.top - GAP - MARGIN;
  const above = below < Math.min(height, MIN_ROOM) && over > below;
  const room = above ? over : below;
  const shown = Math.min(height, room);
  const left = Math.max(MARGIN, Math.min(anchor.left, viewport.width - anchor.width - MARGIN));
  return { top: above ? anchor.top - GAP - shown : anchor.bottom + GAP, left, minWidth: anchor.width, maxHeight: room, above };
}
