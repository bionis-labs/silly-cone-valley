import { bdi, h } from "../dom.ts";
import { unconfirmedCards } from "../confirmmodel.ts";
import type { Store } from "../store.ts";
import { createAskList } from "./asklist.ts";
import { createConfirmList } from "./confirmlist.ts";
import { createHireCards } from "./hirecards.ts";
import { refreshExpiries, requestCard } from "./request.ts";
import { emptyState, sectionHead, skeleton, titleWithCount } from "./ui.ts";

export type MobileNeeds = { node: HTMLElement; render: () => void; stop: () => void };

const EXPIRY_REFRESH_MS = 15000;

const elsewhereText = (count: number): string => `${count} more ${count === 1 ? "needs" : "need"} you on a goal, task, war room or runtime. Open the desktop app for ${count === 1 ? "it" : "them"}.`;

export function createMobileNeeds(store: Store): MobileNeeds {
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, "Needs you");
  const loading = skeleton(3, "Loading what needs you");
  const empty = emptyState({ icon: "inbox", title: "Nothing needs you.", body: "Requests, questions, plans and people to hire show up here while they wait for you." });
  const confirmHead = sectionHead("Confirm before it runs");
  const confirms = createConfirmList(store, { level: 3, away: () => heading });
  const requestsHead = sectionHead("Requests from Claude Code");
  const requests = h("div", { class: "mobile-requests" });
  const asksHead = sectionHead("Questions and plans");
  const asks = createAskList(store, { level: 3, group: false, away: () => heading });
  const hiresHead = sectionHead("People to hire");
  const hires = createHireCards(store, () => heading);
  const elsewhere = h("p", { class: "mobile-elsewhere", hidden: true });
  const shownCards = new Map<string, HTMLElement>();
  const node = h("section", { class: "mobile-screen mobile-needs", "aria-labelledby": "mobile-title" }, heading, loading, empty, confirmHead.head, confirms.element, requestsHead.head, requests, asksHead.head, asks.element, hiresHead.head, hires.list, elsewhere);

  const show = (section: { head: HTMLElement; heading: HTMLElement }, title: string, count: number) => {
    section.head.hidden = section.heading.hidden = count === 0;
    titleWithCount(section.heading, title, count);
  };

  const paintCards = () => {
    const cards = store.openCards;
    const open = new Set(cards.map(({ approval }) => approval.id));
    for (const [id, card] of shownCards)
      if (!open.has(id)) {
        card.remove();
        shownCards.delete(id);
      }
    for (const { run, approval } of cards) {
      if (shownCards.has(approval.id)) continue;
      const card = requestCard(run, approval, (id) => store.nameOf(id), () => heading.focus({ preventScroll: true }), store);
      shownCards.set(approval.id, card);
      requests.append(card);
    }
    requests.hidden = cards.length === 0;
    refreshExpiries(requests);
    return cards.length;
  };

  const plainLinks = () => {
    for (const link of node.querySelectorAll<HTMLAnchorElement>("a")) if (link.getAttribute("href")?.startsWith("#/") === true) link.replaceWith(bdi(link.textContent ?? ""));
  };

  const render = () => {
    const confirming = confirms.render(store.openConfirmations);
    show(confirmHead, "Confirm before it runs", confirming);
    const cards = paintCards();
    show(requestsHead, "Requests from Claude Code", cards);
    const questions = asks.render(store.asksWaiting);
    show(asksHead, "Questions and plans", questions);
    const hiring = hires.render();
    hires.list.hidden = hiring === 0;
    show(hiresHead, "People to hire", hiring);
    loading.hidden = store.desk !== null;
    const listed = unconfirmedCards(store.openCards, store.openConfirmations).length + store.openConfirmations.length + store.asksWaiting.length + store.hiresWaiting.length;
    const others = Math.max(0, store.attentionCount - listed);
    elsewhere.hidden = others === 0;
    elsewhere.textContent = elsewhereText(others);
    empty.hidden = store.desk === null || confirming + cards + questions + hiring + others > 0;
    plainLinks();
  };

  const watcher = typeof MutationObserver === "undefined" ? null : new MutationObserver(plainLinks);
  watcher?.observe(node, { childList: true, subtree: true });

  const tick = window.setInterval(() => refreshExpiries(node), EXPIRY_REFRESH_MS);

  return {
    node,
    render,
    stop() {
      watcher?.disconnect();
      window.clearInterval(tick);
      asks.stop();
      confirms.stop();
    },
  };
}
