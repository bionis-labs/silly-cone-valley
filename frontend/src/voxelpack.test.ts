import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { packLookHashes, poses } from "../../scripts/pack-look-hashes.mjs";
import { lookOfPersona, showPack } from "./pack.ts";
import { charVox } from "./voxel.js";

const pinned: Record<string, string> = JSON.parse(readFileSync(new URL("./testdata/pack_look_hashes.json", import.meta.url), "utf8"));
const earlierPoses = ["work0", "work1", "wave0", "wave1", "still", "sleep", "done0", "done1", "freeze"];
const later = ["danny", "becky"];
const earlier = (key: string) => earlierPoses.includes(key.split(" ")[1]) && !later.includes(key.split(" ")[0]);
const digestOf = (entries: Record<string, string>) => createHash("sha1").update(JSON.stringify(Object.entries(entries).sort())).digest("hex");

test("every pack look, the owner's look and the plain look draw voxel for voxel as pinned, in every pose and frame", () => {
  const now: Record<string, string> = packLookHashes();
  assert.equal(poses.length, 11);
  assert.equal(Object.keys(pinned).length, 19 * poses.length * 2);
  const changed = Object.keys({ ...pinned, ...now }).filter((key) => pinned[key] !== now[key]);
  assert.deepEqual(changed, [], "A pack look changed. If that is deliberate, run `node scripts/pack-look-hashes.mjs --write` and say why in the build log.");
});

test("the 306 entries of the nine earlier poses are still in the fixture, unchanged, whatever poses and people were added after them", () => {
  const original = Object.fromEntries(Object.entries(pinned).filter(([key]) => earlier(key)));
  assert.equal(Object.keys(original).length, 306);
  assert.equal(digestOf(original), "58b87b75a5af85bdd5562d11a97474a2ab85d780", "A pinned entry of an older pose was rewritten. Only entries of new poses and new people may be added to the fixture, or a deliberate change of a piece, said in the build log.");
});

test("the fixture also pins walk0 and walk1 for every look in both frames", () => {
  assert.equal(Object.keys(pinned).filter((key) => /^\w+ walk[01] /.test(key)).length, 19 * 2 * 2);
});

const hashOf = (value: unknown) => createHash("sha1").update(JSON.stringify(value)).digest("hex");

test("a pack persona with no override of their own is drawn from the look the page resolves exactly as the fixture pins it, in every pose and frame", () => {
  const ids = Object.keys(showPack.looks);
  assert.equal(ids.length, 17);
  for (const id of ids) {
    const resolved = lookOfPersona(showPack, { id });
    for (const pose of poses) {
      for (const frame of [0, 1]) assert.equal(hashOf(charVox(resolved, pose, frame)), pinned[`${id} ${pose} ${frame}`], `${id} ${pose} ${frame}`);
    }
  }
});

test("an override stored on a pack persona is drawn instead of the pack's look and leaves the pack's own look as it was", () => {
  const before = JSON.stringify(showPack.looks.richard);
  const override = { ...showPack.looks.richard, style: "bun", outfit: "blazer" };

  const resolved = lookOfPersona(showPack, { id: "richard", look: override });

  assert.equal(resolved, override);
  assert.notEqual(hashOf(charVox(resolved, "work0", 0)), pinned["richard work0 0"]);
  assert.equal(JSON.stringify(showPack.looks.richard), before, "nothing in the pack was written");
  assert.equal(hashOf(charVox(lookOfPersona(showPack, { id: "richard", look: undefined }), "work0", 0)), pinned["richard work0 0"], "no override is the pack's look again");
});
