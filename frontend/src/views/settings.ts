import { announce, h } from "../dom.ts";
import { onHostChange } from "../hostchange.ts";
import { siteNotifications, type BrowserNotifications } from "../notifybrowser.ts";
import { motionAllowed, sitePrefs, steppedTextSize, type PrefStore, type Prefs } from "../prefs.ts";
import { hrefOf } from "../router.ts";
import {
  autoApprovalText,
  listPreference,
  listPreferred,
  motionChoices,
  textSizeAnnouncement,
  textSizeText,
  themeChoices,
  viewChoices,
  type Choice,
} from "../settingsmodel.ts";
import type { Store } from "../store.ts";
import { createColours } from "./appearance.ts";
import { createEngineSection } from "./enginesettings.ts";
import { createGithubSection } from "./githubsettings.ts";
import { createLaneSection } from "./lanesettings.ts";
import { createNotifySection } from "./notifysettings.ts";
import { createPetSettings } from "./petsettings.ts";
import { createPhoneSection } from "./phonesettings.ts";
import { createPushSection } from "./pushsettings.ts";
import { createWeatherSection } from "./weathersettings.ts";
import { pageHead } from "./pagehead.ts";
import { settingsSection, switchSetting } from "./ui.ts";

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

const SETTLE_MS = 800;

function sectionNav(groups: readonly { label: string; parts: readonly Part[] }[], smooth: () => boolean): { node: HTMLElement; watch: (root: HTMLElement) => () => void } {
  const links = new Map<string, HTMLElement>();
  let pinnedUntil = 0;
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
            pinnedUntil = Date.now() + SETTLE_MS;
            heading?.scrollIntoView({ block: "start", behavior: smooth() ? "smooth" : "auto" });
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
          if (Date.now() < pinnedUntil) return;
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
  const lane = createLaneSection(store);
  const push = createPushSection(store);
  const notifications = createNotifySection(browser, push.node);
  const engine = createEngineSection(store);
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

  const nav = sectionNav(
    [
      { label: "This browser", parts: [{ id: "settings-appearance", title: "Appearance" }, { id: "settings-floor", title: "Floor" }, { id: "settings-keyboard", title: "Keyboard" }, { id: "settings-accessibility", title: "Accessibility" }] },
      { label: "Kept by the engine", parts: [{ id: "settings-notifications", title: "Notifications" }, { id: "settings-lane", title: "Lane" }, { id: "settings-weather", title: "Weather" }, { id: "settings-github", title: "GitHub" }, { id: "settings-phone", title: "Phone" }, { id: "settings-engine", title: "Engine" }, { id: "settings-projects", title: "Projects" }, { id: "settings-footprint", title: "Footprint" }] },
    ],
    () => motionAllowed(prefs.get().motion, window.matchMedia?.("(prefers-reduced-motion: reduce)")?.matches ?? false),
  );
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
  host.append(...pageHead({ title: "Settings" }).nodes, h("div", { class: "settings-layout" }, nav.node, sections));
  const unwatch = nav.watch(sections);
  render(prefs.get());
  const renderEngineSide = () => {
    lane.render();
    weather.render();
    github.render();
    push.render();
    engine.render();
    projects.render();
  };
  renderEngineSide();
  void store.refreshWeather();
  void phone.load();
  void store.refreshGithub();
  const stopPrefs = prefs.subscribe(render);
  const stopStore = store.subscribe(renderEngineSide);
  const stopHost = onHostChange(store, () => {
    notifications.reload();
    void store.refreshWeather();
  });
  return () => {
    stopPrefs();
    stopStore();
    stopHost();
    unwatch();
    engine.stop();
    phone.stop();
    notifications.stop();
  };
}
