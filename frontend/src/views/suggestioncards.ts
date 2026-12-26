import { longText } from "./longtext.ts";
import { acceptSuggestion, dismissSuggestion, isSessionEnded, messageOf, type GoalSuggestion, type SuggestionWaiting } from "../api.ts";
import { announce, h } from "../dom.ts";
import { suggestionLabel } from "../needlabel.ts";
import { needKeyOf } from "../notifymodel.ts";
import { refusalLine } from "../snoozemodel.ts";
import type { Store } from "../store.ts";
import { redraw } from "./hirecommon.ts";
import { snoozeButton, snoozeRow, type SnoozeControls } from "./snooze.ts";

type SuggestionOptions = { store: Store; who: string; prefix: string; busy: boolean; chosen: Map<string, string>; answer: (accept: boolean, projectId: string) => void; snooze?: HTMLElement | null };

export const suggestionTitle = (store: Store, g: GoalSuggestion, who: string): string => (g.from ? `${store.nameOf(g.from)} asks ${who} for work` : `${who} suggests a goal`);

export function suggestionBody(g: GoalSuggestion, { store, who, prefix, busy, chosen, answer, snooze }: SuggestionOptions): HTMLElement {
  const projects = store.board?.projects ?? [];
  const about = suggestionLabel(g);
  const select = h("select", { id: `${prefix}-project-${g.id}`, "aria-label": `Project for this goal: ${about}` }, h("option", { value: "" }, "Choose a project"), ...projects.map((p) => h("option", { value: p.id }, p.name)));
  select.value = chosen.get(g.id) ?? projects.find((p) => p.id === g.project_id)?.id ?? "";
  const press = (id: string, label: string, accept: boolean, look?: string) => {
    const node = h("button", { type: "button", id: `${prefix}-${id}-${g.id}`, class: look, "aria-label": `${label}: ${about}`, "aria-disabled": busy ? "true" : undefined }, label);
    node.addEventListener("click", () => {
      if (!busy) answer(accept, select.value);
    });
    return node;
  };
  const start = press("start", "Start goal", true, "primary");
  const dismiss = press("dismiss", "Dismiss", false);
  dismiss.disabled = !store.can("suggestion.dismiss");
  const reason = h("span", { class: "hint", id: `${prefix}-reason-${g.id}` }, "Choose a project to start it.");
  const sync = () => {
    start.disabled = !(select.value !== "" && store.can("suggestion.accept"));
    reason.hidden = select.value !== "" || projects.length === 0;
  };
  sync();
  select.addEventListener("change", () => {
    chosen.set(g.id, select.value);
    sync();
  });
  return h(
    "div",
    { class: "thread-card", "data-kind": "suggestion" },
    h("p", { class: "who" }, suggestionTitle(store, g, who)),
    longText("said", g.brief),
    h("div", { class: "actions" }, projects.length === 0 ? h("span", { class: "hint" }, "Add a project first.") : select, start, dismiss, snooze, reason),
  );
}

export function createSuggestionCards(store: Store, options: { prefix: string; away: () => HTMLElement; phone: boolean }): { list: HTMLElement; render: () => number } {
  const list = h("ul", { class: "suggestions suggestion-cards", "aria-label": "Suggested goals" });
  const busy = new Set<string>();
  const errors = new Map<string, string>();
  const chosen = new Map<string, string>();
  let shown = "";

  async function answer({ personaId, suggestion }: SuggestionWaiting, accept: boolean, projectId: string) {
    const { id } = suggestion;
    busy.add(id);
    errors.delete(id);
    render();
    try {
      if (accept) await acceptSuggestion(personaId, id, projectId);
      else await dismissSuggestion(personaId, id);
      announce(`${accept ? "Goal started" : "Suggestion dismissed"}: ${suggestionLabel(suggestion).replace(/\.$/, "")}.`);
    } catch (error) {
      busy.delete(id);
      if (!isSessionEnded(error)) errors.set(id, refusalLine(accept ? "Not started" : "Not dismissed", messageOf(error)));
      render();
    }
  }

  function item(entry: SuggestionWaiting): HTMLElement {
    const { personaId, suggestion } = entry;
    const key = needKeyOf.suggestion(suggestion.id);
    const controls: SnoozeControls = { now: () => store.now(), place: "suggestion", about: () => suggestionLabel(suggestion), snoozed: () => options.away().focus({ preventScroll: true }) };
    const card = suggestionBody(suggestion, { store, who: store.nameOf(personaId), prefix: options.prefix, busy: busy.has(suggestion.id), chosen, answer: (accept, projectId) => void answer(entry, accept, projectId), snooze: options.phone ? null : snoozeButton(key, controls) });
    const ownRow = options.phone ? snoozeRow(key, controls) : null;
    if (ownRow !== null) card.append(ownRow);
    const failure = errors.get(suggestion.id);
    if (failure !== undefined) card.append(h("p", { class: "field-error", role: "alert" }, failure));
    return h("li", {}, card);
  }

  const focusTargets = () =>
    [...list.querySelectorAll<HTMLButtonElement>("button")]
      .filter((button) => button.id.startsWith(`${options.prefix}-`))
      .map((button) => (button.disabled ? (button.parentElement!.querySelector("select") ?? options.away()) : button));

  function render(): number {
    const waiting = store.suggestionsWaiting;
    const signature = JSON.stringify([waiting.map(({ personaId, suggestion }) => [suggestion, suggestionTitle(store, suggestion, store.nameOf(personaId))]), store.board?.projects ?? [], [...busy], [...errors], store.can("suggestion.accept"), store.can("suggestion.dismiss")]);
    if (signature !== shown) {
      shown = signature;
      redraw(list, focusTargets, () => list.replaceChildren(...waiting.map(item)), options.away);
    }
    return waiting.length;
  }

  return { list, render };
}
