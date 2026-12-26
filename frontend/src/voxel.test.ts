import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { declarationsOf } from "../../scripts/sync-voxel.mjs";
import { showPack } from "./pack.ts";
import type { Look, Pose } from "./voxel.js";
import { bustTop, charVox, LOOK } from "./voxel.js";

const voxelSource = readFileSync(new URL("./voxel.js", import.meta.url), "utf8");
const declarationFile = readFileSync(new URL("./voxel.d.ts", import.meta.url), "utf8");
const required = ["floor-study", "canvas", "meetings"];
const everywhere = ["LOOK", "outfitOf", "charVox"];

type Declaration = { name: string; text: string };

const withPage = (pages: Map<string, string>, name: string, change: (page: string) => string) => {
  const copy = new Map(pages);
  const file = `${name}.html`;
  copy.set(file, change(pages.get(file)!));
  return copy;
};

test("voxel.js is made of declarations only, and the declarations are the ones the extraction rule finds", () => {
  const { declarations, exported, strays } = declarationsOf(voxelSource);
  assert.deepEqual(strays, []);
  assert.deepEqual(declarations.map((declaration) => declaration.name), ["clamp", "hexRgb", "rgbHex", "memo", "mixc", "lighten", "darken", "LOOK", "outfitOf", "grid", "charVox", "bustTop"]);
  assert.deepEqual(exported, ["LOOK", "charVox", "bustTop"]);
  assert.equal(voxelSource.split("\n").filter((line) => /^export\b/.test(line)).length, 1);
});

const lastScriptEnd = (page: string) => page.lastIndexOf("</script>");
test("the declaration file types exactly what voxel.js exports, and every key of LOOK", () => {
  const { exported } = declarationsOf(voxelSource);
  const typed = [...declarationFile.matchAll(/^export (?:const|function) (\w+)/gm)].map((match) => match[1]);
  assert.deepEqual([...typed].sort(), [...exported].sort());
  const block = declarationFile.slice(declarationFile.indexOf("export const LOOK: {"), declarationFile.indexOf("};", declarationFile.indexOf("export const LOOK: {")));
  const keys = [...block.matchAll(/^ {2}(\w+):/gm)].map((match) => match[1]);
  assert.deepEqual(keys, Object.keys(LOOK));
  const poses = declarationFile.match(/export type Pose = ([^;]*);/)![1].match(/"(\w+)"/g)!.map((pose) => pose.slice(1, -1));
  assert.deepEqual(poses, ["work0", "work1", "wave0", "wave1", "still", "sleep", "done0", "done1", "freeze", "walk0", "walk1", "carry0", "carry1"]);
  const look = declarationFile.slice(declarationFile.indexOf("export type Look = {"), declarationFile.indexOf("};", declarationFile.indexOf("export type Look = {")));
  assert.deepEqual([...look.matchAll(/^ {2}(\w+)\??:/gm)].map((match) => match[1]), ["skin", "hair", "hair2", "style", "shirt", "outfit", "pattern", "accent", "under", "bottom", "pants", "shoes", "frame", "beard", "beard2", "hair_split", "beard_split", "acc_colours", "acc"]);
});

const poses = ["work0", "work1", "wave0", "wave1", "still", "sleep", "done0", "done1", "freeze", "walk0", "walk1", "carry0", "carry1"] as const satisfies readonly Pose[];
const looks: [string, Look][] = [...Object.entries(showPack.looks), ["you", showPack.youLook], ["fallback", showPack.fallbackLook]];
const digest = (value: unknown) => createHash("sha1").update(JSON.stringify(value)).digest("hex");

test("every look renders in every pose without throwing, as a grid of 8 by 7 by 19 with voxels in it", () => {
  assert.equal(looks.length, 17);
  for (const [who, look] of looks) {
    for (const pose of poses) {
      for (const frame of [0, 1]) {
        const model = charVox(look, pose, frame);
        assert.deepEqual([model.wd, model.dd, model.hd], [8, 7, 19], `${who} ${pose}`);
        assert.equal(model.vox.length, 19);
        assert.ok(model.vox.every((layer) => layer.length === 7 && layer.every((row) => row.length === 8)));
        assert.ok(model.vox.flat(2).filter(Boolean).length > 100, `${who} ${pose} has almost no voxels`);
        assert.ok(model.vox.flat(2).every((voxel) => voxel === null || /^#[0-9a-f]{6}$/.test(voxel)), `${who} ${pose} has a voxel that is not a colour`);
      }
    }
  }
});

test("charVox does not change with the clock or the call: the same look and pose give the same grid", () => {
  for (const [, look] of looks) for (const pose of poses) assert.equal(digest(charVox(look, pose, 0)), digest(charVox(look, pose, 0)));
});

test("Dinesh's work0 grid is pinned, so a change to the model shows up as a failure and not as a new face", () => {
  assert.equal(digest(charVox(showPack.looks.dinesh, "work0", 0)), "3e8cb3b4ac4f26bbfdd5b3b0725227a6e51796ad");
});

test("bustTop finds the highest layer holding a voxel and never goes below 16", () => {
  const model = charVox(showPack.looks.dinesh, "work0", 0);
  const top = bustTop(model);
  assert.ok(top >= 16 && top < 19);
  assert.ok(model.vox[top].some((row) => row.some(Boolean)) || top === 16);
  for (let z = top + 1; z < 19; z++) assert.ok(model.vox[z].every((row) => row.every((voxel) => voxel === null)));
  assert.equal(bustTop({ wd: 1, dd: 1, hd: 19, vox: Array.from({ length: 19 }, () => [[null]]) }), 16);
});

const lookFields = ["skin", "hair", "hair2", "style", "shirt", "outfit", "pattern", "accent", "under", "bottom", "pants", "shoes", "frame", "beard", "beard2", "hair_split", "beard_split", "acc_colours", "acc"];
const lookOf = (entry: Record<string, unknown>) => Object.fromEntries(lookFields.filter((field) => entry[field] !== undefined).map((field) => [field, entry[field]]));

test("the plain look for an id the pack does not know is a complete look the model can draw and no persona's", () => {
  assert.ok(!Object.values(showPack.looks).some((look) => JSON.stringify(look) === JSON.stringify(showPack.fallbackLook)));
  const { skin, hair, style, shirt, acc } = showPack.fallbackLook;
  for (const value of [skin, hair, shirt]) assert.match(value, /^#[0-9a-f]{6}$/);
  assert.ok(LOOK.styles.some(([id]) => id === style));
  assert.ok(Array.isArray(acc));
});
