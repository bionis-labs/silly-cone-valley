import { unconfirmedCards } from "../confirmmodel.ts";
import { h } from "../dom.ts";
import type { Store } from "../store.ts";
import { fold } from "./fold.ts";
import { refreshExpiries, requestCard } from "./request.ts";

const EXPIRY_REFRESH_MS = 15_000;

export type RequestListOptions = { away: () => HTMLElement | null; snoozing?: boolean; folding?: boolean };

export type RequestListView = {
  element: HTMLElement;
  render: (personaId: string | null) => number;
  pause: () => void;
  stop: () => void;
};

type Shown = { node: HTMLElement; heading: HTMLElement };

export function createRequestList(store: Store, options: RequestListOptions): RequestListView {
  const element = h("div", { class: "request-list", hidden: true });
  const shown = new Map<string, Shown>();
  const leaving = new Set<string>();
  let owner: string | null = null;
  let tick: number | null = null;

  const waits = (id: string) => !leaving.has(id) && !shown.get(id)!.node.hidden;
  const count = () => [...shown.values()].filter(({ node }) => !node.hidden).length;

  function focusAfter(approvalId: string) {
    const active = document.activeElement;
    if (active !== null && active !== document.body && !shown.get(approvalId)?.node.contains(active)) return;
    const order = [...shown.keys()];
    const at = order.indexOf(approvalId);
    const next = [...order.slice(at + 1), ...order.slice(0, Math.max(at, 0))].find(waits);
    if (next === undefined) return options.away()?.focus();
    const { node, heading } = shown.get(next)!;
    (node.getAttribute("data-folded") === "true" ? (node.firstElementChild as HTMLElement) : heading).focus();
  }

  function decided(approvalId: string) {
    if (!shown.has(approvalId)) return;
    leaving.add(approvalId);
    focusAfter(approvalId);
  }

  function drop(approvalId: string) {
    shown.get(approvalId)?.node.remove();
    shown.delete(approvalId);
    leaving.delete(approvalId);
  }

  function pause() {
    if (tick === null) return;
    window.clearInterval(tick);
    tick = null;
  }

  function keepTime() {
    element.hidden = count() === 0;
    if (element.hidden) pause();
    else tick ??= window.setInterval(() => refreshExpiries(element), EXPIRY_REFRESH_MS);
    refreshExpiries(element);
  }

  function clear() {
    for (const id of [...shown.keys()]) drop(id);
    keepTime();
  }

  return {
    element,
    render(personaId) {
      if (personaId !== owner) {
        clear();
        owner = personaId;
      }
      const theirs = store.openCards.filter(({ run }) => run.persona_id === personaId);
      const cards = unconfirmedCards(theirs, store.openConfirmations);
      for (const { run, approval } of cards) {
        if (shown.has(approval.id)) continue;
        const card = requestCard(run, approval, (id) => store.nameOf(id), () => decided(approval.id), store, options.snoozing);
        const heading = card.querySelector<HTMLElement>("h3")!;
        heading.setAttribute("tabindex", "-1");
        const node = options.folding ? fold(approval.id, card, () => heading.textContent ?? "").node : card;
        shown.set(approval.id, { node, heading });
        element.append(node);
      }
      const open = new Set(theirs.map(({ approval }) => approval.id));
      const asked = new Set(cards.map(({ approval }) => approval.id));
      for (const [id, { node }] of shown) node.hidden = !asked.has(id);
      const closed = [...shown.keys()].filter((id) => !open.has(id));
      for (const id of closed) leaving.add(id);
      const held = [...shown.keys()].find((id) => !asked.has(id) && shown.get(id)!.node.contains(document.activeElement));
      if (held !== undefined) focusAfter(held);
      for (const id of closed) drop(id);
      keepTime();
      return count();
    },
    pause,
    stop: clear,
  };
}
