import { isSessionEnded, messageOf, setPersonaProps, setPersonaTitle, type Persona } from "../api.ts";
import { h } from "../dom.ts";
import { toast } from "./ui.ts";
import {
  deskStatus,
  deskWords,
  draftOf,
  normalTitle,
  propChoices,
  propCount,
  propsFull,
  propsFullHint,
  savePlan,
  titleCounter,
  titleProblem,
  withProp,
  withTitleText,
  type DeskDraft,
  type PropId,
} from "../deskmodel.ts";
import { planFailure, withProps, withTitle } from "../teammodel.ts";

export type DeskEditorHooks = {
  onSaved: (desk: { title: string | null; props: string[] | null }) => void;
  onEnded: (error: unknown) => void;
  afterSave: () => void;
};

export type DeskEditor = { node: HTMLElement; setPersona: (persona: Persona) => void; close: () => void };

export function createDeskEditor(initial: Persona, hooks: DeskEditorHooks): DeskEditor {
  let persona = initial;
  let draft: DeskDraft = draftOf(persona);
  let saving = false;
  let closed = false;
  let failure = "";
  let statusLine = "";

  const hint = h("p", { class: "hint", id: "desk-hint" });
  const input = h("input", {
    type: "text",
    id: "desk-title",
    autocomplete: "off",
    spellcheck: "false",
    dir: "auto",
    "aria-describedby": "desk-title-help desk-title-count desk-title-problem",
  }) as HTMLInputElement & { value: string };
  const help = h("p", { class: "hint", id: "desk-title-help" }, "A job title for the nameplate, like Chief of Vibes. Any language or emoji, up to 40 characters, with at least one letter or digit. Not allowed: control, invisible or unassigned characters (an emoji's own joiners are fine), and two spaces in a row.");
  const count = h("p", { class: "hint desk-title-count", id: "desk-title-count" });
  const problem = h("p", { class: "field-error", id: "desk-title-problem", "aria-live": "polite" });
  const plate = h("span", { class: "desk-plate", dir: "auto" });
  const plateRow = h("p", { class: "desk-plate-row" }, "Nameplate: ", plate);

  const boxes: { id: PropId; input: HTMLInputElement & { checked: boolean } }[] = [];
  const items = propChoices.map((choice) => {
    const box = h("input", { type: "checkbox", id: `desk-prop-${choice.id}`, value: choice.id, "aria-describedby": "desk-prop-count" }) as HTMLInputElement & { checked: boolean };
    boxes.push({ id: choice.id, input: box });
    box.addEventListener("change", () => change(withProp(draft, choice.id, box.checked)));
    return h("label", { class: "choice" }, box, choice.label);
  });
  const propCountLine = h("p", { class: "hint", id: "desk-prop-count", "aria-live": "polite" });
  const propsField = h("fieldset", { class: "choices desk-props" }, h("legend", { class: "field-label" }, "Desk props"), h("div", { class: "desk-prop-list" }, ...items), propCountLine);

  const status = h("p", { class: "hint", id: "desk-status", role: "status" });
  const save = h("button", { type: "button", class: "primary", id: "desk-save" }, "Save desk");
  const clear = h("button", { type: "button", id: "desk-clear" }, "Clear title and props");
  const failed = h("p", { class: "field-error", id: "desk-failure", role: "alert", hidden: true });
  const node = h(
    "div",
    { class: "desk-editor" },
    hint,
    h("div", { class: "desk-field" }, h("label", { class: "field-label", for: "desk-title" }, "Title"), input, help, count, problem, plateRow),
    propsField,
    failed,
    h("div", { class: "actions" }, save, clear),
    status,
  );

  function change(next: DeskDraft) {
    draft = next;
    failure = "";
    statusLine = "";
    render();
  }

  input.addEventListener("input", () => change(withTitleText(draft, input.value)));

  function render() {
    if (closed) return;
    if (input.value !== draft.title) input.value = draft.title;
    hint.textContent = deskWords.intro(persona.name);
    const typed = titleProblem(draft.title);
    count.textContent = titleCounter(draft.title);
    problem.textContent = typed ?? "";
    if (typed === null) input.removeAttribute("aria-invalid");
    else input.setAttribute("aria-invalid", "true");
    const shown = normalTitle(draft.title);
    plate.textContent = typed !== null || shown === "" ? "none" : shown;
    const full = propsFull(draft);
    for (const { id, input: box } of boxes) {
      box.checked = draft.props.includes(id);
      box.disabled = full && !box.checked;
    }
    propCountLine.textContent = full ? `${propCount(draft)}. ${propsFullHint}` : propCount(draft);
    const now = deskStatus(draft, persona);
    save.disabled = saving || !now.canSave;
    clear.disabled = saving || !now.canClear;
    status.textContent = statusLine !== "" ? statusLine : now.text;
    failed.textContent = failure;
    failed.hidden = failure === "";
  }

  type Sent = { title: string | null; props: string[] | null };

  async function send(plan: { title?: string | null; props?: string[] | null }, pressed: HTMLElement, clearing: boolean) {
    if (saving) return;
    saving = true;
    failure = "";
    statusLine = "Saving.";
    render();
    const kept: Sent = { title: persona.title ?? null, props: persona.props === undefined ? null : [...persona.props] };
    let changed = false;
    try {
      if (plan.title !== undefined) {
        const answer = await setPersonaTitle(persona.id, plan.title);
        kept.title = answer.title ?? null;
        persona = withTitle(persona, kept.title);
        changed = true;
      }
      if (plan.props !== undefined) {
        const answer = await setPersonaProps(persona.id, plan.props);
        kept.props = answer.props ?? null;
        persona = withProps(persona, kept.props);
        changed = true;
      }
      if (closed) return;
      draft = draftOf(persona);
      statusLine = clearing ? deskWords.cleared : deskWords.set;
      saving = false;
      render();
      hooks.onSaved(kept);
      toast(clearing ? deskWords.removed(persona.name) : deskWords.saved(persona.name));
      hooks.afterSave();
      return;
    } catch (error) {
      if (closed) return;
      if (isSessionEnded(error)) return hooks.onEnded(error);
      statusLine = "Not saved.";
      failure = planFailure(error, messageOf);
      if (changed) hooks.onSaved(kept);
    }
    saving = false;
    render();
    pressed.focus({ preventScroll: true });
  }

  save.addEventListener("click", () => {
    const now = deskStatus(draft, persona);
    if (!now.canSave) return;
    void send(savePlan(draft, persona), save, false);
  });
  clear.addEventListener("click", () => void send({ ...((persona.title ?? "") === "" ? {} : { title: null }), ...((persona.props ?? []).length === 0 ? {} : { props: null }) }, clear, true));
  render();

  return {
    node,
    setPersona: (next) => {
      const clean = !deskStatus(draft, persona).canSave && titleProblem(draft.title) === null;
      persona = next;
      if (clean && !saving) draft = draftOf(next);
      render();
    },
    close: () => {
      closed = true;
    },
  };
}

