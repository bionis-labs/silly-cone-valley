import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { installPage } from "./testing/pageenv.ts";
import { TestElement } from "./testing/testdom.ts";

const page = installPage();
const { fake } = page;

Object.assign(fake, {
  documentElement: {
    setAttribute: () => {},
    removeAttribute: () => {},
    style: { setProperty: () => {} },
  },
  hidden: false,
});
const fakeWindow = (globalThis as unknown as { window: { location: object } }).window;
Object.assign(fakeWindow, { matchMedia: () => ({ matches: false }) });
Object.assign(globalThis, { location: fakeWindow.location, history: { replaceState: () => {} } });

page.reset({ "/api/v1/hello": () => ({ status: 401, body: { error: { code: "unauthorized", message: "no" } } }) });
const main = new TestElement("main", fake);
main.className = "mobile";
main.setAttribute("id", "mobile");
page.body.append(main);

const entry = readFileSync(new URL("../mobile.html", import.meta.url), "utf8");

test("the entry page is a phone screen with the fixed head", () => {
  assert.match(entry, /<html lang="en" data-mobile>/);
  assert.match(entry, /<meta name="viewport" content="width=device-width, initial-scale=1\.0, viewport-fit=cover">/);
  assert.match(entry, /<meta name="color-scheme" content="light dark">/);
  assert.match(entry, /<script src="\/early\.js"><\/script>/);
  assert.match(entry, /<link rel="stylesheet" href="\/style\.css">/);
  assert.match(entry, /<main class="mobile" id="mobile"/);
  assert.match(entry, /<p id="announce"[^>]*role="status">/);
  assert.match(entry, /<script type="module" src="\/src\/mobile\.ts"><\/script>/);
  assert.doesNotMatch(entry, /style=|<style|<script>[^<]/);
});

test("the build lists the entry", () => {
  assert.match(readFileSync(new URL("../vite.config.ts", import.meta.url), "utf8"), /mobile: join\(import\.meta\.dirname, "mobile\.html"\)/);
});

test("importing the entry mounts into main.mobile, loads no hand and says the session ended with no token", async () => {
  await import("./mobile.ts");
  await page.settle();
  const section = main.find("section")[0];
  assert.ok(section, "a screen section is mounted");
  assert.match(main.textContent, /Session ended\./);
  assert.equal(page.calls.filter((call) => call.path.includes("/hands/")).length, 0);
});

test("the entry imports no hand, notification, intro, dock, drag or hologram module", () => {
  const imports = readFileSync(new URL("./mobile.ts", import.meta.url), "utf8")
    .split("\n")
    .filter((line) => line.startsWith("import "));
  assert.ok(imports.length > 0);
  for (const line of imports) assert.doesNotMatch(line, /pagehand|notif|launchintro|dock|drag|hologram/i);
});

test("the phone styles keep touch targets, the safe area and one spacing mechanism", () => {
  const css = readFileSync(new URL("../public/style.css", import.meta.url), "utf8");
  const phone = css.slice(css.indexOf("html[data-mobile] { --touch"), css.indexOf(".launch-intro {"));
  assert.match(phone, /--touch: 2\.75rem/);
  assert.match(phone, /\.mobile-tab \{[^}]*min-height: 3\.5rem/);
  assert.match(phone, /\.mobile-tabs \{[^}]*env\(safe-area-inset-bottom\)/);
  assert.match(phone, /\.mobile \{[^}]*min-height: 100dvh/);
  assert.match(phone, /\.mobile-talk \.composer, \.mobile-run \.composer \{[^}]*--composer-min: calc\(5\.5rem \+ 2px\)/, "the message box starts three lines tall");
  assert.match(phone, /\.mobile-talk textarea, \.mobile-run textarea \{[^}]*min-height: var\(--composer-min/);
  assert.doesNotMatch(phone, /a\.button/);
  assert.doesNotMatch(phone, /min-height: 100%/);
  assert.doesNotMatch(phone, /\.mobile-screen \{[^}]*gap/);
  assert.doesNotMatch(phone, /style=/);
});

test("the tab bar is drawn over everything that scrolls under it", () => {
  const css = readFileSync(new URL("../public/style.css", import.meta.url), "utf8");
  const layer = (rule: RegExp) => Number(css.match(rule)?.[1]);
  const tabs = layer(/\n\.mobile-tabs \{[^}]*z-index: (\d+)/);
  assert.ok(tabs > layer(/\.ask-option > \.ask-other-text \{[^}]*z-index: (\d+)/), "the Other box of a question");
  assert.ok(tabs > layer(/\n\.lc-bar \{[^}]*z-index: (\d+)/), "the bar of a line comment");
});

test("the notice is a row of its own that takes no room while closed and pushes the screen down while open", () => {
  const css = readFileSync(new URL("../public/style.css", import.meta.url), "utf8");
  assert.match(css, /\.mobile-notice \{[^}]*grid-template-rows: 0fr[^}]*margin-block-end: -1rem/);
  assert.match(css, /\.mobile-notice\[data-open="true"\] \{[^}]*grid-template-rows: 1fr[^}]*margin-block-end: 0/);
  assert.doesNotMatch(css, /\.mobile-notice[^{]*\{[^}]*position: (fixed|absolute)/);
});

test("every screen's title sits in a row as tall as a corner button and has one size, so it never moves with or without a button", () => {
  const css = readFileSync(new URL("../public/style.css", import.meta.url), "utf8");
  assert.match(css, /\.screen-line > h1 \{[^}]*min-height: var\(--touch\)/);
  assert.match(css, /\.mobile-corner \{[^}]*width: var\(--touch\)[^}]*height: var\(--touch\)/);
  assert.doesNotMatch(css, /\.mobile-(talk|run) h1[^{]*\{[^}]*font-size/);
});

test("navigation tabs keep their box when selected, so nothing shifts", () => {
  const css = readFileSync(new URL("../public/style.css", import.meta.url), "utf8");
  for (const selector of [".nav a", ".mobile-tab"]) {
    const rule = css.match(new RegExp(`(?:^|\\n)${selector.replace(".", "\\.")} \\{[^}]*\\}`));
    assert.ok(rule, selector);
    assert.match(rule[0], /border: 1px solid transparent/, selector);
  }
});
