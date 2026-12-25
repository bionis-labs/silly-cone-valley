import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { stateTones } from "./views/floorchip.ts";
import type { StateKind } from "./floormodel.ts";
import { contrast, tokensOf } from "./testing/colours.ts";

const css = readFileSync(new URL("../public/style.css", import.meta.url), "utf8").replace(/\/\*[\s\S]*?\*\//g, "");
const rules = [...css.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map((match) => ({ selector: match[1].trim().replace(/\s+/g, " "), body: match[2].trim().replace(/\s+/g, " ") }));
const rule = (selector: string) => rules.filter((candidate) => candidate.selector === selector);
const only = (selector: string) => {
  const found = rule(selector);
  assert.ok(found.length > 0, `${selector} is defined`);
  return found[0].body;
};
const declaration = (body: string, property: string) => body.match(new RegExp(`(?:^|;| )${property}: ([^;]+)`))?.[1];

const themes = { day: tokensOf(only(":root")), night: tokensOf(only(':root:not([data-theme="light"])')) };

const tokenOf = (theme: "day" | "night", value: string | undefined) => themes[theme][value?.match(/var\((--[\w-]+)\)/)?.[1] ?? ""];

test("the stage's inner parts have their own class names, and no global rule styles any class the stage uses but the shared glyph", () => {
  const used = ["floor-stage", "floor-tags", "floor-group", "floor-glows", "floor-glow", "floor-instruments", "floor-room-hint", "floor-thing", "thing-label", "thing-badge", "floor-hires", "floor-hire", "hire-plus", "hire-word", "floor-tag", "tag-dot", "tag-txt", "tag-row", "tag-name", "tag-state", "tag-line", "tag-doing", "tag-lead", "glyph"];
  const stageSource = readFileSync(new URL("./views/floorstage.ts", import.meta.url), "utf8");
  const classes = new Set([...stageSource.matchAll(/class: "([^"]+)"/g)].flatMap((match) => match[1].split(" ")));
  for (const name of classes) assert.ok(used.includes(name), `${name} is a class the test knows`);
  for (const name of used.filter((candidate) => candidate !== "glyph")) {
    const global = rules.filter(({ selector }) => selector.split(",").some((part) => new RegExp(`\\.${name}(?![\\w-])`).test(part) && !/\.floor-(stage|tag|tags|thing|hires)(?![\w-])/.test(part.replace(new RegExp(`\\.${name}(?![\\w-])`), ""))));
    assert.deepEqual(global.map(({ selector }) => selector), /^(floor|thing|hire)-/.test(name) ? global.map(({ selector }) => selector) : [], name);
  }
  for (const name of ["row", "dot", "name", "sub", "txt", "stw"]) assert.ok(!classes.has(name), `${name} is a global class`);
});

test(".tag-row sets its own padding and minimum height, so a pill is as tall as the floor study's", () => {
  const body = only(".floor-tag .tag-row");
  assert.equal(declaration(body, "min-height"), "0");
  assert.equal(declaration(body, "padding"), "0");
});

test("a pill or a card sits above the calm dots, and a hovered or focused tag above both", () => {
  const z = (selector: string) => Number(declaration(only(selector), "z-index"));
  assert.equal(z(".floor-tag"), 1);
  assert.equal(z('.floor-tag[data-level="pill"], .floor-tag[data-level="card"]'), 2);
  assert.equal(z(".floor-tag:hover, .floor-tag:focus-visible"), 3);
  const order = (selector: string) => rules.findIndex((candidate) => candidate.selector === selector);
  assert.ok(order('.floor-tag[data-level="pill"], .floor-tag[data-level="card"]') < order(".floor-tag:hover, .floor-tag:focus-visible"));
  assert.equal(declaration(only(".floor-stage"), "isolation"), "isolate");
});

test("the stage has the floor study's vignette, and a tag has the floor study's shadow and a card its width", () => {
  assert.match(only(".floor-stage::after"), /radial-gradient\(ellipse 75% 75% at 50% 50%, transparent 55%, var\(--edge\) 100%\)/);
  assert.match(only(".floor-tag"), /box-shadow: 0 2px 6px rgb\(0 0 0 \/ 0.28\)/);
  assert.equal(declaration(only('.floor-tag[data-level="card"]'), "max-width"), "13.5rem");
});

test("Coned off is the warning tone on the List chip and on the tag, Away is the calm idle tone, and amber means only Coned off", () => {
  const expected: Record<StateKind, string> = { needs_you: "signal", coned_off: "warning", working: "live", in_war_room: "live", done: "ok", in_review: "live", away: "idle", idle: "idle" };
  assert.deepEqual(stateTones, expected);
  assert.equal(declaration(only('.floor-tag[data-state="coned_off"]'), "--st"), "var(--warning)");
  assert.equal(rule('.floor-tag[data-state="away"]').length, 0);
  assert.equal(declaration(only('.floor-tag[data-level="card"][data-state="coned_off"]'), "background"), "var(--warning-subtle)");
  assert.equal(declaration(only('.floor-tag[data-level="card"][data-state="coned_off"]'), "border-color"), "var(--warning)");
  const chip = rules.find((candidate) => candidate.selector.includes('.chip[data-tone="warning"]'))!;
  assert.equal(declaration(chip.body, "color"), "var(--warning)");
  assert.equal(declaration(chip.body, "background"), "var(--warning-subtle)");
  const amber = rules.filter(({ selector, body }) => selector.startsWith(".floor-tag") && /var\(--warning/.test(body)).map(({ selector }) => selector);
  assert.deepEqual(amber, ['.floor-tag[data-state="coned_off"]', '.floor-tag[data-level="card"][data-state="coned_off"]']);
  assert.doesNotMatch(css, /floor-tag\[data-state="coned_off"\][^{]*\{[^}]*danger/);
});

test("Done is the success tone on the tag and on the bust ring, and both read at 3 to 1 against their plate in both themes", () => {
  assert.equal(declaration(only('.floor-tag[data-state="done"]'), "--st"), "var(--success)");
  assert.equal(declaration(only('.bust[data-state="done"]'), "--st"), "var(--success)");
  assert.equal(declaration(rule('.chip[data-tone="ok"]')[0].body, "color"), "var(--success)");
  for (const theme of ["day", "night"] as const) {
    const ring = themes[theme]["--success"];
    const plate = themes[theme]["--sunken"];
    assert.ok(contrast(ring, plate) >= 3, `${theme} ring on its plate ${contrast(ring, plate).toFixed(2)}`);
  }
});

test("a tag is a button that does not take the global button's height, font or centred text, and a pressed tag wears the focus ring above its neighbours", () => {
  const tag = only(".floor-tag");
  assert.equal(declaration(tag, "min-height"), "0");
  assert.equal(declaration(tag, "font"), "inherit");
  assert.equal(declaration(tag, "text-align"), "start");
  const pressed = only('.floor-tag[aria-pressed="true"][data-state]');
  assert.equal(declaration(pressed, "background"), "var(--selected)");
  assert.equal(declaration(pressed, "border-color"), "var(--accent)");
  assert.equal(declaration(pressed, "z-index"), "3");
  assert.doesNotMatch(pressed, /outline/, "selection is the app's pressed cue, never an outline");
  assert.equal(declaration(pressed, "box-shadow"), "0 0 0 1px var(--accent), 0 2px 6px rgb(0 0 0 / 0.28)", "a 2 pixel accent edge that is not only a colour change");
  const order = (selector: string) => rules.findIndex((candidate) => candidate.selector === selector);
  assert.ok(order('.floor-tag[aria-pressed="true"][data-state]') > order('.floor-tag[data-level="card"][data-state="needs_you"]'), "a selected card beats an attention card");
  assert.ok(order('.floor-tag[aria-pressed="true"][data-state]') > order('.floor-tag[data-level="card"][data-state="coned_off"]'));
  assert.equal(declaration(only(".floor-tags"), "pointer-events"), "none");
  assert.equal(declaration(tag, "pointer-events"), "auto");
});

test("the close-up is a framed window as wide as its popup, 5 to 3, on the stage's own backdrop in both themes, so no band of popup shows around the drawing", () => {
  const body = only(".floor-closeup");
  assert.equal(declaration(body, "display"), "block");
  assert.equal(declaration(body, "width"), "100%");
  assert.equal(declaration(body, "aspect-ratio"), "5 / 3");
  assert.equal(declaration(body, "border"), "1px solid var(--border)");
  assert.equal(/color|shadow/.test(body), false, "its colours are the backdrop's");
  const day = declaration(only(".floor-stage, .floor-closeup"), "background");
  const night = declaration(only(':root[data-theme="dark"] :is(.floor-stage, .floor-closeup)'), "background");
  assert.match(day ?? "", /var\(--day-stage-0, #[0-9a-f]{6}\)/);
  assert.match(night ?? "", /var\(--night-stage-0, #[0-9a-f]{6}\)/);
  assert.equal(rule(".floor-popup .floor-closeup").length, 0, "no narrower size inside a popup");
});

test("a decision's text and a card's text wrap anywhere and keep their line breaks, so a long path or address never scrolls the page sideways", () => {
  const body = only(".panel .said, .thread-card .said");

  assert.equal(declaration(body, "white-space"), "pre-wrap");
  assert.equal(declaration(body, "overflow-wrap"), "anywhere");
  assert.equal(declaration(only(".msg .said"), "overflow-wrap"), "anywhere");
});

test("what a person is doing shows on a pill, a card, a hover and a focus and nowhere else, never animates, and reads at 4.5 to 1", () => {
  const base = only(".floor-tag .tag-doing");
  assert.equal(declaration(base, "display"), "none");
  assert.equal(declaration(base, "color"), "var(--text-2)");
  assert.equal(declaration(base, "white-space"), "nowrap");
  assert.equal(declaration(base, "text-overflow"), "ellipsis");
  assert.doesNotMatch(base, /animation/);
  const shown = rules.find((candidate) => candidate.body === "display: block;" && candidate.selector.includes(".tag-doing"));
  assert.ok(shown, "one rule shows it");
  for (const way of ['[data-level="pill"]', '[data-level="card"]', ":hover", ":focus-visible"]) assert.ok(shown.selector.includes(`.floor-tag${way} .tag-doing:not(:empty)`), way);
  assert.deepEqual(rules.filter((candidate) => /animation|transition/.test(candidate.body) && candidate.selector.includes("tag-doing")), [], "the words appear, they do not move, so Motion off and reduced motion change nothing about them");
  for (const theme of ["day", "night"] as const) assert.ok(contrast(tokenOf(theme, declaration(base, "color"))!, tokenOf(theme, "var(--raised)")!) >= 4.5, theme);
});

test("the room hint, the thing labels and the toast sit on plates of the page's own colours with no text shadow, and read at 4.5 to 1 in both themes", () => {
  const hint = only(".floor-room-hint");
  assert.equal(declaration(hint, "color"), "var(--text-2)");
  assert.match(declaration(hint, "background") ?? "", /^color-mix\(in srgb, var\(--raised\) 88%, transparent\)$/);
  assert.equal(declaration(hint, "pointer-events"), "none");
  const plates = [[".thing-label", "var(--text)"], [".floor-toast", "var(--text)"], [".floor-popup", "var(--text)"]] as const;
  for (const [selector, colour] of plates) {
    const body = only(selector);
    assert.equal(declaration(body, "color"), colour, selector);
    assert.equal(declaration(body, "text-shadow"), undefined, selector);
    for (const theme of ["day", "night"] as const) {
      const ratio = contrast(tokenOf(theme, declaration(body, "color"))!, tokenOf(theme, declaration(body, "background")?.replace(/^(var\(--[\w-]+\)).*$/, "$1"))!);
      assert.ok(ratio >= 4.5, `${selector} ${theme} ${ratio.toFixed(2)}`);
    }
  }
  for (const theme of ["day", "night"] as const) assert.ok(contrast(tokenOf(theme, "var(--text-2)")!, tokenOf(theme, "var(--raised)")!) >= 4.5, `hint ${theme}`);
  assert.doesNotMatch(css, /room-shadow/);
  assert.equal(rules.some(({ selector }) => /\.floor-room(?![\w-])/.test(selector)), false, "room labels are gone");
  assert.ok(css.includes(".floor-popup, .floor-toast, .floor-hire, .thing-label, .floor-room-hint { color: CanvasText; background: Canvas; border-color: CanvasText; }"), "plates keep their edge under forced colours");
});

test("the Floor page is full bleed: no padding, no scroll, the stage takes what the header does not, and nothing is a side column", () => {
  assert.match(only('.app:has(#page[data-floor="map"])'), /height: 100dvh/);
  const content = only('.app:has(#page[data-floor="map"]) > .content');
  assert.equal(declaration(content, "padding"), "0");
  assert.equal(declaration(content, "overflow"), "hidden");
  const page = only('#page[data-floor="map"]');
  assert.equal(declaration(page, "display"), "flex");
  assert.equal(declaration(page, "flex-direction"), "column");
  assert.equal(declaration(page, "min-height"), "0");
  assert.equal(declaration(only('#page[data-floor="map"] > .floor-map'), "flex"), "1");
  assert.equal(declaration(only(".floor-main"), "position"), "relative");
  assert.equal(declaration(only(".floor-region"), "display"), "flex");
  assert.doesNotMatch(css, /\.floor-side(?![\w-])/);
  assert.doesNotMatch(css, /\.floor-region \{ grid-template-columns/);
  assert.equal(rules.some(({ selector }) => /\.floor-(camera|zoom|turn|switch|callouts?)(?![\w-])/.test(selector)), false, "the camera bar, its readouts, the switch and the callouts are gone");
});

test("a popup is a floating dialog above the stage that takes the pointer while its layer lets the stage through, and its close button is at least 24 pixels", () => {
  assert.equal(declaration(only(".floor-popups"), "pointer-events"), "none");
  assert.equal(declaration(only(".floor-popups"), "position"), "absolute");
  const popup = only(".floor-popup");
  assert.equal(declaration(popup, "position"), "absolute");
  assert.equal(declaration(popup, "pointer-events"), "auto");
  assert.equal(declaration(popup, "overflow-y"), "auto");
  assert.match(declaration(popup, "max-width") ?? declaration(popup, "width") ?? "", /calc\(100% - 1rem\)/);
  assert.ok(Number(declaration(only(".floor-popups"), "z-index")) > Number(declaration(only(".floor-tag"), "z-index")));
  const close = only(".floor-popup-close");
  const rem = (value: string | undefined) => Number(value?.replace("rem", ""));
  assert.ok(rem(declaration(close, "min-width")) * 16 >= 24);
  assert.ok(rem(declaration(close, "min-height")) * 16 >= 24);
  assert.equal(declaration(only('.floor-stage[data-carrying="true"] ~ .floor-popups'), "display"), "none", "no popup while a person is carried");
});

test("a popup's close button keeps the button's face and edge around a 12 pixel glyph, and the heading leaves room for it", () => {
  const close = only(".floor-popup-close");
  assert.doesNotMatch(close, /--(fill|edge|lo): transparent/);
  assert.equal(declaration(only(".floor-popup-close .px-icon"), "width"), "12px");
  assert.equal(declaration(only(".floor-popup h2"), "padding-inline-end"), "2.75rem");
});

test("a Motion item the system holds off is an outlined button in text that reads at 4.5 to 1, not a dimmed box", () => {
  const held = only(".floor-motion:disabled");
  assert.equal(declaration(held, "opacity"), "1");
  assert.equal(declaration(held, "--fill"), "var(--surface)");
  assert.equal(declaration(held, "--edge"), "var(--border-strong)");
  for (const theme of ["day", "night"] as const) assert.ok(contrast(themes[theme]["--text-2"], themes[theme]["--surface"]) >= 4.5, `${theme} text`);
  assert.equal(declaration(only(".floor-motion-state"), "margin-inline-start"), "auto");
});

test("the keys in Keys and gestures are chips that wrap between keys and never inside one", () => {
  const chip = only(".floor-help-keys kbd");
  assert.equal(declaration(chip, "border"), "1px solid var(--border-strong)");
  assert.equal(declaration(chip, "white-space"), "nowrap");
  assert.equal(declaration(only(".floor-help-keys dt"), "flex-wrap"), "wrap");
});

test("the empty office's sign floats over the stage and under every popup, and is gone, not just clear, when its room is off the stage", () => {
  const sign = only(".floor-empty-sign");
  assert.equal(declaration(sign, "position"), "absolute");
  assert.ok(Number(declaration(sign, "z-index")) < Number(declaration(only(".floor-popups"), "z-index")));
  assert.equal(declaration(only(".floor-empty-sign[data-away]"), "visibility"), "hidden");
  assert.equal(declaration(only(".floor-empty-sign .empty-panel"), "background"), "var(--surface)");
});

test("a toast sits at the foot of the stage, never takes the pointer and is not a place to click", () => {
  const toast = only(".floor-toast");
  assert.equal(declaration(toast, "pointer-events"), "none");
  assert.equal(declaration(toast, "position"), "absolute");
  assert.equal(declaration(toast, "bottom"), "1rem");
  assert.equal(declaration(toast, "overflow-wrap"), "anywhere");
});

test("a thing in the office is a transparent button that takes the pointer, a circle only shows, a thing off the stage is untouchable until focused, and the badge reads at 3 to 1", () => {
  const thing = only(".floor-thing");
  assert.equal(declaration(thing, "min-height"), "0");
  assert.equal(declaration(thing, "background"), "none");
  assert.equal(declaration(thing, "pointer-events"), "auto");
  assert.ok(Number(declaration(thing, "z-index")) < Number(declaration(only(".floor-tag"), "z-index")), "a person's tag stays clickable over a thing");
  assert.equal(declaration(only(".floor-instruments, .floor-hires"), "pointer-events"), "none");
  const off = only('.floor-thing[data-off="true"]:not(:focus-visible), .floor-thing[data-thing="circle"]');
  assert.equal(declaration(off, "pointer-events"), "none");
  const label = only(".thing-label");
  assert.equal(declaration(label, "opacity"), "0");
  assert.equal(declaration(label, "pointer-events"), "none");
  assert.ok(Number(declaration(only(".floor-thing:hover .thing-label, .floor-thing:focus-visible .thing-label, .floor-thing[data-hover=\"true\"] .thing-label"), "opacity")) === 1);
  const badge = only(".thing-badge");
  assert.equal(declaration(badge, "pointer-events"), "none");
  for (const theme of ["day", "night"] as const) assert.ok(contrast(tokenOf(theme, declaration(badge, "color"))!, tokenOf(theme, declaration(badge, "background"))!) >= 3, `${theme} badge`);
});

test("a hire chip is hidden until the pointer is near or hiring is needed, shows at 12 pixels or more, is always reachable by keyboard, and its plus reads at 3 to 1", () => {
  const chip = only(".floor-hire");
  assert.equal(declaration(chip, "opacity"), "0");
  assert.equal(declaration(chip, "pointer-events"), "auto");
  assert.match(declaration(chip, "font") ?? "", /^700 0\.75rem\//);
  assert.equal(declaration(only('.floor-hire[data-shown="true"], .floor-hire:hover, .floor-hire:focus-visible, .floor-hire[data-needed="true"]'), "opacity"), "1");
  assert.equal(declaration(only('.floor-hire[data-shown="false"][data-needed="false"]:not(:focus-visible)'), "pointer-events"), "none");
  const plus = only(".floor-hire .hire-plus");
  for (const theme of ["day", "night"] as const) assert.ok(contrast(tokenOf(theme, declaration(plus, "color"))!, tokenOf(theme, declaration(plus, "background"))!) >= 3, `${theme} plus`);
});

test("the Motion toggle in the menu wears the accent edge when pressed, a non-colour cue under forced colours, and the note under it keeps its own margin", () => {
  const pressed = only('.floor-motion[aria-pressed="true"]');
  assert.equal(declaration(pressed, "--edge"), "var(--accent)");
  assert.equal(declaration(pressed, "--fill"), "var(--selected)");
  assert.ok(css.includes('.floor-motion[aria-pressed="true"] { border-width: 3px; }'), "3 pixels under forced colours");
  for (const theme of ["day", "night"] as const) assert.ok(contrast(themes[theme]["--accent"], themes[theme]["--surface"]) >= 3, `${theme} accent edge`);
  assert.equal(declaration(only(".floor-motion-note"), "margin"), "0.5rem 0 0");
});

test("nothing draws a focus ring: focus shows only as the border of a text field", () => {
  assert.equal(only(":focus-visible"), "outline: none;");
  const focusRules = rules.filter(({ selector }) => /:focus/.test(selector));
  const drawing = focusRules.filter(({ body }) => /(^|[; ])outline(-[a-z]+)?: (?!none)/.test(body)).map(({ selector }) => selector);
  assert.deepEqual(drawing, []);
  const field = focusRules.find(({ selector }) => selector.startsWith(":is(input:not("));
  assert.ok(field, "text fields keep their focus border");
  assert.match(field.body, /border-color: var\(--focus\)/);
});
