import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

const css = readFileSync(new URL("../public/style.css", import.meta.url), "utf8").replace(/\/\*[\s\S]*?\*\//g, "");

type Rule = { media: string; selector: string; body: string };

const squash = (text: string) => text.trim().replace(/\s+/g, " ");

function rulesOf(text: string, media = ""): Rule[] {
  const found: Rule[] = [];
  let at = 0;
  while (at < text.length) {
    const open = text.indexOf("{", at);
    if (open < 0) break;
    let depth = 0;
    let end = open;
    for (; end < text.length; end++) {
      if (text[end] === "{") depth++;
      if (text[end] === "}" && --depth === 0) break;
    }
    const selector = squash(text.slice(at, open));
    const body = text.slice(open + 1, end);
    if (selector.startsWith("@media")) found.push(...rulesOf(body, selector));
    else found.push({ media, selector, body: squash(body) });
    at = end + 1;
  }
  return found;
}

const rules = rulesOf(css);
const handScope = /:root\[data-hands="on"\]|\.floor-stage\[data-hand="on"\]/;

test("the system cursor is hidden only while a hand is drawn: every cursor: none is scoped to the page's or the map's hand being on", () => {
  const hiding = rules.filter((rule) => /cursor: none/.test(rule.body));
  assert.ok(hiding.length >= 2);
  for (const rule of hiding) for (const part of rule.selector.split(",")) assert.match(part, handScope, `${rule.selector} hides the cursor without a hand`);
});

test("with the page's hand on, the root, every element and a dialog's backdrop hide the system cursor, outside forced colours", () => {
  const page = rules.filter((rule) => rule.selector.includes(':root[data-hands="on"]') && !rule.selector.includes("data-hand-flip"));
  assert.equal(page.length, 1);
  assert.deepEqual(
    page[0].selector.split(",").map((part) => part.trim()),
    [':root[data-hands="on"]', ':root[data-hands="on"] *', ':root[data-hands="on"] ::backdrop'],
  );
  assert.equal(page[0].body, "cursor: none !important;");
  assert.equal(page[0].media, "@media not (forced-colors: active)", "forced colours keep the system cursor");
});

test("the flip twin hides the system cursor with a transparent image so a changed value makes the webview apply it again", () => {
  const twin = rules.filter((rule) => rule.selector.includes('data-hand-flip="b"'));
  assert.equal(twin.length, 2);
  for (const rule of twin) assert.ok(rule.body.includes("data:image/gif") && rule.body.includes("none !important"));
  assert.equal(twin.find((rule) => rule.selector.includes(':root[data-hands="on"]'))!.media, "@media not (forced-colors: active)");
});

test("the hand is a fixed 96 px overlay that never takes a pointer, drawn pixelated, never animated, and gone under forced colours", () => {
  const hand = rules.filter((rule) => rule.selector === ".page-hand");
  const base = hand.find((rule) => rule.media === "")!.body;
  for (const declaration of ["position: fixed;", "width: 96px;", "height: 96px;", "pointer-events: none;", "image-rendering: pixelated;", "inset: 0 auto auto 0;"]) assert.ok(base.includes(declaration), declaration);
  assert.doesNotMatch(hand.map((rule) => rule.body).join(" "), /transition|animation/);
  assert.equal(hand.find((rule) => rule.media === "@media (forced-colors: active)")?.body, "display: none !important;");
});

test("text fields, selects and disabled controls keep the cursors the stylesheet gives them, since the page turns its hand off over them", () => {
  const formRules = rules.filter((rule) => rule.selector.split(",").some((part) => /(^|\s)(input|textarea|select)\b|:disabled|aria-disabled/.test(part)) && /cursor:/.test(rule.body));
  assert.ok(formRules.some((rule) => rule.selector === "select:disabled" && rule.body.includes("cursor: not-allowed")));
  assert.ok(formRules.some((rule) => rule.selector.includes("button:disabled") && rule.body.includes("cursor: not-allowed")));
  for (const rule of formRules) assert.doesNotMatch(rule.body, /cursor: none/, rule.selector);
});
