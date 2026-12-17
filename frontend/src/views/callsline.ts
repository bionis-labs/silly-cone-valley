import { faceOf } from "../calldetail.ts";
import { callsText, MAX_DOTS, stateText } from "../callsline.ts";
import { bdi, h } from "../dom.ts";
import { sitePrefs, toggled } from "../prefs.ts";
import type { CallDetail, Column, RunNote } from "../runbarcode.ts";
import { pixelIcon } from "./ui.ts";

const isOpen = (key: string): boolean => sitePrefs.get().openCalls.includes(key);
let made = 0;

const dot = (call: Column): HTMLElement => h("i", { class: "calls-dot", "data-verb": call.kind, "data-outcome": call.outcome, "aria-hidden": "true" });

const openRows = new Set<string>();

export function noteLine(note: RunNote): HTMLElement {
  return h("li", { class: `calls-note step ${note.problem ? "is-problem" : "is-notice"}`, "data-seq": String(note.seq) }, bdi(note.text));
}

export type DetailOf = (call: Column) => CallDetail | undefined;

function row(key: string, call: Column, detailOf: DetailOf | undefined): HTMLElement {
  const detail = detailOf?.(call);
  if (detail === undefined) return h("li", { class: "calls-row", "data-outcome": call.outcome }, dot(call), h("span", { class: "calls-label" }, bdi(call.label)), h("span", { class: "calls-state" }, stateText(call)));
  const face = faceOf(detail.tool, detail.input);
  const rowKey = `${key}:${call.seq}`;
  const body = h("div", { class: "calls-detail", id: `calls-detail-${++made}` });
  const toggle = h(
    "button",
    { type: "button", class: "calls-row-toggle", "aria-expanded": "false", "aria-controls": body.id },
    dot(call),
    h("span", { class: "calls-tool" }, bdi(face.name)),
    h("code", { class: "calls-target" }, bdi(face.target)),
    h("span", { class: "calls-state" }, stateText(call)),
    h("span", { class: "calls-chevron" }, pixelIcon("chevronRight")),
  );
  const node = h("li", { class: "calls-row has-detail", "data-outcome": call.outcome, "data-open": "false" }, toggle, body);
  const sync = () => {
    const open = openRows.has(rowKey);
    node.setAttribute("data-open", String(open));
    toggle.setAttribute("aria-expanded", String(open));
    body.hidden = !open;
    if (open && body.children.length === 0) {
      body.replaceChildren(
        ...(face.body === "" ? [] : [h("pre", { class: "calls-input" }, face.body)]),
        h("pre", { class: "calls-output", "data-empty": String(detail.output === "") }, detail.output === "" ? (call.outcome === "running" ? "Running…" : "No output kept.") : detail.output),
      );
    }
  };
  toggle.addEventListener("click", () => {
    if (openRows.has(rowKey)) openRows.delete(rowKey);
    else openRows.add(rowKey);
    sync();
  });
  sync();
  return node;
}

export function callsLine(key: string, calls: readonly Column[], maxDots = MAX_DOTS, detailOf?: DetailOf, runHref?: string): HTMLElement {
  const rows = h("ol", { class: "calls-rows", id: `calls-${++made}` });
  const hidden = Math.max(0, calls.length - maxDots);
  const dots = h("span", { class: "calls-dots", "aria-hidden": "true" }, ...calls.slice(hidden).map(dot), hidden > 0 ? h("span", { class: "calls-more" }, `+${hidden}`) : null);
  const toggle = h("button", { type: "button", class: "calls-toggle", "aria-expanded": "false", "aria-controls": rows.id }, dots, h("span", { class: "calls-text" }, callsText(calls)), h("span", { class: "calls-chevron" }, pixelIcon("chevronRight")));
  const node = h("li", { class: "calls-line", "data-open": "false", "data-calls": key, "data-live": String(calls.some((call) => call.outcome === "running")) }, toggle, rows);

  function sync() {
    const open = isOpen(key);
    node.setAttribute("data-open", String(open));
    toggle.setAttribute("aria-expanded", String(open));
    rows.hidden = !open;
    if (open && rows.children.length === 0) rows.replaceChildren(...calls.map((call) => row(key, call, detailOf)), ...(runHref === undefined ? [] : [h("li", { class: "calls-open-run" }, h("a", { href: runHref }, "Open the run log"))]));
  }

  toggle.addEventListener("click", () => {
    sitePrefs.set({ openCalls: toggled(sitePrefs.get().openCalls, key, !isOpen(key)) });
    sync();
  });
  sync();
  return node;
}
