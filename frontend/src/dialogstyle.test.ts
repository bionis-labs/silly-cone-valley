import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

const css = readFileSync(new URL("../public/style.css", import.meta.url), "utf8").replace(/\/\*[\s\S]*?\*\//g, "");
const rules = [...css.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map((match) => ({ selector: match[1].trim().replace(/\s+/g, " "), body: match[2].trim().replace(/\s+/g, " ") }));
const only = (selector: string) => {
  const found = rules.filter((candidate) => candidate.selector === selector);
  assert.equal(found.length, 1, `${selector} is defined once`);
  return found[0].body;
};
const declaration = (body: string, property: string) => body.match(new RegExp(`(?:^|;| )${property}: ([^;]+)`))?.[1];

test("the confirmation dialog is wide enough for a request, shows the request box without a second frame, and lets the box grow", () => {
  assert.match(declaration(only(".confirm-dialog"), "width") ?? "", /^min\(40rem,/);
  assert.equal(declaration(only(".confirm-dialog"), "border"), "0");
  assert.equal(declaration(only(".confirm-dialog"), "padding"), "0");
  assert.match(declaration(only(".confirm-box"), "max-height") ?? "", /min\(24rem, 50dvh\)/);
  assert.ok(css.indexOf(".confirm-dialog {") > css.indexOf(".move-dialog {"), "the dialog rule comes after the one it narrows");
});

test("code is set in the mono face on the sunken surface for every view", () => {
  const body = only("code");
  assert.equal(declaration(body, "font-family"), "var(--mono)");
  assert.equal(declaration(body, "background"), "var(--sunken)");
  assert.equal(declaration(body, "overflow-wrap"), "anywhere");
});

test("the dock's waiting column has room for a request card's ring and glow inside its own scroller", () => {
  const padding = rules.filter((candidate) => candidate.selector === ".dock-asks").map((candidate) => declaration(candidate.body, "padding")).find((value) => value !== undefined);
  assert.ok(Number.parseFloat(padding ?? "0") >= 0.5);
});

test("the share pane is one flex column in which the file fills what is left, so only the file scrolls", () => {
  assert.equal(declaration(only(".share-pane"), "display"), "flex");
  assert.equal(declaration(only(".share-pane"), "flex-direction"), "column");
  assert.match(only(".share-panel"), /min-height: 0/);
  for (const selector of [".share-pre", ".share-md", ".share-frame"]) assert.match(only(selector), /flex: 1 1 auto/, selector);
  assert.equal(declaration(only(".share-frame"), "height"), "min(26rem, 60dvh)");
  assert.doesNotMatch(only(".share-pre"), /max-height/);
  assert.doesNotMatch(only(".share-md"), /max-height/);
});

test("a popup's close button sticks to the top of the popup's scroller and sits at its end", () => {
  const body = only(".floor-popup-close");
  assert.equal(declaration(body, "position"), "sticky");
  assert.equal(declaration(body, "top"), "-0.25rem");
  assert.equal(declaration(body, "margin-block")?.split(" ")[0], declaration(body, "top"));
  assert.match(declaration(body, "margin-inline") ?? "", /^auto/);
});

test("the share viewer header's actions line up with the title, and the panel's own close hides when the tab strip has its own", () => {
  assert.equal(declaration(only(".ask-panel-head .actions"), "margin-top"), "0");
  assert.equal(declaration(only('.side-pane:not([data-tabs="1"]) .pane-close'), "display"), "none");
});

test("Always allow has a warning treatment of its own and the stop shortcut the danger colour", () => {
  assert.match(only("button.quiet-warning"), /color: var\(--warning\)/);
  assert.equal(declaration(only("button.floor-details-link[data-danger]"), "color"), "var(--danger)");
});

test("the open picture stays inside the safe area, and by exactly today's spacing where there is none", () => {
  const side = (name: string) => `max(1rem, env(safe-area-inset-${name}))`;
  assert.equal(declaration(only(".lightbox-bar"), "padding"), `max(0.75rem, env(safe-area-inset-top)) ${side("right")} 0.75rem ${side("left")}`);
  assert.equal(declaration(only(".lightbox-stage"), "padding"), `0 ${side("right")} ${side("bottom")} ${side("left")}`);
});

test("the page behind the open picture cannot be scrolled", () => {
  assert.equal(declaration(only("html:has(.lightbox[open])"), "overflow"), "hidden");
});

test("the open file's name and size are light in both themes, because the bar is always dark", () => {
  assert.equal(declaration(only(".lightbox-head"), "color"), "#fff");
  assert.equal(declaration(only(".lightbox-head .lightbox-meta"), "color"), "#b9bfd4");
});
