import { addPersona, isSessionEnded, messageOf, setPersonaSetup } from "../api.ts";
import { h } from "../dom.ts";
import { onceKey } from "../idempotency.ts";
import { setupHelp } from "../personaeditmodel.ts";
import type { Store } from "../store.ts";
import { toast } from "./ui.ts";
import { addableRoles, addProblem, briefStatus, deriveId, hasFreeDesk, maxBrief, noFreeDeskText, planFailure, type AddProblem } from "../teammodel.ts";

export type PersonaFormHooks = { ended: () => void };

export type PersonaForm = { root: HTMLElement; render: () => void };

export function createPersonaForm(store: Store, hooks: PersonaFormHooks): PersonaForm {
  const attempt = onceKey();
  let adding = false;
  let idEdited = false;

  const name = h("input", { id: "add-name", name: "name", autocomplete: "off", required: true, maxlength: 40, placeholder: "Celeste" });
  const id = h("input", { id: "add-id", name: "id", autocomplete: "off", spellcheck: false, required: true, maxlength: 32, "aria-describedby": "add-id-hint" });
  const role = h("select", { id: "add-role", name: "role" }, ...addableRoles.map((choice) => h("option", { value: choice.value }, choice.label)));
  const brief = h("textarea", { id: "add-brief", name: "brief", rows: 4, autocomplete: "off", "aria-describedby": "add-brief-hint add-brief-count" });
  const count = h("p", { class: "hint", id: "add-brief-count" });
  const setup = h("input", { type: "checkbox", role: "switch", id: "add-setup", name: "own_setup", "aria-describedby": "add-setup-help" }) as HTMLInputElement;
  const setupHint = h("p", { class: "hint", id: "add-setup-help" });
  const setupRow = h("div", { class: "switch-row" }, setup, h("label", { for: "add-setup" }, "Use my Claude setup"));
  const problem = h("p", { class: "field-error", id: "add-problem", role: "alert", hidden: true });
  const desk = h("p", { class: "hint", id: "add-desk", hidden: true }, noFreeDeskText);
  const submit = h("button", { type: "submit", class: "primary", id: "add-submit" }, "Add persona");

  const form = h(
    "form",
    { class: "panel start", id: "add-persona", novalidate: true, "aria-labelledby": "add-heading" },
    h("h2", { id: "add-heading" }, "Add a persona"),
    h("p", { class: "hint" }, "They take the spare desk. To make them host, add them first, then choose Make host on their card."),
    h(
      "div",
      { class: "add-grid" },
      h("div", { class: "add-field" }, h("label", { class: "field-label", for: "add-name" }, "Name"), name),
      h("div", { class: "add-field" }, h("label", { class: "field-label", for: "add-id" }, "Id"), id, h("p", { class: "hint", id: "add-id-hint" }, "From the name. Lowercase letters, digits and hyphens. Fixed once added.")),
      h("div", { class: "add-field" }, h("label", { class: "field-label", for: "add-role" }, "Role"), role),
    ),
    h("label", { class: "field-label", for: "add-brief" }, "Brief, optional"),
    brief,
    h("p", { class: "hint", id: "add-brief-hint" }, `Who they are and how they should work, up to ${maxBrief.toLocaleString("en-US")} characters. You can change it later on their profile.`),
    count,
    setupRow,
    setupHint,
    desk,
    problem,
    h("div", { class: "actions" }, submit),
  );
  const root = h("section", { class: "team-add", "aria-label": "Add a persona" }, form);

  const fields = () => ({ name: name.value, id: id.value.trim(), role: role.value, brief: brief.value });

  const targets: Record<AddProblem["field"], HTMLElement> = { name, id, role, brief, desk: submit };

  function showProblem(found: AddProblem | null, text = found?.text ?? "") {
    problem.textContent = text;
    problem.hidden = text === "";
    for (const control of [name, id, role, brief]) control.removeAttribute("aria-invalid");
    if (found !== null && found.field !== "desk") targets[found.field].setAttribute("aria-invalid", "true");
  }

  function render() {
    const free = hasFreeDesk(store.roster) || store.roster.length === 0;
    desk.hidden = free;
    submit.disabled = !store.can("persona.add");
    if (adding || !free) submit.setAttribute("aria-disabled", "true");
    else submit.removeAttribute("aria-disabled");
    count.textContent = briefStatus(brief.value, "").count;
    setupRow.hidden = setupHint.hidden = !store.can("persona.set_setup");
    setupHint.textContent = setupHelp(name.value.trim(), setup.checked, true);
    root.hidden = !store.can("persona.add");
  }

  name.addEventListener("input", () => {
    if (!idEdited) id.value = deriveId(name.value);
    render();
  });
  setup.addEventListener("change", render);
  id.addEventListener("input", () => {
    idEdited = id.value !== "" && id.value !== deriveId(name.value);
  });
  brief.addEventListener("input", render);

  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    if (adding) return;
    const values = fields();
    const ownSetup = setup.checked && store.can("persona.set_setup");
    const found = addProblem(values, store.roster);
    showProblem(found);
    if (found !== null) {
      targets[found.field].focus();
      return;
    }
    adding = true;
    render();
    try {
      const persona = await addPersona(values.id, values.name.trim(), values.role, values.brief, attempt.for(JSON.stringify(values)));
      attempt.done();
      store.upsertPersona(persona);
      toast(`Added ${persona.name}.`);
      name.value = id.value = brief.value = "";
      setup.checked = false;
      idEdited = false;
      role.selectedIndex = 0;
      if (ownSetup) {
        try {
          store.upsertPersona(await setPersonaSetup(persona.id, true));
        } catch (error) {
          if (isSessionEnded(error)) hooks.ended();
          else showProblem(null, `${persona.name} was added without your Claude setup. ${planFailure(error, messageOf)} Turn it on in Settings on their profile.`);
        }
      }
    } catch (error) {
      if (isSessionEnded(error)) hooks.ended();
      else {
        const text = planFailure(error, messageOf);
        showProblem(null, text);
      }
    }
    adding = false;
    render();
  });

  render();
  return { root, render };
}
