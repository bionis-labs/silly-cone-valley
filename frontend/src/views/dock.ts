import { looseEscape } from "../escape.ts";
import { pixelIcon } from "./ui.ts";
import { announce, h } from "../dom.ts";
import { personaBust } from "../bust.ts";
import { announcementOf, dockButtonLabel, dockHidden, dockLayout, dockPaneLabel, dockShortcutKey, isDockShortcut, latestHostSeq, newHostMessages, onHostThread, settledSeen, unreadCount, type DockLayout, type Seen } from "../dockmodel.ts";
import type { PrefStore } from "../prefs.ts";
import { hrefOf, type Route } from "../router.ts";
import type { Store } from "../store.ts";
import { createAskList, type AskListView } from "./asklist.ts";
import { createConfirmList, type ConfirmListView } from "./confirmlist.ts";
import { fold } from "./fold.ts";
import { createProgressLine } from "./progress.ts";
import { refreshExpiries, requestCard } from "./request.ts";
import { createSidePane } from "./sidepane.ts";
import { createThreadPane, liveChip, type ThreadPane } from "./threadpane.ts";

export type DockEnv = {
  app: HTMLElement;
  pane: HTMLElement;
  toggle: HTMLElement;
  prefs: PrefStore;
  route: () => Route;
  wide: { matches: boolean; addEventListener: (type: "change", listener: (event: { matches: boolean }) => void) => void };
  modalOpen: () => boolean;
  visibility: { visible: () => boolean; addEventListener: (type: "visibilitychange", listener: () => void) => void };
  keys: { addEventListener: (type: "keydown", listener: (event: KeyboardEvent) => void) => void };
};

const DOCK_DOTS = 16;

export function createDock(store: Store, env: DockEnv) {
  const { app, pane: aside, toggle, prefs } = env;
  const title = h("h2", { id: "dock-title" });
  const state = h("div", { class: "chips" });
  const thread = h("a", { class: "link-button quiet dock-open", id: "dock-thread", href: "#/floor", "aria-label": "Open the full thread", title: "Open the full thread" }, pixelIcon("openOut"));
  const close = h("button", { type: "button", class: "dock-close", id: "dock-close", "aria-label": "Close the chat" }, pixelIcon("close"));
  const waiting = h("section", { class: "dock-cards", "aria-label": "Waiting for you", hidden: true });
  const asksPlace = h("section", { class: "dock-asks-list", "aria-label": "Questions, plans and confirmations", hidden: true });
  const decisions = h("div", { class: "dock-asks", id: "dock-asks" }, asksPlace, waiting);
  const progress = createProgressLine("dock-progress");
  const chatBox = h("div", { class: "dock-chat" }, progress.element);
  const fileBox = h("div", { class: "dock-file" });
  const side = createSidePane("Chat and what is waiting for you");
  side.define({ id: "chat", label: "Chat", node: chatBox });
  side.define({ id: "asks", label: "Waiting for you", node: decisions });
  side.define({ id: "file", label: "File", node: fileBox, onClose: () => pane?.viewer.close() });
  const shownCards = new Map<string, HTMLElement>();
  let refocus = false;
  const face = h("span", { class: "dock-face" });
  const headFace = h("span", { class: "dock-head-face" });
  const label = h("span", { class: "dock-label" });
  const dot = h("span", { class: "dock-dot", "aria-hidden": "true", hidden: true });
  toggle.replaceChildren(face, label, dot);
  toggle.setAttribute("aria-controls", aside.id);
  aside.append(h("header", { class: "dock-head" }, headFace, title, thread, close, state), side.element);

  let open = false;
  let hostId = "";
  let guest = "";
  let pane: ThreadPane | null = null;
  let asks: AskListView | null = null;
  let confirms: ConfirmListView | null = null;
  let layout: DockLayout = dockLayout(env.wide.matches);
  let announced: number | null = null;
  let catchUp = false;
  let closing = false;
  let closeTimer: ReturnType<typeof setTimeout> | undefined;

  const animates = () => typeof getComputedStyle === "function" && getComputedStyle(aside).animationName.split(",").some((name) => name.trim() !== "" && name.trim() !== "none");
  function stopClosing() {
    closing = false;
    clearTimeout(closeTimer);
  }
  function endClosing() {
    if (!closing) return;
    stopClosing();
    aside.hidden = true;
    app.dataset.dock = "closed";
  }
  function beginClosing() {
    closing = true;
    closeTimer = setTimeout(endClosing, 700);
  }

  const seen = (): Seen => ({ persona: prefs.get().dockPersona, seq: prefs.get().dockSeq });

  function remember(next: Seen) {
    const now = seen();
    if (now.persona !== next.persona || now.seq !== next.seq) prefs.set({ dockPersona: next.persona, dockSeq: next.seq });
  }

  const shownId = () => (guest !== "" && store.roster.some((persona) => persona.id === guest) ? guest : store.hostId());
  const hiddenHere = () => dockHidden(env.route(), shownId());

  function paintCards() {
    const cards = store.openCards.filter(({ run }) => run.persona_id === hostId);
    const open = new Set(cards.map(({ approval }) => approval.id));
    let lost = false;
    for (const [id, node] of shownCards) {
      if (open.has(id)) continue;
      lost = lost || node.contains(document.activeElement);
      node.remove();
      shownCards.delete(id);
    }
    for (const { run, approval } of cards) {
      if (shownCards.has(approval.id)) continue;
      const card = requestCard(run, approval, (id) => store.nameOf(id), () => {
        refocus = true;
      }, store);
      const node = fold(approval.id, card, () => card.querySelector("h3")?.textContent ?? "").node;
      shownCards.set(approval.id, node);
      waiting.append(node);
    }
    waiting.hidden = cards.length === 0;
    refreshExpiries(waiting);
    if (refocus && (lost || focusIsFree())) pane?.composer.text.focus({ preventScroll: true });
    refocus = false;
  }

  function dropCards() {
    for (const node of shownCards.values()) node.remove();
    shownCards.clear();
    waiting.hidden = true;
  }

  let askCount = 0;

  function paintAsks() {
    if (asks === null) return;
    askCount = asks.render(store.asksOf(hostId)) + (confirms?.render(store.confirmationsOf(hostId)) ?? 0);
    asksPlace.hidden = asks.element.hidden && (confirms?.element.hidden ?? true);
  }

  function paintDecisions(cards: number) {
    const count = askCount + cards + (pane?.thread?.suggestions.length ?? 0);
    side.label("asks", count === 0 ? "Waiting for you" : `Waiting for you (${count})`, count > 0 && side.shown() !== "asks");
    side.present("asks", count > 0);
  }

  function dropPane() {
    if (pane === null) return;
    asks?.stop();
    asks?.element.remove();
    asks = null;
    confirms?.stop();
    confirms?.element.remove();
    confirms = null;
    asksPlace.hidden = true;
    askCount = 0;
    pane.close();
    pane.node.remove();
    pane.viewer.element.remove();
    pane.suggestions.remove();
    pane.problem.remove();
    pane = null;
    side.present("chat", false);
    side.present("file", false);
    side.present("asks", false);
    announced = null;
    dropCards();
  }

  function ensurePane() {
    const id = shownId();
    if (pane !== null && hostId === id) return;
    dropPane();
    hostId = id;
    aside.setAttribute("data-drop-persona", id);
    const list = createAskList(store, { level: 3, group: false, away: () => pane?.composer.text ?? null });
    asks = list;
    confirms = createConfirmList(store, { level: 3, away: () => pane?.composer.text ?? null });
    asksPlace.append(list.element, confirms.element);
    pane = createThreadPane(store, id, {
      openAsk: (askId) => {
        pane?.viewer.close();
        paintDecisions(shownCards.size);
        side.show("asks");
        void list.open(askId);
      },
      viewerShown: (shown, shared) => {
        if (shown) side.label("file", shared);
        side.present("file", shown);
        if (shown) side.show("file");
      },
      suggestionsOutside: true,
      presence: false,
      dots: DOCK_DOTS,
      composerId: "dock-composer",
      render: () => paint(),
      announceHolds: false,
      lean: () => !open,
      labels: id === store.hostId() ? { composer: "Message the host", conversation: "Conversation with the host" } : { composer: `Message ${store.nameOf(id)}`, conversation: `Conversation with ${store.nameOf(id)}` },
    });
    chatBox.append(pane.problem, pane.node);
    fileBox.append(pane.viewer.element);
    decisions.append(pane.suggestions);
    side.present("chat", true);
  }

  function focusIsFree(): boolean {
    const active = document.activeElement;
    return active === null || active === document.body || aside.contains(active);
  }

  function setOpen(next: boolean) {
    if (next === open) return;
    const returnFocus = !next && focusIsFree();
    open = next;
    if (!next) guest = "";
    pane?.scroll.follow();
    update();
    if (open) {
      pane?.composer.text.focus({ preventScroll: true });
      void pane?.load();
    } else if (returnFocus) toggle.focus({ preventScroll: true });
  }

  let faceKey = "";
  function paintFace(waiting: boolean) {
    const persona = store.bustOf(hostId);
    const front = store.bustOf(store.hostId());
    const key = `${hostId}|${store.hostId()}|${JSON.stringify(persona.look ?? null)}|${JSON.stringify(front.look ?? null)}|${waiting}`;
    if (key === faceKey || hostId === "") return;
    faceKey = key;
    face.replaceChildren(personaBust(front, "sm", waiting ? "waiting" : "idle"));
    headFace.replaceChildren(personaBust(persona, "md", waiting ? "waiting" : "idle"));
  }

  function paint() {
    const host = store.nameOf(hostId);
    const hosting = hostId === store.hostId();
    const t = pane?.thread ?? null;
    let unread = 0;
    if (hosting && t !== null && pane !== null && !hiddenHere()) {
      const latest = latestHostSeq(t);
      if (announced === null) announced = latest;
      else if (latest > announced) {
        if (env.visibility.visible()) announce(announcementOf(host, newHostMessages(t, announced), open));
        announced = latest;
      }
      const next = settledSeen(t, seen(), (open && env.visibility.visible()) || catchUp, store.desk?.as_of_seq ?? null);
      catchUp = false;
      remember(next);
      unread = unreadCount(t, next);
    }
    label.textContent = store.nameOf(store.hostId());
    paintFace(unread > 0);
    dot.hidden = unread === 0;
    toggle.setAttribute("aria-label", dockButtonLabel(store.nameOf(store.hostId()), unread > 0));
    title.textContent = host;
    aside.setAttribute("aria-label", dockPaneLabel(host));
    close.setAttribute("aria-label", hosting ? "Close the chat" : `Close the chat with ${host}`);
    thread.setAttribute("href", hrefOf.persona(hostId));
    if (open && t !== null && pane !== null) {
      state.replaceChildren(liveChip(t));
      progress.render(store.progressOf(hostId));
      paintAsks();
      paintCards();
      paintDecisions(shownCards.size);
      pane.paint();
    }
  }

  function update() {
    const gone = hiddenHere();
    if (gone) {
      if (guest !== "") {
        guest = "";
        open = false;
      }
      dropPane();
      catchUp = catchUp || onHostThread(env.route(), store.hostId());
    } else ensurePane();
    const showing = !gone && open;
    if (showing || gone) stopClosing();
    else if (!closing && app.dataset.dock === "open") beginClosing();
    toggle.hidden = gone;
    if (store.hostId() === "") toggle.removeAttribute("data-drop-persona");
    else toggle.setAttribute("data-drop-persona", store.hostId());
    aside.hidden = !showing && !closing;
    toggle.setAttribute("aria-expanded", String(showing));
    app.dataset.dock = showing ? "open" : closing ? "closing" : "closed";
    app.dataset.dockLayout = layout;
    if (closing && !animates()) endClosing();
    const keys = prefs.get().shortcuts;
    if (keys) toggle.setAttribute("aria-keyshortcuts", dockShortcutKey);
    else toggle.removeAttribute("aria-keyshortcuts");
    if (!gone) paint();
  }

  aside.addEventListener("animationend", (event) => {
    if (event.target === aside) endClosing();
  });
  toggle.addEventListener("click", () => setOpen(!open));
  close.addEventListener("click", () => setOpen(false));
  aside.addEventListener("keydown", (event) => {
    const key = event as KeyboardEvent;
    if (key.key !== "Escape" || key.isComposing || !open) return;
    event.preventDefault();
    setOpen(false);
  });
  env.keys.addEventListener("keydown", (event) => {
    if (open && !hiddenHere() && looseEscape(event, env.modalOpen())) {
      event.preventDefault();
      setOpen(false);
      return;
    }
    if (hiddenHere() || !isDockShortcut(event, prefs.get().shortcuts, env.modalOpen())) return;
    event.preventDefault();
    setOpen(!open);
  });
  env.wide.addEventListener("change", (event) => {
    layout = dockLayout(event.matches);
    update();
  });
  env.visibility.addEventListener("visibilitychange", () => update());
  prefs.subscribe(() => update());
  store.subscribe(() => update());
  update();

  return {
    update,
    open: () => {
      guest = "";
      update();
      setOpen(true);
    },
    openFor: (personaId: string) => {
      guest = personaId === store.hostId() ? "" : personaId;
      update();
      if (open) {
        pane?.composer.text.focus({ preventScroll: true });
        void pane?.load();
      } else setOpen(true);
    },
    get layout() {
      return layout;
    },
  };
}
