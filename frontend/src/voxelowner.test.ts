import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { ownerPoseHashes } from "../../scripts/owner-pose-hashes.mjs";
import { showPack } from "./pack.ts";
import { charVox, type Look, type VoxelModel } from "./voxel.js";
import { OWNER_POSES, ownerVox } from "./voxelowner.ts";

const pinned: Record<string, string> = JSON.parse(readFileSync(new URL("./testdata/owner_pose_hashes.json", import.meta.url), "utf8"));
const looks: [string, Look][] = [...Object.entries(showPack.looks), ["you", showPack.youLook], ["fallback", showPack.fallbackLook]];
const sporty: Look = { skin: "#fbe3d0", hair: "#6fbbe3", style: "pigtails", shirt: "#eef1f8", outfit: "trackjacket", under: "#6fbbe3", accent: "#f6ae8c", acc: ["headset", "mic", "watch"], frame: "#cde4f1" };
const at = (model: VoxelModel, x: number, y: number, z: number) => model.vox[z][y][x];
const topOf = (model: VoxelModel) => model.vox.findLastIndex((layer) => layer.some((row) => row.some(Boolean)));

test("every owner pose of every pack look, the owner's look and the plain look is an 8 by 7 by 19 grid of colours", () => {
  for (const [who, look] of [...looks, ["sporty", sporty] as [string, Look]]) {
    for (const pose of OWNER_POSES) {
      const model = ownerVox(look, pose);
      assert.deepEqual([model.wd, model.dd, model.hd], [8, 7, 19], `${who} ${pose}`);
      assert.ok(model.vox.every((layer) => layer.length === 7 && layer.every((row) => row.length === 8)), `${who} ${pose}`);
      assert.ok(model.vox.flat(2).every((voxel) => voxel === null || /^#[0-9a-f]{6}$/.test(voxel)), `${who} ${pose} has a voxel that is not a colour`);
    }
  }
});

test("no owner pose is a persona pose: the two lists share no name", () => {
  const declared = readFileSync(new URL("./voxel.d.ts", import.meta.url), "utf8");
  const personaPoses = [...declared.match(/export type Pose = ([^;]*);/)![1].matchAll(/"(\w+)"/g)].map((match) => match[1]);
  assert.equal(personaPoses.length, 11);
  assert.deepEqual(OWNER_POSES.filter((pose) => personaPoses.includes(pose)), []);
  assert.equal(OWNER_POSES.length, 13);
});

test("every pack look, the owner's look and the plain look wear the owner's poses voxel for voxel as pinned", () => {
  const now: Record<string, string> = ownerPoseHashes();
  assert.equal(Object.keys(pinned).length, 17 * OWNER_POSES.length);
  const changed = Object.keys({ ...pinned, ...now }).filter((key) => pinned[key] !== now[key]);
  assert.deepEqual(changed, [], "An owner pose changed. If that is deliberate, run `node scripts/owner-pose-hashes.mjs --write` and say why in the build log.");
});

test("a stretch lifts the look's own arms over the head: the sleeves are the still arm's colours, the hands are skin above the hair, and nothing hangs at the sides", () => {
  for (const look of [showPack.looks.laurie, showPack.looks.russ, showPack.youLook, sporty]) {
    const still = charVox(look, "still", 0);
    const sleeves = new Set([0, 7].flatMap((x) => [2, 3].flatMap((y) => [4, 5, 6, 7, 8].map((z) => at(still, x, y, z)))));
    for (const pose of ["stretch0", "stretch1"] as const) {
      const model = ownerVox(look, pose);
      for (const x of [0, 7]) for (const z of [3, 4, 5, 6, 7]) assert.equal(at(model, x, 2, z), null, `${pose}: something still hangs at ${x}, ${z}`);
      for (const x of [0, 7]) for (const z of [9, 10, 11, 12]) assert.ok(sleeves.has(at(model, x, 2, z)), `${pose}: ${at(model, x, 2, z)} at ${x}, ${z} is not a sleeve of this look`);
    }
    assert.equal(at(ownerVox(look, "stretch0"), 0, 0, 17), look.skin);
    assert.equal(at(ownerVox(look, "stretch1"), 3, 0, 17), look.skin, "the hands meet over the head");
  }
});

test("the watch stays on the wrist when the arm goes up", () => {
  const still = charVox(sporty, "still", 0);
  const watch = at(still, 0, 2, 4);
  assert.equal(watch, "#3a4156");
  assert.equal(at(ownerVox(sporty, "stretch0"), 0, 1, 15), watch);
});

test("a sip holds the red desk mug in front of the mouth, and between sips at the chest", () => {
  const sip = ownerVox(showPack.youLook, "sip1");
  for (const z of [10, 11]) assert.equal(at(sip, 4, 6, z), "#e8504a");
  assert.equal(at(sip, 4, 6, 12), "#5a3522");
  const held = ownerVox(showPack.youLook, "sip0");
  for (const z of [8, 9]) assert.equal(at(held, 5, 6, z), "#e8504a");
  assert.equal(at(held, 4, 6, 10), null);
});

test("music puts headphones on a look that has none, keeps a look's own, and a nod lowers the head by one voxel", () => {
  const plain = showPack.fallbackLook;
  assert.deepEqual(ownerVox(plain, "nod0"), charVox({ ...plain, acc: [...plain.acc, "headphones"] }, "still", 0));
  const own = { ...plain, acc: ["headphones"] };
  assert.deepEqual(ownerVox(own, "nod0"), charVox(own, "still", 0));
  const up = ownerVox(plain, "nod0");
  const down = ownerVox(plain, "nod1");
  assert.equal(topOf(down), topOf(up) - 1);
  assert.equal(at(up, 2, 5, 12), "#1c2030", "an eye");
  assert.equal(at(down, 2, 5, 11), "#1c2030", "the same eye one voxel lower");
  for (const z of [3, 4, 5, 6, 7, 8]) assert.equal(at(down, 0, 2, z), at(up, 0, 2, z), "the arms stay where they were");
});

test("the phone is held up over the desk while the head looks down at it", () => {
  for (const pose of ["phone0", "phone1"] as const) {
    const model = ownerVox(showPack.youLook, pose);
    assert.equal(at(model, 3, 6, 8), "#1c2030");
    assert.equal(at(model, 3, 6, 10), "#8fd3f4");
    assert.equal(topOf(model), topOf(charVox(showPack.youLook, "still", 0)) - 1);
  }
  assert.notDeepEqual(ownerVox(showPack.youLook, "phone0"), ownerVox(showPack.youLook, "phone1"), "a thumb taps");
});

test("drawing a pose never writes the look it was given", () => {
  const look = structuredClone(sporty);
  for (const pose of OWNER_POSES) ownerVox(look, pose);
  assert.deepEqual(look, sporty);
});

test("looking up lifts the head one voxel, slumping and the face in the hands lower it, and cheering raises a hand above the head", () => {
  const still = topOf(ownerVox(showPack.youLook, "nod0"));
  assert.equal(topOf(ownerVox(showPack.youLook, "lookup")), still + 1);
  assert.ok(topOf(ownerVox(showPack.youLook, "slump")) < still);
  assert.ok(topOf(ownerVox(showPack.youLook, "cheer0")) > still);
  assert.ok(topOf(ownerVox(showPack.youLook, "cheer1")) > still);
  assert.notDeepEqual(ownerVox(showPack.youLook, "cheer0").vox, ownerVox(showPack.youLook, "cheer1").vox);
});
