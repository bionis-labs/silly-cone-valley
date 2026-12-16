import { isSessionEnded, messageOf, setOwnerLook, setPersonaLook, type Persona } from "../api.ts";
import { bust } from "../bust.ts";
import { createLookPreview } from "./lookpreview.ts";
import { h } from "../dom.ts";
import { toast } from "./ui.ts";
import {
  accessoryColourShown,
  accessoryCount,
  accessoryFull,
  accessoryFullHint,
  accessoryGroups,
  choiceSpecs,
  colourShown,
  colourSpecs,
  colourStatus,
  describeLook,
  draftOf,
  isColourable,
  isDirty,
  lookFieldsets,
  lookOfDraft,
  lookStatus,
  lookWords,
  nextSwatch,
  ownerLookWords,
  swatchLabel,
  withAccessory,
  withAccessoryColour,
  withChoice,
  withColour,
  withoutColour,
  type ChoiceKey,
  type ColourKey,
  type Draft,
  type FieldSpec,
  type LookWords,
} from "../lookmodel.ts";
import { lookOfPersona, showPack, type Pack } from "../pack.ts";
import { isCustom, planFailure } from "../teammodel.ts";
import type { Look } from "../voxel.js";

export type LookEditorHooks = {
  onSaved: (look: Look | null) => void;
  onEnded: (error: unknown) => void;
  afterSave: () => void;
};

export type LookCopy = { hint: string; caption: string; label: string; saved: string; cleared: string };

export type LookSubject = {
  saved: Look | undefined;
  base: Look;
  clearsAtBase: boolean;
  words: LookWords;
  copy: LookCopy;
  save: (look: Look | null) => Promise<Look | null>;
};

export function personaLook(persona: Persona, pack: Pack = showPack): LookSubject {
  const custom = isCustom(persona);
  const words = lookWords(custom);
  return {
    saved: persona.look,
    base: lookOfPersona(pack, { id: persona.id }),
    clearsAtBase: !custom,
    words,
    copy: {
      hint: `Pick the pieces for how ${persona.name} looks on the Floor, the List and the Team page. The preview redraws as you go. Nothing changes until you save.`,
      caption: `${persona.name}, as you have it now`,
      label: `${persona.name}'s look as you have it now`,
      saved: `Saved the look for ${persona.name}.`,
      cleared: words.cleared(persona.name),
    },
    save: async (look) => (await setPersonaLook(persona.id, look)).look ?? null,
  };
}

export function ownerLook(saved: Look | null, pack: Pack = showPack): LookSubject {
  return {
    saved: saved ?? undefined,
    base: pack.youLook,
    clearsAtBase: true,
    words: ownerLookWords,
    copy: {
      hint: "Pick the pieces for how you look at your desk on the Floor. The preview redraws as you go. Nothing changes until you save.",
      caption: "You, as you have it now",
      label: "Your look as you have it now",
      saved: "Saved your look.",
      cleared: ownerLookWords.cleared("You"),
    },
    save: async (look) => (await setOwnerLook(look)).look ?? null,
  };
}

export type LookEditor = { node: HTMLElement; setSubject: (subject: LookSubject) => void; close: () => void };

export function createLookEditor(initial: LookSubject, hooks: LookEditorHooks): LookEditor {
  let subject = initial;
  const baselineOf = (current: LookSubject): Look => current.saved ?? current.base;
  const words = subject.words;
  let draft = draftOf(baselineOf(subject));
  let saving = false;
  let closed = false;
  let failure = "";
  let statusLine = "";

  const previewBox = h("div", { class: "look-preview-figure", role: "img" });
  const previewCaption = h("p", { class: "hint" }, "Preview");
  const stage = createLookPreview();
  const preview = h("div", { class: "look-preview" }, previewBox, previewCaption, stage.node);

  const hint = h("p", { class: "hint", id: "look-hint" });
  const problem = h("p", { class: "field-error", id: "look-problem", role: "alert", hidden: true });
  const status = h("p", { class: "hint", id: "look-status", role: "status" });
  const save = h("button", { type: "button", class: "primary", id: "look-save" }, "Save look");
  const clear = h("button", { type: "button", id: "look-clear" }, words.clear);
  const actions = h("div", { class: "actions" }, save, clear);

  const updaters: ((draft: Draft) => void)[] = [];

  function change(next: Draft) {
    draft = next;
    failure = "";
    statusLine = "";
    render();
  }

  function choiceField(key: ChoiceKey): HTMLElement {
    const spec = choiceSpecs[key];
    const id = `look-${key}`;
    const chips: { value: string; chip: HTMLElement }[] = [];
    const groups = spec.groups.map((group) => {
      const row = group.options.map((option) => {
        const chip = h("button", { type: "button", class: "look-chip", id: `${id}-${option.value}`, role: "radio", "aria-checked": "false", tabindex: -1 }, option.label);
        chip.addEventListener("click", () => change(withChoice(draft, key, option.value)));
        chip.addEventListener("keydown", (event) => {
          const at = chips.findIndex((entry) => entry.chip === chip);
          const to = nextSwatch(at, (event as KeyboardEvent).key, chips.length);
          if (to === null) return;
          event.preventDefault();
          chips[to].chip.focus();
          change(withChoice(draft, key, chips[to].value));
        });
        chips.push({ value: option.value, chip });
        return chip;
      });
      return spec.groups.length === 1 ? h("div", { class: "look-chips" }, ...row) : h("div", { class: "look-chip-group" }, h("span", { class: "look-chip-label" }, group.label), h("div", { class: "look-chips" }, ...row));
    });
    const needs = key === "hairSplit" ? "hair2" : key === "beardSplit" ? "beard2" : null;
    updaters.push((current) => {
      if (needs !== null) field.hidden = current.colours[needs] === "";
      for (const { value, chip } of chips) {
        const on = value === current.choices[key];
        chip.setAttribute("aria-checked", String(on));
        chip.setAttribute("tabindex", on ? "0" : "-1");
      }
    });
    const field = h("div", { class: "look-field", id, role: "radiogroup", "aria-labelledby": `${id}-label` }, h("span", { class: "field-label", id: `${id}-label` }, spec.label), ...groups);
    return field;
  }

  function colourField(key: ColourKey): HTMLElement {
    const spec = colourSpecs[key];
    const id = `look-${key}`;
    const input = h("input", { type: "color", id, "aria-describedby": `${id}-value` });
    const value = h("span", { class: "look-colour-value", id: `${id}-value` });
    const clearColour = spec.optional ? h("button", { type: "button", id: `${id}-clear`, "aria-label": `Clear ${spec.label.toLowerCase()}` }, "Clear") : null;
    const swatches = spec.palette.map((hex, index) => {
      const swatch = h("button", { type: "button", class: "look-swatch", id: `${id}-swatch-${index}`, "aria-label": swatchLabel(spec, index), "aria-pressed": "false", tabindex: -1 });
      swatch.style.backgroundColor = hex;
      swatch.addEventListener("click", () => change(withColour(draft, key, hex)));
      swatch.addEventListener("keydown", (event) => {
        const to = nextSwatch(index, (event as KeyboardEvent).key, spec.palette.length);
        if (to === null) return;
        event.preventDefault();
        swatch.setAttribute("tabindex", "-1");
        swatches[to].setAttribute("tabindex", "0");
        swatches[to].focus();
      });
      return swatch;
    });
    const group = h("div", { class: "look-swatches", role: "group", "aria-label": `${spec.label} swatches` }, ...swatches);
    input.addEventListener("input", () => change(withColour(draft, key, input.value)));
    clearColour?.addEventListener("click", () => {
      change(withoutColour(draft, key));
      input.focus({ preventScroll: true });
    });
    updaters.push((current) => {
      const shown = colourShown(current, key);
      const own = current.colours[key];
      input.value = shown;
      value.textContent = colourStatus(current, key);
      if (clearColour) clearColour.disabled = own === "";
      const pressed = own === "" ? -1 : spec.palette.indexOf(own);
      swatches.forEach((swatch, index) => {
        swatch.setAttribute("aria-pressed", String(index === pressed));
        swatch.setAttribute("tabindex", index === Math.max(pressed, 0) ? "0" : "-1");
      });
    });
    group.style.setProperty("--cols", String(Math.ceil(spec.palette.length / 2)));
    return h("div", { class: "look-field", "data-colour": key }, h("div", { class: "look-colour-row" }, h("label", { class: "field-label", for: id }, spec.label), value, input, clearColour), group);
  }

  const fieldOf = (field: FieldSpec): HTMLElement => (field.kind === "choice" ? choiceField(field.key) : colourField(field.key));

  function accessoryField(): HTMLElement {
    const buttons: { id: string; chip: HTMLElement; square: HTMLInputElement | null }[] = [];
    const groups = accessoryGroups.map((group) => {
      const items = group.options.map((option) => {
        const chip = h("button", { type: "button", class: "look-chip", id: `look-acc-${option.value}`, "aria-pressed": "false", "aria-describedby": "look-acc-count" }, option.label);
        chip.addEventListener("click", () => change(withAccessory(draft, option.value, chip.getAttribute("aria-pressed") !== "true")));
        if (!isColourable(option.value)) {
          buttons.push({ id: option.value, chip, square: null });
          return chip;
        }
        const square = h("input", { type: "color", class: "look-acc-colour", id: `look-acc-${option.value}-colour`, "aria-label": `${option.label} colour`, hidden: true }) as HTMLInputElement;
        square.addEventListener("input", () => change(withAccessoryColour(draft, option.value, square.value)));
        buttons.push({ id: option.value, chip, square });
        return h("span", { class: "look-chip-wrap" }, chip, square);
      });
      return h("div", { class: "look-chip-group", role: "group", "aria-label": group.label }, h("span", { class: "look-chip-label" }, group.label), h("div", { class: "look-chips" }, ...items));
    });
    const count = h("p", { class: "hint", id: "look-acc-count", "aria-live": "polite" });
    updaters.push((current) => {
      const full = accessoryFull(current);
      for (const { id, chip, square } of buttons) {
        const on = current.acc.includes(id);
        chip.setAttribute("aria-pressed", String(on));
        (chip as HTMLButtonElement).disabled = full && !on;
        if (square === null) continue;
        square.hidden = !on;
        square.value = accessoryColourShown(current, id);
      }
      count.textContent = full ? `${accessoryCount(current)}. ${accessoryFullHint}` : accessoryCount(current);
    });
    return h("div", { class: "look-field" }, ...groups, count);
  }

  const form = h(
    "div",
    { class: "look-form" },
    ...lookFieldsets.map((set) => h("fieldset", { class: "look-fieldset", id: `look-set-${set.id}` }, h("legend", {}, set.legend), ...set.fields.map(fieldOf), ...(set.accessories ? [accessoryField()] : []))),
  );
  const node = h("div", { class: "look-editor" }, preview, h("div", { class: "look-main" }, hint, form, problem, actions, status));

  function render() {
    if (closed) return;
    const look = lookOfDraft(draft);
    for (const update of updaters) update(draft);
    previewBox.replaceChildren(bust(look, "xl", "idle", false));
    previewBox.setAttribute("aria-label", `${subject.copy.label}: ${describeLook(look)}`);
    previewCaption.textContent = subject.copy.caption;
    stage.set(look);
    hint.textContent = subject.copy.hint;
    const now = lookStatus(draft, subject.saved, baselineOf(subject), words);
    save.disabled = saving || !now.canSave;
    clear.disabled = saving || !now.canClear;
    status.textContent = statusLine !== "" ? statusLine : now.text;
    problem.textContent = failure;
    problem.hidden = failure === "";
  }

  async function send(look: Look | null, pressed: HTMLElement) {
    if (saving) return;
    saving = true;
    failure = "";
    statusLine = "Saving.";
    render();
    try {
      const kept = await subject.save(look);
      if (closed) return;
      subject = { ...subject, saved: kept ?? undefined };
      draft = draftOf(baselineOf(subject));
      statusLine = kept === null ? words.back : words.set;
      saving = false;
      render();
      hooks.onSaved(kept);
      toast(kept === null ? subject.copy.cleared : subject.copy.saved);
      hooks.afterSave();
      return;
    } catch (error) {
      if (closed) return;
      if (isSessionEnded(error)) return hooks.onEnded(error);
      statusLine = "Not saved.";
      failure = planFailure(error, messageOf);
    }
    saving = false;
    render();
    pressed.focus({ preventScroll: true });
  }

  save.addEventListener("click", () => {
    if (!isDirty(draft, baselineOf(subject))) return;
    const atBase = subject.clearsAtBase && !isDirty(draft, subject.base);
    void send(atBase ? null : lookOfDraft(draft), save);
  });
  clear.addEventListener("click", () => void send(null, clear));
  render();

  return {
    node,
    setSubject: (next) => {
      const wasClean = !isDirty(draft, baselineOf(subject));
      subject = next;
      if (wasClean && !saving) draft = draftOf(baselineOf(next));
      render();
    },
    close: () => {
      closed = true;
      stage.stop();
    },
  };
}
