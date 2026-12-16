import { fetchThread, messageOf, sendToThread, type Thread } from "../api.ts";
import { bust, bustStateOf } from "../bust.ts";
import { bdi, h, partNode } from "../dom.ts";
import { onceKey } from "../idempotency.ts";
import { placePopup } from "../floorpopover.ts";
import { showPack } from "../pack.ts";
import { CARD_DELAY_MS, CARD_LEAVE_MS, hoverAllowed, personCardOf, quickHintOf, quickSendLabel, quickUnavailable, type PersonCard } from "../personacard.ts";
import { runtimeBlocked } from "../runtimemodel.ts";
import { Latest } from "../snapshot.ts";
import type { Store } from "../store.ts";
import { sentText } from "../threadmodel.ts";
import { drafts } from "./threaddrafts.ts";
import { stateChip } from "./floorchip.ts";
import { floorViewOf } from "./floorview.ts";
import { toast } from "./ui.ts";

const MARKER = "[data-persona-id]";
const FOCUSABLE = "a[href], button:not(:disabled), input:not(:disabled), select, textarea, [tabindex]:not([tabindex='-1'])";

export type PersonCardEnv = { doc: Document; win: Window; onFloorMap: () => boolean; now: () => number };

const browserEnv = (): PersonCardEnv => ({ doc: document, win: window, onFloorMap: () => document.getElementById("page")?.dataset.floor === "map", now: () => Date.now() });

export function mountPersonCards(store: Store, env: PersonCardEnv = browserEnv()): () => void {
  const { doc, win } = env;
  const head = h("div", { class: "person-card-head" });
  const input = h("input", { type: "text", class: "person-card-input", autocomplete: "off", placeholder: "Quick message", maxlength: 4000 });
  const send = h("button", { type: "submit", class: "primary" }, "Send");
  const hint = h("p", { class: "hint person-card-hint", hidden: true });
  const problem = h("p", { class: "field-error", role: "alert", hidden: true });
  const form = h("form", { class: "person-card-send" }, input, send);
  const card = h("div", { class: "person-card", role: "group", hidden: true }, head, form, hint, problem);
  doc.body.append(card);

  const loads = new Latest();
  const key = onceKey();
  let opener: HTMLElement | null = null;
  let shownFor = "";
  let thread: Thread | null = null;
  let sending = false;
  let showTimer = 0;
  let hideTimer = 0;
  let shownHead = "";

  const markerOf = (target: EventTarget | null): HTMLElement | null => (target instanceof Element ? target.closest<HTMLElement>(MARKER) : null);
  const keeping = () => doc.activeElement === input || input.value !== "" || sending;

  function paint() {
    if (opener === null) return;
    if (!opener.isConnected) {
      const again = doc.querySelector<HTMLElement>(`[data-persona-id="${CSS.escape(opener.dataset.personaId ?? "")}"]:is(:hover, :focus-within)`);
      if (again === null) return void close(false);
      opener = again;
    }
    const model: PersonCard | null = personCardOf(floorViewOf(store, showPack, env.now()), opener.dataset.personaId ?? "", showPack);
    if (model === null) return void close(false);
    const signature = JSON.stringify(model);
    if (signature !== shownHead) {
      shownHead = signature;
      head.replaceChildren(
        bust(model.look, "xl", bustStateOf(model.state)),
        h(
          "div",
          { class: "person-card-text" },
          h("strong", {}, bdi(model.name)),
          h("span", { class: "row-meta" }, bdi(model.sub)),
          h("span", {}, stateChip(model.state, showPack), model.line.length === 0 ? null : " ", ...model.line.map(partNode)),
          model.doing.length === 0 ? null : h("span", { class: "person-card-doing" }, "Now: ", ...model.doing.map(partNode)),
        ),
      );
      card.setAttribute("aria-label", model.label);
      input.setAttribute("aria-label", quickSendLabel(model.name));
    }
    const allowed = store.can("thread.send");
    input.disabled = !allowed || sending;
    send.disabled = !allowed || sending;
    send.textContent = sending ? "Sending…" : "Send";
    const note = allowed ? quickHintOf(thread, runtimeBlocked(store.desk?.runtimes, store.roster.find((persona) => persona.id === model.personaId)?.runtime)) : quickUnavailable;
    hint.textContent = note;
    hint.hidden = note === "";
    place();
  }

  function place() {
    if (opener === null) return;
    const rect = opener.getBoundingClientRect();
    const size = { w: card.offsetWidth, h: card.offsetHeight };
    const placed = placePopup({ x: rect.left, y: rect.top, w: rect.width, h: rect.height }, size, { w: win.innerWidth, h: win.innerHeight }, 6);
    card.style.transform = `translate(${placed.x.toFixed(1)}px, ${placed.y.toFixed(1)}px)`;
  }

  function open(from: HTMLElement) {
    win.clearTimeout(hideTimer);
    if (opener === from && !card.hidden) return;
    const id = from.dataset.personaId ?? "";
    if (personCardOf(floorViewOf(store, showPack, env.now()), id, showPack) === null) return;
    if (shownFor !== id) {
      input.value = "";
      problem.hidden = true;
      thread = null;
      shownHead = "";
    }
    shownFor = id;
    opener = from;
    card.hidden = false;
    paint();
    const ticket = loads.begin();
    fetchThread(id).then(
      (fresh) => {
        if (!loads.isCurrent(ticket)) return;
        thread = fresh;
        paint();
      },
      () => undefined,
    );
  }

  function close(restoreFocus: boolean) {
    win.clearTimeout(showTimer);
    win.clearTimeout(hideTimer);
    if (card.hidden) return;
    const back = restoreFocus && card.contains(doc.activeElement) ? opener : null;
    card.hidden = true;
    opener = null;
    shownFor = "";
    loads.begin();
    if (back?.isConnected === true) back.focus({ preventScroll: true });
  }

  const showSoon = (from: HTMLElement) => {
    win.clearTimeout(hideTimer);
    win.clearTimeout(showTimer);
    if (opener === from && !card.hidden) return;
    showTimer = win.setTimeout(() => open(from), CARD_DELAY_MS);
  };

  const hideSoon = () => {
    win.clearTimeout(showTimer);
    if (card.hidden) return;
    win.clearTimeout(hideTimer);
    hideTimer = win.setTimeout(() => (keeping() ? undefined : close(false)), CARD_LEAVE_MS);
  };

  const over = (event: Event) => {
    const mark = markerOf(event.target);
    if (mark === null || !hoverAllowed((event as PointerEvent).pointerType, env.onFloorMap())) return;
    showSoon(mark);
  };
  const out = (event: Event) => {
    const leaving = markerOf(event.target);
    const to = (event as PointerEvent).relatedTarget as Node | null;
    if (leaving === null || (to !== null && (leaving.contains(to) || card.contains(to)))) return;
    hideSoon();
  };
  const focused = (event: Event) => {
    const mark = markerOf(event.target);
    if (mark === null || env.onFloorMap() || !(event.target as Element).matches(":focus-visible")) return;
    showSoon(mark);
  };
  const blurred = (event: Event) => {
    if (markerOf(event.target) === null) return;
    const to = (event as FocusEvent).relatedTarget as Node | null;
    if (to !== null && card.contains(to)) return;
    win.clearTimeout(showTimer);
    if (opener !== null && !keeping()) hideSoon();
  };

  const nextAfter = (from: HTMLElement, step: 1 | -1): HTMLElement | null => {
    const all = [...doc.querySelectorAll<HTMLElement>(FOCUSABLE)].filter((node) => !card.contains(node) && node.checkVisibility());
    const at = all.findIndex((node) => node === from || node.contains(from) || from.contains(node));
    return all[at + step] ?? null;
  };

  const keys = (event: KeyboardEvent) => {
    if (card.hidden || opener === null) return;
    if (event.key === "Escape") return void close(true);
    if (event.key !== "Tab") return;
    const inside = card.contains(event.target as Node);
    const stops = [...card.querySelectorAll<HTMLElement>(FOCUSABLE)];
    if (!inside && !event.shiftKey && opener.contains(event.target as Node) && stops.length > 0) {
      event.preventDefault();
      stops[0].focus();
    } else if (inside && !event.shiftKey && event.target === stops.at(-1)) {
      event.preventDefault();
      const next = nextAfter(opener, 1);
      close(false);
      next?.focus();
    } else if (inside && event.shiftKey && event.target === stops[0]) {
      event.preventDefault();
      close(true);
      opener?.focus();
    }
  };

  const away = (event: Event) => {
    if (!card.hidden && !card.contains(event.target as Node) && markerOf(event.target) === null) close(false);
  };
  const scrolled = (event: Event) => {
    if (!card.hidden && !card.contains(event.target as Node)) close(false);
  };

  form.addEventListener("submit", (event) => {
    event.preventDefault();
    const text = input.value.trim();
    const id = shownFor;
    if (text === "" || sending || id === "") return;
    sending = true;
    problem.hidden = true;
    send.textContent = "Sending…";
    paint();
    const intoTask = thread !== null && thread.live && !thread.chat;
    sendToThread(id, text, key.for(`${id}\n${text}`)).then(
      (sent) => {
        key.done();
        sending = false;
        input.value = "";
        toast(sentText(sent, store.nameOf(id), intoTask));
        close(true);
      },
      (error) => {
        sending = false;
        send.textContent = "Send";
        if (opener === null) {
          if (!drafts.has(id)) drafts.set(id, text);
          toast(`Your message to ${store.nameOf(id)} was not sent. ${messageOf(error)} It is kept in their conversation box.`, { tone: "problem" });
          return;
        }
        problem.textContent = messageOf(error);
        problem.hidden = false;
        paint();
      },
    );
  });
  card.addEventListener("pointerenter", () => win.clearTimeout(hideTimer));
  card.addEventListener("pointerleave", hideSoon);
  doc.addEventListener("pointerover", over);
  doc.addEventListener("pointerout", out);
  doc.addEventListener("focusin", focused);
  doc.addEventListener("focusout", blurred);
  doc.addEventListener("keydown", keys);
  doc.addEventListener("pointerdown", away);
  doc.addEventListener("scroll", scrolled, { capture: true, passive: true });
  const moved = () => close(false);
  win.addEventListener("hashchange", moved);
  const stop = store.subscribe(paint);

  return () => {
    close(false);
    stop();
    for (const [type, handler] of [["pointerover", over], ["pointerout", out], ["focusin", focused], ["focusout", blurred], ["keydown", keys], ["pointerdown", away]] as const) doc.removeEventListener(type, handler as EventListener);
    doc.removeEventListener("scroll", scrolled, { capture: true });
    win.removeEventListener("hashchange", moved);
    card.remove();
  };
}
