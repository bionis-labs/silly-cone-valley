import { bdi, h } from "../dom.ts";
import { entryOf, sentHomeLine } from "../hiremodel.ts";
import type { Store } from "../store.ts";
import { hireOne } from "./hirecommon.ts";

export type AwayNote = { node: HTMLElement; render: () => boolean };

export function createAwayNote(store: Store, personaId: string, afterHire: () => void): AwayNote {
  const text = h("p", {});
  const button = h("button", { type: "button", class: "primary", id: "away-hire" });
  const problem = h("p", { class: "field-error", id: "away-problem", hidden: true });
  const node = h("div", { class: "away-note", hidden: true }, text, h("div", { class: "actions" }, button), problem);
  let working = false;

  button.addEventListener("click", async () => {
    const person = store.hirable.find((entry) => entry.id === personaId);
    if (working || person === undefined) return;
    working = true;
    button.setAttribute("aria-disabled", "true");
    problem.hidden = true;
    const failure = await hireOne(store, entryOf(person));
    working = false;
    button.removeAttribute("aria-disabled");
    if (failure === "") return afterHire();
    problem.textContent = failure;
    problem.hidden = false;
  });

  function render() {
    const person = store.personaOf(personaId) === undefined ? store.hirable.find((entry) => entry.id === personaId && entry.dismissed) : undefined;
    node.hidden = button.hidden = person === undefined;
    if (person === undefined) return false;
    text.replaceChildren(bdi(person.name), ` was sent home. ${sentHomeLine} Hire them to bring them back.`);
    button.textContent = `Hire ${person.name}`;
    button.disabled = !store.can("persona.hire");
    return true;
  }

  return { node, render };
}
