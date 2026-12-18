import { runtimeKinds, runtimeLabel } from "../runtimemodel.ts";
import { createRuntimeBlock } from "./runtimeblock.ts";
import { fetchSettings, isSessionEnded, messageOf, setEngineSetting, setTeamRuntime, type EngineSetting, type EngineSettings } from "../api.ts";
import { announce, h } from "../dom.ts";
import { siteNotifications, type BrowserNotifications } from "../notifybrowser.ts";
import { sitePrefs, steppedTextSize, type PrefStore, type Prefs } from "../prefs.ts";
import { hrefOf } from "../router.ts";
import {
  autoApprovalText,
  engineGroups,
  laneFacts,
  liveResetText,
  liveSavedText,
  liveSettingHint,
  liveValueProblem,
  signInCovered,
  listPreference,
  listPreferred,
  motionChoices,
  sourceText,
  textSizeAnnouncement,
  textSizeText,
  themeChoices,
  viewChoices,
  type Choice,
  movedEveryoneText,
} from "../settingsmodel.ts";
import type { Store } from "../store.ts";
import { planFailure } from "../teammodel.ts";
import { checkRuntimeAgain } from "./runtime.ts";
import { laneButtons } from "./lane.ts";
import { createColours } from "./appearance.ts";
import { createNotifySection } from "./notifysettings.ts";
import { createPhoneSection } from "./phonesettings.ts";
import { createGithubSection } from "./githubsettings.ts";
import { createWeatherSection } from "./weathersettings.ts";
import { createPetSettings } from "./petsettings.ts";
import { pageHead, settingsSection, switchSetting, toast } from "./ui.ts";

type Control = { sync: (prefs: Prefs) => void };

function radioGroup<T extends string>(name: string, legend: string, choices: Choice<T>[], read: (prefs: Prefs) => T, write: (value: T) => void, look = "choices"): { node: HTMLElement } & Control {
  const inputs = choices.map((choice) => {
    const input = h("input", { type: "radio", id: `settings-${name}-${choice.value}`, name, value: choice.value, onchange: () => void (input.checked && write(choice.value)) });
    return { choice, input };
  });
  const node = h(
    "fieldset",
    { class: look },
    h("legend", { class: "field-label" }, legend),
    ...inputs.map(({ choice, input }) => h("label", { class: "choice", for: input.id }, input, choice.label)),
  );
  return {
    node,
    sync(prefs) {
      for (const { choice, input } of inputs) input.checked = choice.value === read(prefs);
    },
  };
}

function checkbox(id: string, label: string, read: (prefs: Prefs) => boolean, write: (on: boolean) => void): { node: HTMLElement } & Control {
  const input = h("input", { type: "checkbox", id, onchange: () => write(input.checked) });
  return {
    node: switchSetting(input, label),
    sync(prefs) {
      input.checked = read(prefs);
    },
  };
}

type Part = { readonly id: string; readonly title: string };

function sectionNav(groups: readonly { label: string; parts: readonly Part[] }[]): { node: HTMLElement; watch: (root: HTMLElement) => () => void } {
  const links = new Map<string, HTMLElement>();
  const mark = (id: string) => {
    for (const [key, link] of links) {
      if (key === id) link.setAttribute("aria-current", "true");
      else link.removeAttribute("aria-current");
    }
  };
  const node = h(
    "nav",
    { class: "settings-nav", "aria-label": "Settings sections" },
    ...groups.flatMap(({ label, parts }) => [
      h("p", { class: "settings-nav-group" }, label),
      h(
        "ul",
        {},
        ...parts.map(({ id, title }) => {
          const link = h("a", { href: hrefOf.settings, "data-section": id }, title);
          link.addEventListener("click", (event) => {
            event.preventDefault();
            const heading = document.getElementById(id);
            heading?.scrollIntoView({ block: "start" });
            heading?.focus({ preventScroll: true });
            mark(id);
          });
          links.set(id, link);
          return h("li", {}, link);
        }),
      ),
    ]),
  );
  mark(groups[0]?.parts[0]?.id ?? "");
  return {
    node,
    watch(root) {
      if (typeof IntersectionObserver === "undefined") return () => {};
      const seen = new IntersectionObserver(
        (entries) => {
          const top = entries.filter((entry) => entry.isIntersecting).map((entry) => entry.target.getAttribute("aria-labelledby") ?? "")[0];
          if (top) mark(top);
        },
        { rootMargin: "0px 0px -70% 0px" },
      );
      for (const part of root.querySelectorAll("section.settings-section")) seen.observe(part);
      return () => seen.disconnect();
    },
  };
}

function fact(label: string, ...value: (Node | string)[]): HTMLElement[] {
  return [h("dt", {}, label), h("dd", {}, ...value)];
}

function laneSection(store: Store): { node: HTMLElement; render: () => void } {
  const facts = h("dl", { class: "facts" });
  const problem = h("p", { class: "field-error", role: "alert", hidden: true });
  const again = h("button", { type: "button" }, "Check again");
  const actions = h("div", { class: "actions" }, again);
  let buttons: HTMLButtonElement[] = [];
  let shown = "";
  let pressed = false;
  again.addEventListener("click", async () => {
    again.disabled = true;
    problem.hidden = true;
    try {
      await checkRuntimeAgain(store);
    } catch (error) {
      problem.textContent = messageOf(error);
      problem.hidden = false;
    }
    again.disabled = false;
    again.focus();
  });
  const node = settingsSection(
    "settings-lane",
    "Lane",
    facts,
    actions,
    problem,
  );
  return {
    node,
    render() {
      const { desk } = store;
      const signature = JSON.stringify([desk?.runtimes.claude ?? null, desk?.lane ?? null]);
      if (signature === shown) return;
      shown = signature;
      facts.replaceChildren(...laneFacts(desk).flatMap(({ label, value }) => fact(label, value)));
      const active = document.activeElement;
      const hadFocus = buttons.some((button) => button === active) || (pressed && (active === null || active === document.body));
      pressed = false;
      for (const button of buttons) button.remove();
      buttons = desk === null || signInCovered(desk) ? [] : laneButtons(store, desk.lane, problem, () => void (pressed = false));
      for (const button of buttons) button.addEventListener("click", () => void (pressed = true));
      actions.append(...buttons);
      if (hadFocus) buttons[0]?.focus();
    },
  };
}

function liveControl(store: Store, entry: EngineSetting, saved: (data: EngineSettings, words: string, focusId: string) => void): HTMLElement[] {
  const id = `settings-live-${entry.key}`;
  const choices = entry.key === "default_runtime" ? runtimeKinds.map((kind) => h("option", { value: kind }, runtimeLabel(kind))) : [h("option", { value: "on" }, "on"), h("option", { value: "off" }, "off")];
  const field: HTMLInputElement | HTMLSelectElement =
    entry.key === "breakers" || entry.key === "default_runtime"
      ? h("select", { id, "aria-describedby": `${id}-hint ${id}-problem` }, ...choices)
      : h("input", { type: "text", id, spellcheck: false, autocomplete: "off", inputmode: entry.key === "max_live" ? "numeric" : "text", class: "mono", "aria-describedby": `${id}-hint ${id}-problem` });
  field.value = entry.input ?? "";
  const save = h("button", { type: "button", id: `${id}-save`, class: "primary" }, "Save");
  const reset = h("button", { type: "button", id: `${id}-reset`, "aria-label": `Reset ${entry.label.toLowerCase()}` }, "Reset");
  const everyone = entry.key === "default_runtime" ? h("button", { type: "button", id: `${id}-everyone` }, `Move everyone to ${runtimeLabel(entry.input ?? entry.value)}`) : null;
  const problem = h("p", { class: "field-error", id: `${id}-problem`, role: "alert", hidden: true });
  const allowed = store.can("settings.set");
  let busy = false;

  function paint() {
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
    if (!busy) {
      problem.textContent = wrong;
      problem.hidden = wrong === "";
    }
  }

  async function send(value: string | null) {
    busy = true;
    problem.hidden = true;
    paint();
    try {
      const data = await setEngineSetting(entry.key, value);
      const fresh = data.entries.find((candidate) => candidate.key === entry.key) ?? entry;
      saved(data, value === null ? liveResetText(fresh) : liveSavedText(fresh), value === null ? `${id}-reset` : `${id}-save`);
    } catch (error) {
      if (isSessionEnded(error)) throw error;
      busy = false;
      paint();
      problem.textContent = planFailure(error, messageOf);
      problem.hidden = false;
      field.focus({ preventScroll: true });
    }
  }

  async function moveEveryone() {
    busy = true;
    problem.hidden = true;
    paint();
    try {
      const done = await setTeamRuntime(field.value);
      const data = await fetchSettings();
      saved(data, movedEveryoneText(done.runtime, done.moved), `${id}-everyone`);
    } catch (error) {
      if (isSessionEnded(error)) throw error;
      busy = false;
      paint();
      problem.textContent = planFailure(error, messageOf);
      problem.hidden = false;
    }
  }

  field.addEventListener(entry.key === "breakers" || entry.key === "default_runtime" ? "change" : "input", paint);
  field.addEventListener("keydown", (event) => {
    if ((event as KeyboardEvent).key === "Enter" && !save.disabled) void send(field.value.trim());
  });
  save.addEventListener("click", () => void send(field.value.trim()));
  reset.addEventListener("click", () => void send(null));
  everyone?.addEventListener("click", () => void moveEveryone());
  paint();
  return [
    h("dt", {}, h("label", { for: id }, entry.label)),
    h(
      "dd",
      { class: "live-setting" },
      h("div", { class: "actions" }, field, save, reset, ...(everyone === null ? [] : [everyone])),
      h("p", { class: "hint", id: `${id}-hint` }, ...(liveSettingHint(entry.key) === "" ? [] : [liveSettingHint(entry.key), " "]), h("span", { class: "row-meta" }, sourceText(entry))),
      problem,
    ),
  ];
}

function engineSection(store: Store): { node: HTMLElement; stop: () => void; render: () => void } {
  const body = h("div", { class: "engine-settings" });
  const problem = h("p", { class: "field-error", role: "alert", hidden: true });
  const retry = h("button", { type: "button", hidden: true }, "Try again");
  let closed = false;
  let latest = 0;

  const note = (variable: string) => h("span", { class: "row-meta" }, " Set with ", h("code", {}, variable), ".");

  function render(data: EngineSettings) {
    body.replaceChildren(
      ...engineGroups(data).flatMap((group) => [
        h("h3", {}, group.title),
        h("dl", { class: "facts" }, ...group.entries.flatMap((entry) => (entry.editable ? liveControl(store, entry, onSaved) : fact(entry.label, h("span", { class: "mono" }, entry.value), note(entry.variable))))),
      ]),
    );
  }

  function onSaved(data: EngineSettings, words: string, focusId: string) {
    if (closed) return;
    render(data);
    toast(words);
    const again = document.getElementById(focusId);
    if (again instanceof HTMLButtonElement && !again.disabled) again.focus({ preventScroll: true });
    else document.getElementById(focusId.replace(/-(save|reset)$/, ""))?.focus({ preventScroll: true });
  }

  async function load(retried: boolean) {
    const mine = ++latest;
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
      body.replaceChildren();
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
    },
  };
}

function projectsSection(store: Store): { node: HTMLElement; render: () => void } {
  const list = h("ul", { class: "rows", "aria-label": "Projects" });
  const empty = h("p", { class: "hint", hidden: true }, "There are no projects yet.");
  let shown = "";
  return {
    node: settingsSection("settings-projects", "Projects", empty, list),
    render() {
      const projects = store.board?.projects ?? [];
      const signature = JSON.stringify(projects.map((project) => [project.id, project.name, project.auto_approval.on]));
      if (signature !== shown) {
        shown = signature;
        list.replaceChildren(...projects.map((project) => h("li", { class: "row" }, h("a", { class: "row-title", href: hrefOf.project(project.id) }, project.name), h("span", { class: "row-meta" }, autoApprovalText(project)))));
      }
      list.hidden = projects.length === 0;
      empty.hidden = projects.length > 0 || store.board === null;
    },
  };
}

export function mountSettings(host: HTMLElement, store: Store, prefs: PrefStore = sitePrefs, browser: BrowserNotifications = siteNotifications): () => void {
  const view = radioGroup("floor-view", "Open the Floor as", viewChoices, (p) => p.floorView, (floorView) => prefs.set({ floorView }), "choices seg");
  const theme = radioGroup("theme", "Theme", themeChoices, (p) => p.theme, (value) => prefs.set({ theme: value }), "choices seg");
  const motion = radioGroup("motion", "Motion", motionChoices, (p) => p.motion, (value) => prefs.set({ motion: value }), "choices seg");
  const shortcuts = checkbox(
    "settings-shortcuts",
    "Use single-key shortcuts",
    (p) => p.shortcuts,
    (on) => prefs.set({ shortcuts: on }),
  );
  const hands = checkbox("settings-hands", "Hand cursors", (p) => p.hands, (on) => prefs.set({ hands: on }));
  const list = checkbox("settings-prefer-list", "Prefer the list view of the Floor", listPreferred, (on) => prefs.set({ floorView: listPreference(on) }));

  const sizeValue = h("span", { class: "text-size-value", id: "settings-text-size-value" });
  const smaller = h("button", { type: "button", "aria-describedby": "settings-text-size-value", onclick: () => press(smaller, steppedTextSize(prefs.get().textSize, -1)) }, "Make text smaller");
  const larger = h("button", { type: "button", "aria-describedby": "settings-text-size-value", onclick: () => press(larger, steppedTextSize(prefs.get().textSize, 1)) }, "Make text larger");
  const reset = h("button", { type: "button", "aria-describedby": "settings-text-size-value", onclick: () => press(reset, 100) }, "Reset text size");
  const size = h(
    "div",
    { class: "setting", role: "group", "aria-labelledby": "settings-text-size-label" },
    h("span", { class: "field-label", id: "settings-text-size-label" }, "Text size"),
    h("div", { class: "actions" }, smaller, sizeValue, larger, reset),
  );

  function press(from: HTMLButtonElement, next: Prefs["textSize"]) {
    prefs.set({ textSize: next });
    announce(textSizeAnnouncement(next));
    if (from.disabled) [larger, smaller].find((button) => !button.disabled)?.focus();
  }

  const colours = createColours(prefs);
  const pet = createPetSettings(prefs);
  const controls: Control[] = [colours, view, theme, motion, hands, pet, shortcuts, list];
  const lane = laneSection(store);
  const notifications = createNotifySection(browser);
  const engine = engineSection(store);
  const weather = createWeatherSection(store);
  const github = createGithubSection(store);
  const phone = createPhoneSection(store);
  const projects = projectsSection(store);

  function render(current: Prefs) {
    for (const control of controls) control.sync(current);
    sizeValue.textContent = textSizeText(current.textSize);
    smaller.disabled = steppedTextSize(current.textSize, -1) === current.textSize;
    larger.disabled = steppedTextSize(current.textSize, 1) === current.textSize;
    reset.disabled = current.textSize === 100;
  }

  const nav = sectionNav([
    { label: "This browser", parts: [{ id: "settings-appearance", title: "Appearance" }, { id: "settings-floor", title: "Floor" }, { id: "settings-keyboard", title: "Keyboard" }, { id: "settings-accessibility", title: "Accessibility" }] },
    { label: "Kept by the engine", parts: [{ id: "settings-notifications", title: "Notifications" }, { id: "settings-lane", title: "Lane" }, { id: "settings-weather", title: "Weather" }, { id: "settings-github", title: "GitHub" }, { id: "settings-phone", title: "Phone" }, { id: "settings-engine", title: "Engine" }, { id: "settings-projects", title: "Projects" }, { id: "settings-footprint", title: "Footprint" }] },
  ]);
  const sections = h(
    "div",
    { class: "settings-sections" },
    settingsSection("settings-appearance", "Appearance", theme.node, colours.node, motion.node, size, hands.node, pet.node),
    settingsSection("settings-floor", "Floor", view.node),
    settingsSection("settings-keyboard", "Keyboard", shortcuts.node),
    settingsSection("settings-accessibility", "Accessibility", list.node),
    notifications.node,
    lane.node,
    weather.node,
    github.node,
    phone.node,
    engine.node,
    projects.node,
    settingsSection("settings-footprint", "Footprint", h("p", {}, h("a", { href: hrefOf.footprint }, "See the footprint"))),
  );
  host.append(pageHead({ title: "Settings" }), h("div", { class: "settings-layout" }, nav.node, sections));
  const unwatch = nav.watch(sections);
  render(prefs.get());
  const renderEngineSide = () => {
    lane.render();
    weather.render();
    github.render();
    phone.render();
    engine.render();
    projects.render();
  };
  renderEngineSide();
  void store.refreshWeather();
  void phone.load();
  void store.refreshGithub();
  const stopPrefs = prefs.subscribe(render);
  const stopStore = store.subscribe(renderEngineSide);
  return () => {
    stopPrefs();
    stopStore();
    unwatch();
    engine.stop();
    phone.stop();
    notifications.stop();
  };
}
