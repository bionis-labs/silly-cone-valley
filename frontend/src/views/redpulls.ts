import { openWebLink } from "../api.ts";
import { bdi, chip, h } from "../dom.ts";
import { routeHref } from "../mobilemodel.ts";
import { redCardsOf, redFixedText, type RedCard } from "../redpullsmodel.ts";
import { hrefOf } from "../router.ts";
import type { Store } from "../store.ts";
import { redraw } from "./hirecommon.ts";
import { toast } from "./ui.ts";

export type RedPulls = { list: HTMLElement; render: () => number };

export function createRedPulls(store: Store, options: { phone: boolean; away: () => HTMLElement }): RedPulls {
  const list = h("ul", { class: options.phone ? "work-list red-pulls" : "rows red-pulls", "aria-label": "Red pull requests", "data-arrivals": "pulls" });
  let shown = "";

  async function fix({ address, ref }: RedCard) {
    const goal = await store.fixRed(address);
    if (goal === null) return;
    toast(redFixedText(ref), { action: { label: "Open goal", run: () => void (window.location.hash = options.phone ? routeHref("goal", goal.id) : hrefOf.goal(goal.id)) } });
  }

  function browser({ address, ref }: RedCard): HTMLElement {
    const id = `red-open-${ref}`;
    const label = `Open in browser, ${ref}`;
    if (options.phone) return h("a", { class: "link-button quiet", id, href: address, target: "_blank", rel: "noreferrer noopener", "aria-label": label }, "Open in browser");
    const button = h("button", { type: "button", id, "aria-label": label }, "Open in browser");
    button.addEventListener("click", () => void openWebLink(address).catch(() => window.open(address, "_blank", "noopener")));
    return button;
  }

  function item(card: RedCard): HTMLElement {
    const working = store.redBusy.has(card.address);
    const word = working ? "Fixing…" : "Fix it";
    const press = h("button", { type: "button", class: "primary", id: `red-fix-${card.ref}`, "aria-label": `${word}, ${card.ref}`, "aria-disabled": working ? "true" : undefined }, word);
    press.disabled = !store.can("pull.fix");
    press.addEventListener("click", () => void fix(card));
    const title = h("span", { class: options.phone ? "work-title" : "row-title" }, bdi(card.title));
    const ref = h("span", { class: options.phone ? "work-line" : "row-meta" }, bdi(card.ref));
    const failure = store.redErrors.get(card.address);
    const problem = failure === undefined ? null : h("p", { class: "field-error", role: "alert" }, failure);
    const actions = h("div", { class: "actions" }, press, browser(card));
    return options.phone
      ? h("li", {}, h("div", { class: "work-row" }, title, chip(card.chip, card.tone), ref), actions, problem)
      : h("li", { class: "row red-row" }, title, chip(card.chip, card.tone), ref, actions, problem);
  }

  function render(): number {
    const cards = redCardsOf(store.redPulls);
    const signature = JSON.stringify([cards, store.can("pull.fix"), [...store.redBusy], [...store.redErrors]]);
    if (signature !== shown) {
      shown = signature;
      redraw(list, () => [...list.querySelectorAll<HTMLElement>("button")].filter((button) => button.id.startsWith("red-")), () => list.replaceChildren(...cards.map(item)), options.away);
    }
    return cards.length;
  }

  return { list, render };
}
