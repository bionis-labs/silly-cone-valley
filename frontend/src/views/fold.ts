import { h } from "../dom.ts";
import { sitePrefs, toggled } from "../prefs.ts";

const isFolded = (id: string): boolean => sitePrefs.get().foldedCards.includes(id);
const setFolded = (id: string, on: boolean) => sitePrefs.set({ foldedCards: toggled(sitePrefs.get().foldedCards, id, on) });
let made = 0;

export type Fold = { node: HTMLElement; sync(): void; open(): void };

export function fold(id: string, body: HTMLElement, summary: () => string, tag: "div" | "li" = "div", footer: HTMLElement | null = null): Fold {
  const region = h("div", { class: "fold-body", id: `fold-${++made}` }, body, footer);
  const title = h("span", { class: "fold-title" });
  const verb = h("span", { class: "fold-verb" });
  const bar = h("button", { type: "button", class: "fold-bar", "aria-expanded": "true", "aria-controls": region.id }, title, verb);
  const node = h(tag, { class: "fold", "data-folded": "false" }, bar, region);

  function sync() {
    const closed = isFolded(id);
    node.setAttribute("data-folded", String(closed));
    bar.setAttribute("aria-expanded", String(!closed));
    verb.textContent = closed ? "Show" : "Hide";
    const text = summary();
    if (title.textContent !== text) title.textContent = text;
  }

  bar.addEventListener("click", () => {
    setFolded(id, !isFolded(id));
    sync();
  });
  sync();
  return {
    node,
    sync,
    open() {
      setFolded(id, false);
      sync();
    },
  };
}
