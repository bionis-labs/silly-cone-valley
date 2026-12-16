import { bdi, h } from "../dom.ts";
import { dateTime, visible } from "../format.ts";
import { decidedLine, decidedOf, sectionLead, sectionTitle, titleOf } from "../proposalsmodel.ts";
import { hrefOf } from "../router.ts";
import type { Store } from "../store.ts";
import { createNoteCards } from "./notecards.ts";

const decidedShown = 5;

export function createRecordsNotes(store: Store, fallback: () => HTMLElement | null): { node: HTMLElement; close: () => void } {
  const title = h("h2", { class: "section-title", id: "records-notes-title" }, sectionTitle);
  const lead = h("p", { class: "hint" }, sectionLead);
  const cards = createNoteCards(store, fallback, "records-note");
  const decidedTitle = h("h3", {}, "Recently decided");
  const decided = h("ul", { class: "rows notices", "aria-label": "Recently decided notes" });
  const node = h("section", { class: "records-notes", "aria-labelledby": "records-notes-title", hidden: true }, title, lead, cards.list, decidedTitle, decided);
  let shown = "";

  function render() {
    const waiting = cards.render();
    const recent = decidedOf(store.proposals ?? []).slice(0, decidedShown);
    title.textContent = waiting === 0 ? sectionTitle : `${sectionTitle} (${waiting})`;
    cards.list.hidden = waiting === 0;
    lead.hidden = waiting === 0;
    const signature = JSON.stringify(recent);
    if (signature !== shown) {
      shown = signature;
      decided.replaceChildren(
        ...recent.map((proposal) =>
          h(
            "li",
            { class: "row" },
            proposal.record_id === "" ? h("span", { class: "row-title" }, bdi(titleOf(proposal))) : h("a", { class: "row-title", href: hrefOf.record(proposal.record_id) }, bdi(titleOf(proposal))),
            h("span", { class: "row-meta" }, `${visible(store.nameOf(proposal.persona_id))}. ${decidedLine(proposal)} ${dateTime(proposal.decided_at ?? proposal.proposed_at)}`),
          ),
        ),
      );
    }
    decidedTitle.hidden = decided.hidden = recent.length === 0;
    node.hidden = waiting === 0 && recent.length === 0;
  }

  render();
  const stop = store.subscribe(render);
  return { node, close: stop };
}
