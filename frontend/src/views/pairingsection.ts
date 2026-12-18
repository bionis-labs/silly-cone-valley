import { allowPairing, cancelPairing, fetchPhoneHost, fetchPhonePairing, messageOf, startPairing } from "../api.ts";
import { announce, h } from "../dom.ts";
import { announcementOf, canAllow, countdown, pairingState, spokenCode, type PairingView, type PairingWire, type Phase } from "../pairingmodel.ts";
import { addedText } from "../phonemodel.ts";
import type { Store } from "../store.ts";
import { settle } from "./confirmdialog.ts";
import { toast } from "./ui.ts";

const POLL_MS = 1000;
const PROBLEM = "settings-pairing-problem";
const SHOWS_MATCH: readonly Phase[] = ["number", "confirmed", "writing"];

export function createPairingBlock(store: Store, onAdded: () => void = () => undefined): { node: HTMLElement; load: () => Promise<void>; stop: () => void } {
  const start = h("button", { type: "button", "data-kind": "primary" }, "Pair a phone");
  const matches = h("button", { type: "button", "data-kind": "primary" }, "It matches");
  const cancel = h("button", { type: "button" }, "Cancel");
  const status = h("p", { class: "pair-status", tabindex: "-1" });
  const code = h("p", { class: "pair-code" });
  const left = h("p", { class: "hint pair-left" });
  const problem = h("p", { class: "pair-problem field-error", id: PROBLEM, hidden: true });
  const node = h("div", { class: "pairing", "aria-describedby": PROBLEM }, status, code, left, problem, h("div", { class: "actions" }, start, matches, cancel));
  const buttons = [cancel, start, matches];

  let snapshot: PairingWire | null = null;
  let view: PairingView = pairingState(null, Date.now());
  let lastPhase: Phase = "off";
  let timer: number | null = null;
  let busy = false;
  let inflight = false;
  let applied = 0;
  let closed = false;
  const toasted = new Set<string>();

  function showProblem(text: string) {
    problem.textContent = text;
    problem.hidden = text === "";
  }

  function render() {
    const hadFocus = buttons.find((button) => button === document.activeElement);
    status.textContent = view.sentence;
    status.hidden = view.sentence === "";
    code.hidden = view.code === "";
    code.replaceChildren(
      ...(view.code === "" ? [] : [...view.code.split(" ").map((group) => h("span", { "aria-hidden": "true" }, group)), h("span", { class: "visually-hidden" }, spokenCode(view.code.replace(" ", "")))]),
    );
    left.textContent = view.open ? `Closes in ${countdown(view.secondsLeft)}` : "";
    left.hidden = !view.open;
    start.hidden = view.open;
    start.disabled = busy;
    cancel.hidden = !view.open;
    cancel.disabled = busy;
    matches.hidden = !SHOWS_MATCH.includes(view.phase);
    matches.disabled = busy || !canAllow(view);
    if (hadFocus !== undefined && (hadFocus.hidden || hadFocus.disabled)) (buttons.find((button) => !button.hidden && !button.disabled) ?? status).focus();
  }

  function schedule() {
    if (view.open && timer === null) timer = window.setInterval(() => view.open && void tick(), POLL_MS);
    if (!view.open && timer !== null) {
      window.clearInterval(timer);
      timer = null;
    }
  }

  function apply(next: PairingWire, quiet = false) {
    applied += 1;
    snapshot = next;
    view = pairingState(next, Date.now());
    render();
    if (!quiet && view.phase !== lastPhase && !(view.phase === "done" && toasted.has(next.session))) {
      const words = announcementOf(view);
      if (words !== "") announce(words);
    }
    lastPhase = view.phase;
    schedule();
  }

  async function tick(quiet = false) {
    if (inflight || closed) return;
    inflight = true;
    try {
      const generation = applied;
      const next = await fetchPhonePairing();
      if (!closed && generation === applied) apply(next, quiet);
    } catch {
      if (!closed) render();
    } finally {
      inflight = false;
    }
  }

  async function run(work: () => Promise<void>) {
    if (busy) return;
    busy = true;
    showProblem("");
    render();
    try {
      await work();
    } catch (error) {
      const sentence = messageOf(error);
      showProblem(sentence);
      announce(sentence);
    }
    busy = false;
    render();
  }

  const begin = () =>
    run(async () => {
      const sent = await startPairing();
      if (sent.kind === "done") apply(sent.result);
    });

  const stopPairing = () =>
    run(async () => {
      const sent = await cancelPairing();
      if (sent.kind === "done") apply(sent.result);
    });

  const allow = () =>
    run(async () => {
      if (snapshot === null || !canAllow(view)) return;
      const session = snapshot.session;
      const outcome = await settle(allowPairing(await fetchPhoneHost(), snapshot), store, matches);
      if (outcome.kind === "done") {
        toasted.add(session);
        toast(addedText(outcome.result.added), outcome.result.added ? {} : { tone: "info" });
        onAdded();
      }
      if (outcome.kind === "failed") showProblem(outcome.reason);
      void tick();
    });

  start.addEventListener("click", () => void begin());
  cancel.addEventListener("click", () => void stopPairing());
  matches.addEventListener("click", () => void allow());
  render();

  return {
    node,
    load: () => tick(true),
    stop() {
      closed = true;
      if (timer !== null) window.clearInterval(timer);
      timer = null;
    },
  };
}
