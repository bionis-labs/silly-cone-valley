import assert from "node:assert/strict";
import { test } from "node:test";

import { showPack } from "./pack.ts";
import { charVox, type Look, type Pose, type VoxelModel } from "./voxel.js";
import { FACING_STEPS, quarterOf, turnModel } from "./voxelturn.ts";

const SIDE_STEPS = [
  [1, 0],
  [0, 1],
  [-1, 0],
  [0, -1],
] as const;
const everyPose: Pose[] = ["work0", "work1", "wave0", "wave1", "still", "sleep", "done0", "done1", "freeze", "walk0", "walk1", "carry0", "carry1"];
const looks: Look[] = [...Object.values(showPack.looks), showPack.youLook, showPack.fallbackLook];
const plain: Look = { skin: "#f6d6bd", hair: "#4a3426", style: "part", shirt: "#4b5a86", acc: [] };

const cellsOf = (model: VoxelModel) => model.vox.flatMap((layer, z) => layer.flatMap((row, j) => row.flatMap((colour, i) => (colour === null ? [] : [{ i, j, z, colour }]))));
const count = (model: VoxelModel) => cellsOf(model).length;

function features(without: Look, withIt: Look, pose: Pose, turns: number) {
  const a = turnModel(charVox(without, pose, 0), turns);
  const b = turnModel(charVox(withIt, pose, 0), turns);
  return cellsOf(b)
    .filter(({ i, j, z, colour }) => a.vox[z][j][i] !== colour)
    .map(({ i, j }) => ({ across: i + 0.5 - b.wd / 2, down: j + 0.5 - b.dd / 2 }));
}

const along = (cells: { across: number; down: number }[], step: readonly [number, number]) => cells.map(({ across, down }) => across * step[0] + down * step[1]).sort((x, y) => x - y);

test("four quarter turns bring every look in every pose back to the same grid", () => {
  for (const look of looks)
    for (const pose of everyPose) {
      const model = charVox(look, pose, 0);
      assert.deepEqual(turnModel(turnModel(turnModel(turnModel(model, 1), 1), 1), 1), model);
      assert.deepEqual(turnModel(model, 4), model);
      assert.deepEqual(turnModel(model, 0), model);
    }
});

test("a turn keeps every voxel and swaps the width and the depth on an odd quarter", () => {
  for (const look of looks)
    for (const pose of everyPose) {
      const model = charVox(look, pose, 0);
      for (const quarter of [0, 1, 2, 3]) {
        const turned = turnModel(model, quarter);
        assert.equal(count(turned), count(model));
        assert.deepEqual([turned.wd, turned.dd, turned.hd], quarter % 2 === 0 ? [8, 7, 19] : [7, 8, 19]);
        assert.deepEqual(cellsOf(turned).map(({ colour }) => colour).sort(), cellsOf(model).map(({ colour }) => colour).sort());
      }
    }
});

test("turns count modulo four, backwards and forwards, and the model that was turned is not touched", () => {
  assert.deepEqual([quarterOf(-1), quarterOf(4), quarterOf(5), quarterOf(-4), quarterOf(2.2)], [3, 0, 1, 0, 2]);
  const model = charVox(plain, "still", 0);
  const before = JSON.stringify(model);
  assert.deepEqual(turnModel(model, -1), turnModel(model, 3));
  assert.deepEqual(turnModel(model, 5), turnModel(model, 1));
  turnModel(model, 1);
  assert.equal(JSON.stringify(model), before);
});

test("the eyes end up on the side the facing names, with the left and right kept", () => {
  const eyes = cellsOf(charVox(plain, "still", 0)).filter(({ colour, z }) => colour === "#1c2030" && z === 12);
  assert.equal(eyes.length, 2);
  for (const quarter of [0, 1, 2, 3]) {
    const turned = turnModel(charVox(plain, "still", 0), quarter);
    const seen = cellsOf(turned)
      .filter(({ colour, z }) => colour === "#1c2030" && z === 12)
      .map(({ i, j }) => ({ across: i + 0.5 - turned.wd / 2, down: j + 0.5 - turned.dd / 2 }));
    assert.deepEqual(along(seen, FACING_STEPS[quarter]), [2, 2], `facing ${quarter}`);
    assert.deepEqual(along(seen, SIDE_STEPS[quarter]), [-1.5, 1.5], `facing ${quarter}`);
  }
});

test("freckles, the headset boom and the chest emblem stay on the front of the figure whichever way it faces", () => {
  const pieces: [string, Look, Look, Pose][] = [
    ["freckles", plain, { ...plain, acc: ["freckles"] }, "still"],
    ["boom", { ...plain, acc: ["headset"] }, { ...plain, acc: ["headset", "mic"] }, "work0"],
    ["emblem", { ...plain, outfit: "trackjacket", accent: "#f6ae8c" }, { ...plain, outfit: "trackjacket", accent: "#f6ae8c", acc: ["emblem"] }, "wave0"],
    ["emblem walking", { ...plain, outfit: "trackjacket", accent: "#f6ae8c" }, { ...plain, outfit: "trackjacket", accent: "#f6ae8c", acc: ["emblem"] }, "walk0"],
  ];
  for (const [name, without, withIt, pose] of pieces) {
    const base = features(without, withIt, pose, 0);
    assert.ok(base.length > 0, name);
    const ahead = along(base, FACING_STEPS[0]);
    const aside = along(base, SIDE_STEPS[0]);
    assert.ok(ahead.every((value) => value > 0), `${name} is on the front`);
    for (const quarter of [1, 2, 3]) {
      const turned = features(without, withIt, pose, quarter);
      assert.deepEqual(along(turned, FACING_STEPS[quarter]), ahead, `${name} facing ${quarter}`);
      assert.deepEqual(along(turned, SIDE_STEPS[quarter]), aside, `${name} facing ${quarter}`);
    }
  }
});

test("the facing steps are the four world directions, clockwise from the front as seen from above, starting at plus y", () => {
  assert.deepEqual(FACING_STEPS, [
    [0, 1],
    [-1, 0],
    [0, -1],
    [1, 0],
  ]);
});
