import { h } from "../dom.ts";
import { hrefOf } from "../router.ts";
import type { Store } from "../store.ts";
import { createRunDesk } from "./rundesk.ts";
import { pageHead } from "./ui.ts";

export function mountDesk(host: HTMLElement, store: Store, runId: string): () => void {
  const controls = h("div", { class: "actions" });
  const head = pageHead({ title: "Loading…", purpose: " ", actions: [controls] });
  head.className = "page-head run-head";
  const chips = h("div", { class: "chips" });
  const purpose = head.querySelector<HTMLElement>("p")!;
  purpose.parentElement!.append(chips);
  const desk = createRunDesk(
    store,
    runId,
    { title: head.querySelector<HTMLElement>("h1")!, purpose, chips, controls, composerId: "composer", listHref: hrefOf.runs, listLabel: "Back to Activity", setsTabTitle: true },
    (parts) =>
      h(
        "div",
        { class: "desk" },
        parts.requests,
        h("section", { class: "activity" }, parts.feedHead, parts.scroller, parts.jump, parts.composer),
        h("aside", { class: "facts-panel" }, parts.factsHead, parts.facts),
      ),
  );
  host.append(h("p", { class: "crumb" }, h("a", { href: hrefOf.runs }, "Activity")), head, desk.barcode, desk.problem, desk.loading, desk.gone, desk.body);
  desk.render();
  return desk.stop;
}
