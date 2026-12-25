import { ApiError, decideConfirmation, messageOf, type Guarded } from "../api.ts";
import { ALLOW_HINT, allowed, decidedWords, denied, END_MARK, headerTime, rtlRuns, settledLine, sizeLabel, splitText, type Confirmation, type Decision } from "../confirmmodel.ts";
import { announce, bdi, h, keepFocus, type Child } from "../dom.ts";
import { visible } from "../format.ts";
import { onceKey, type AttemptKey } from "../idempotency.ts";
import type { Store } from "../store.ts";
import { onSingleClick } from "./ui.ts";

export type HeadingLevel = 1 | 2 | 3 | 4;

export type Settled = { kind: "allowed"; result: unknown } | { kind: "denied" } | { kind: "failed"; reason: string } | { kind: "left" };

export type ConfirmCardOptions = {
  level: HeadingLevel;
  decided?: (settled: Settled) => void;
  close?: () => void;
};

export type ConfirmCard = {
  element: HTMLElement;
  heading: HTMLElement;
  confirmation: () => Confirmation;
  failure: () => string;
  update: (confirmation: Confirmation) => void;
  stop: () => void;
};

export const HEADING = "Confirm before it runs";

export type Opener = HTMLElement | null | (() => HTMLElement | null);

const openerOf = (opener: Opener): HTMLElement | null => (typeof opener === "function" ? opener() : opener);

const focusable = (target: HTMLElement | null): target is HTMLElement => target !== null && target.isConnected && !(target as HTMLButtonElement).disabled;

export function nextOpenHeading(): HTMLElement | null {
  const card = [...document.querySelectorAll<HTMLElement>("[data-confirmation]")].find((node) => node.isConnected && node.dataset.state === "open");
  return card === undefined ? null : document.getElementById(card.getAttribute("aria-labelledby") ?? "");
}

function focusLost(): boolean {
  const active = document.activeElement;
  return active === null || active === document.body || !active.isConnected;
}

function landFocus(target: HTMLElement | null) {
  if (focusable(target)) target.focus();
  if (focusLost()) (nextOpenHeading() ?? document.querySelector("main")?.querySelector<HTMLElement>("h1"))?.focus();
}

let made = 0;

const headingTag = (level: HeadingLevel) => (["h1", "h2", "h3", "h4"] as const)[level - 1];

function requestNode(request: string): HTMLElement {
  const pieces = rtlRuns(visible(request)).map((piece) => (piece.rtl ? bdi(piece.text) : piece.text));
  return h("div", { class: "confirm-text" }, ...pieces);
}

export function createConfirmCard(store: Store, initial: Confirmation, options: ConfirmCardOptions): ConfirmCard {
  let confirmation = initial;
  const key = `confirm-${++made}`;
  const attempt: AttemptKey = onceKey();
  const heading = h(headingTag(options.level), { id: `${key}-h`, class: "ask-heading", tabindex: "-1" }, HEADING);
  const element = h("section", { class: "ask", "aria-labelledby": heading.id, "data-kind": "confirmation", "data-confirmation": initial.id });
  let observer: IntersectionObserver | null = null;
  let buttons: HTMLButtonElement[] = [];
  let allow: HTMLButtonElement | null = null;
  let hint: HTMLElement | null = null;
  let problem: HTMLElement | null = null;
  let busy = false;
  let reachedEnd = false;
  let shown = "";
  let failure = "";

  function say(text: string) {
    if (problem === null) return;
    problem.textContent = text;
    problem.hidden = text === "";
  }

  function readyToAllow() {
    reachedEnd = true;
    observer?.disconnect();
    observer = null;
    if (allow === null) return;
    if (!busy) allow.disabled = false;
    allow.removeAttribute("aria-describedby");
    if (hint !== null) hint.hidden = true;
  }

  function watchEnd(box: HTMLElement, end: HTMLElement) {
    const Observer = (globalThis as { IntersectionObserver?: typeof IntersectionObserver }).IntersectionObserver;
    if (Observer === undefined) return readyToAllow();
    observer = new Observer(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting && entry.intersectionRatio >= 0.99)) readyToAllow();
      },
      { root: box, threshold: [0.99, 1] },
    );
    observer.observe(end);
  }

  async function decide(decision: Decision) {
    if (busy || confirmation.state !== "open") return;
    if (decision === "allow" && !reachedEnd) return;
    busy = true;
    for (const button of buttons) button.disabled = true;
    say("");
    failure = "";
    try {
      const result = await decideConfirmation(confirmation.id, decision, attempt.for(`${confirmation.id}:${decision}`));
      attempt.done();
      const next = decision === "allow" ? allowed(confirmation) : denied(confirmation);
      announce(decidedWords(decision));
      busy = false;
      confirmation = next;
      render();
      store.confirmationSettled(next);
      options.decided?.(decision === "allow" ? { kind: "allowed", result } : { kind: "denied" });
    } catch (error) {
      busy = false;
      failure = visible(messageOf(error));
      say(failure);
      for (const button of buttons) button.disabled = false;
      if (allow !== null && !reachedEnd) allow.disabled = true;
      if (error instanceof ApiError && (error.status === 409 || error.status === 404)) void store.refreshConfirmations();
    }
  }

  function header(): HTMLElement {
    const now = store.now();
    const name = store.nameOf(confirmation.personaId);
    const time = headerTime(confirmation, now);
    return h(
      "header",
      { class: "ask-head" },
      h("div", { class: "ask-title" }, heading, h("p", { class: "ask-meta" }, time === "" ? null : h("time", { datetime: confirmation.requestedAt }, time), time !== "" && name !== "" ? ", " : null, name === "" ? null : h("span", {}, "asked by ", bdi(name)))),
    );
  }

  function openBody(): Child[] {
    const { sentence, request } = splitText(confirmation.text);
    const body: Child[] = [h("p", { class: "confirm-sentence" }, bdi(visible(sentence)))];
    problem = h("p", { class: "field-error", id: `${key}-problem`, role: "alert", hidden: true });
    const deny = h("button", { type: "button", class: "quiet-danger" }, "Deny");
    allow = h("button", { type: "button", class: "primary" }, "Allow");
    onSingleClick(deny, () => void decide("deny"));
    onSingleClick(allow, () => void decide("allow"));
    allow.addEventListener("keydown", (event) => {
      if ((event as KeyboardEvent).key === "Enter") event.preventDefault();
    });
    buttons = [allow, deny];
    hint = null;
    reachedEnd = request === null;
    if (request !== null) {
      const caption = h("p", { class: "confirm-size hint", id: `${key}-size` }, sizeLabel(request));
      const end = h("p", { class: "confirm-end" }, END_MARK);
      const box = h("div", { class: "ask-preview confirm-box", role: "region", tabindex: 0, "aria-labelledby": caption.id }, requestNode(request), end);
      hint = h("p", { class: "hint", id: `${key}-hint` }, ALLOW_HINT);
      allow.disabled = true;
      allow.setAttribute("aria-describedby", hint.id);
      body.push(caption, box, hint);
      watchEnd(box, end);
    }
    body.push(problem, h("div", { class: "actions" }, allow, deny));
    return body;
  }

  function closedBody(): Child[] {
    const line = h("p", { class: "ask-outcome" }, bdi(settledLine(confirmation)));
    if (options.close === undefined) return [line];
    const close = h("button", { type: "button" }, "Close");
    close.addEventListener("click", () => options.close?.());
    return [line, h("div", { class: "actions" }, close)];
  }

  function render() {
    const signature = JSON.stringify([confirmation, store.nameOf(confirmation.personaId)]);
    if (signature === shown) return;
    shown = signature;
    observer?.disconnect();
    observer = null;
    keepFocus(element, () => {
      element.dataset.state = confirmation.state;
      const open = confirmation.state === "open";
      if (!open) {
        buttons = [];
        allow = null;
        hint = null;
        problem = null;
      }
      element.replaceChildren(header(), ...(open ? openBody() : closedBody()).filter((child): child is Node | string => child !== null && child !== undefined && child !== false));
    });
  }

  const unsubscribe = store.subscribe(() => {
    const known = store.confirmationById(confirmation.id);
    if (known === undefined || busy) return;
    if (known.state !== confirmation.state || known.outcome !== confirmation.outcome || known.reason !== confirmation.reason) {
      confirmation = known;
      render();
    }
  });

  render();

  return {
    element,
    heading,
    confirmation: () => confirmation,
    failure: () => failure,
    update(next) {
      confirmation = next;
      render();
    },
    stop() {
      observer?.disconnect();
      unsubscribe();
    },
  };
}

export function openConfirmation(store: Store, confirmation: Confirmation, opener: Opener): Promise<Settled> {
  return new Promise((resolve) => {
    let settled: Settled = { kind: "left" };
    const dialog = h("dialog", { class: "move-dialog confirm-dialog" });
    const card = createConfirmCard(store, confirmation, {
      level: 2,
      decided: (result) => {
        settled = result;
        dialog.close();
      },
      close: () => dialog.close(),
    });
    dialog.setAttribute("aria-labelledby", card.heading.id);
    dialog.append(card.element);
    dialog.addEventListener("close", () => {
      card.stop();
      dialog.remove();
      resolve(settled.kind === "left" && card.failure() !== "" ? { kind: "failed", reason: card.failure() } : settled);
      window.setTimeout(() => landFocus(openerOf(opener)), 0);
    });
    document.body.append(dialog);
    dialog.showModal();
    card.heading.focus();
  });
}

export type Outcome<T> = { kind: "done"; result: T } | { kind: "denied" } | { kind: "failed"; reason: string } | { kind: "left" };

export async function settle<T>(pending: Promise<Guarded<T>>, store: Store, opener: Opener, attempt?: AttemptKey): Promise<Outcome<T>> {
  const sent = await pending;
  if (sent.kind === "done") return { kind: "done", result: sent.result };
  const settled = await openConfirmation(store, sent.confirmation, opener);
  if (settled.kind === "allowed") return { kind: "done", result: settled.result as T };
  if (settled.kind === "denied") attempt?.done();
  return settled;
}

export async function confirmed<T>(pending: Promise<Guarded<T>>, store: Store, opener: Opener, attempt?: AttemptKey): Promise<T | null> {
  const outcome = await settle(pending, store, opener, attempt);
  return outcome.kind === "done" ? outcome.result : null;
}
