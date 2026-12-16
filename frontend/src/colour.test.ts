import assert from "node:assert/strict";
import { test } from "node:test";

import {
  blue,
  clamp,
  contrast,
  darken,
  derive,
  deriveWithNotes,
  distance,
  fromLch,
  lchOf,
  lighten,
  mix,
  mulberry,
  parseHex,
  presetOf,
  presets,
  readout,
  rgba,
  staticDanger,
  tokenNames,
  type Hex,
  type Theme,
  type TokenName,
} from "./colour.ts";
const hex = (value: string): Hex => {
  const parsed = parseHex(value);
  assert.ok(parsed, value);
  return parsed;
};

const themes: Theme[] = ["night", "day"];

function randomHex(next: () => number): Hex {
  return hex(`#${Array.from({ length: 3 }, () => Math.floor(next() * 256).toString(16).padStart(2, "0")).join("")}`);
}

function failures(primary: Hex, accent: Hex, theme: Theme): string[] {
  return readout(derive(primary, accent, theme), theme)
    .filter((reading) => reading.ratio < reading.min)
    .map((reading) => `${primary} ${accent} ${theme}: ${reading.label} ${reading.ratio.toFixed(2)} < ${reading.min}`);
}

test("a colour is six hex digits with a hash, read in any case and kept in lower case", () => {
  assert.equal(parseHex("#1F6FC9"), "#1f6fc9");
  assert.equal(parseHex(" #3be3ff "), "#3be3ff");
  for (const bad of ["1f6fc9", "#fff", "#1f6fc", "#1f6fc9a", "#12345g", "", "rgb(1,2,3)", null, 7, undefined]) assert.equal(parseHex(bad), null, String(bad));
});

test("a colour read into OKLCH and back comes back as itself", () => {
  const next = mulberry(7);
  for (let i = 0; i < 200; i++) {
    const colour = randomHex(next);
    const { l, c, h } = lchOf(colour);
    assert.ok(distance(fromLch(l, c, h), colour) < 0.004, colour);
  }
  assert.equal(contrast(hex("#ffffff"), hex("#000000")), 21);
  assert.equal(contrast(hex("#777777"), hex("#777777")), 1);
});

test("every preset meets AA in both themes: text 4.5, controls and marks 3", () => {
  assert.deepEqual(presets.map((preset) => preset.name), ["Blue", "Violet", "Purple", "Plain black", "Graphite", "Laguna"]);
  for (const preset of presets) for (const theme of themes) assert.deepEqual(failures(preset.primary, preset.accent, theme), []);
});

test("any pair of colours meets AA in both themes, however pale, dark or loud", () => {
  const next = mulberry(2026);
  const extremes = ["#ffffff", "#000000", "#ffff00", "#00ff00", "#0000ff", "#ff0000", "#808080", "#00ffff", "#ff00ff", "#0a0a0a", "#f5f5f5"].map(hex);
  const pairs: [Hex, Hex][] = extremes.flatMap((primary) => extremes.map((accent): [Hex, Hex] => [primary, accent]));
  for (let i = 0; i < 300; i++) pairs.push([randomHex(next), randomHex(next)]);
  const failed = pairs.flatMap(([primary, accent]) => themes.flatMap((theme) => failures(primary, accent, theme)));
  assert.deepEqual(failed, []);
});

test("every token is a lower-case colour and the same pair always gives the same tokens", () => {
  for (const theme of themes) {
    const tokens = derive(hex("#7c5cff"), hex("#ffb48c"), theme);
    assert.deepEqual(Object.keys(tokens), [...tokenNames]);
    for (const name of tokenNames) assert.equal(parseHex(tokens[name]), tokens[name], name);
    assert.deepEqual(derive(hex("#7c5cff"), hex("#ffb48c"), theme), tokens);
  }
});

const today: Record<Theme, Partial<Record<TokenName, string>>> = {
  day: { bg: "#f3f8fd", surface: "#ffffff", raised: "#ffffff", sunken: "#e7f0f9", hover: "#eaf2fb", selected: "#dbeafa", line: "#c5d4e6", lineStrong: "#748aa6", text: "#0e1f35", text2: "#3b526e", muted: "#566b85", primary: "#1a68bd", primaryFill: "#1f6fc9", onPrimary: "#ffffff" },
  night: { bg: "#070b14", surface: "#0c1222", raised: "#121a2e", sunken: "#070b14", hover: "#1d2846", selected: "#10304a", line: "#212b45", lineStrong: "#5a6992", text: "#e8eeff", text2: "#aab6d8", muted: "#8794ba", accent: "#3be3ff" },
};

test("the Blue preset gives today's colours, within what an eye can tell apart", () => {
  for (const theme of themes) {
    const tokens = derive(blue.primary, blue.accent, theme);
    for (const [name, was] of Object.entries(today[theme]) as [TokenName, string][]) {
      assert.ok(distance(tokens[name], hex(was)) < 0.02, `${theme} ${name}: ${tokens[name]} was ${was}`);
    }
  }
  assert.equal(derive(blue.primary, blue.accent, "night").primaryFill, "#1f6fc9");
  assert.equal(derive(blue.primary, blue.accent, "night").onPrimary, "#ffffff");
});

test("a preset is found by its pair and only by its pair", () => {
  assert.equal(presetOf(hex("#236263"), hex("#e26d2d"))?.name, "Laguna");
  assert.equal(presetOf(hex("#236263"), hex("#3be3ff")), null);
  assert.equal(blue.name, "Blue");
});

test("a colour that had to move to stay readable says so in words", () => {
  assert.deepEqual(deriveWithNotes(blue.primary, blue.accent, "night").notes, []);
  assert.deepEqual(deriveWithNotes(hex("#ffee00"), hex("#3be3ff"), "day").notes, [
    "The button colour is darker than the one you picked, so its label and its edge stay readable.",
    "The accent is darker than the one you picked, so it stands out on every panel.",
  ]);
  assert.deepEqual(deriveWithNotes(hex("#101010"), hex("#000060"), "night").notes, ["The accent is lighter than the one you picked, so it stands out on every panel."]);
});

test("the status colours are not part of the derived tokens", () => {
  for (const status of ["working", "needs", "signal", "warning", "danger", "success", "idle"]) assert.equal(tokenNames.includes(status as TokenName), false);
  assert.deepEqual(staticDanger, { night: "#ff6a4d", day: "#8a0700" });
});
