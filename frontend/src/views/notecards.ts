import { acceptNote, isSessionEnded, messageOf, rejectNote, ApiError, type NoteProposal } from "../api.ts";
import { announce, bdi, h } from "../dom.ts";
import { dateTime } from "../format.ts";
import { markdownBody } from "../markdown.ts";
import { noteLabel } from "../needlabel.ts";
import { needKeyOf } from "../notifymodel.ts";
import {
  acceptedText,
  decisionFailure,
  oneLine,
  pendingOf,
  reasonCount,
  rejectedText,
  titleOf,
} from "../proposalsmodel.ts";
import { hrefOf } from "../router.ts";
import type { Store } from "../store.ts";
import { redraw } from "./hirecommon.ts";
import { snoozeButton, snoozeRow } from "./snooze.ts";

export type NoteCards = { list: HTMLElement; render: () => number };

type Decision = "accept" | "reject";

export function createNoteCards(store: Store, fallback: () => HTMLElement | null, prefix = "note", snoozing?: "button" | "row"): NoteCards {
  const list = h("ul", { class: "rows note-cards", "aria-label": "Notes to accept" });
  const busy = new Set<string>();
  const errors = new Map<string, string>();
  const reasons = new Map<string, string>();
  const keys = new Map<string, string>();
  let shown = "";

  const keyFor = (id: string, decision: Decision): string => {
    const name = `${id}:${decision}`;
    let key = keys.get(name);
    if (key === undefined) {
      key = crypto.randomUUID();
      keys.set(name, key);
    }
    return key;
  };

  function snooze(proposal: NoteProposal): HTMLElement | null {
    if (snoozing === undefined) return null;
    const controls = { now: () => store.now(), place: prefix, about: () => noteLabel(proposal), snoozed: () => fallback()?.focus({ preventScroll: true }) };
    return (snoozing === "row" ? snoozeRow : snoozeButton)(needKeyOf.note(proposal.id), controls);
  }

  async function decide(proposal: NoteProposal, decision: Decision) {
    if (busy.has(proposal.id)) return;
    busy.add(proposal.id);
    errors.delete(proposal.id);
    render();
    try {
      if (decision === "accept") await acceptNote(proposal.id, keyFor(proposal.id, decision));
      else await rejectNote(proposal.id, (reasons.get(proposal.id) ?? "").trim(), keyFor(proposal.id, decision));
      keys.delete(`${proposal.id}:${decision}`);
      reasons.delete(proposal.id);
      announce(decision === "accept" ? acceptedText(proposal.title) : rejectedText(proposal.title));
      await store.refreshProposals();
    } catch (error) {
      if (isSessionEnded(error)) {
        busy.delete(proposal.id);
        render();
        return;
      }
      const text = error instanceof ApiError ? decisionFailure(error.code, messageOf(error)) : messageOf(error);
      errors.set(proposal.id, `${decision === "accept" ? "Not accepted" : "Not rejected"}. ${text}`);
      if (error instanceof ApiError && (error.code === "conflict" || error.code === "not_found")) await store.refreshProposals();
    }
    busy.delete(proposal.id);
    render();
  }

  function card(proposal: NoteProposal): HTMLElement {
    const working = busy.has(proposal.id);
    const allowed = store.can("memory.accept");
    const failure = errors.get(proposal.id) ?? "";
    const reasonId = `${prefix}-${proposal.id}-reason`;
    const accept = h("button", { type: "button", class: "primary", id: `${prefix}-${proposal.id}-accept`, "aria-describedby": `${prefix}-${proposal.id}-text` }, working ? "Working…" : "Accept");
    const reject = h("button", { type: "button", id: `${prefix}-${proposal.id}-reject` }, "Reject");
    accept.setAttribute("aria-label", `Accept the note ${titleOf(proposal)} from ${store.nameOf(proposal.persona_id)}`);
    reject.setAttribute("aria-label", `Reject the note ${titleOf(proposal)} from ${store.nameOf(proposal.persona_id)}`);
    accept.disabled = !allowed;
    reject.disabled = !allowed;
    if (working) {
      accept.setAttribute("aria-disabled", "true");
      reject.setAttribute("aria-disabled", "true");
    }
    accept.addEventListener("click", () => void decide(proposal, "accept"));
    reject.addEventListener("click", () => void decide(proposal, "reject"));
    const reason = h("input", { type: "text", id: reasonId, autocomplete: "off", "aria-describedby": `${reasonId}-count` }) as HTMLInputElement;
    reason.value = reasons.get(proposal.id) ?? "";
    const count = h("span", { class: "row-meta", id: `${reasonId}-count` }, reasonCount(reason.value));
    reason.addEventListener("input", () => {
      const clean = oneLine(reason.value);
      if (clean !== reason.value) reason.value = clean;
      reasons.set(proposal.id, reason.value);
      count.textContent = reasonCount(reason.value);
    });
    const text = markdownBody(proposal.text, "note-text md", {});
    text.setAttribute("id", `${prefix}-${proposal.id}-text`);
    return h(
      "li",
      { class: "row note-card", "data-proposal-id": proposal.id },
      h("h3", { class: "row-title" }, bdi(titleOf(proposal))),
      h("p", { class: "row-meta" }, h("a", { href: hrefOf.persona(proposal.persona_id), "data-persona-id": proposal.persona_id }, bdi(store.nameOf(proposal.persona_id))), ` proposed this ${dateTime(proposal.proposed_at)}`),
      text,
      h("div", { class: "field" }, h("label", { class: "field-label", for: reasonId }, "Reason for rejecting (optional, one line)"), reason, count),
      h("div", { class: "actions" }, accept, reject, snoozing === "button" ? snooze(proposal) : null),
      snoozing === "row" ? snooze(proposal) : null,
      allowed ? null : h("p", { class: "hint" }, "This engine cannot decide notes."),
      failure === "" ? null : h("p", { class: "field-error", role: "alert" }, failure),
    );
  }

  function render(): number {
    const all = pendingOf(store.proposals ?? []);
    const pending = snoozing === undefined ? all : store.notesWaiting;
    const live = new Set(all.map((proposal) => proposal.id));
    for (const map of [errors, reasons]) for (const id of [...map.keys()]) if (!live.has(id)) map.delete(id);
    const signature = JSON.stringify([pending, store.can("memory.accept"), [...busy], [...errors]]);
    if (signature !== shown) {
      shown = signature;
      redraw(list, () => [...list.querySelectorAll<HTMLElement>("button")].filter((button) => button.id.startsWith(`${prefix}-`)), () => list.replaceChildren(...pending.map(card)), fallback);
    }
    return pending.length;
  }

  return { list, render };
}
