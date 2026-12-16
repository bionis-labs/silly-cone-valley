import { personaBust } from "../bust.ts";
import { bdi, chip, h } from "../dom.ts";
import { hireListOf, sentHomeLine, sentHomeWords, type HireEntry } from "../hiremodel.ts";
import type { Store } from "../store.ts";
import { moveOf, newcomer } from "../deskmove.ts";
import type { PackDesk } from "../pack.ts";
import type { DeskActions } from "./deskactions.ts";
import { hireOne, redraw } from "./hirecommon.ts";
import { workingOf } from "./working.ts";

export type HireList = { root: HTMLElement; render: () => void; stop: () => void };

export type HireSpot = { desk: PackDesk; place: string; actions: DeskActions };

async function hireAt(at: HireSpot, entry: HireEntry): Promise<string> {
  const move = moveOf(newcomer(entry.id, entry.name, entry.role), { desk: at.desk, place: at.place, verdict: "free", holder: null, text: "" });
  if (move === null) return "";
  const outcome = await at.actions.run(move);
  return outcome.done ? "" : outcome.sentence;
}

export function createHireList(store: Store, scope: string, fallback: () => HTMLElement | null, spot?: () => HireSpot | null): HireList {
  const summary = h("p", { class: "hint hire-summary" });
  const cards = h("ul", { class: "hire-cards", "aria-label": "People you can hire" });
  const root = h("div", { class: "hire-list" }, summary, cards);
  const working = workingOf(store);
  const errors = new Map<string, string>();
  let shown = "";

  async function hire(entry: HireEntry) {
    if (working.has(entry.id)) return;
    errors.delete(entry.id);
    const at = spot?.() ?? null;
    const failure = at === null ? await hireOne(store, entry) : await hireAt(at, entry);
    if (failure !== "") errors.set(entry.id, failure);
    render();
  }

  function card(entry: HireEntry, allowed: boolean, primary: boolean): HTMLElement {
    const errorId = `hire-error-${scope}-${entry.id}`;
    const failure = errors.get(entry.id) ?? "";
    const hiring = working.has(entry.id);
    const button = h("button", { type: "button", class: primary ? "primary" : "", id: `hire-${scope}-${entry.id}`, "aria-describedby": failure === "" ? undefined : errorId, "aria-disabled": hiring ? "true" : undefined }, hiring ? "Hiring…" : entry.label);
    button.disabled = !allowed;
    button.addEventListener("click", () => void hire(entry));
    const portrait = personaBust({ id: entry.id, look: entry.look }, "md", "idle");
    const node = h(
      "li",
      { class: "card hire-card", "data-persona-id": entry.id, "data-sent-home": String(entry.sentHome), "aria-busy": hiring ? "true" : undefined },
      portrait,
      h("h3", { class: "name" }, bdi(entry.name)),
      h("p", { class: "role" }, entry.roleTitle, entry.sentHome ? " " : null, entry.sentHome ? chip(sentHomeWords, "idle") : null),
      h("p", { class: "hire-line" }, entry.line),
      entry.sentHome ? h("p", { class: "row-meta" }, sentHomeLine) : null,
      h("div", { class: "actions" }, button),
      failure === "" ? null : h("p", { class: "field-error", id: errorId }, failure),
    );
    return node;
  }

  function render() {
    const view = hireListOf(store.hirable, store.roster.length);
    for (const id of [...errors.keys()]) if (!view.entries.some((entry) => entry.id === id)) errors.delete(id);
    const allowed = store.can("persona.hire");
    const signature = JSON.stringify([view, allowed, working.ids(), [...errors]]);
    if (signature === shown) return;
    shown = signature;
    summary.textContent = view.line;
    redraw(cards, () => [...cards.querySelectorAll<HTMLElement>("button")], () => cards.replaceChildren(...view.entries.map((entry, index) => card(entry, allowed, index === 0))), fallback);
  }

  const stop = working.subscribe(render);

  return { root, render, stop };
}
