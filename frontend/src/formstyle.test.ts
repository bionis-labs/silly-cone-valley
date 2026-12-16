import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

const css = readFileSync(new URL("../public/style.css", import.meta.url), "utf8");
const squash = (text: string) => text.trim().replace(/\s+/g, " ");
const selectRule = squash(css.match(/\nselect \{([^}]*)\}/)![1]);
const selectAt = css.indexOf("\nselect {");
const rulesNaming = (pattern: RegExp) => [...css.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map((match) => ({ at: match.index, selector: squash(match[1]), body: squash(match[2]) })).filter((rule) => pattern.test(rule.selector));
const forcedColours = squash(css.slice(css.indexOf("@media (forced-colors: active) {"), css.indexOf("\n}\n", css.indexOf("@media (forced-colors: active) {"))));

test("a select draws its own caret: no native arrow, three rows of 2px pixels in the text's colour, 12px in from the right edge and centred on one column, the text padded clear of it", () => {
  assert.match(selectRule, /appearance: none;/);
  assert.doesNotMatch(selectRule, /clip-path/);
  const rows = [...selectRule.matchAll(/linear-gradient\(currentColor, currentColor\) right (\d+)px top (?:calc\(50% ([-+]) (\d+)px\)|50%) \/ (\d+)px 2px no-repeat/g)].map(([, right, sign, shift, width]) => ({ right: Number(right), top: sign === undefined ? 0 : Number(`${sign}${shift}`), width: Number(width) }));
  assert.deepEqual(rows.map((row) => row.width), [10, 6, 2], "a pixel triangle, widest row first");
  assert.deepEqual(rows.map((row) => row.top), [-2, 0, 2], "rows of 2px, one under the other, centred");
  assert.equal(Math.min(...rows.map((row) => row.right)), 12);
  assert.equal(new Set(rows.map((row) => row.right + row.width / 2)).size, 1, "every row is centred on the same column");
  const padding = Number(selectRule.match(/padding-right: ([\d.]+)rem;/)![1]) * 16;
  assert.ok(padding >= Math.max(...rows.map((row) => row.right + row.width)) + 8, `the text stops ${padding}px from the edge, clear of the caret`);
  assert.match(selectRule, /no-repeat, var\(--sunken\);/, "the field keeps its own fill under the caret");
});

test("no other rule gives a select a fill or the native arrow, a disabled select looks and points disabled, and forced colours gets the system's own arrow back", () => {
  const others = rulesNaming(/(^|[\s,>(])select\b(?![-\w])/).filter((rule) => rule.at > selectAt && rule.selector !== "select");
  assert.ok(others.length >= 5);
  for (const rule of others) assert.doesNotMatch(rule.body, /background|appearance/, rule.selector);
  assert.ok(rulesNaming(/select:disabled/).some((rule) => /opacity: 0\.55/.test(rule.body)));
  assert.ok(rulesNaming(/^select:disabled$/).some((rule) => rule.body === "cursor: not-allowed;"));
  assert.match(forcedColours, /select \{ appearance: auto; background-image: none; \}/);
});

test("a colour swatch shows its own colour: the stepped face every button draws is not painted over it", () => {
  const swatch = squash(css.match(/\n\.look-swatch \{([^}]*)\}/)![1]);
  assert.match(swatch, /background-image: none;/);
  assert.match(readFileSync(new URL("./views/lookeditor.ts", import.meta.url), "utf8"), /swatch\.style\.backgroundColor = hex;/);
});
