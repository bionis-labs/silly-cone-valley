import { h } from "../dom.ts";
import { hrefOf } from "../router.ts";
import type { Store } from "../store.ts";
import { createRunDesk } from "./rundesk.ts";
import { pageHead } from "./pagehead.ts";

export function mountDesk(host: HTMLElement, store: Store, runId: string): () => void {
  const controls = h("div", { class: "actions" });
  const chips = h("div", { class: "chips" });
  const { nodes, title, purpose } = pageHead({ title: null, kind: "record", crumb: [h("a", { href: hrefOf.runs }, "Activity")], purpose: null, actions: [controls], under: [chips] });
  const desk = createRunDesk(
    store,
    runId,
    { title, purpose, chips, controls, composerId: "composer", listHref: hrefOf.runs, listLabel: "Back to Activity", setsTabTitle: true },
    (parts) =>
      h(
        "div",
        { class: "desk" },
        parts.requests,
        h("section", { class: "activity" }, parts.feedHead, parts.scroller, parts.jump, parts.composer),
        h("aside", { class: "facts-panel" }, parts.factsHead, parts.facts),
      ),
  );
  host.append(...nodes, desk.barcode, desk.problem, desk.loading, desk.gone, desk.body);
  desk.render();
  return desk.stop;
}
