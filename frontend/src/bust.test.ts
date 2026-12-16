import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { bust, bustCells, bustStateOf, bustUrl, frontView, paintBust, personaBust, personaRing, portraitVisible, type BustSize } from "./bust.ts";
import type { StateKind } from "./floormodel.ts";
import { showPack } from "./pack.ts";
import { drawnCanvas, withCanvases, type DrawnCanvas } from "./testing/canvas.ts";
import { installDocument, TestElement } from "./testing/testdom.ts";
import type { Look } from "./voxel.js";
import { bustTop, charVox } from "./voxel.js";

const fake = installDocument();
const ids = Object.keys(showPack.looks);
const sizes: [BustSize, number][] = [["sm", 4], ["md", 6], ["xl", 8]];
const hashOf = (cells: unknown) => JSON.stringify(cells);
const withHair = (look: Look, hair: string): Look => ({ ...look, hair });
let uniqueLook = 0;
const aNewLook = (): Look => ({ ...showPack.fallbackLook, shirt: `#${(0x100000 + ++uniqueLook * 977).toString(16).padStart(6, "0")}` });

test("the front view takes the voxel nearest the viewer in each column, from the top row down, and leaves empty columns empty", () => {
  const vox: (string | null)[][][] = [
    [[null, "#000001"], [null, null]],
    [[null, "#000002"], ["#000003", null]],
    [[null, null], [null, null]],
  ];
  const model = { wd: 2, dd: 2, hd: 3, vox };
  assert.deepEqual(frontView(model, 0, 1), [
    ["#000003", "#000002"],
    [null, "#000001"],
  ]);
  assert.deepEqual(frontView(model, 1, 1), [["#000003", "#000002"]]);
  assert.deepEqual(frontView(model, 2, 2), [[null, null]]);
});

test("a bust is 8 columns wide and as many rows as the layers from the shoulders to the top of the hair", () => {
  for (const id of ids) {
    const cells = bustCells(showPack.looks[id]);
    const top = bustTop(charVox(showPack.looks[id], "work0", 0));
    assert.equal(cells.length, top - 7 + 1, id);
    assert.ok(cells.every((row) => row.length === 8), id);
    assert.ok(cells.flat().filter(Boolean).length > 20, `${id}: almost nothing to see`);
    assert.ok(cells.at(-1)!.some(Boolean), `${id}: the bottom row is the shoulders`);
  }
});

test("a bust is deterministic: the same look gives the same pixels, and every persona's bust differs from every other's", () => {
  const seen = new Map<string, string>();
  for (const id of ids) {
    const first = hashOf(bustCells(showPack.looks[id]));
    assert.equal(hashOf(bustCells(structuredClone(showPack.looks[id]))), first, id);
    assert.equal(seen.get(first), undefined, `${id} looks like ${seen.get(first)}`);
    seen.set(first, id);
  }
  assert.equal(seen.size, 15);
  for (const look of [showPack.youLook, showPack.fallbackLook]) assert.equal(seen.get(hashOf(bustCells(look))), undefined);
});

test("a changed hair colour changes the bust", () => {
  assert.notEqual(hashOf(bustCells(withHair(showPack.looks.gilfoyle, "#35261e"))), hashOf(bustCells(showPack.looks.gilfoyle)));
});

test("painting skips empty cells and puts one px-sized square at each cell's place", () => {
  const canvas = drawnCanvas();
  paintBust([[null, "#aa0000"], ["#00bb00", null]], 6, canvas.getContext!("2d")!);
  assert.deepEqual(canvas.rects, [
    { fill: "#aa0000", x: 6, y: 0, width: 6, height: 6 },
    { fill: "#00bb00", x: 0, y: 6, width: 6, height: 6 },
  ]);
});

test("the bust of each of the fifteen pack looks is pinned, so a change to the pose or the crop shows up as a failure and not as a new face", () => {
  const pinned: Record<string, string> = JSON.parse(readFileSync(new URL("./testdata/pack_bust_hashes.json", import.meta.url), "utf8"));
  assert.deepEqual(Object.keys(pinned).sort(), [...ids].sort());
  for (const id of ids) assert.equal(createHash("sha1").update(JSON.stringify(bustCells(showPack.looks[id]))).digest("hex"), pinned[id], id);
});

test("a bust is drawn once per look and size and then reused, and a different look or size is drawn anew", () => {
  const made: DrawnCanvas[] = [];
  const restore = withCanvases(fake, made);
  const look = aNewLook();
  const first = bustUrl(look, "sm");
  assert.match(first!, /^data:image\/png;base64,/);
  assert.equal(bustUrl({ ...look }, "sm"), first);
  assert.equal(made.length, 1);
  assert.notEqual(bustUrl(look, "md"), first);
  assert.equal(made.length, 2);
  bustUrl(aNewLook(), "sm");
  assert.equal(made.length, 3);
  restore();
});

test("the canvas is as wide as 8 voxels and as tall as the rows, at the size's pixels per voxel", () => {
  const made: DrawnCanvas[] = [];
  const restore = withCanvases(fake, made);
  const look = aNewLook();
  const rows = bustCells(look).length;
  for (const [size, px] of sizes) bustUrl(look, size);
  restore();
  assert.deepEqual(made.map((canvas) => [canvas.width, canvas.height]), sizes.map(([, px]) => [8 * px, rows * px]));
});

test("with no 2D canvas there is no image and no throw, and the bust is drawn later when a canvas exists", () => {
  const look = aNewLook();
  assert.equal(bustUrl(look, "sm"), null);
  assert.equal(bustUrl(look, "sm", () => ({ width: 0, height: 0, getContext: () => null })), null);
  const made: DrawnCanvas[] = [];
  const restore = withCanvases(fake, made);
  assert.ok(bustUrl(look, "sm"));
  restore();
  assert.equal(made.length, 1);
});

const attributesOf = (element: TestElement): string[] => [...element.attributes.keys()].sort();

test("a bust is a round plate with a ring for the state, hidden from assistive technology, and its image has empty alt text", () => {
  const restore = withCanvases(fake);
  const plate = bust(aNewLook(), "sm", "waiting") as unknown as TestElement;
  restore();
  assert.equal(plate.tag, "span");
  assert.equal(plate.className, "bust sm");
  assert.equal(plate.getAttribute("data-state"), "waiting");
  assert.equal(plate.getAttribute("aria-hidden"), "true");
  assert.deepEqual(attributesOf(plate), ["aria-hidden", "data-state"]);
  const [image] = plate.find("img");
  assert.equal(image.getAttribute("alt"), "");
  assert.match(image.getAttribute("src")!, /^data:image\/png;base64,/);
  assert.deepEqual(attributesOf(image), ["alt", "src"]);
  assert.equal(plate.textContent, "");
  assert.equal(plate.find("img").length, 1);
});

test("the three sizes map to the three classes of the stylesheet, and the middle size is the plain bust", () => {
  const classes = sizes.map(([size]) => (bust(showPack.fallbackLook, size, "idle") as unknown as TestElement).className);
  assert.deepEqual(classes, ["bust sm", "bust", "bust xl"]);
});

test("with no canvas the plate stays and carries no src", () => {
  const plate = bust(aNewLook(), "xl", "idle") as unknown as TestElement;
  assert.equal(plate.getAttribute("aria-hidden"), "true");
  assert.equal(plate.find("img")[0].getAttribute("src"), null);
});

test("a persona the pack does not know, or an id built to hurt, gets the plain look and puts nothing of the id in any attribute", () => {
  const restore = withCanvases(fake);
  const hostile = ['"><img src=x onerror=alert(1)>', "__proto__", "constructor", "toString", "hasOwnProperty", ""];
  for (const id of hostile) {
    const plate = personaBust({ id }, "md", "idle") as unknown as TestElement;
    const everything = [plate, ...plate.find("img")].flatMap((element) => [...element.attributes.values()]);
    assert.ok(everything.every((value) => !value.includes("onerror") && !value.includes("<") && !value.includes("proto") && !value.includes("constructor")), id);
    assert.equal(plate.find("img").length, 1);
    assert.equal(plate.textContent, "");
    assert.equal(plate.find("img")[0].getAttribute("src"), bustUrl(showPack.fallbackLook, "md"));
  }
  restore();
});

test("a persona's bust is its look and does not depend on its name", () => {
  const restore = withCanvases(fake);
  const before = (personaBust({ id: "gilfoyle" }, "sm", "idle") as unknown as TestElement).find("img")[0].getAttribute("src");
  const after = (personaBust({ id: "gilfoyle" }, "sm", "idle") as unknown as TestElement).find("img")[0].getAttribute("src");
  restore();
  assert.equal(before, after);
  assert.notEqual(before, (personaBust({ id: "laurie" }, "sm", "idle") as unknown as TestElement).find("img")[0].getAttribute("src"));
});

test("each state of a desk has a ring, and the states that need the owner share the loud one", () => {
  const kinds: StateKind[] = ["needs_you", "coned_off", "working", "in_review", "away", "idle"];
  assert.deepEqual(kinds.map(bustStateOf), ["waiting", "waiting", "working", "working", "idle", "idle"]);
});

test("the persona header ring is live only while a live conversation has a turn running", () => {
  assert.equal(personaRing({ live: true, turn_running: true }), "working");
  assert.equal(personaRing({ live: true, turn_running: false }), "idle");
  assert.equal(personaRing({ live: false, turn_running: true }), "idle");
  assert.equal(personaRing({ live: false, turn_running: false }), "idle");
});

test("the persona header portrait shows only once the thread has loaded and the persona exists", () => {
  const thread = { live: false, turn_running: false };
  assert.equal(portraitVisible(null, false), false);
  assert.equal(portraitVisible(null, true), false);
  assert.equal(portraitVisible(thread, true), false);
  assert.equal(portraitVisible(thread, false), true);
});

test("the persona page sets the portrait from the two rules and from nothing else", () => {
  const source = readFileSync(new URL("./views/persona.ts", import.meta.url), "utf8");
  assert.ok(source.includes("portrait.hidden = !portraitVisible(thread, pane.notFound);"));
  assert.ok(source.includes('portrait.setAttribute("data-state", personaRing(thread));'));
  assert.ok(source.includes("portrait.replaceWith(next);"));
  assert.equal(source.split("portrait.").length - 1, 3);
  assert.ok(source.includes('personaBust(personaNow(), "xl", "idle")'));
  assert.ok(source.includes('h("div", { class: "desk-head" }, portrait, head)'));
});

test("the stylesheet's .bust rules use only tokens the stylesheet defines", () => {
  const sheet = readFileSync(new URL("../public/style.css", import.meta.url), "utf8");
  const rules = sheet.split("\n").filter((line) => line.startsWith(".bust"));
  assert.ok(rules.length >= 7);
  for (const [, token] of rules.join("\n").matchAll(/var\((--[\w-]+)/g)) assert.ok(sheet.includes(`${token}:`), token);
});

test("the module writes no markup, no style attribute and makes no request", () => {
  const source = readFileSync(new URL("./bust.ts", import.meta.url), "utf8");
  for (const forbidden of [/innerHTML/, /outerHTML/, /insertAdjacentHTML/, /\bstyle\b/, /\bfetch\b/, /https?:/, /XMLHttpRequest/, /\bnew Image\b/]) assert.doesNotMatch(source, forbidden);
});
