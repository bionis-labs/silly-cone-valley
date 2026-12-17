import { callsText, MAX_DOTS, stateText } from "../callsline.ts";
import { bdi, h } from "../dom.ts";
import { sitePrefs, toggled } from "../prefs.ts";
import type { Column } from "../runbarcode.ts";
import { pixelIcon } from "./ui.ts";

const isOpen = (key: string): boolean => sitePrefs.get().openCalls.includes(key);
let made = 0;

const dot = (call: Column): HTMLElement => h("i", { class: "calls-dot", "data-verb": call.kind, "data-outcome": call.outcome, "aria-hidden": "true" });

function row(call: Column): HTMLElement {
  return h("li", { class: "calls-row", "data-outcome": call.outcome }, dot(call), h("span", { class: "calls-label" }, bdi(call.label)), h("span", { class: "calls-state" }, stateText(call)));
}

export function callsLine(key: string, calls: readonly Column[], maxDots = MAX_DOTS): HTMLElement {
  const rows = h("ol", { class: "calls-rows", id: `calls-${++made}` });
  const hidden = Math.max(0, calls.length - maxDots);
  const dots = h("span", { class: "calls-dots", "aria-hidden": "true" }, ...calls.slice(hidden).map(dot), hidden > 0 ? h("span", { class: "calls-more" }, `+${hidden}`) : null);
  const toggle = h("button", { type: "button", class: "calls-toggle", "aria-expanded": "false", "aria-controls": rows.id }, dots, h("span", { class: "calls-text" }, callsText(calls)), h("span", { class: "calls-chevron" }, pixelIcon("chevronRight")));
  const node = h("li", { class: "calls-line", "data-open": "false", "data-calls": key }, toggle, rows);

  function sync() {
    const open = isOpen(key);
    node.setAttribute("data-open", String(open));
    toggle.setAttribute("aria-expanded", String(open));
    rows.hidden = !open;
    if (open && rows.children.length === 0) rows.replaceChildren(...calls.map(row));
  }

  toggle.addEventListener("click", () => {
    sitePrefs.set({ openCalls: toggled(sitePrefs.get().openCalls, key, !isOpen(key)) });
    sync();
  });
  sync();
  return node;
}
