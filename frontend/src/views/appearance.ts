import { colourAnnouncement, contrastSummary, isBlue, noteLines, readingsOf, rowText, type ThemeReading } from "../appearancemodel.ts";
import { blue, cssToken, parseHex, presetOf, presets, tokenNames, type Hex } from "../colour.ts";
import { announce, h } from "../dom.ts";
import type { PrefStore, Prefs } from "../prefs.ts";

export type Colours = { node: HTMLElement; sync: (prefs: Prefs) => void };

function paintVars(element: HTMLElement, vars: Record<string, string>) {
  for (const [name, value] of Object.entries(vars)) element.style.setProperty(name, value);
}

function swatch(primary: Hex, accent: Hex): HTMLElement {
  const first = h("span", {});
  const second = h("span", {});
  paintVars(first, { "--swatch": primary });
  paintVars(second, { "--swatch": accent });
  return h("span", { class: "swatch", "aria-hidden": "true" }, first, second);
}

function picker(id: string, label: string, onPick: (value: Hex, done: boolean) => void) {
  const code = h("span", { class: "colour-code", id: `${id}-code` });
  const input = h("input", { type: "color", id, "aria-describedby": `${id}-code` });
  const read = () => parseHex(input.value);
  input.addEventListener("input", () => {
    const value = read();
    if (value !== null) onPick(value, false);
  });
  input.addEventListener("change", () => {
    const value = read();
    if (value !== null) onPick(value, true);
  });
  return {
    node: h("div", { class: "colour-picker" }, h("label", { class: "field-label", for: id }, label), h("div", { class: "colour-picker-row" }, input, code)),
    show(value: Hex) {
      if (input.value !== value) input.value = value;
      code.textContent = value;
    },
  };
}

function previewPane(): { node: HTMLElement; paint: (reading: ThemeReading) => void } {
  const name = h("span", { class: "preview-name" });
  const node = h(
    "div",
    { class: "preview-pane" },
    name,
    h("div", { class: "preview-row" }, h("span", { class: "preview-mark" }), h("span", {}, "Inbox"), h("span", { class: "preview-muted" }, "2 waiting")),
    h("div", { class: "preview-row", "data-selected": "" }, h("span", {}, "Selected task"), h("span", { class: "preview-link" }, "Open the task")),
    h("div", { class: "preview-row" }, h("span", { class: "preview-button", "data-kind": "primary" }, "Approve plan"), h("span", { class: "preview-button" }, "Send back")),
  );
  return {
    node,
    paint(reading) {
      name.textContent = reading.name;
      paintVars(node, Object.fromEntries(tokenNames.map((token) => [`--${cssToken[token]}`, reading.tokens[token]])));
    },
  };
}

export function createColours(prefs: PrefStore): Colours {
  const hintId = "settings-preset-hint";
  const choices = presets.map((preset) => {
    const input = h("input", { type: "radio", id: `settings-preset-${preset.id}`, name: "preset", value: preset.id });
    input.addEventListener("change", () => {
      if (!input.checked) return;
      prefs.set({ primary: preset.primary, accent: preset.accent });
      announce(colourAnnouncement(preset.primary, preset.accent));
    });
    return { preset, input, label: h("label", { class: "choice", for: input.id }, input, swatch(preset.primary, preset.accent), preset.name) };
  });
  const own = h("p", { class: "hint", id: hintId });
  const presetField = h("fieldset", { class: "choices seg", "aria-describedby": hintId }, h("legend", { class: "field-label" }, "Colours"), ...choices.map((choice) => choice.label), own);

  const pick = (patch: Partial<Prefs>, done: boolean) => {
    prefs.set(patch);
    if (done) announce(colourAnnouncement(prefs.get().primary, prefs.get().accent));
  };
  const primary = picker("settings-primary", "Primary", (value, done) => pick({ primary: value }, done));
  const accent = picker("settings-accent", "Accent", (value, done) => pick({ accent: value }, done));
  const reset = h("button", { type: "button", id: "settings-colour-reset" }, "Reset to Blue");
  reset.addEventListener("click", () => {
    prefs.set({ primary: blue.primary, accent: blue.accent });
    announce(colourAnnouncement(blue.primary, blue.accent));
    choices[0].input.focus();
  });

  const panes = [previewPane(), previewPane()];
  const summary = h("p", { class: "contrast-summary", id: "settings-contrast-summary" });
  const notes = h("ul", { class: "contrast-notes", "aria-label": "Adjustments" });
  const lists = h("div", { class: "contrast-rows" });

  const node = h(
    "div",
    { class: "setting colours" },
    presetField,
    h(
      "div",
      { class: "colour-pickers", role: "group", "aria-labelledby": "settings-pickers-label", "aria-describedby": "settings-pickers-hint" },
      h("span", { class: "field-label visually-hidden", id: "settings-pickers-label" }, "Your own colours"),
      primary.node,
      accent.node,
    ),
    h("p", { class: "hint", id: "settings-pickers-hint" }, "Primary fills buttons and marks the current page. Accent marks focus, toggles and the rail. The app adjusts both until every text and control is readable."),
    h("div", { class: "actions" }, reset),
    h("figure", { class: "preview", "aria-hidden": "true" }, ...panes.map((pane) => pane.node)),
    summary,
    notes,
    h("details", { class: "contrast-details" }, h("summary", {}, "Every pair, measured"), lists),
  );

  let shown = "";
  return {
    node,
    sync(current) {
      const preset = presetOf(current.primary, current.accent);
      for (const choice of choices) choice.input.checked = choice.preset === preset;
      own.textContent = preset === null ? "Your own colours are in use. Pick a preset to go back to one." : "A preset sets both colours. The pickers below change one at a time.";
      primary.show(current.primary);
      accent.show(current.accent);
      reset.disabled = isBlue(current.primary, current.accent);
      const key = `${current.primary}${current.accent}`;
      if (key === shown) return;
      shown = key;
      const readings = readingsOf(current.primary, current.accent);
      readings.forEach((reading, index) => panes[index].paint(reading));
      summary.textContent = contrastSummary(readings);
      const lines = noteLines(readings);
      notes.hidden = lines.length === 0;
      notes.replaceChildren(...lines.map((line) => h("li", {}, line)));
      lists.replaceChildren(...readings.map((reading) => h("div", {}, h("h3", {}, reading.name), h("ul", {}, ...reading.rows.map((row) => h("li", {}, rowText(row)))))));
    },
  };
}
