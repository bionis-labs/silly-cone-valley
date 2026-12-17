import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { blue, cssToken, derive, mulberry, parseHex, presets, tokenNames } from "./colour.ts";
import { contrast, tokensOf } from "./testing/colours.ts";

const css = readFileSync(new URL("../public/style.css", import.meta.url), "utf8");
const indexHtml = readFileSync(new URL("../index.html", import.meta.url), "utf8");

const squash = (text: string) => text.trim().replace(/\s+/g, " ");

function blockAt(text: string, open: number): { body: string; end: number } {
  let depth = 0;
  for (let at = open; at < text.length; at++) {
    if (text[at] === "{") depth++;
    if (text[at] === "}" && --depth === 0) return { body: text.slice(text.indexOf("{", open) + 1, at), end: at + 1 };
  }
  throw new Error("unbalanced braces");
}

function rulesOf(text: string): { selector: string; body: string }[] {
  const found: { selector: string; body: string }[] = [];
  let at = 0;
  while (at < text.length) {
    const open = text.indexOf("{", at);
    if (open < 0) break;
    const { body, end } = blockAt(text, open);
    found.push({ selector: squash(text.slice(at, open)), body: squash(body) });
    at = end;
  }
  return found;
}

const darkMedia = [...css.matchAll(/@media \(prefers-color-scheme: dark\)\s*\{/g)].flatMap((match) => rulesOf(blockAt(css, match.index).body));
const topRules = rulesOf(css).filter((rule) => !rule.selector.startsWith("@"));

test("every rule under the dark media query is guarded by the owner not having chosen daylight", () => {
  assert.ok(darkMedia.length >= 4);
  for (const { selector } of darkMedia) assert.ok(selector.startsWith(':root:not([data-theme="light"])'), selector);
});

test("every dark rule has a twin under data-theme dark with the same declarations, so Night looks the same however it was chosen", () => {
  for (const { selector, body } of darkMedia) {
    const twin = selector.replace(':root:not([data-theme="light"])', ':root[data-theme="dark"]');
    const found = topRules.filter((rule) => rule.selector === twin);
    assert.ok(found.some((rule) => rule.body === body), twin);
  }
});

test("both dark palettes set color-scheme dark so form controls and scrollbars follow, and the bare palette sets light", () => {
  const night = darkMedia.find((rule) => rule.selector === ':root:not([data-theme="light"])' && rule.body.includes("--bg:"))!;
  const attribute = topRules.find((rule) => rule.selector === ':root[data-theme="dark"]' && rule.body.includes("--bg:"))!;
  assert.match(night.body, /color-scheme: dark;/);
  assert.match(attribute.body, /color-scheme: dark;/);
  const day = topRules.find((rule) => rule.selector === ":root" && rule.body.includes("--bg:"))!;
  assert.match(day.body, /color-scheme: light;/);
});

test("every colour token of the daylight palette is redefined by the night palette, so a switch leaves none behind", () => {
  const tokens = (body: string) => [...body.matchAll(/(--[\w-]+):/g)].map((match) => match[1]).sort();
  const day = topRules.find((rule) => rule.selector === ":root" && rule.body.includes("--bg:"))!;
  const night = topRules.find((rule) => rule.selector === ':root[data-theme="dark"]' && rule.body.includes("--bg:"))!;
  const colours = (body: string) => tokens(body).filter((token) => !["--shadow", "--mono", "--sans"].includes(token));
  assert.deepEqual(colours(night.body), colours(day.body));
});

test("the text size is a token that scales the root font size", () => {
  assert.ok(topRules.some((rule) => rule.selector === "html" && /font-size: calc\(100% \* var\(--text-scale, 1\)\);/.test(rule.body)));
});

test("an owner's Reduced stops every animation, and Full brings the two the app has back under any system setting", () => {
  assert.ok(topRules.some((rule) => rule.selector.includes(':root[data-motion="reduced"] *') && rule.body === "animation: none !important; transition: none !important;"));
  const animated = topRules.filter((rule) => /animation:/.test(rule.body) && !/none/.test(rule.body));
  assert.ok(animated.length >= 2);
  for (const rule of animated) assert.ok(rule.selector.includes(':root[data-motion="full"]'), rule.selector);
  const guarded = [...css.matchAll(/@media \(prefers-reduced-motion: no-preference\)\s*\{/g)].flatMap((match) => rulesOf(blockAt(css, match.index).body));
  assert.ok(guarded.length >= 2);
  for (const rule of guarded.filter((candidate) => /animation:/.test(candidate.body))) {
    const full = animated.find((candidate) => candidate.body === rule.body && candidate.selector.includes(":root[data-motion=\"full\"]"));
    assert.ok(full, `${rule.selector} has a Full twin`);
  }
});

function deepRules(text: string): { selector: string; body: string }[] {
  return rulesOf(text).flatMap((rule) => (rule.selector.startsWith("@") && !rule.selector.startsWith("@keyframes") ? deepRules(rule.body) : [rule]));
}

test("no transition or smooth scroll is declared anywhere, inside a media query or not, except by the Reduced rule that switches transitions off", () => {
  const stray = deepRules(css).filter((rule) => /\btransition\b|(?<!over)scroll-behavior/.test(rule.body) && !rule.selector.includes(':root[data-motion="reduced"]'));
  assert.deepEqual(stray, []);
});

test("the navigation rail scrolls when large text or a short window does not leave room for every link", () => {
  const rail = topRules.find((rule) => rule.selector === ".rail")!;
  assert.match(rail.body, /height: 100dvh;/);
  assert.match(rail.body, /overflow-y: auto;/);
});

const day = tokensOf(topRules.find((rule) => rule.selector === ":root" && rule.body.includes("--bg:"))!.body);
const night = tokensOf(topRules.find((rule) => rule.selector === ':root[data-theme="dark"]' && rule.body.includes("--bg:"))!.body);

function failuresOf(palette: Record<string, string>, name: string) {
  const surfaces = ["--bg", "--surface", "--raised", "--sunken", "--selected"];
  const failures: string[] = [];
  const need = (foreground: string, background: string, minimum: number) => {
    const ratio = contrast(palette[foreground], palette[background]);
    if (ratio < minimum) failures.push(`${name} ${foreground} on ${background}: ${ratio.toFixed(2)} is below ${minimum}`);
  };
  for (const foreground of ["--text", "--text-2", "--muted", "--primary"]) for (const background of surfaces) if (!(foreground === "--muted" && background === "--selected")) need(foreground, background, 4.5);
  for (const foreground of ["--text", "--text-2", "--muted"]) need(foreground, "--rail", 4.5);
  need("--on-primary", "--primary-fill", 4.5);
  need("--on-danger", "--danger", 4.5);
  need("--on-signal", "--signal", 4.5);
  for (const foreground of ["--focus", "--border-strong", "--accent", "--primary-fill"]) for (const background of surfaces.slice(0, 4)) need(foreground, background, 3);
  need("--accent", "--rail", 3);
  for (const status of ["--working", "--signal", "--warning", "--danger", "--success", "--idle"]) {
    need(status, `${status}-subtle`, 4.5);
    for (const background of ["--bg", "--surface", "--raised"]) need(status, background, status === "--idle" ? 3 : 4.5);
  }
  return failures;
}

test("the rendered text, primary, accent, focus, border and status pairs of both palettes read at 4.5 to 1 for text and 3 to 1 for the focus ring, marks and borders", () => {
  assert.deepEqual(failuresOf(day, "daylight"), []);
  assert.deepEqual(failuresOf(night, "night"), []);
});

const themeOf = { day, night } as const;

test("with any preset or a picked pair, the derived colours and the fixed status colours still meet those pairs in both themes", () => {
  const next = mulberry(8);
  const random = () => parseHex(`#${Math.floor(next() * 0xffffff).toString(16).padStart(6, "0")}`)!;
  const pairs = [...presets.map((preset) => [preset.primary, preset.accent] as const), ...Array.from({ length: 40 }, () => [random(), random()] as const)];
  for (const [primary, accent] of pairs) {
    for (const theme of ["day", "night"] as const) {
      const tokens = derive(primary, accent, theme);
      const palette = { ...themeOf[theme], ...Object.fromEntries(tokenNames.map((name) => [`--${cssToken[name]}`, tokens[name]])) };
      assert.deepEqual(failuresOf(palette, `${primary} ${accent} ${theme}`), []);
    }
  }
});

test("the stylesheet's first-paint colours are exactly the Blue preset's, set through a day or night property that the preference can replace", () => {
  for (const [theme, body] of [["day", topRules.find((rule) => rule.selector === ":root" && rule.body.includes("--bg:"))!.body], ["night", topRules.find((rule) => rule.selector === ':root[data-theme="dark"]' && rule.body.includes("--bg:"))!.body]] as const) {
    const tokens = derive(blue.primary, blue.accent, theme);
    for (const name of tokenNames) assert.ok(body.includes(`--${cssToken[name]}: var(--${theme}-${cssToken[name]}, ${tokens[name]});`), `${theme} ${name}`);
  }
});

test("the status colours are fixed in the stylesheet and never read a property the preference sets", () => {
  for (const body of [topRules.find((rule) => rule.selector === ":root" && rule.body.includes("--bg:"))!.body, topRules.find((rule) => rule.selector === ':root[data-theme="dark"]' && rule.body.includes("--bg:"))!.body]) {
    for (const status of ["--working", "--signal", "--warning", "--danger", "--success", "--idle"]) {
      assert.match(body, new RegExp(`${status}: #[0-9a-f]{6};`), status);
      assert.match(body, new RegExp(`${status}-subtle: #[0-9a-f]{6};`), status);
    }
  }
});

test("secondary text on a selected card is text-2, and muted would pass there too because the engine solves both against the selected wash", () => {
  for (const preset of presets) for (const theme of ["day", "night"] as const) {
    const tokens = derive(preset.primary, preset.accent, theme);
    assert.ok(contrast(tokens.text2, tokens.selected) >= 4.5, `${preset.name} ${theme} text-2`);
    assert.ok(contrast(tokens.muted, tokens.selected) >= 4.5, `${preset.name} ${theme} muted`);
  }
  assert.ok(topRules.some((rule) => rule.selector === '.cards .pick[aria-pressed="true"] .row-meta' && rule.body === "color: var(--text-2);"));
});

test("the page needs no inline script: the engine's policy allows only its own scripts, and the first module applies the stored choices", () => {
  assert.doesNotMatch(indexHtml, /<script(?![^>]*\bsrc=)/);
  const main = readFileSync(new URL("./main.ts", import.meta.url), "utf8");
  assert.ok(main.indexOf("startPrefs();") > 0);
  const before = main.slice(0, main.indexOf("startPrefs();"));
  assert.doesNotMatch(before, /mountFloor\(|new Store|startConnection\(/, "nothing is built or fetched before the choices are applied");
});
