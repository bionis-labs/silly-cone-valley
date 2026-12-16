import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import {
  accessoryColourShown,
  accessoryFull,
  accessoryGroups,
  canonical,
  choiceSpecs,
  colourKeys,
  colourShown,
  colourSpecs,
  colourStatus,
  describeLook,
  draftOf,
  isDirty,
  lookFieldsets,
  lookOfDraft,
  lookStatus,
  lookWords,
  maxAccessories,
  nextSwatch,
  swatchLabel,
  withAccessory,
  withAccessoryColour,
  withChoice,
  withColour,
  withoutColour,
} from "./lookmodel.ts";
import { showPack } from "./pack.ts";
import { LOOK, type Look } from "./voxel.js";

const goldenUrl = new URL("../../domain/testdata/look_pieces.txt", import.meta.url);
const generatorPath = new URL("../../scripts/look-pieces.mjs", import.meta.url).pathname;

const sky: Look = { skin: "#f0d6c2", hair: "#8fb4d9", style: "long", shirt: "#eef1f8", outfit: "ziphoodie", accent: "#e07a5f", acc: ["headset", "freckles"] };

test("the pieces list the engine validates against is exactly what LOOK in voxel.js can draw", () => {
  const regenerated = execFileSync(process.execPath, [generatorPath], { encoding: "utf8" });
  assert.equal(
    readFileSync(goldenUrl, "utf8"),
    regenerated,
    "domain/testdata/look_pieces.txt is out of date. After changing LOOK in frontend/src/voxel.js run `node scripts/look-pieces.mjs --write`, then add the new ids to the lists at the top of domain/look.go.",
  );
});

test("the page offers every id of the pieces list and no other, grouped as LOOK groups them", () => {
  const golden = readFileSync(goldenUrl, "utf8").trim().split("\n").map((line) => line.split(" "));
  const listed = (kind: string) => golden.filter(([k]) => k === kind).map(([, id]) => id);
  const values = (groups: { options: { value: string }[] }[]) => groups.flatMap((group) => group.options.map((option) => option.value));
  assert.deepEqual(values(choiceSpecs.style.groups), listed("style"));
  assert.deepEqual(values(choiceSpecs.outfit.groups), listed("outfit"));
  assert.deepEqual(values(choiceSpecs.pattern.groups), listed("pattern"));
  assert.deepEqual(values(choiceSpecs.bottom.groups), listed("bottom"));
  assert.deepEqual(values(accessoryGroups), listed("accessory"));
  assert.deepEqual(choiceSpecs.style.groups.map((group) => group.label), ["Short", "Medium", "Long", "Up", "Hats"]);
  assert.deepEqual(accessoryGroups.map((group) => group.label), ["Glasses", "Face", "Extras", "Fun"]);
  assert.equal(String(maxAccessories), listed("max_accessories")[0]);
  assert.ok(!values(accessoryGroups).includes("hoodie") && !values(accessoryGroups).includes("blazer"), "the legacy spellings are not offered");
});

test("every colour field has a palette from the look model and a label", () => {
  assert.deepEqual(colourSpecs.skin.palette, LOOK.skins);
  assert.deepEqual(colourSpecs.hair.palette, LOOK.hairs);
  assert.deepEqual(colourSpecs.hair2.palette, LOOK.hairs);
  assert.deepEqual(colourSpecs.shirt.palette, LOOK.shirts);
  assert.deepEqual(colourSpecs.pants.palette, LOOK.pants);
  assert.deepEqual(colourSpecs.shoes.palette, LOOK.shoes);
  assert.deepEqual(colourSpecs.under.palette, LOOK.unders);
  assert.deepEqual(colourSpecs.accent.palette, LOOK.accents);
  assert.deepEqual(colourSpecs.frame.palette, LOOK.frames);
  assert.deepEqual(colourKeys.filter((key) => !colourSpecs[key].optional), ["skin", "hair", "shirt"]);
  const placed = lookFieldsets.flatMap((set) => set.fields.filter((field) => field.kind === "colour").map((field) => field.key));
  assert.deepEqual([...placed].sort(), [...colourKeys].sort(), "every colour sits in exactly one group");
  assert.ok(colourKeys.every((key) => /^[A-Z].* colour$/.test(colourSpecs[key].label)));
});

test("a swatch is named by its field, its place in the palette and its hex, so the hex is never the only name", () => {
  assert.equal(swatchLabel(colourSpecs.hair, 2), `Hair colour 3 of ${LOOK.hairs.length}, ${LOOK.hairs[2]}`);
  assert.equal(swatchLabel(colourSpecs.skin, 0), `Skin colour 1 of ${LOOK.skins.length}, ${LOOK.skins[0]}`);
  const names = colourKeys.flatMap((key) => colourSpecs[key].palette.map((_, index) => swatchLabel(colourSpecs[key], index)));
  assert.equal(new Set(names).size, names.length, "no two swatches share a name");
});

test("arrow keys, Home and End move through a swatch group and wrap, and every other key is left alone", () => {
  assert.equal(nextSwatch(0, "ArrowRight", 5), 1);
  assert.equal(nextSwatch(4, "ArrowRight", 5), 0);
  assert.equal(nextSwatch(0, "ArrowLeft", 5), 4);
  assert.equal(nextSwatch(2, "ArrowDown", 5), 3);
  assert.equal(nextSwatch(2, "ArrowUp", 5), 1);
  assert.equal(nextSwatch(3, "Home", 5), 0);
  assert.equal(nextSwatch(1, "End", 5), 4);
  assert.equal(nextSwatch(1, "Enter", 5), null);
  assert.equal(nextSwatch(1, "a", 5), null);
});

test("a look becomes a draft and back to the same look, with an outfit, pattern and bottom of the plain kind left out", () => {
  assert.deepEqual(lookOfDraft(draftOf(sky)), sky);
  const explicit: Look = { ...sky, outfit: "tee", pattern: "none", bottom: "pants" };
  assert.deepEqual(canonical(explicit), { skin: sky.skin, hair: sky.hair, style: sky.style, shirt: sky.shirt, accent: sky.accent, acc: sky.acc });
  assert.equal(draftOf(showPack.fallbackLook).choices.outfit, "tee");
  assert.equal(draftOf({ ...sky, outfit: undefined }).choices.outfit, "tee");
});

test("editing a draft changes only what was edited and never the draft it started from", () => {
  const draft = draftOf(sky);
  const edited = withColour(withChoice(draft, "style", "bun"), "hair", "#AABBCC");
  assert.equal(edited.colours.hair, "#aabbcc");
  assert.equal(edited.choices.style, "bun");
  assert.equal(draft.colours.hair, "#8fb4d9");
  assert.equal(draft.choices.style, "long");
  assert.deepEqual(edited.acc, draft.acc);
});

test("an optional colour can be set and cleared, and until it is set the figure's own default is what the picker shows", () => {
  const draft = draftOf({ ...sky, hair: "#112233" });
  assert.equal(colourStatus(draft, "pants"), "Not set.");
  assert.equal(colourShown(draft, "pants"), LOOK.defaults.pants);
  assert.equal(colourShown(draft, "beard"), "#112233", "a beard follows the hair until it is set");
  assert.equal(colourShown(draft, "hair2"), "#112233");
  const set = withColour(draft, "pants", "#2b4a6a");
  assert.equal(colourStatus(set, "pants"), "#2b4a6a");
  assert.equal(lookOfDraft(set).pants, "#2b4a6a");
  const cleared = withoutColour(set, "pants");
  assert.equal(lookOfDraft(cleared).pants, undefined);
  assert.ok(!("pants" in lookOfDraft(cleared)));
});

test("accessories are ticked and unticked, never twice, and never past the most the engine allows", () => {
  let draft = draftOf({ ...sky, acc: [] });
  for (const group of accessoryGroups) for (const option of group.options) draft = withAccessory(draft, option.value, true);
  assert.equal(draft.acc.length, maxAccessories);
  assert.equal(accessoryFull(draft), true);
  const same = withAccessory(draft, draft.acc[0], true);
  assert.deepEqual(same.acc, draft.acc);
  const fewer = withAccessory(draft, draft.acc[0], false);
  assert.equal(fewer.acc.length, maxAccessories - 1);
  assert.equal(accessoryFull(fewer), false);
});

test("the order accessories were ticked in is not a change: they are kept in the pieces list order", () => {
  const draft = draftOf({ ...sky, acc: ["glasses", "headset", "freckles"] });
  const untickedAndTickedAgain = withAccessory(withAccessory(draft, "glasses", false), "glasses", true);

  assert.deepEqual(untickedAndTickedAgain.acc, ["glasses", "headset", "freckles"]);
  assert.equal(isDirty(untickedAndTickedAgain, { ...sky, acc: ["glasses", "headset", "freckles"] }), false);
  assert.equal(isDirty(draftOf({ ...sky, acc: ["freckles", "glasses", "headset"] }), { ...sky, acc: ["glasses", "headset", "freckles"] }), false);
  assert.deepEqual(lookOfDraft(withAccessory(draftOf({ ...sky, acc: [] }), "freckles", true)).acc, ["freckles"]);
  assert.deepEqual(lookOfDraft(withAccessory(withAccessory(draftOf({ ...sky, acc: [] }), "freckles", true), "glasses", true)).acc, ["glasses", "freckles"]);
});

test("a draft is dirty only when its look differs from the one it is measured against", () => {
  const draft = draftOf(sky);
  assert.equal(isDirty(draft, sky), false);
  assert.equal(isDirty(draft, { ...sky, outfit: "ziphoodie", pattern: "none" }), false, "an explicit plain pattern is the same look");
  assert.equal(isDirty(withChoice(draft, "pattern", "plaid"), sky), true);
  assert.equal(isDirty(withAccessory(draft, "watch", true), sky), true);
  assert.equal(isDirty(withColour(draft, "skin", sky.skin), sky), false);
});

test("the status says in words whether there are unsaved changes, whether a look is saved and whether it can be cleared", () => {
  const words = lookWords(true);
  const draft = draftOf(showPack.fallbackLook);
  assert.deepEqual(lookStatus(draft, undefined, showPack.fallbackLook, words), { dirty: false, canSave: false, canClear: false, text: "Using the plain look. Change a piece to give it its own." });
  const changed = withChoice(draft, "style", "bun");
  assert.deepEqual(lookStatus(changed, undefined, showPack.fallbackLook, words), { dirty: true, canSave: true, canClear: false, text: "Unsaved changes." });
  assert.deepEqual(lookStatus(draftOf(sky), sky, sky, words), { dirty: false, canSave: false, canClear: true, text: "Saved." });
  assert.deepEqual(lookStatus(withChoice(draftOf(sky), "style", "bun"), sky, sky, words), { dirty: true, canSave: true, canClear: true, text: "Unsaved changes." });
});

test("for a person of the show the words say the show's look and the way back to it, and the custom words keep their old sentences", () => {
  const show = lookWords(false);
  const own = lookWords(true);
  const richard = showPack.looks.richard;
  assert.equal(show.clear, "Use the show's look");
  assert.equal(own.clear, "Use the plain look");
  assert.deepEqual(lookStatus(draftOf(richard), undefined, richard, show), { dirty: false, canSave: false, canClear: false, text: "Using the show's look. Change a piece to give them their own." });
  assert.deepEqual(lookStatus(draftOf(sky), sky, richard, show), { dirty: true, canSave: true, canClear: true, text: "Unsaved changes." });
  assert.deepEqual(lookStatus(draftOf(sky), sky, sky, show), { dirty: false, canSave: false, canClear: true, text: "Using the look you gave them. Use the show's look to go back." });
  assert.equal(show.back, "Using the show's look.");
  assert.equal(show.cleared("Richard"), "Richard is back to the show's look.");
  assert.equal(own.cleared("Celeste"), "Celeste now has the plain look.");
  assert.doesNotMatch(JSON.stringify([show.clear, show.unset, show.back, show.set]), /plain/);
});

test("every look the pack gives a persona opens in the editor as it is: every piece is one the pickers have, nothing is dirty, and what is saved from it is a valid look", () => {
  const choiceIds = (key: "style" | "outfit" | "pattern" | "bottom") => choiceSpecs[key].groups.flatMap((group) => group.options.map((option) => option.value));
  const accessories = accessoryGroups.flatMap((group) => group.options.map((option) => option.value));
  for (const [id, look] of Object.entries(showPack.looks)) {
    assert.ok(choiceIds("style").includes(look.style), `${id} style ${look.style}`);
    for (const key of ["outfit", "pattern", "bottom"] as const) if (look[key] !== undefined) assert.ok(choiceIds(key).includes(look[key]), `${id} ${key} ${look[key]}`);
    for (const piece of look.acc) assert.ok(accessories.includes(piece), `${id} accessory ${piece}`);
    assert.ok(look.acc.length <= maxAccessories, id);
    assert.equal(isDirty(draftOf(look), look), false, `${id} is not a change`);
    assert.deepEqual(draftOf(look).acc, [...look.acc].sort((x, y) => accessories.indexOf(x) - accessories.indexOf(y)), id);
    assert.equal(lookOfDraft(draftOf(look)).style, look.style, id);
  }
});

test("a stored look with a piece this version does not have opens with pieces the pickers know, drawn the way the figure draws an unknown piece", () => {
  const stale: Look = { ...sky, style: "pompom", outfit: "tuxedo", pattern: "dots", bottom: "kilt", acc: ["jetpack", "headset"] };

  const draft = draftOf(stale);

  assert.deepEqual(draft.choices, { style: "bald", outfit: "tee", pattern: "none", bottom: "pants", hairSplit: "fb", beardSplit: "lr" });
  assert.deepEqual(draft.acc, ["headset"]);
  assert.equal(lookOfDraft(draft).outfit, undefined, "an unknown outfit is not sent back");
  assert.equal(describeLook(lookOfDraft(draft)).includes("tuxedo"), false);
});

test("a look is described in words for a screen reader, with its pieces by name and its accessories listed", () => {
  assert.equal(describeLook(sky), "Long hair; outfit Zip hoodie, open; pattern Plain; bottom Trousers; skin #f0d6c2, hair #8fb4d9, shirt #eef1f8; accessories Headset, Freckles.");
  assert.match(describeLook({ ...sky, acc: [] }), /no accessories\.$/);
});

test("a second hair colour and a split are kept in the look only when both are set, and the front and back split is the default that is never written", () => {
  const base = draftOf(sky);
  assert.equal(lookOfDraft(withChoice(base, "hairSplit", "lr")).hair_split, undefined, "no second colour, no split");
  const two = withColour(withChoice(base, "hairSplit", "lr"), "hair2", "#2f5d9a");
  assert.equal(lookOfDraft(two).hair_split, "lr");
  assert.equal(lookOfDraft(withChoice(two, "hairSplit", "fb")).hair_split, undefined);
  assert.equal(draftOf(lookOfDraft(two)).choices.hairSplit, "lr");
  const beard = withColour(withChoice(withColour(base, "beard", "#3a2a22"), "beardSplit", "mixed"), "beard2", "#e8e8ee");
  assert.deepEqual([lookOfDraft(beard).beard2, lookOfDraft(beard).beard_split], ["#e8e8ee", "mixed"]);
});

test("an accessory can have its own colour while it is on, which shows the default until chosen and goes when the accessory goes", () => {
  const on = withAccessory(draftOf({ ...sky, acc: [] }), "scarf", true);
  assert.equal(accessoryColourShown(on, "scarf"), colourShown(on, "accent"));
  assert.equal(lookOfDraft(on).acc_colours, undefined);
  const coloured = withAccessoryColour(on, "scarf", "#AABBCC");
  assert.equal(accessoryColourShown(coloured, "scarf"), "#aabbcc");
  assert.deepEqual(lookOfDraft(coloured).acc_colours, { scarf: "#aabbcc" });
  assert.equal(withAccessoryColour(on, "freckles", "#aabbcc"), on, "a piece with no colour of its own takes none");
  assert.equal(withAccessoryColour(draftOf({ ...sky, acc: [] }), "scarf", "#aabbcc").accColours.scarf, undefined, "an accessory that is off takes none");
  assert.equal(lookOfDraft(withAccessory(coloured, "scarf", false)).acc_colours, undefined);
  assert.equal(accessoryColourShown(withAccessory(draftOf({ ...sky, acc: [] }), "catears", true), "catears"), sky.hair, "ears follow the hair");
});
