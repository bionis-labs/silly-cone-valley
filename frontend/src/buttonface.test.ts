import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";

const css = readFileSync(new URL("../public/style.css", import.meta.url), "utf8");
const sources = readdirSync(new URL(".", import.meta.url), { recursive: true, encoding: "utf8" })
  .filter((name) => name.endsWith(".ts") && !name.endsWith(".test.ts"))
  .map((name) => readFileSync(new URL(name, import.meta.url), "utf8"))
  .join("\n");

const looks = new Set(["primary", "quiet", "quiet-danger", "quiet-warning", "danger", "icon", "has-icon", "link-button", "mono", "visually-hidden"]);
const flat = new Set(["pick", "calls-toggle", "calls-row-toggle", "folder-crumb", "folder-entry", "issue-row", "person-row", "strip-person", "mini-tile", "md-image-open", "md-open", "share-zoom", "share-picture", "look-swatch", "floor-hire", "floor-tag", "floor-thing"]);

export function buttonClasses(source: string): Set<string> {
  const buttons = [...source.matchAll(/\bh\("button", \{[^\n]*?\bclass: [`"]([^`"$]+)/g)].map((match) => match[1]);
  const links = [...source.matchAll(/\bclass: [`"]([^`"$]*\blink-button\b[^`"$]*)/g)].map((match) => match[1]);
  return new Set([...buttons, ...links].flatMap((names) => names.split(/\s+/)).filter((name) => name !== "" && !looks.has(name)));
}

export function offCentre(sheet: string, classes: ReadonlySet<string>): string[] {
  return [...sheet.matchAll(/([^{};]+)\{([^{}]*)\}/g)].flatMap(([, selectors, body]) => {
    const vertical = [...body.matchAll(/(?:^|[;\s])(padding(?:-block|-top|-bottom)?):([^;]*)/g)].map((match) => match[2]);
    if (vertical.length === 0 || vertical.some((value) => value.includes("var(--face)"))) return [];
    return selectors.split(",").map((selector) => selector.trim()).filter((selector) => {
      const last = selector.replace(/::?[\w-]+(\([^)]*\))?/g, "").split(/[\s>+~]+/).at(-1) ?? "";
      return !selector.includes("::") && [...last.matchAll(/\.([\w-]+)/g)].some((match) => classes.has(match[1]));
    });
  });
}

test("a button that sets its own vertical padding leaves room for its stepped face, so its label sits in the middle", () => {
  const classes = buttonClasses(sources);
  for (const name of ["ask-open", "send-button", "share-pill", "lightbox-close"]) assert.ok(classes.has(name), `${name} is read from the source`);
  assert.deepEqual(offCentre(css, new Set([...classes].filter((name) => !flat.has(name)))), []);
});

test("the check sees a button whose padding forgets the face, and lets the right form, other elements and inline padding be", () => {
  const classes = new Set(["ask-open"]);
  assert.deepEqual(offCentre(".ask .ask-open { padding: 0 0.625rem; }", classes), [".ask .ask-open"]);
  assert.deepEqual(offCentre(".ask-open { color: red; padding-block: 0; }", classes), [".ask-open"]);
  assert.deepEqual(offCentre(".ask-open { padding: var(--press) 0.625rem calc(var(--face) - var(--press)); }", classes), []);
  assert.deepEqual(offCentre(".ask-open { padding-inline: 1rem; }\n.ask-open span { padding: 0; }", classes), []);
});

test("a button never looks like a link: only menu items and the floor's own things have no face", () => {
  const faceless = [...css.matchAll(/([^{};]+)\{([^{}]*--edge: transparent[^{}]*)\}/g)].map((match) => match[1].trim());
  assert.deepEqual(faceless, [".nav-more-button", ".more-list > :is(button, a)", ".floor-thing"]);
});
