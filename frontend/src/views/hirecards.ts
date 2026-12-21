import { personaBust } from "../bust.ts";
import { bdi, h } from "../dom.ts";
import { candidatesLabel, hireCardsOf, type HireCard, type HireEntry } from "../hiremodel.ts";
import { needKeyOf } from "../notifymodel.ts";
import { hrefOf } from "../router.ts";
import type { Store } from "../store.ts";
import { hireOne, redraw } from "./hirecommon.ts";
import { hireLabel } from "../needlabel.ts";
import { snoozeRow } from "./snooze.ts";

export type HireCards = { list: HTMLElement; render: () => number };

export function createHireCards(store: Store, fallback: () => HTMLElement | null, snoozing = false): HireCards {
  const list = h("ul", { class: "rows hire-needs", "aria-label": "People to hire" });
  const busy = new Set<string>();
  const errors = new Map<string, string>();
  let shown = "";

  async function hire(role: string, entry: HireEntry) {
    if (busy.has(entry.id)) return;
    busy.add(entry.id);
    errors.delete(role);
    render();
    const failure = await hireOne(store, entry);
    if (failure !== "") errors.set(role, `${entry.name} was not hired. ${failure}`);
    busy.delete(entry.id);
    render();
  }

  function candidate(role: string, entry: HireEntry, primary: boolean): HTMLElement {
    const working = busy.has(entry.id);
    const button = h("button", { type: "button", class: primary ? "primary" : "", id: `hire-need-${role}-${entry.id}`, "aria-disabled": working ? "true" : undefined }, working ? "Hiring…" : entry.label);
    button.disabled = !store.can("persona.hire");
    button.addEventListener("click", () => void hire(role, entry));
    return h(
      "li",
      { class: "hire-candidate", "data-persona-id": entry.id },
      personaBust({ id: entry.id, look: entry.look }, "sm", "idle"),
      h("span", { class: "hire-candidate-name" }, bdi(entry.name), entry.sentHome ? h("span", { class: "row-meta" }, " Sent home") : null),
      button,
    );
  }

  function waitingLine(card: HireCard): HTMLElement | null {
    if (card.waiting.length === 0) return null;
    const links = card.waiting.flatMap((task, index) => [index === 0 ? "" : ", ", h("a", { href: hrefOf.task(task.id) }, bdi(task.title))]);
    return h("p", { class: "row-meta" }, "Waiting: ", ...links, card.moreWaiting > 0 ? ` and ${card.moreWaiting} more` : "", ".");
  }

  function row(card: HireCard): HTMLElement {
    const failure = errors.get(card.role) ?? "";
    return h(
      "li",
      { class: "row hire-need", "data-role": card.role },
      h("h3", { class: "row-title" }, card.title),
      h("p", { class: "row-meta" }, card.reason),
      waitingLine(card),
      card.candidates.length === 0 ? null : h("ul", { class: "hire-candidates", "aria-label": candidatesLabel(card.role) }, ...card.candidates.map((entry, index) => candidate(card.role, entry, index === 0))),
      card.line === "" ? null : h("p", { class: "hint" }, card.line, card.full ? null : " ", card.full ? null : h("a", { href: hrefOf.team }, "Open the team")),
      failure === "" ? null : h("p", { class: "field-error" }, failure),
      snoozing ? snoozeRow(needKeyOf.hire(card.role), { now: () => store.now(), snoozed: () => fallback()?.focus(), place: "hire", about: () => hireLabel(card.role) }) : null,
    );
  }

  function render(): number {
    const cards = hireCardsOf(store.hiresWaiting, store.hirable, store.roster.length);
    for (const role of [...errors.keys()]) if (!cards.some((card) => card.role === role)) errors.delete(role);
    const signature = JSON.stringify([cards, store.can("persona.hire"), [...busy], [...errors]]);
    if (signature !== shown) {
      shown = signature;
      redraw(list, () => [...list.querySelectorAll<HTMLElement>("button")].filter((button) => button.id.startsWith("hire-need-")), () => list.replaceChildren(...cards.map(row)), fallback);
    }
    return cards.length;
  }

  return { list, render };
}
