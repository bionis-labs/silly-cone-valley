import { h } from "../dom.ts";
import { pixelIcon } from "./ui.ts";

export type SideTabSpec = { id: string; label: string; node: HTMLElement; onClose?: () => void };

export type SidePane = {
  element: HTMLElement;
  define(tab: SideTabSpec): void;
  present(id: string, on: boolean): void;
  label(id: string, text: string, attention?: boolean): void;
  show(id: string): void;
  shown(): string;
  isPresent(id: string): boolean;
};

type Tab = { spec: SideTabSpec; present: boolean; slot: HTMLElement; button: HTMLButtonElement; shut: HTMLButtonElement | null; panel: HTMLElement };

let made = 0;

export function createSidePane(name: string): SidePane {
  const key = `side-${++made}`;
  const strip = h("div", { class: "side-tabs", role: "tablist", "aria-label": name, hidden: true });
  const panels = h("div", { class: "side-panels" });
  const element = h("div", { class: "side-pane", hidden: true }, strip, panels);
  const tabs = new Map<string, Tab>();
  let recent: string[] = [];
  let active = "";

  const here = () => [...tabs.values()].filter((tab) => tab.present);

  function settle() {
    const open = here();
    if (!open.some((tab) => tab.spec.id === active)) active = [...recent].reverse().find((id) => tabs.get(id)?.present === true) ?? open[0]?.spec.id ?? "";
    for (const tab of tabs.values()) {
      const on = tab.present && tab.spec.id === active;
      tab.slot.hidden = !tab.present;
      tab.panel.hidden = !on;
      tab.button.setAttribute("aria-selected", String(on));
      tab.button.setAttribute("tabindex", on ? "0" : "-1");
      tab.slot.setAttribute("data-active", String(on));
    }
    strip.hidden = open.length < 2;
    element.hidden = open.length === 0;
    element.setAttribute("data-tabs", String(open.length));
    element.setAttribute("data-shown", active);
  }

  function show(id: string) {
    const tab = tabs.get(id);
    if (tab === undefined || !tab.present) return;
    active = id;
    recent = [...recent.filter((other) => other !== id), id];
    settle();
  }

  function step(from: string, by: number) {
    const open = here();
    const next = open[(open.findIndex((tab) => tab.spec.id === from) + by + open.length) % open.length];
    if (next === undefined) return;
    show(next.spec.id);
    next.button.focus({ preventScroll: true });
  }

  return {
    element,
    define(spec) {
      const id = `${key}-${tabs.size}`;
      const button = h("button", { type: "button", class: "side-tab", role: "tab", id: `${id}-tab`, "aria-controls": `${id}-panel`, "aria-selected": "false", tabindex: -1 }, spec.label);
      const shut = spec.onClose === undefined ? null : h("button", { type: "button", class: "side-tab-close", "aria-label": `Close ${spec.label}` }, pixelIcon("close"));
      const slot = h("div", { class: "side-tab-slot", hidden: true }, button, shut);
      const panel = h("div", { class: "side-panel", role: "tabpanel", id: `${id}-panel`, "aria-labelledby": `${id}-tab`, hidden: true }, spec.node);
      const tab: Tab = { spec, present: false, slot, button, shut, panel };
      button.addEventListener("click", () => show(spec.id));
      button.addEventListener("keydown", (event) => {
        const move = event.key === "ArrowRight" ? 1 : event.key === "ArrowLeft" ? -1 : 0;
        if (move === 0) return;
        event.preventDefault();
        step(spec.id, move);
      });
      shut?.addEventListener("click", () => spec.onClose?.());
      tabs.set(spec.id, tab);
      strip.append(slot);
      panels.append(panel);
    },
    present(id, on) {
      const tab = tabs.get(id);
      if (tab === undefined || tab.present === on) return;
      tab.present = on;
      settle();
    },
    label(id, text, attention = false) {
      const tab = tabs.get(id);
      if (tab === undefined) return;
      if (tab.button.textContent !== text) {
        tab.button.textContent = text;
        tab.shut?.setAttribute("aria-label", `Close ${text}`);
      }
      tab.slot.setAttribute("data-attention", String(attention));
    },
    show,
    shown: () => active,
    isPresent: (id) => tabs.get(id)?.present === true,
  };
}
