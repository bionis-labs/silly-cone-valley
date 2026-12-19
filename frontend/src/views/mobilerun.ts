import { h } from "../dom.ts";
import { routeHref } from "../mobilemodel.ts";
import type { Store } from "../store.ts";
import { createRunDesk } from "./rundesk.ts";

export type MobileRun = { node: HTMLElement; render: () => void; stop: () => void };

export function createMobileRun(store: Store, runId: string): MobileRun {
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, "Run");
  const back = h("a", { class: "mobile-back", href: routeHref("runs") }, "Back to Runs");
  const chips = h("p", { class: "chips" });
  const controls = h("div", { class: "mobile-decide" });
  const desk = createRunDesk(store, runId, { title: heading, purpose: null, chips, controls, composerId: "mobile-composer", listHref: routeHref("runs"), listLabel: "Back to Runs", setsTabTitle: false }, (parts) => {
    const facts = h("details", { class: "note-detail run-facts" }, h("summary", {}, "This run"), parts.facts);
    return h("div", { class: "mobile-run-body" }, parts.requests, facts, h("section", { class: "activity" }, parts.scroller, parts.jump, parts.composer));
  });
  const node = h("section", { class: "mobile-screen mobile-run", "aria-labelledby": "mobile-title" }, h("div", { class: "mobile-talk-head" }, back, heading), chips, controls, desk.problem, desk.loading, desk.gone, desk.body);
  return { node, render: desk.render, stop: desk.stop };
}
