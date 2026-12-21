import type { Confirmation } from "../confirmmodel.ts";
import { orderConfirmations, standalone } from "../confirmmodel.ts";
import { h, keepFocus } from "../dom.ts";
import { needKeyOf } from "../notifymodel.ts";
import type { Store } from "../store.ts";
import { createConfirmCard, type ConfirmCard, type HeadingLevel } from "./confirmdialog.ts";
import { fold, type Fold } from "./fold.ts";
import { confirmationLabel } from "../needlabel.ts";
import { snoozeRow } from "./snooze.ts";

export type ConfirmListOptions = {
  level: HeadingLevel;
  away?: () => HTMLElement | null;
  snoozing?: boolean;
};

export type ConfirmListView = {
  element: HTMLElement;
  render: (confirmations: readonly Confirmation[]) => number;
  stop: () => void;
};

export function createConfirmList(store: Store, options: ConfirmListOptions): ConfirmListView {
  const element = h("div", { class: "ask-list confirm-list" });
  const cards = new Map<string, ConfirmCard>();
  const folds = new Map<string, Fold>();
  let shown = "";

  function cardOf(confirmation: Confirmation): ConfirmCard {
    const known = cards.get(confirmation.id);
    if (known !== undefined) {
      known.update(confirmation);
      return known;
    }
    const made = createConfirmCard(store, confirmation, {
      level: options.level,
      decided: () => (options.away?.() ?? null)?.focus({ preventScroll: false }),
    });
    cards.set(confirmation.id, made);
    const footer = options.snoozing && standalone([confirmation]).length === 1 ? snoozeRow(needKeyOf.confirmation(confirmation.id), { now: () => store.now(), snoozed: () => (options.away?.() ?? null)?.focus({ preventScroll: false }), place: "confirmation", about: () => confirmationLabel(confirmation) }) : null;
    folds.set(confirmation.id, fold(confirmation.id, made.element, () => made.heading.textContent ?? "", "div", footer));
    return made;
  }

  return {
    element,
    render(confirmations) {
      const ordered = orderConfirmations(confirmations);
      for (const id of cards.keys())
        if (!ordered.some((confirmation) => confirmation.id === id)) {
          cards.get(id)?.stop();
          cards.delete(id);
          folds.delete(id);
        }
      const signature = ordered.map((confirmation) => confirmation.id).join(",");
      const nodes = ordered.map((confirmation) => {
        cardOf(confirmation);
        const folded = folds.get(confirmation.id)!;
        folded.sync();
        return folded.node;
      });
      if (signature !== shown) {
        shown = signature;
        keepFocus(element, () => element.replaceChildren(...nodes));
      }
      element.hidden = ordered.length === 0;
      return ordered.length;
    },
    stop() {
      for (const card of cards.values()) card.stop();
      cards.clear();
      folds.clear();
    },
  };
}
