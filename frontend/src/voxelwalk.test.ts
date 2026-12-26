import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { showPack } from "./pack.ts";
import type { Look, Pose, VoxelModel } from "./voxel.js";
import { charVox, LOOK } from "./voxel.js";

const plain: Look = { skin: "#f6d6bd", hair: "#4a3426", style: "part", shirt: "#4b5a86", pants: "#2d3552", shoes: "#e8e8ee", acc: [] };
const everything = [...LOOK.extras, ...LOOK.glasses, ...LOOK.faces].map(([id]) => id);
const walks = [
  ["walk0", 0],
  ["walk1", 1],
] as const;

const cells = (model: VoxelModel) => model.vox.flatMap((layer, z) => layer.flatMap((row, y) => row.flatMap((colour, x) => (colour === null ? [] : [{ x, y, z, colour }]))));
const changedCells = (a: VoxelModel, b: VoxelModel) => {
  const out: { x: number; y: number; z: number }[] = [];
  for (let z = 0; z < a.hd; z++) for (let y = 0; y < a.dd; y++) for (let x = 0; x < a.wd; x++) if (a.vox[z][y][x] !== b.vox[z][y][x]) out.push({ x, y, z });
  return out;
};
const inLimbs = ({ x, z }: { x: number; z: number }) => z <= 2 || (z <= 8 && (x === 0 || x === 7));

test("a walking figure of every outfit, bottom and hair style, bare and with every extra, is 8 by 7 by 19, all real colours, and changes nothing but the legs and the arms", () => {
  let looks = 0;
  for (const [outfit] of LOOK.outfits)
    for (const [bottom] of LOOK.bottoms)
      for (const [style] of LOOK.styles)
        for (const acc of [[], everything]) {
          const look: Look = { ...plain, outfit, bottom, style, accent: "#b8323a", under: "#eef1f8", frame: "#6fbbe3", acc };
          const still = charVox(look, "still", 0);
          looks += 1;
          for (const [pose, frame] of walks) {
            const model = charVox(look, pose, frame);
            const who = `${outfit} ${bottom} ${style} ${acc.length} ${pose}`;
            assert.deepEqual([model.wd, model.dd, model.hd], [8, 7, 19], who);
            assert.ok(model.vox.flat(2).every((voxel) => voxel === null || /^#[0-9a-f]{6}$/.test(voxel)), `${who} has a voxel that is not a colour`);
            assert.deepEqual(changedCells(still, model).filter((cell) => !inLimbs(cell)), [], `${who} changed something that is not a leg or an arm`);
          }
        }
  assert.equal(looks, 18 * LOOK.bottoms.length * LOOK.styles.length * 2);
});

test("the pack's people, the owner and the plain look walk in both frames with the same number of voxels in each", () => {
  for (const look of [...Object.values(showPack.looks), showPack.youLook, showPack.fallbackLook]) {
    const [a, b] = walks.map(([pose, frame]) => cells(charVox(look, pose, frame)).length);
    assert.equal(a, b);
  }
});

test("each frame differs from standing and from the other frame", () => {
  const [a, b] = walks.map(([pose, frame]) => charVox(plain, pose, frame));
  const still = charVox(plain, "still", 0);
  assert.ok(changedCells(still, a).length > 10);
  assert.ok(changedCells(still, b).length > 10);
  assert.ok(changedCells(a, b).length > 10);
});

const forwardFoot = (model: VoxelModel): number => {
  const reach = [2, 4].map((x0) => Math.max(...cells(model).filter(({ x, z, colour }) => z <= 1 && x >= x0 && x <= x0 + 1 && colour === plain.shoes).map(({ y }) => y)));
  return reach[0] > reach[1] ? 0 : 1;
};

const forwardHand = (model: VoxelModel): number => {
  const reach = [0, 7].map((x0) => Math.max(...cells(model).filter(({ x, z, colour }) => z <= 4 && x === x0 && colour === plain.skin).map(({ y }) => y)));
  return reach[0] > reach[1] ? 0 : 1;
};

test("the arms swing opposite to the legs: the hand that goes forward is on the side of the leg that goes back, and each frame swaps the sides", () => {
  const [a, b] = walks.map(([pose, frame]) => charVox(plain, pose, frame));
  assert.notEqual(forwardFoot(a), forwardFoot(b));
  assert.notEqual(forwardHand(a), forwardHand(b));
  for (const model of [a, b]) assert.notEqual(forwardFoot(model), forwardHand(model));
});

test("the trailing foot is lifted by a voxel and the leading foot stays on the floor, so a walk reads from the front too", () => {
  for (const [pose, frame] of walks) {
    const shoes = cells(charVox(plain, pose, frame)).filter(({ colour, z }) => colour === plain.shoes && z <= 1);
    assert.deepEqual([...new Set(shoes.map(({ z }) => z))].sort(), [0, 1]);
  }
});

test("no limb is cut off, under any outfit or bottom: both arms and both shoes keep every voxel they have standing", () => {
  const column = (model: VoxelModel, wanted: number) => cells(model).filter(({ x }) => x === wanted).length;
  const shoes = (model: VoxelModel) => cells(model).filter(({ colour, z }) => colour === plain.shoes && z <= 1).length;
  for (const [outfit] of LOOK.outfits)
    for (const [bottom] of LOOK.bottoms) {
      const look = { ...plain, outfit, bottom };
      const still = charVox(look, "still", 0);
      for (const [pose, frame] of walks) {
        const model = charVox(look, pose, frame);
        for (const x of [0, 7]) assert.equal(column(model, x), column(still, x), `${outfit} ${bottom} ${pose} arm ${x}`);
        assert.equal(shoes(model), shoes(still), `${outfit} ${bottom} ${pose} shoes`);
      }
    }
});

const WATCH = "#3a4156";
const watchOf = (model: VoxelModel) => cells(model).filter(({ x, colour }) => x === 0 && colour === WATCH);

test("a watch sits on the two cuff voxels of the swung arm in both walk frames, and never on the shoulder or the elbow", () => {
  for (const [outfit] of LOOK.outfits) {
    const look: Look = { ...plain, outfit, shoes: "#e8e8ee", acc: ["watch"] };
    for (const [pose, frame] of walks) {
      const model = charVox(look, pose, frame);
      const marks = watchOf(model);
      const swung = outfit === "tank" ? [] : frame === 0 ? [4, 5] : [0, 1];
      assert.deepEqual(marks.map(({ y, z }) => [y, z]).sort(), swung.map((y) => [y, 4]), `${outfit} ${pose}`);
    }
  }
});

test("without a watch no walking voxel is watch coloured, and the standing poses keep the watch where they had it", () => {
  for (const [pose, frame] of walks) assert.equal(watchOf(charVox(plain, pose, frame)).length, 0);
  const worn = charVox({ ...plain, acc: ["watch"] }, "still", 0);
  assert.deepEqual(watchOf(worn).map(({ y, z }) => [y, z]), [[2, 4], [3, 4]]);
});

const kilt: Look = { ...plain, bottom: "kilt" };
const digest = (model: VoxelModel) => createHash("sha1").update(JSON.stringify(model)).digest("hex");
const pinnedKilt: Record<string, string> = JSON.parse(readFileSync(new URL("./testdata/unknown_bottom_hashes.json", import.meta.url), "utf8"));

test("a bottom this build does not know draws in the nine old poses exactly as it did before the walk, from the legs and the hem band", () => {
  assert.equal(Object.keys(pinnedKilt).length, 18);
  for (const [key, wanted] of Object.entries(pinnedKilt)) {
    const [pose, frame] = key.split(" ");
    assert.equal(digest(charVox(kilt, pose as Pose, Number(frame))), wanted, key);
  }
});

test("a bottom this build does not know can walk: bare legs, no thigh row of trousers, and the hem band", () => {
  for (const [pose, frame] of walks) {
    const model = charVox(kilt, pose, frame);
    assert.deepEqual([model.wd, model.dd, model.hd], [8, 7, 19]);
    assert.equal(cells(model).filter(({ z, colour }) => z === 2 && colour === plain.pants).length, 4 * 6);
  }
});

test("the track jacket has no marker colour left while walking and the cuffs are next to the hands", () => {
  const jacket: Look = { ...plain, outfit: "trackjacket", accent: "#f6ae8c", under: "#cde4f1", acc: ["headset", "mic", "freckles", "emblem"] };
  for (const [pose, frame] of walks) {
    const model = charVox(jacket, pose, frame);
    assert.ok(model.vox.flat(2).every((voxel) => voxel === null || /^#[0-9a-f]{6}$/.test(voxel)));
    const hands = cells(model).filter(({ x, z, colour }) => (x === 0 || x === 7) && z <= 4 && colour === jacket.skin);
    assert.equal(hands.length, 4);
  }
});

const FOLDER = ["#e3c48a", "#f4f1ea"];
const carries = [
  ["carry0", "walk0", 0],
  ["carry1", "walk1", 1],
] as const;
const inFolder = ({ x, y, z }: { x: number; y: number; z: number }) => y === 5 && x >= 2 && x <= 5 && z >= 4 && z <= 6;
const joined = (all: { x: number; y: number; z: number }[]): boolean => {
  const key = ({ x, y, z }: { x: number; y: number; z: number }) => `${x},${y},${z}`;
  const left = new Set(all.map(key));
  const open = all.slice(0, 1);
  left.delete(key(all[0]));
  while (open.length > 0) {
    const { x, y, z } = open.pop()!;
    for (const next of [[x + 1, y, z], [x - 1, y, z], [x, y + 1, z], [x, y - 1, z], [x, y, z + 1], [x, y, z - 1]]) {
      const [a, b, c] = next;
      if (left.delete(key({ x: a, y: b, z: c }))) open.push({ x: a, y: b, z: c });
    }
  }
  return left.size === 0;
};

test("carrying, every outfit, bottom and hair style holds a 4 by 1 by 3 folder in front, with both arms unbroken up to the hands, on the legs of the walk", () => {
  for (const [outfit] of LOOK.outfits)
    for (const [bottom] of LOOK.bottoms)
      for (const [style] of LOOK.styles)
        for (const acc of [[], everything]) {
          const look: Look = { ...plain, outfit, bottom, style, accent: "#b8323a", under: "#eef1f8", frame: "#6fbbe3", acc };
          for (const [pose, walk, frame] of carries) {
            const model = charVox(look, pose, frame);
            const who = `${outfit} ${bottom} ${style} ${acc.length} ${pose}`;
            assert.deepEqual([model.wd, model.dd, model.hd], [8, 7, 19], who);
            assert.ok(model.vox.flat(2).every((voxel) => voxel === null || /^#[0-9a-f]{6}$/.test(voxel)), who);
            const folder = cells(model).filter(inFolder);
            assert.ok(folder.length === 12 && folder.every(({ colour }) => FOLDER.includes(colour)), `${who} has no whole folder`);
            const walking = charVox(look, walk, frame);
            assert.deepEqual(changedCells(walking, model).filter((cell) => !inFolder(cell) && cell.x !== 0 && cell.x !== 7 && !(cell.y === 5 && cell.z === 5)), [], `${who} changed something besides the arms and the folder`);
          }
        }
});

test("the hands are on the folder and each arm runs from the shoulder to its hand without a gap", () => {
  for (const [outfit] of LOOK.outfits)
    for (const [pose, , frame] of carries) {
      const model = charVox({ ...plain, outfit }, pose, frame);
      for (const [hand, arm] of [[1, 0], [6, 7]]) {
        assert.equal(model.vox[5][5][hand], plain.skin, `${outfit} ${pose}`);
        const limb = cells(model).filter(({ x, y, z }) => z >= 5 && z <= 8 && y >= 2 && (x === arm || (x === hand && y === 5 && z === 5)));
        assert.ok(limb.some((cell) => cell.z === 8) && limb.some((cell) => cell.x === hand) && joined(limb), `${outfit} ${pose} arm ${arm}`);
      }
    }
});

test("a watch is on the wrist of the arm that carries", () => {
  const model = charVox({ ...plain, acc: ["watch"] }, "carry0", 0);
  assert.deepEqual(watchOf(model).map(({ y, z }) => [y, z]), [[4, 5]]);
});
