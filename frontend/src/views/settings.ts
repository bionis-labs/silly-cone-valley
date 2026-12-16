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
import { createWeatherSection } from "./weathersettings.ts";
import { createPetSettings } from "./petsettings.ts";
import { pageHead, settingsSection, switchSetting, toast } from "./ui.ts";

type Control = { sync: (prefs: Prefs) => void };

function radioGroup<T extends string>(name: string, legend: string, hint: string, choices: Choice<T>[], read: (prefs: Prefs) => T, write: (value: T) => void, look = "choices"): { node: HTMLElement } & Control {
  const hintId = `settings-${name}-hint`;
  const inputs = choices.map((choice) => {
    const input = h("input", { type: "radio", id: `settings-${name}-${choice.value}`, name, value: choice.value, onchange: () => void (input.checked && write(choice.value)) });
    return { choice, input };
  });
  const node = h(
    "fieldset",
    { class: look, "aria-describedby": hintId },
    h("legend", { class: "field-label" }, legend),
    ...inputs.map(({ choice, input }) => h("label", { class: "choice", for: input.id }, input, choice.label)),
    h("p", { class: "hint", id: hintId }, hint),
  );
  return {
    node,
    sync(prefs) {
      for (const { choice, input } of inputs) input.checked = choice.value === read(prefs);
    },
  };
}

function checkbox(id: string, label: string, hint: string, read: (prefs: Prefs) => boolean, write: (on: boolean) => void): { node: HTMLElement } & Control {
  const input = h("input", { type: "checkbox", id, onchange: () => write(input.checked) });
  return {
    node: switchSetting(input, label, hint),
    sync(prefs) {
      input.checked = read(prefs);
    },
  };
}

const IN_BROWSER = "Saved in this browser.";
const IN_ENGINE = "Kept by the engine, for every window.";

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
    "Runs go through the Claude Code on this computer and your own sign-in. This app never sees your login.",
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
  const save = h("button", { type: "button", id: `${id}-save` }, "Save");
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
      h("p", { class: "hint", id: `${id}-hint` }, liveSettingHint(entry.key), " ", h("span", { class: "row-meta" }, sourceText(entry))),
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
    IN_ENGINE,
    h("p", { class: "hint" }, "Models, live runs and the circuit breakers apply when you save, and Reset goes back to the variable or the default. The rest are read when the engine starts: set the variable, then restart the app."),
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
    node: settingsSection("settings-projects", "Projects", "Plan auto-approval is set for each project on its own page.", empty, list),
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
  const view = radioGroup("floor-view", "Open the Floor as", "Automatic shows the map on a wide screen and the list on a narrow one. Show the list in the office menu, the L key and Show the map on the list change this choice too.", viewChoices, (p) => p.floorView, (floorView) => prefs.set({ floorView }), "choices seg");
  const theme = radioGroup("theme", "Theme", "Match system follows the light or dark setting of your device.", themeChoices, (p) => p.theme, (value) => prefs.set({ theme: value }), "choices seg");
  const motion = radioGroup("motion", "Motion", "Reduced stops every animation, the Floor's included. Full keeps them even when your device asks for less.", motionChoices, (p) => p.motion, (value) => prefs.set({ motion: value }), "choices seg");
  const shortcuts = checkbox(
    "settings-shortcuts",
    "Use single-key shortcuts",
    "M, N, O, L, D, Q, E, 0, plus, minus and the question mark on the Floor map; M, N, Shift N and F on a task card; C for the chat with the host; G then F, I, P, G, T, E, R, K, U or S to go to a page; a slash to jump to the filters or search of the page you are on. The arrow keys, Page Up, Page Down, Home, End and Escape keep working.",
    (p) => p.shortcuts,
    (on) => prefs.set({ shortcuts: on }),
  );
  const hands = checkbox("settings-hands", "Hand cursors", "Draw a pixel-art hand instead of your pointer on every page. Text fields keep their text cursor. Off uses your normal cursor.", (p) => p.hands, (on) => prefs.set({ hands: on }));
  const list = checkbox("settings-prefer-list", "Prefer the list view of the Floor", "The same people and states as the map, as a table. The same choice as List under Floor.", listPreferred, (on) => prefs.set({ floorView: listPreference(on) }));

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
  const weather = createWeatherSection(store, IN_ENGINE);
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
    { label: "Kept by the engine", parts: [{ id: "settings-notifications", title: "Notifications" }, { id: "settings-lane", title: "Lane" }, { id: "settings-weather", title: "Weather" }, { id: "settings-phone", title: "Phone" }, { id: "settings-engine", title: "Engine" }, { id: "settings-projects", title: "Projects" }, { id: "settings-footprint", title: "Footprint" }] },
  ]);
  const sections = h(
    "div",
    { class: "settings-sections" },
    settingsSection("settings-appearance", "Appearance", IN_BROWSER, theme.node, colours.node, motion.node, size, hands.node, pet.node),
    settingsSection("settings-floor", "Floor", IN_BROWSER, view.node),
    settingsSection("settings-keyboard", "Keyboard", IN_BROWSER, shortcuts.node),
    settingsSection("settings-accessibility", "Accessibility", IN_BROWSER, list.node, h("p", { class: "hint" }, "Reduced motion and text size are under Appearance.")),
    notifications.node,
    lane.node,
    weather.node,
    phone.node,
    engine.node,
    projects.node,
    settingsSection("settings-footprint", "Footprint", "Where this app and the claude command write on your computer, and what the app does not look at.", h("p", {}, h("a", { href: hrefOf.footprint }, "See the footprint"))),
  );
  host.append(pageHead({ title: "Settings", purpose: "How the app looks in this browser, and how the engine runs." }), h("div", { class: "settings-layout" }, nav.node, sections));
  const unwatch = nav.watch(sections);
  render(prefs.get());
  const renderEngineSide = () => {
    lane.render();
    weather.render();
    phone.render();
    engine.render();
    projects.render();
  };
  renderEngineSide();
  void store.refreshWeather();
  const stopPrefs = prefs.subscribe(render);
  const stopStore = store.subscribe(renderEngineSide);
  return () => {
    stopPrefs();
    stopStore();
    unwatch();
    engine.stop();
    notifications.stop();
  };
}
