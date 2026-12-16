import type { Approval, Run } from "../api.ts";
import type { Ask } from "../askmodel.ts";
import { personaBust } from "../bust.ts";
import { unconfirmedCards, type Confirmation } from "../confirmmodel.ts";
import { announce, bdi, h } from "../dom.ts";
import type { KeyLike } from "../dockmodel.ts";
import type { Store } from "../store.ts";
import type { Held } from "../holdsmodel.ts";
import { hintOf, orderTriage, placeOf, placeText, restText, skipTo, triageKey, type TriageItem, type TriageKey } from "../triagemodel.ts";
import { createAskDialog, type AskDialog } from "./askdialog.ts";
import { createConfirmCard, openConfirmation, type ConfirmCard } from "./confirmdialog.ts";
import { heldBy } from "./holdsup.ts";
import { requestCard } from "./request.ts";
import { pixelIcon } from "./ui.ts";

type Entry =
  | { kind: "request"; run: Run; approval: Approval }
  | { kind: "confirm"; confirmation: Confirmation }
  | { kind: "ask"; ask: Ask };

type Shown = { id: string; node: HTMLElement; ask?: AskDialog; confirm?: ConfirmCard; placeLine: HTMLElement };

export type TriageEnv = {
  host: HTMLElement;
  shortcuts: () => boolean;
  modalOpen: () => boolean;
  keys: { addEventListener: (type: "keydown", listener: (event: KeyboardEvent) => void) => void; removeEventListener: (type: "keydown", listener: (event: KeyboardEvent) => void) => void } | null;
};

export type TriageView = { element: HTMLElement; toggle: HTMLButtonElement; render: () => void; stop: () => void };

const keyHint = (key: string): HTMLElement => h("span", { class: "key-hint", "aria-hidden": "true" }, key);

export function createTriage(store: Store, env: TriageEnv): TriageView {
  const heading = h("h2", { id: "triage-heading", class: "triage-heading", tabindex: "-1" }, "Triage");
  const body = h("div", { class: "triage-body" });
  const hint = h("p", { class: "hint triage-hint" });
  const skip = h("button", { type: "button", "aria-keyshortcuts": "S" }, "Skip", keyHint("S"));
  const leave = h("button", { type: "button", class: "quiet", "aria-keyshortcuts": "T" }, "Leave triage", keyHint("T"));
  const controls = h("div", { class: "actions triage-controls" }, skip, leave);
  const element = h("section", { class: "triage panel", "aria-labelledby": "triage-heading", hidden: true }, heading, body, hint, controls);
  const toggle = h("button", { type: "button", class: "triage-toggle", "aria-pressed": "false", "aria-keyshortcuts": "T", hidden: true }, pixelIcon("inbox"), "Triage", keyHint("T"));

  let active = false;
  let current = "";
  let lastIndex = 0;
  let shown: Shown | null = null;
  let entries = new Map<string, Entry>();
  let order: TriageItem[] = [];
  let focusNext = false;

  function collect() {
    entries = new Map();
    const items: TriageItem[] = [];
    const heldOfRun = (run: Run): Held => heldBy(store, run.persona_id, store.taskOfRun(run.id)?.id ?? "");
    for (const { run, approval } of unconfirmedCards(store.openCards, store.openConfirmations)) {
      entries.set(approval.id, { kind: "request", run, approval });
      items.push({ id: approval.id, kind: "request", personaId: run.persona_id, at: Date.parse(approval.expires_at) || 0, held: heldOfRun(run) });
    }
    for (const confirmation of store.openConfirmations) {
      const card = store.openCards.find(({ approval }) => approval.id === confirmation.approvalId);
      entries.set(confirmation.id, { kind: "confirm", confirmation });
      items.push({ id: confirmation.id, kind: "confirm", personaId: confirmation.personaId, at: Date.parse(confirmation.requestedAt) || 0, held: card === undefined ? null : heldOfRun(card.run) });
    }
    for (const ask of [...store.asksWaiting, ...store.pastDeadlineAsks]) {
      entries.set(ask.id, { kind: "ask", ask });
      items.push({ id: ask.id, kind: "ask", personaId: ask.personaId, at: Date.parse(ask.askedAt) || 0, held: ask.blocking && ask.colleague === null ? heldBy(store, ask.personaId, ask.taskId) : null });
    }
    order = orderTriage(items);
  }

  function dispose() {
    shown?.ask?.stop();
    shown?.confirm?.stop();
    shown = null;
  }

  const decided = () => {
    focusNext = true;
    render();
  };

  function build(item: TriageItem, entry: Entry): Shown {
    const placeLine = h("p", { class: "triage-place" });
    const who = h("div", { class: "triage-who" }, personaBust(store.bustOf(item.personaId), "xl", "waiting"), h("div", {}, h("p", { class: "triage-name", "data-persona-id": item.personaId }, bdi(store.nameOf(item.personaId))), placeLine));
    if (entry.kind === "request") {
      const card = requestCard(entry.run, entry.approval, (id) => store.nameOf(id), decided, store);
      for (const button of card.querySelectorAll("button")) {
        const keyOf = button.textContent === "Allow once" ? "A" : button.textContent === "Deny" ? "D" : "";
        if (keyOf !== "") button.setAttribute("aria-keyshortcuts", keyOf);
      }
      return { id: item.id, node: h("div", { class: "triage-card" }, who, card), placeLine };
    }
    if (entry.kind === "confirm") {
      const confirm = createConfirmCard(store, entry.confirmation, { level: 3, decided });
      return { id: item.id, node: h("div", { class: "triage-card" }, who, confirm.element), confirm, placeLine };
    }
    const dialog = createAskDialog(store, entry.ask, { level: 3, sent: decided });
    return { id: item.id, node: h("div", { class: "triage-card" }, who, dialog.element), ask: dialog, placeLine };
  }

  function render() {
    collect();
    const attention = store.attentionCount;
    if (attention === 0) active = false;
    toggle.hidden = order.length === 0 && !active;
    toggle.setAttribute("aria-pressed", String(active));
    element.hidden = !active;
    if (active) env.host.dataset.triage = "on";
    else delete env.host.dataset.triage;
    if (!active) {
      dispose();
      return;
    }
    const place = placeOf(order, current, lastIndex);
    if (place === null) {
      dispose();
      heading.textContent = "Triage";
      body.replaceChildren(h("p", { class: "triage-done" }, "Every quick decision is made."), h("p", {}, restText(Math.max(0, attention))));
      hint.textContent = "";
      skip.hidden = true;
      if (focusNext) heading.focus();
      focusNext = false;
      return;
    }
    skip.hidden = order.length < 2;
    current = place.id;
    lastIndex = place.number - 1;
    const entry = entries.get(current);
    const item = order[lastIndex];
    if (entry === undefined || item === undefined) return;
    heading.textContent = `Triage: ${placeText(place)}`;
    if (shown === null || shown.id !== current) {
      dispose();
      shown = build(item, entry);
      body.replaceChildren(shown.node);
      if (focusNext) heading.focus();
      focusNext = false;
    } else if (entry.kind === "ask") shown.ask?.update(entry.ask);
    else if (entry.kind === "confirm") shown.confirm?.update(entry.confirmation);
    shown.placeLine.textContent = placeText(place);
    hint.textContent = hintOf(entry.kind, entry.kind === "ask" && entry.ask.body.kind === "plan");
  }

  function enter() {
    if (active || order.length === 0) return;
    active = true;
    current = order[0].id;
    lastIndex = 0;
    dispose();
    render();
    heading.focus();
  }

  function exit() {
    if (!active) return;
    active = false;
    render();
    toggle.focus();
  }

  function skipOne() {
    if (order.length < 2) return;
    current = skipTo(order, current);
    focusNext = true;
    render();
  }

  function act(key: TriageKey) {
    if (key === "toggle") return active ? exit() : enter();
    if (!active) return;
    if (key === "skip") return skipOne();
    const entry = entries.get(current);
    if (entry?.kind === "request") {
      const wanted = key === "allow" ? "Allow once" : "Deny";
      [...(shown?.node.querySelectorAll("button") ?? [])].find((button) => button.textContent === wanted)?.click();
    } else if (entry?.kind === "confirm" && key === "allow") void openConfirmation(store, entry.confirmation, () => heading);
    else if (entry?.kind === "ask") announce(entry.ask.body.kind === "plan" ? "Read the plan, then choose Approve plan or Send back." : "Choose an option with the number keys, then press Enter.");
  }

  const onKey = (event: KeyboardEvent) => {
    const key = triageKey(event as KeyLike, env.shortcuts(), env.modalOpen());
    if (key === null || (key !== "toggle" && !active)) return;
    event.preventDefault();
    act(key);
  };

  toggle.addEventListener("click", () => act("toggle"));
  skip.addEventListener("click", skipOne);
  leave.addEventListener("click", exit);
  env.keys?.addEventListener("keydown", onKey);

  return {
    element,
    toggle,
    render,
    stop() {
      env.keys?.removeEventListener("keydown", onKey);
      dispose();
      delete env.host.dataset.triage;
    },
  };
}
