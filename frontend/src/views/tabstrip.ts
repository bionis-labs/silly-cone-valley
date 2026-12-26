import { h } from "../dom.ts";
import { pixelIcon } from "./ui.ts";

export type TabStrip = { readonly element: HTMLElement; sync(): void; reveal(tab: Element): void };

export function createTabStrip(tabs: HTMLElement, what: string): TabStrip {
  const step = (way: "previous" | "next", label: string) => h("button", { type: "button", class: "strip-step", "data-way": way, "aria-label": label, title: label, hidden: true }, pixelIcon("play"));
  const back = step("previous", `Show the ${what} before`);
  const on = step("next", `Show the ${what} after`);
  const element = h("div", { class: "strip" }, back, tabs, on);

  function sync() {
    const cut = !tabs.hidden && tabs.scrollWidth > element.clientWidth + 1;
    back.hidden = !cut;
    on.hidden = !cut;
    element.hidden = tabs.hidden;
    back.setAttribute("aria-disabled", String(tabs.scrollLeft <= 1));
    on.setAttribute("aria-disabled", String(tabs.scrollLeft + tabs.clientWidth >= tabs.scrollWidth - 1));
  }

  function reveal(tab: Element) {
    sync();
    const room = tabs.getBoundingClientRect();
    const place = tab.getBoundingClientRect();
    const peek = back.hidden ? 0 : 24;
    if (place.left < room.left + peek) tabs.scrollLeft += place.left - room.left - peek;
    else if (place.right > room.right - peek) tabs.scrollLeft += place.right - room.right + peek;
    sync();
  }

  back.addEventListener("click", () => tabs.scrollBy({ left: -tabs.clientWidth * 0.8 }));
  on.addEventListener("click", () => tabs.scrollBy({ left: tabs.clientWidth * 0.8 }));
  tabs.addEventListener("scroll", sync, { passive: true });
  if (typeof ResizeObserver === "function") new ResizeObserver(sync).observe(element);
  return { element, sync, reveal };
}
