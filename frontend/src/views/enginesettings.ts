import { runtimeKinds, runtimeLabel } from "../runtimemodel.ts";
import { createRuntimeBlock } from "./runtimeblock.ts";
import { fetchSettings, isSessionEnded, messageOf, setEngineSetting, setTeamRuntime, type EngineSetting, type EngineSettings } from "../api.ts";
import { announce, h } from "../dom.ts";
import { engineGroups, isOnOffSetting, liveResetText, liveSavedText, liveSettingHint, liveValueProblem, movedEveryoneText, sourceText } from "../settingsmodel.ts";
import type { Store } from "../store.ts";
import { planFailure } from "../teammodel.ts";
import { fact } from "./settingsfact.ts";
import { settingsSection, toast } from "./ui.ts";

type Saving = { started: () => void; saved: (data: EngineSettings, words: string, focusId: string) => void; ended: () => void };

type LiveControl = { nodes: HTMLElement[]; update: (next: EngineSetting) => void; repaint: () => void };

function liveControl(store: Store, first: EngineSetting, saving: Saving): LiveControl {
  let entry = first;
  const id = `settings-live-${entry.key}`;
  const choices = entry.key === "default_runtime" ? runtimeKinds.map((kind) => h("option", { value: kind }, runtimeLabel(kind))) : [h("option", { value: "on" }, "on"), h("option", { value: "off" }, "off")];
  const picks = isOnOffSetting(entry.key) || entry.key === "default_runtime";
  const field: HTMLInputElement | HTMLSelectElement =
    picks
      ? h("select", { id, "aria-describedby": `${id}-hint ${id}-problem` }, ...choices)
      : h("input", { type: "text", id, spellcheck: false, autocomplete: "off", inputmode: entry.key === "max_live" ? "numeric" : "text", class: "mono", "aria-describedby": `${id}-hint ${id}-problem` });
  field.value = entry.input ?? "";
  const save = h("button", { type: "button", id: `${id}-save`, class: "primary" }, "Save");
  const reset = h("button", { type: "button", id: `${id}-reset`, "aria-label": `Reset ${entry.label.charAt(0).toLowerCase()}${entry.label.slice(1)}` }, "Reset");
  const everyone = entry.key === "default_runtime" ? h("button", { type: "button", id: `${id}-everyone` }, `Move everyone to ${runtimeLabel(entry.input ?? entry.value)}`) : null;
  const problem = h("p", { class: "field-error", id: `${id}-problem`, role: "alert", hidden: true });
  const source = h("span", { class: "row-meta" }, sourceText(entry));
  let busy = false;

  function paint(judge = true) {
    const allowed = store.can("settings.set");
    const text = field.value.trim();
    const wrong = text === "" ? "" : liveValueProblem(entry.key, text);
    field.disabled = busy || !allowed;
    field.setAttribute("aria-invalid", wrong === "" ? "false" : "true");
    save.disabled = busy || !allowed || text === "" || wrong !== "" || text === entry.input;
    reset.disabled = busy || !allowed || entry.source !== "settings";
    if (everyone !== null) {
      everyone.disabled = busy || !store.can("team.set_runtime");
      everyone.textContent = `Move everyone to ${runtimeLabel(field.value)}`;
    }
    if (judge && !busy) {
      problem.textContent = wrong;
      problem.hidden = wrong === "";
    }
  }

  async function send(value: string | null) {
    busy = true;
    problem.hidden = true;
    paint();
    saving.started();
    try {
      const data = await setEngineSetting(entry.key, value);
      const fresh = data.entries.find((candidate) => candidate.key === entry.key) ?? entry;
      busy = false;
      field.value = fresh.input ?? "";
      saving.saved(data, value === null ? liveResetText(fresh) : liveSavedText(fresh), value === null ? `${id}-reset` : `${id}-save`);
    } catch (error) {
      if (isSessionEnded(error)) throw error;
      busy = false;
      paint();
      problem.textContent = planFailure(error, messageOf);
      problem.hidden = false;
      field.focus({ preventScroll: true });
    } finally {
      saving.ended();
    }
  }

  async function moveEveryone() {
    busy = true;
    problem.hidden = true;
    paint();
    saving.started();
    try {
      const done = await setTeamRuntime(field.value);
      const data = await fetchSettings();
      busy = false;
      saving.saved(data, movedEveryoneText(done.runtime, done.moved), `${id}-everyone`);
    } catch (error) {
      if (isSessionEnded(error)) throw error;
      busy = false;
      paint();
      problem.textContent = planFailure(error, messageOf);
      problem.hidden = false;
    } finally {
      saving.ended();
    }
  }

  field.addEventListener(picks ? "change" : "input", () => paint());
  field.addEventListener("keydown", (event) => {
    if ((event as KeyboardEvent).key === "Enter" && !save.disabled) void send(field.value.trim());
  });
  save.addEventListener("click", () => void send(field.value.trim()));
  reset.addEventListener("click", () => void send(null));
  everyone?.addEventListener("click", () => void moveEveryone());
  paint();
  const nodes = [
    h("dt", {}, h("label", { for: id }, entry.label)),
    h(
      "dd",
      { class: "live-setting" },
      h("div", { class: "actions" }, field, save, reset, ...(everyone === null ? [] : [everyone])),
      h("p", { class: "hint", id: `${id}-hint` }, ...(liveSettingHint(entry.key) === "" ? [] : [liveSettingHint(entry.key), " "]), source),
      problem,
    ),
  ];
  return {
    nodes,
    update(next) {
      if (field.value === (entry.input ?? "")) field.value = next.input ?? "";
      entry = next;
      source.textContent = sourceText(entry);
      paint(false);
    },
    repaint: () => paint(false),
  };
}

export function createEngineSection(store: Store, options: { editableOnly?: boolean } = {}): { node: HTMLElement; stop: () => void; render: () => void } {
  const body = h("div", { class: "engine-settings" });
  const problem = h("p", { class: "field-error", role: "alert", hidden: true });
  const retry = h("button", { type: "button", hidden: true }, "Try again");
  let closed = false;
  let latest = 0;
  let writing = 0;
  let seen = "";
  let permitted = "";
  const controls = new Map<string, LiveControl>();
  const marks = () => `${store.epoch} ${store.settingsRevision}`;
  const permissions = () => `${store.can("settings.set")} ${store.can("team.set_runtime")}`;
  const saving: Saving = {
    started: () => void writing++,
    saved: onSaved,
    ended() {
      writing--;
      refresh();
    },
  };

  const note = (variable: string) => h("span", { class: "row-meta" }, " Set with ", h("code", {}, variable), ".");

  function controlFor(entry: EngineSetting): HTMLElement[] {
    const known = controls.get(entry.key);
    if (known !== undefined) {
      known.update(entry);
      return known.nodes;
    }
    const made = liveControl(store, entry, saving);
    controls.set(entry.key, made);
    return made.nodes;
  }

  function render(data: EngineSettings) {
    const held = document.activeElement as HTMLElement | null;
    const inside = held !== null && body.contains(held);
    body.replaceChildren(
      ...engineGroups(options.editableOnly === true ? { entries: data.entries.filter((entry) => entry.editable) } : data).flatMap((group) => [
        h("h3", {}, group.title),
        h("dl", { class: "facts" }, ...group.entries.flatMap((entry) => (entry.editable ? controlFor(entry) : fact(entry.label, h("span", { class: "mono" }, entry.value), note(entry.variable))))),
      ]),
    );
    if (inside && document.activeElement !== held) held.focus({ preventScroll: true });
  }

  function refresh() {
    if (!closed && writing === 0 && seen !== marks()) void load(false);
  }

  function onSaved(data: EngineSettings, words: string, focusId: string) {
    if (closed) return;
    latest++;
    render(data);
    toast(words);
    const again = document.getElementById(focusId);
    if (again instanceof HTMLButtonElement && !again.disabled) again.focus({ preventScroll: true });
    else document.getElementById(focusId.replace(/-(save|reset)$/, ""))?.focus({ preventScroll: true });
  }

  async function load(retried: boolean) {
    const mine = ++latest;
    seen = marks();
    retry.disabled = true;
    problem.hidden = true;
    try {
      const data = await fetchSettings();
      if (closed || mine !== latest) return;
      retry.hidden = true;
      render(data);
      if (retried) {
        announce("Engine settings loaded.");
        node.querySelector<HTMLElement>("h2")?.focus();
      }
    } catch (error) {
      if (closed || mine !== latest) return;
      problem.textContent = `Could not read the engine settings. ${messageOf(error)}`;
      problem.hidden = false;
      retry.hidden = false;
      if (controls.size === 0) body.replaceChildren();
    } finally {
      retry.disabled = false;
    }
  }

  const blocks = runtimeKinds.map((kind) => createRuntimeBlock(store, kind, () => undefined, { heading: "h3", program: true }));
  const node = settingsSection(
    "settings-engine",
    "Engine",
    ...blocks.map((block) => block.node),
    body,
    problem,
    h("div", { class: "actions" }, retry),
  );
  retry.addEventListener("click", () => void load(true));
  body.append(h("p", { class: "hint" }, "Reading the engine settings."));
  void load(false);
  return {
    node,
    stop() {
      closed = true;
    },
    render() {
      for (const block of blocks) block.render();
      const now = permissions();
      if (now !== permitted) {
        permitted = now;
        for (const control of controls.values()) control.repaint();
      }
      refresh();
    },
  };
}
