import assert from "node:assert/strict";
import { test } from "node:test";

import type { Persona } from "../api.ts";
import { maxAccessories } from "../lookmodel.ts";
import { showPack } from "../pack.ts";
import { withCanvases } from "../testing/canvas.ts";
import { installPage } from "../testing/pageenv.ts";
import { chooseChip, chosenOf, isPressed, pressChip } from "../testing/lookkit.ts";
import { TestElement } from "../testing/testdom.ts";
import { LOOK, type Look } from "../voxel.js";
import { createLookEditor, ownerLook, personaLook } from "./lookeditor.ts";

const page = installPage();
const { fake, region } = page;

type Control = TestElement & { value: string; disabled: boolean; checked: boolean };
type Answer = { status: number; body: unknown };

const celeste: Persona = { id: "celeste", name: "Celeste", role: "pm", custom: true };
const richard: Persona = { id: "richard", name: "Richard", role: "architect" };
const sky: Look = { skin: "#f0d6c2", hair: "#8fb4d9", style: "long", shirt: "#eef1f8", outfit: "ziphoodie", acc: ["headset"] };

const ok = (look: Look | null): Answer => ({ status: 200, body: { accepted: true, result: { ...celeste, brief: "", ...(look === null ? {} : { look }) } } });

function open(persona: Persona = celeste, answer: () => Answer = () => ok(sky)) {
  page.reset({ "/api/v1/commands": answer });
  const saved: (Look | null)[] = [];
  const ended: unknown[] = [];
  let focused = 0;
  const editor = createLookEditor(personaLook(persona), { onSaved: (look) => void saved.push(look), onEnded: (error) => void ended.push(error), afterSave: () => void focused++ });
  const root = editor.node as unknown as TestElement;
  return { editor, root, saved, ended, focused: () => focused };
}

const part = (root: TestElement, id: string) => root.byId(id) as Control;
const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, unknown> });
const choose = (root: TestElement, id: string, value: string) => chooseChip(root, id.replace("look-", ""), value);
const pick = (root: TestElement, id: string, hex: string) => {
  part(root, id).value = hex;
  part(root, id).fire("input");
};
const tick = (root: TestElement, id: string, on: boolean) => pressChip(root, id, on);
const imageOf = (root: TestElement) => root.find("img")[0].getAttribute("src");

test("each piece list is a labelled chip group: style grouped as the look model groups it, the others flat, accessories as toggle chips", () => {
  const { root } = open();
  const chipsOf = (key: string) => part(root, `look-${key}`).find("button");

  for (const id of ["look-style", "look-outfit", "look-pattern", "look-bottom"]) {
    assert.equal(part(root, id).getAttribute("role"), "radiogroup", id);
    assert.ok(part(root, id).getAttribute("aria-labelledby"), `${id} has a label`);
  }
  assert.deepEqual(part(root, "look-style").find("span").filter((node) => node.className === "look-chip-label").map((node) => node.textContent), ["Short", "Medium", "Long", "Up", "Hats"]);
  assert.equal(chipsOf("style").length, LOOK.styles.length);
  assert.deepEqual(chipsOf("outfit").map((chip) => chip.getAttribute("id")), LOOK.outfits.map(([id]) => `look-outfit-${id}`));
  assert.equal(part(root, "look-pattern").find("span").filter((node) => node.className === "look-chip-label").length, 0);
  assert.deepEqual(chipsOf("bottom").map((chip) => chip.textContent), ["Trousers", "Shorts", "Skirt", "Mini skirt"]);
  const toggles = root.find("button").filter((button) => (button.getAttribute("id") ?? "").startsWith("look-acc-"));
  assert.equal(toggles.length, LOOK.glasses.length + LOOK.faces.length + LOOK.extras.length + LOOK.fun.length);
  assert.ok(toggles.every((chip) => chip.getAttribute("aria-pressed") !== null), "every accessory chip says whether it is on");
});

test("every colour has a native colour input, a label and its swatches, and each swatch is named by field, place and hex", () => {
  const { root } = open();

  const fields: [string, string, string[]][] = [
    ["skin", "Skin colour", LOOK.skins],
    ["hair", "Hair colour", LOOK.hairs],
    ["hair2", "Second hair colour", LOOK.hairs],
    ["beard", "Beard colour", LOOK.hairs],
    ["shirt", "Shirt colour", LOOK.shirts],
    ["accent", "Accent colour", LOOK.accents],
    ["under", "Under-layer colour", LOOK.unders],
    ["pants", "Trousers colour", LOOK.pants],
    ["shoes", "Shoe colour", LOOK.shoes],
    ["frame", "Frame colour", LOOK.frames],
  ];
  for (const [key, label, palette] of fields) {
    assert.equal(part(root, `look-${key}`).getAttribute("type"), "color");
    assert.equal(root.find("label").find((candidate) => candidate.getAttribute("for") === `look-${key}`)!.textContent, label);
    const swatches = root.find("button").filter((button) => button.id.startsWith(`look-${key}-swatch-`));
    assert.equal(swatches.length, palette.length, label);
    assert.equal(swatches[2].getAttribute("aria-label"), `${label} 3 of ${palette.length}, ${palette[2]}`);
    assert.equal(swatches[2].style.backgroundColor, palette[2]);
    assert.ok(swatches.every((swatch) => swatch.getAttribute("type") === "button"));
  }
});

test("a swatch group is one tab stop that arrow keys move through, and the chosen swatch is pressed", () => {
  const { root } = open({ ...celeste, look: sky });
  const swatch = (key: string, index: number) => part(root, `look-${key}-swatch-${index}`);
  const stops = (key: string) => root.find("button").filter((button) => button.id.startsWith(`look-${key}-swatch-`) && button.getAttribute("tabindex") === "0");

  assert.equal(stops("hair").length, 1, "one tab stop in a group");
  assert.equal(stops("hair")[0].id, "look-hair-swatch-0");
  swatch("hair", 0).fire("keydown", { key: "ArrowRight" });
  assert.equal(fake.activeElement, swatch("hair", 1));
  swatch("hair", 1).fire("keydown", { key: "End" });
  assert.equal(fake.activeElement, swatch("hair", LOOK.hairs.length - 1));
  swatch("hair", LOOK.hairs.length - 1).fire("keydown", { key: "ArrowRight" });
  assert.equal(fake.activeElement, swatch("hair", 0), "wraps");
  const event = swatch("hair", 0).fire("keydown", { key: "a" });
  assert.equal(event.defaultPrevented, false, "other keys are left alone");

  swatch("hair", 4).fire("click");
  assert.equal(swatch("hair", 4).getAttribute("aria-pressed"), "true");
  assert.equal(swatch("hair", 0).getAttribute("aria-pressed"), "false");
  assert.equal(stops("hair")[0].id, "look-hair-swatch-4", "the tab stop follows the choice");
  assert.equal(part(root, "look-hair").value, LOOK.hairs[4]);
  assert.equal(part(root, "look-hair-value").textContent, LOOK.hairs[4]);
});

test("moving through a swatch group with the keys moves the tab stop with the focus, before anything is chosen", () => {
  const { root } = open({ ...celeste, look: sky });
  const swatch = (index: number) => part(root, `look-shoes-swatch-${index}`);
  const stops = () => root.find("button").filter((button) => button.id.startsWith("look-shoes-swatch-") && button.getAttribute("tabindex") === "0").map((button) => button.id);

  assert.deepEqual(stops(), ["look-shoes-swatch-0"]);
  swatch(0).fire("keydown", { key: "ArrowRight" });
  assert.deepEqual(stops(), ["look-shoes-swatch-1"], "the old stop is off and the new one on");
  swatch(1).fire("keydown", { key: "ArrowRight" });
  assert.deepEqual(stops(), ["look-shoes-swatch-2"]);
  assert.equal(fake.activeElement, swatch(2));
  swatch(2).fire("keydown", { key: "Home" });
  assert.deepEqual(stops(), ["look-shoes-swatch-0"]);
});

test("a persona with no look starts from the plain look it is drawn with, and nothing can be saved yet", () => {
  const { root } = open();

  assert.equal(chosenOf(root, "style"), showPack.fallbackLook.style);
  assert.equal(part(root, "look-skin").value, showPack.fallbackLook.skin);
  assert.equal(part(root, "look-status").textContent, "Using the plain look. Change a piece to give it its own.");
  assert.equal(part(root, "look-save").disabled, true);
  assert.equal(part(root, "look-clear").disabled, true);
  assert.equal(part(root, "look-status").getAttribute("role"), "status");
});

test("a saved look fills the pickers, and an optional colour that is not set says so and cannot be cleared", () => {
  const { root } = open({ ...celeste, look: { ...sky, accent: "#e07a5f" } });

  assert.equal(part(root, "look-hair").value, "#8fb4d9");
  assert.equal(chosenOf(root, "style"), "long");
  assert.equal(chosenOf(root, "outfit"), "ziphoodie");
  assert.equal((part(root, "look-acc-headset").getAttribute("aria-pressed") === "true"), true);
  assert.equal((part(root, "look-acc-freckles").getAttribute("aria-pressed") === "true"), false);
  assert.equal(part(root, "look-accent-value").textContent, "#e07a5f");
  assert.equal(part(root, "look-accent-clear").disabled, false);
  assert.equal(part(root, "look-pants-value").textContent, "Not set.");
  assert.equal(part(root, "look-pants-clear").disabled, true);
  assert.equal(part(root, "look-pants-clear").getAttribute("aria-label"), "Clear trousers colour");
  assert.equal(part(root, "look-status").textContent, "Saved.");
  assert.equal(part(root, "look-clear").disabled, false);
});

test("every change redraws the live figure and updates its text alternative, and the figure is a labelled image", () => {
  const restore = withCanvases(fake);
  const { root } = open({ ...celeste, look: sky });
  const figure = root.find("div").find((node) => node.className === "look-preview-figure")!;
  const first = imageOf(root);

  assert.equal(figure.getAttribute("role"), "img");
  assert.match(figure.getAttribute("aria-label")!, /^Celeste's look as you have it now: Long hair; outfit Zip hoodie, open; /);
  assert.match(first!, /^data:image\/png/);
  choose(root, "look-style", "bun");
  const second = imageOf(root);
  pick(root, "look-shirt", "#123456");
  const third = imageOf(root);
  tick(root, "freckles", true);
  const fourth = imageOf(root);
  restore();

  assert.equal(new Set([first, second, third, fourth]).size, 4, "each change is a new drawing");
  assert.match(figure.getAttribute("aria-label")!, /Bun hair/);
  assert.match(figure.getAttribute("aria-label")!, /shirt #123456/);
  assert.match(figure.getAttribute("aria-label")!, /accessories Headset, Freckles\.$/);
  assert.equal(root.find("img").length, 1, "one figure, replaced and not added to");
});

test("changing a piece shows the unsaved state in words and turns Save on, and changing it back turns both off", () => {
  const { root } = open({ ...celeste, look: sky });

  choose(root, "look-style", "bun");

  assert.equal(part(root, "look-status").textContent, "Unsaved changes.");
  assert.equal(part(root, "look-save").disabled, false);
  choose(root, "look-style", "long");
  assert.equal(part(root, "look-status").textContent, "Saved.");
  assert.equal(part(root, "look-save").disabled, true);
});

test("Save sends the look as the model holds it, the engine's answer replaces the draft, the result is announced and focus goes to the heading", async () => {
  const kept: Look = { ...sky, style: "bun", hair: "#aabbcc" };
  const { root, saved, focused } = open({ ...celeste, look: sky }, () => ok(kept));
  choose(root, "look-style", "bun");
  pick(root, "look-hair", "#AABBCC");

  part(root, "look-save").fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.set_look", payload: { persona_id: "celeste", look: kept } }]);
  assert.deepEqual(saved, [kept]);
  assert.equal(part(root, "look-status").textContent, "Saved.");
  assert.equal(region.textContent, "Saved the look for Celeste.");
  assert.equal(part(root, "look-save").disabled, true);
  assert.equal(focused(), 1);
});

test("a first look is sent for a persona that had none", async () => {
  const { root, saved } = open(celeste, () => ok(sky));
  choose(root, "look-style", "long");
  pick(root, "look-shirt", "#eef1f8");

  part(root, "look-save").fire("click");
  await page.settle();

  const [command] = sent();
  assert.equal(command.type, "persona.set_look");
  assert.equal((command.payload.look as Look).style, "long");
  assert.equal((command.payload.look as Look).shirt, "#eef1f8");
  assert.deepEqual(saved, [sky]);
  assert.equal(part(root, "look-clear").disabled, false, "now there is a look to clear");
});

test("an optional colour that is cleared is left out of the look that is sent", async () => {
  const { root } = open({ ...celeste, look: { ...sky, accent: "#e07a5f", pants: "#2b4a6a" } });

  part(root, "look-accent-clear").fire("click");
  part(root, "look-save").fire("click");
  await page.settle();

  const look = sent()[0].payload.look as Look;
  assert.equal("accent" in look, false);
  assert.equal(look.pants, "#2b4a6a");
  assert.equal(fake.activeElement, part(root, "look-accent"), "focus stays with the field that was cleared");
});

test("Use the plain look clears it, goes back to the plain figure, announces it and tells the page", async () => {
  const { root, saved, focused } = open({ ...celeste, look: sky }, () => ok(null));
  choose(root, "look-style", "bun");

  part(root, "look-clear").fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.set_look", payload: { persona_id: "celeste", look: null } }]);
  assert.deepEqual(saved, [null]);
  assert.equal(chosenOf(root, "style"), showPack.fallbackLook.style);
  assert.equal(part(root, "look-status").textContent, "Using the plain look.");
  assert.equal(region.textContent, "Celeste now has the plain look.");
  assert.equal(part(root, "look-clear").disabled, true);
  assert.equal(focused(), 1);
});

test("a refused save shows the engine's sentence in an alert, keeps the draft and the button, and says it was not saved", async () => {
  const refusal = () => ({ status: 400, body: { error: { code: "invalid", message: "look: Hair colour must look like #aabbcc.", field: "look" } } });
  const { root, saved, focused } = open({ ...celeste, look: sky }, refusal);
  choose(root, "look-style", "bun");

  part(root, "look-save").fire("click");
  await page.settle();

  assert.equal(part(root, "look-problem").textContent, "Hair colour must look like #aabbcc.");
  assert.equal(part(root, "look-problem").getAttribute("role"), "alert");
  assert.equal(part(root, "look-problem").hidden, false);
  assert.equal(part(root, "look-status").textContent, "Not saved.");
  assert.equal(chosenOf(root, "style"), "bun");
  assert.equal(part(root, "look-save").disabled, false);
  assert.deepEqual(saved, []);
  assert.equal(focused(), 0);
  assert.equal(fake.activeElement, part(root, "look-save"), "focus is back on the button that was pressed");
  choose(root, "look-style", "long");
  assert.equal(part(root, "look-problem").hidden, true, "the next change clears the problem");
});

test("a conflict sentence from the engine is shown as it is", async () => {
  const { root } = open({ ...celeste, look: sky }, () => ({ status: 409, body: { error: { code: "conflict", message: "Another look is being saved. Try again in a moment." } } }));
  choose(root, "look-style", "bun");

  part(root, "look-save").fire("click");
  await page.settle();

  assert.equal(part(root, "look-problem").textContent, "Another look is being saved. Try again in a moment.");
});

test("a save cannot be sent twice while one is in flight", async () => {
  let release: () => void = () => {};
  const { root } = open({ ...celeste, look: sky });
  page.gate = new Promise<void>((resolve) => void (release = resolve));
  choose(root, "look-style", "bun");

  part(root, "look-save").fire("click");
  part(root, "look-save").fire("click");
  assert.equal(part(root, "look-save").disabled, true);
  assert.equal(part(root, "look-status").textContent, "Saving.");
  release();
  await page.settle();

  assert.equal(sent().length, 1);
});

test("a session that ended while saving is handed to the page", async () => {
  const { root, ended } = open({ ...celeste, look: sky }, () => ({ status: 401, body: { error: { code: "unauthenticated", message: "Your session ended." } } }));
  choose(root, "look-style", "bun");

  part(root, "look-save").fire("click");
  await page.settle();

  assert.equal(ended.length, 1);
});

test("accessories stop at the most the engine allows, say why, and come back when one is unticked", () => {
  const { root } = open({ ...celeste, look: { ...sky, acc: [] } });
  const ids = [...LOOK.glasses, ...LOOK.faces, ...LOOK.extras].map(([id]) => id);

  for (const id of ids.slice(0, maxAccessories)) tick(root, id, true);

  assert.equal(part(root, "look-acc-count").textContent, `${maxAccessories} of ${maxAccessories} accessories. You can pick up to ${maxAccessories}. Untick one to pick another.`);
  assert.equal(part(root, `look-acc-${ids[maxAccessories]}`).disabled, true);
  assert.equal(part(root, `look-acc-${ids[0]}`).disabled, false, "a ticked box can always be unticked");
  tick(root, ids[0], false);
  assert.equal(part(root, `look-acc-${ids[maxAccessories]}`).disabled, false);
  assert.equal(part(root, "look-acc-count").textContent, `${maxAccessories - 1} of ${maxAccessories} accessories`);
});

test("each accessory chip is described by the count, which is a polite live region, so the greyed-out state at the maximum is announced", () => {
  const { root } = open({ ...celeste, look: { ...sky, acc: [] } });
  const chips = root.find("button").filter((button) => (button.getAttribute("id") ?? "").startsWith("look-acc-"));

  assert.ok(chips.every((chip) => chip.getAttribute("aria-describedby") === "look-acc-count"));
  assert.equal(part(root, "look-acc-count").getAttribute("aria-live"), "polite");
});

test("unticking and ticking an accessory again is not a change, and an order of ticking is not one either", () => {
  const { root } = open({ ...celeste, look: { ...sky, acc: ["glasses", "headset"] } });

  tick(root, "glasses", false);
  assert.equal(part(root, "look-status").textContent, "Unsaved changes.");
  tick(root, "glasses", true);

  assert.equal(part(root, "look-status").textContent, "Saved.");
  assert.equal(part(root, "look-save").disabled, true);
});

test("a look saved from elsewhere replaces a clean draft, and leaves one with unsaved changes alone", () => {
  const { editor, root } = open({ ...celeste, look: sky });

  editor.setSubject(personaLook({ ...celeste, look: { ...sky, style: "bun" } }));
  assert.equal(chosenOf(root, "style"), "bun");
  assert.equal(part(root, "look-status").textContent, "Saved.");

  choose(root, "look-style", "bob");
  editor.setSubject(personaLook({ ...celeste, look: { ...sky, style: "afro" } }));
  assert.equal(chosenOf(root, "style"), "bob");
  assert.equal(part(root, "look-status").textContent, "Unsaved changes.");
});

test("a rename follows into the labels and the text alternative", () => {
  const { editor, root } = open({ ...celeste, look: sky });

  editor.setSubject(personaLook({ ...celeste, name: "Celeste B.", look: sky }));

  assert.match(root.find("div").find((node) => node.className === "look-preview-figure")!.getAttribute("aria-label")!, /^Celeste B\.'s look/);
});

test("a closed editor ignores a save that finishes after it", async () => {
  const opened = open({ ...celeste, look: sky });
  choose(opened.root, "look-style", "bun");

  part(opened.root, "look-save").fire("click");
  opened.editor.close();
  await page.settle();

  assert.deepEqual(opened.saved, []);
  assert.equal(region.textContent, "");
});

const dressedRichard = (): Look => ({ ...showPack.looks.richard, style: "bun", outfit: "blazer" });
const okFor = (persona: Persona, look: Look | null): Answer => ({ status: 200, body: { accepted: true, result: { ...persona, brief: "", ...(look === null ? {} : { look }) } } });

test("a person of the show starts from the show's look, so the owner edits what they see, and nothing can be saved or cleared yet", () => {
  const { root } = open(richard);
  const pack = showPack.looks.richard;

  assert.equal(chosenOf(root, "style"), pack.style);
  assert.equal(part(root, "look-skin").value, pack.skin);
  assert.equal(part(root, "look-hair").value, pack.hair);
  assert.equal(part(root, "look-shirt").value, pack.shirt);
  assert.equal(chosenOf(root, "outfit"), pack.outfit ?? "tee");
  for (const id of LOOK.glasses.concat(LOOK.faces, LOOK.extras, LOOK.fun).map(([piece]) => piece)) assert.equal((part(root, `look-acc-${id}`).getAttribute("aria-pressed") === "true"), pack.acc.includes(id), id);
  assert.equal(part(root, "look-status").textContent, "Using the show's look. Change a piece to give them their own.");
  assert.equal(part(root, "look-clear").textContent, "Use the show's look");
  assert.equal(part(root, "look-save").disabled, true);
  assert.equal(part(root, "look-clear").disabled, true);
});

test("every person of the show opens from their own look and not from the plain one", () => {
  for (const id of Object.keys(showPack.looks)) {
    const { root } = open({ id, name: id, role: "builder" });
    assert.equal(chosenOf(root, "style"), showPack.looks[id].style, id);
    assert.equal(part(root, "look-skin").value, showPack.looks[id].skin, id);
    assert.equal(part(root, "look-save").disabled, true, id);
  }
});

test("a person of the show who has an override of their own opens from it, says it is the owner's look and can go back to the show's", () => {
  const { root } = open({ ...richard, look: dressedRichard() });

  assert.equal(chosenOf(root, "style"), "bun");
  assert.equal(chosenOf(root, "outfit"), "blazer");
  assert.equal(part(root, "look-status").textContent, "Using the look you gave them. Use the show's look to go back.");
  assert.equal(part(root, "look-clear").disabled, false);
});

test("dressing a person of the show sends the look for that person, drops the draft onto what the engine kept and announces it", async () => {
  const kept = dressedRichard();
  const { root, saved, focused } = open(richard, () => okFor(richard, kept));
  choose(root, "look-style", "bun");
  choose(root, "look-outfit", "blazer");
  assert.equal(part(root, "look-status").textContent, "Unsaved changes.");

  part(root, "look-save").fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.set_look", payload: { persona_id: "richard", look: kept } }]);
  assert.deepEqual(saved, [kept]);
  assert.equal(part(root, "look-status").textContent, "Using the look you gave them. Use the show's look to go back.");
  assert.equal(region.textContent, "Saved the look for Richard.");
  assert.equal(part(root, "look-clear").disabled, false);
  assert.equal(focused(), 1);
});

test("Use the show's look removes the override with a null look, returns the pickers to the show's look and announces it", async () => {
  const { root, saved } = open({ ...richard, look: dressedRichard() }, () => okFor(richard, null));

  part(root, "look-clear").fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.set_look", payload: { persona_id: "richard", look: null } }]);
  assert.deepEqual(saved, [null]);
  assert.equal(chosenOf(root, "style"), showPack.looks.richard.style, "the pack's look is back, not the plain look");
  assert.equal(part(root, "look-status").textContent, "Using the show's look.");
  assert.equal(region.textContent, "Richard is back to the show's look.");
  assert.equal(part(root, "look-clear").disabled, true);
});

test("saving the show's own look unchanged is not a change, so nothing is sent and no override is stored", () => {
  const { root } = open(richard);

  choose(root, "look-style", "bun");
  choose(root, "look-style", showPack.looks.richard.style);
  part(root, "look-save").fire("click");

  assert.equal(part(root, "look-save").disabled, true);
  assert.deepEqual(sent(), []);
});

test("the editor never renames anyone: the only command it sends is persona.set_look and the name stays as the show spells it", async () => {
  const { root } = open(richard, () => okFor(richard, dressedRichard()));
  choose(root, "look-style", "bun");

  part(root, "look-save").fire("click");
  await page.settle();

  assert.deepEqual(sent().map((command) => command.type), ["persona.set_look"]);
  assert.equal(root.find("div").find((node) => node.className === "look-preview-figure")!.getAttribute("aria-label")!.startsWith("Richard's look as you have it now"), true);
});

test("a stored look with pieces this version does not have opens with known pickers, draws and can be saved over", async () => {
  const restore = withCanvases(fake);
  const stale: Look = { ...sky, style: "pompom", outfit: "tuxedo", acc: ["jetpack", "headset"] };
  const { root } = open({ ...richard, look: stale }, () => okFor(richard, sky));

  assert.equal(chosenOf(root, "style"), "bald");
  assert.equal(chosenOf(root, "outfit"), "tee");
  assert.equal((part(root, "look-acc-headset").getAttribute("aria-pressed") === "true"), true);
  assert.match(imageOf(root)!, /^data:image\/png/);
  choose(root, "look-style", "long");
  part(root, "look-save").fire("click");
  await page.settle();
  restore();

  const look = sent()[0].payload.look as Look;
  assert.equal(look.style, "long");
  assert.equal(look.outfit, undefined, "the unknown outfit is not sent back");
  assert.deepEqual(look.acc, ["headset"]);
});

test("a custom persona keeps the plain-look words on the clear button", async () => {
  const { root } = open({ ...celeste, look: sky }, () => ok(null));

  assert.equal(part(root, "look-clear").textContent, "Use the plain look");
  part(root, "look-clear").fire("click");
  await page.settle();

  assert.equal(region.textContent, "Celeste now has the plain look.");
});

test("for a person of the show, picking the show's own pieces back by hand and saving sends null, so no override that would not follow the pack is stored", async () => {
  const pack = showPack.looks.richard;
  const { root, saved } = open({ ...richard, look: dressedRichard() }, () => okFor(richard, null));
  choose(root, "look-style", pack.style);
  choose(root, "look-outfit", pack.outfit ?? "tee");
  assert.equal(part(root, "look-status").textContent, "Unsaved changes.", "it still differs from what is stored");
  assert.equal(part(root, "look-save").disabled, false);

  part(root, "look-save").fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.set_look", payload: { persona_id: "richard", look: null } }]);
  assert.deepEqual(saved, [null]);
  assert.equal(part(root, "look-status").textContent, "Using the show's look.");
  assert.equal(region.textContent, "Richard is back to the show's look.");
  assert.equal(part(root, "look-clear").disabled, true);
});

test("a custom persona who picks the plain look's pieces by hand still saves a look, because the plain look is not hers to follow", async () => {
  const plain = showPack.fallbackLook;
  const { root } = open({ ...celeste, look: sky }, () => ok(plain));
  choose(root, "look-style", plain.style);
  pick(root, "look-skin", plain.skin);
  pick(root, "look-hair", plain.hair);
  pick(root, "look-shirt", plain.shirt);
  choose(root, "look-outfit", plain.outfit ?? "tee");
  tick(root, "headset", false);

  part(root, "look-save").fire("click");
  await page.settle();

  const [command] = sent();
  assert.notEqual((command.payload as { look: unknown }).look, null);
});

function openOwner(saved: Look | null, answer: () => Answer) {
  page.reset({ "/api/v1/commands": answer });
  const kept: (Look | null)[] = [];
  const editor = createLookEditor(ownerLook(saved), { onSaved: (look) => void kept.push(look), onEnded: () => {}, afterSave: () => {} });
  return { editor, root: editor.node as unknown as TestElement, kept };
}

const ownerOk = (look: Look | null): Answer => ({ status: 200, body: { accepted: true, result: { look } } });

test("the owner's figure opens from the plain look of the office, says so, and nothing can be saved or cleared yet", () => {
  const { root } = openOwner(null, () => ownerOk(null));

  assert.equal(chosenOf(root, "style"), showPack.youLook.style);
  assert.equal(part(root, "look-skin").value, showPack.youLook.skin);
  assert.equal(part(root, "look-status").textContent, "Using the plain look. Change a piece to make it yours.");
  assert.equal(part(root, "look-clear").textContent, "Use the plain look");
  assert.equal(part(root, "look-save").disabled, true);
  assert.equal(part(root, "look-clear").disabled, true);
  assert.match(part(root, "look-hint").textContent, /how you look at your desk on the Floor/);
});

test("saving the owner's figure sends owner.set_look with the look, keeps what the engine kept and announces it", async () => {
  const kept: Look = { ...showPack.youLook, style: "spiky", hair: "#2a1f1a" };
  const { root, kept: saved } = openOwner(null, () => ownerOk(kept));
  choose(root, "look-style", "spiky");
  pick(root, "look-hair", "#2A1F1A");

  part(root, "look-save").fire("click");
  await page.settle();

  assert.deepEqual(sent().map((command) => command.type), ["owner.set_look"]);
  assert.equal((sent()[0].payload.look as Look).style, "spiky");
  assert.equal((sent()[0].payload.look as Look).hair, "#2a1f1a");
  assert.equal("persona_id" in sent()[0].payload, false);
  assert.deepEqual(saved, [kept]);
  assert.equal(region.textContent, "Saved your look.");
  assert.equal(part(root, "look-clear").disabled, false);
});

test("Use the plain look sends null for the owner, and picking the plain pieces back by hand sends null too", async () => {
  const mine: Look = { ...showPack.youLook, style: "spiky" };
  const cleared = openOwner(mine, () => ownerOk(null));
  part(cleared.root, "look-clear").fire("click");
  await page.settle();
  assert.deepEqual(sent(), [{ type: "owner.set_look", payload: { look: null } }]);
  assert.equal(chosenOf(cleared.root, "style"), showPack.youLook.style);
  assert.equal(region.textContent, "You have the plain look again.");

  const byHand = openOwner(mine, () => ownerOk(null));
  choose(byHand.root, "look-style", showPack.youLook.style);
  part(byHand.root, "look-save").fire("click");
  await page.settle();
  assert.deepEqual(sent(), [{ type: "owner.set_look", payload: { look: null } }]);
});

test("an accessory that is on shows a colour square, a change there goes into the saved look, and a split chip group shows once a second hair colour is set", async () => {
  const { root } = open({ ...celeste, look: { ...sky, acc: [] } });
  assert.equal(part(root, "look-acc-scarf-colour").hidden, true, "no square while the accessory is off");
  assert.equal(part(root, "look-acc-freckles-colour"), null, "a piece with no colour has no square");
  assert.equal(part(root, "look-hairSplit").hidden, true, "no split before a second colour");

  tick(root, "scarf", true);
  assert.equal(part(root, "look-acc-scarf-colour").hidden, false);
  pick(root, "look-acc-scarf-colour", "#aabbcc");
  pick(root, "look-hair2", "#2f5d9a");
  assert.equal(part(root, "look-hairSplit").hidden, false);
  choose(root, "look-hairSplit", "lr");

  part(root, "look-save").fire("click");
  await page.settle();
  const look = sent()[0].payload.look as Look;
  assert.deepEqual([look.acc_colours, look.hair2, look.hair_split], [{ scarf: "#aabbcc" }, "#2f5d9a", "lr"]);
});
