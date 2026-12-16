import { cancelPending, messageOf, type Persona } from "../api.ts";
import { announce, h } from "../dom.ts";
import type { Store } from "../store.ts";
import { pendingOf } from "../teammodel.ts";
import { runInPlace } from "./inplace.ts";

export type PendingLine = { element: HTMLElement; show: (persona: Persona | undefined, roster: readonly Persona[]) => void };

export function createPendingLine(store: Store, scope: string, restoreFocus: () => void): PendingLine {
  const text = h("span", { class: "pending-text" });
  const button = h("button", { type: "button", class: "pending-cancel", id: `pending-cancel-${scope}` }, "Cancel");
  const problem = h("p", { class: "field-error", id: `pending-problem-${scope}`, hidden: true });
  const element = h("div", { class: "pending", hidden: true }, h("p", { class: "pending-line" }, text, " ", button), problem);
  let shown: Persona | undefined;

  runInPlace(button, problem, async () => {
    const persona = shown;
    const change = persona === undefined ? null : pendingOf(persona, store.roster);
    if (persona === undefined || change === null) return "";
    try {
      await cancelPending(persona.id);
      announce(change.cancelled);
      return "";
    } catch (error) {
      const sentence = messageOf(error);
      announce(sentence);
      return sentence;
    }
  });

  return {
    element,
    show(persona, roster) {
      shown = persona;
      const change = persona === undefined ? null : pendingOf(persona, roster);
      const lost = change === null && !element.hidden && element.contains(document.activeElement);
      element.hidden = change === null;
      button.hidden = change === null;
      if (lost) restoreFocus();
      if (change === null) return;
      if (text.textContent !== change.text) text.textContent = change.text;
      button.setAttribute("aria-label", change.cancel);
    },
  };
}

export function createPendingList(store: Store, restoreFocus: () => void): { element: HTMLElement; render: () => void } {
  const element = h("div", { class: "floor-pending", hidden: true });
  const lines = new Map<string, PendingLine>();

  return {
    element,
    render() {
      const roster = store.roster;
      const waiting = roster.filter((persona) => pendingOf(persona, roster) !== null);
      for (const [id, line] of lines) {
        if (waiting.some((persona) => persona.id === id)) continue;
        line.show(undefined, roster);
        line.element.remove();
        lines.delete(id);
      }
      for (const persona of waiting) {
        let line = lines.get(persona.id);
        if (line === undefined) {
          line = createPendingLine(store, `floor-${persona.id}`, restoreFocus);
          lines.set(persona.id, line);
          element.append(line.element);
        }
        line.show(persona, roster);
      }
      element.hidden = waiting.length === 0;
    },
  };
}
