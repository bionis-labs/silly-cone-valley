import { fetchPersona, isSessionEnded, messageOf, setPersonaBrief } from "../api.ts";
import { h } from "../dom.ts";
import { toast } from "./ui.ts";
import { onceKey } from "../idempotency.ts";
import { briefStatus, maxBrief, planFailure } from "../teammodel.ts";

export type BriefEditor = { node: HTMLElement; load: () => Promise<void>; setName: (name: string) => void; close: () => void };

export function createBriefEditor(personaId: string, onEnded: (error: unknown) => void): BriefEditor {
  let saved = "";
  let loaded = false;
  let saving = false;
  const attempt = onceKey();
  let closed = false;
  let name = personaId;
  let failure = "";

  const text = h("textarea", { id: "profile-brief-text", rows: 8, autocomplete: "off", disabled: true, "aria-describedby": "profile-brief-hint profile-brief-count" });
  const hint = h("p", { class: "hint", id: "profile-brief-hint" }, `Who this persona is, how they should work and what to keep in mind, up to ${maxBrief.toLocaleString("en-US")} characters. Every run of theirs reads it, after their name, role and voice.`);
  const count = h("p", { class: "hint", id: "profile-brief-count" });
  const problem = h("p", { class: "field-error", id: "profile-brief-problem", role: "alert", hidden: true });
  const status = h("p", { class: "hint", id: "profile-brief-status", role: "status" }, "Reading the brief.");
  const save = h("button", { type: "button", class: "primary", id: "profile-brief-save", disabled: true }, "Save brief");
  const retry = h("button", { type: "button", id: "profile-brief-retry", hidden: true }, "Try again");
  const node = h("div", { class: "brief-editor" }, h("label", { class: "field-label", for: "profile-brief-text" }, "Brief"), text, hint, count, problem, h("div", { class: "actions" }, save, retry), status);

  function render() {
    const now = briefStatus(text.value, saved);
    count.textContent = now.count;
    text.disabled = !loaded || saving;
    save.disabled = !loaded || saving || !now.canSave;
    const shown = now.over ? now.problem : failure;
    problem.textContent = shown;
    problem.hidden = shown === "";
    if (now.over) text.setAttribute("aria-invalid", "true");
    else text.removeAttribute("aria-invalid");
  }

  async function load() {
    retry.hidden = true;
    failure = "";
    status.textContent = "Reading the brief.";
    try {
      const persona = await fetchPersona(personaId);
      if (closed) return;
      saved = persona.brief;
      text.value = persona.brief;
      loaded = true;
      status.textContent = persona.brief === "" ? "No brief yet." : "Saved.";
    } catch (error) {
      if (closed) return;
      if (isSessionEnded(error)) return onEnded(error);
      status.textContent = "";
      failure = `Could not read the brief. ${messageOf(error)}`;
      retry.hidden = false;
    }
    render();
  }

  async function submit() {
    if (saving || !loaded) return;
    const value = text.value;
    if (!briefStatus(value, saved).canSave) return;
    saving = true;
    failure = "";
    status.textContent = "Saving.";
    render();
    try {
      const persona = await setPersonaBrief(personaId, value, attempt.for(value));
      attempt.done();
      if (closed) return;
      saved = persona.brief;
      text.value = persona.brief;
      status.textContent = persona.brief === "" ? "Cleared the brief." : "Saved.";
      toast(persona.brief === "" ? `Cleared the brief for ${name}.` : `Saved the brief for ${name}.`);
    } catch (error) {
      if (closed) return;
      if (isSessionEnded(error)) return onEnded(error);
      status.textContent = "Not saved.";
      failure = planFailure(error, messageOf);
    }
    saving = false;
    render();
    if (!closed) text.focus({ preventScroll: true });
  }

  text.addEventListener("input", () => {
    failure = "";
    render();
  });
  save.addEventListener("click", () => void submit());
  retry.addEventListener("click", () => void load());
  render();

  return {
    node,
    load,
    setName: (next) => {
      name = next;
    },
    close: () => {
      closed = true;
    },
  };
}
