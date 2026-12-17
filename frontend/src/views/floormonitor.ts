import { faceOf } from "../calldetail.ts";
import { bdi, h } from "../dom.ts";
import { timeOfDay } from "../format.ts";
import { callsOf, idleText, monitorLabel, stateOf } from "../monitormodel.ts";
import type { Barcode, Column } from "../runbarcode.ts";
import { followScroll, shellNodes } from "./shared.ts";
import { pixelIcon } from "./ui.ts";

export type MonitorCalls = Pick<Barcode, "columns" | "detailOf">;

export type MonitorHooks = { watch: (personaId: string, update: (calls: MonitorCalls | null) => void) => () => void };

export type MonitorPanel = { element: HTMLElement; show: (personaId: string, name: string) => void; hide: () => void; stop: () => void; focusTarget: () => HTMLElement };

type Shown = { node: HTMLElement; state: HTMLElement; outcome: string; text: string };

const whenOf = (at: number): string => (at > 0 ? timeOfDay(new Date(at).toISOString()) : "");

export function createMonitor(hooks: MonitorHooks): MonitorPanel {
  const heading = h("h2", { tabindex: "-1" }, "Monitor");
  const idle = h("p", { class: "floor-monitor-idle" });
  const list = h("ol", { class: "floor-monitor-lines" });
  const screen = h("div", { class: "floor-monitor-screen", role: "region", "aria-label": "Calls in the current run", tabindex: "0", dir: "ltr" }, idle, list);
  const jump = h("button", { type: "button", class: "jump", hidden: true, "aria-label": "Jump to latest", title: "Jump to latest" }, pixelIcon("arrowDown"));
  const element = h("section", { class: "panel floor-monitor", "aria-label": "Monitor" }, heading, screen, jump);
  const scroll = followScroll(screen, jump);
  const rows = new Map<number, Shown>();
  let who: string | null = null;
  let stopWatching: (() => void) | null = null;

  function rowOf(call: Column, calls: MonitorCalls): Shown {
    const detail = calls.detailOf(call);
    const face = detail === undefined ? { name: call.label, target: "", syntax: "text" } : faceOf(detail.tool, detail.input);
    const state = h("span", { class: "floor-monitor-state" });
    const target = h("code", { class: "floor-monitor-target", dir: "ltr" }, ...(face.syntax === "shell" ? shellNodes(face.target) : [face.target]));
    const node = h("li", { "data-verb": call.kind, "data-outcome": call.outcome }, h("time", { class: "floor-monitor-time" }, whenOf(call.at)), h("span", { class: "floor-monitor-call" }, h("span", { class: "floor-monitor-tool" }, bdi(face.name)), " ", target), state);
    return { node, state, outcome: "", text: "" };
  }

  function sync(call: Column, shown: Shown) {
    const text = stateOf(call);
    if (shown.outcome === call.outcome && shown.text === text) return;
    shown.outcome = call.outcome;
    shown.text = text;
    shown.node.setAttribute("data-outcome", call.outcome);
    shown.state.replaceChildren(text === "" ? h("span", { class: "visually-hidden" }, "Done") : text);
  }

  function accept(calls: MonitorCalls | null) {
    const wanted = calls === null ? [] : callsOf(calls.columns);
    if (who !== null) element.setAttribute("aria-label", monitorLabel(who, calls === null ? null : wanted));
    idle.textContent = idleText(calls === null ? null : wanted);
    idle.hidden = wanted.length > 0;
    list.hidden = wanted.length === 0;
    const keep = new Set(wanted.map((call) => call.seq));
    for (const [seq, shown] of rows)
      if (!keep.has(seq)) {
        shown.node.remove();
        rows.delete(seq);
      }
    for (const call of wanted) {
      let shown = rows.get(call.seq);
      if (shown === undefined) {
        shown = rowOf(call, calls!);
        rows.set(call.seq, shown);
        list.append(shown.node);
      }
      sync(call, shown);
    }
    scroll.stick();
  }

  function release() {
    stopWatching?.();
    stopWatching = null;
    who = null;
  }

  return {
    element,
    focusTarget: () => heading,
    show(id, name) {
      release();
      who = name;
      heading.replaceChildren(bdi(name), "'s monitor");
      rows.clear();
      list.replaceChildren();
      scroll.follow();
      accept(null);
      stopWatching = hooks.watch(id, accept);
    },
    hide: release,
    stop: release,
  };
}
