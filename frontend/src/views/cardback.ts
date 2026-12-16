import { type Back, FLIP_TO_BACK, FLIP_TO_FRONT } from "../cardbackmodel.ts";
import { h } from "../dom.ts";

export type RecordSource = { read: (personaId: string) => Back; open: () => Promise<void> };

export type CardFlip = { row: HTMLElement; back: HTMLElement; refresh: () => void };

export function createCardFlip(item: HTMLElement, head: HTMLElement, front: HTMLElement, personaId: string, nameId: string, source: RecordSource): CardFlip {
  const toggleId = `flip-${personaId}`;
  const backId = `record-${personaId}`;
  const toggle = h("button", { type: "button", class: "trade-toggle", id: toggleId, "aria-controls": backId, "aria-labelledby": `${toggleId} ${nameId}` }, FLIP_TO_BACK);
  const facts = h("dl", { class: "trade-facts" });
  const note = h("p", { class: "hint trade-note" });
  const back = h("div", { class: "trade-face trade-back", id: backId, role: "group", "aria-labelledby": `${backId}-title`, hidden: true }, h("h3", { class: "trade-title", id: `${backId}-title` }, "Record"), facts, note);
  let flipped = false;

  function paint() {
    const record = source.read(personaId);
    facts.replaceChildren(...record.facts.flatMap((fact) => [h("dt", {}, fact.label), h("dd", {}, fact.value)]));
    note.textContent = record.note;
  }

  function flip(next: boolean) {
    if (next === flipped) return;
    flipped = next;
    front.setAttribute("data-flip", "");
    back.setAttribute("data-flip", "");
    front.hidden = next;
    back.hidden = !next;
    toggle.textContent = next ? FLIP_TO_FRONT : FLIP_TO_BACK;
    if (next) {
      paint();
      void source.open().then(() => {
        if (flipped) paint();
      });
    }
  }

  toggle.addEventListener("click", () => flip(!flipped));
  const surface = () => {
    if ((globalThis.getSelection?.()?.toString() ?? "") !== "") return;
    const focusedInside = front.contains(document.activeElement) || back.contains(document.activeElement);
    flip(!flipped);
    if (focusedInside) toggle.focus({ preventScroll: true });
  };
  head.addEventListener("click", surface);
  back.addEventListener("click", surface);
  item.addEventListener("keydown", (event) => {
    if (event.key !== "Escape" || !flipped) return;
    flip(false);
    toggle.focus({ preventScroll: true });
  });
  return { row: h("div", { class: "trade-flip" }, toggle), back, refresh: () => flipped && paint() };
}
