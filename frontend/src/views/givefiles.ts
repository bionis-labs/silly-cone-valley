import { addItems, chipText, chipTitle, countLine, leftText, unknownPaths, type DropItem } from "../dropmodel.ts";
import { announce, h } from "../dom.ts";
import { pixelIcon } from "./ui.ts";

const held = new Map<string, DropItem[]>();
const over = new Map<string, number>();
const listeners = new Set<() => void>();

const changed = () => listeners.forEach((listener) => listener());

export const heldFor = (personaId: string): readonly DropItem[] => held.get(personaId) ?? [];

export function give(personaId: string, items: readonly DropItem[]): number {
  const next = addItems(heldFor(personaId), items);
  held.set(personaId, next.items);
  over.set(personaId, (over.get(personaId) ?? 0) + next.left);
  changed();
  return next.left;
}

export function release(personaId: string) {
  held.delete(personaId);
  over.delete(personaId);
  changed();
}

function removeAt(personaId: string, index: number) {
  const rest = heldFor(personaId).filter((_, at) => at !== index);
  if (rest.length === 0) release(personaId);
  else {
    held.set(personaId, rest);
    changed();
  }
}

export function createChips(personaId: string) {
  const list = h("ul", { class: "plain drop-chip-list", "aria-label": "Items going with your message" });
  const note = h("p", { class: "row-meta" });
  const node = h("div", { class: "drop-chips", "data-drop-chips": personaId, hidden: true }, list, note);
  function paint() {
    const items = heldFor(personaId);
    node.hidden = items.length === 0;
    list.replaceChildren(
      ...items.map((item, index) => {
        const remove = h("button", { type: "button", class: "quiet drop-chip-remove", "aria-label": `Remove ${item.name}` }, pixelIcon("close"));
        remove.addEventListener("click", () => removeAt(personaId, index));
        return h("li", { class: "drop-chip", "data-kind": item.kind, title: chipTitle(item) }, h("span", { class: "drop-chip-text" }, chipText(item)), remove);
      }),
    );
    const parts = [countLine(items), unknownPaths(items) > 0 ? "The browser does not tell where a file came from, so the agent gets its name only." : "", leftText(over.get(personaId) ?? 0)];
    note.textContent = parts.filter((part) => part !== "").join(" ");
  }
  listeners.add(paint);
  paint();
  return {
    node,
    focus: () => node.querySelector<HTMLElement>("button")?.focus({ preventScroll: true }),
    close: () => void listeners.delete(paint),
  };
}

export function said(name: string, count: number) {
  announce(`${count === 1 ? "1 item" : `${count} items`} ready to give to ${name}. Type what to do with ${count === 1 ? "it" : "them"} and send.`);
}
