import assert from "node:assert/strict";
import { test } from "node:test";

import { showPack } from "./pack.ts";
import type { Look, Pose, VoxelModel } from "./voxel.js";
import { charVox, LOOK } from "./voxel.js";

const poses = ["work0", "work1", "wave0", "wave1", "still", "sleep", "done0", "done1", "freeze", "walk0", "walk1", "carry0", "carry1"] as const satisfies readonly Pose[];
const sky = "#6fbbe3";
const pale = "#cde4f1";
const peach = "#f6ae8c";
const plain: Look = { skin: "#f6d6bd", hair: "#5fa3d6", style: "bald", shirt: sky, under: pale, accent: peach, acc: [] };
const jacket: Look = { ...plain, outfit: "trackjacket" };
const celeste: Look = { ...jacket, style: "waist", frame: pale, acc: ["headset", "mic", "freckles", "emblem"] };
const at = (model: VoxelModel, x: number, y: number, z: number) => model.vox[z][y][x];
const cells = (model: VoxelModel) => model.vox.flatMap((layer, z) => layer.flatMap((row, y) => row.map((colour, x) => ({ x, y, z, colour }))));
const changedCells = (a: VoxelModel, b: VoxelModel) => {
  const others = cells(b);
  return cells(a).filter((cell, index) => cell.colour !== others[index].colour).map(({ x, y, z }) => `${x},${y},${z}`);
};
const cuff = "#5b99ba";
const cuffsOf = (model: VoxelModel) => cells(model).filter(({ x, y, colour }) => colour === cuff && !(x === 4 && y === 4));

test("the new swatches are entries of the hair, shirt, under, accent and frame palettes, each a distinct colour", () => {
  assert.deepEqual([LOOK.hairs.length, LOOK.shirts.length, LOOK.unders.length, LOOK.accents.length, LOOK.frames.length], [32, 32, 32, 32, 32]);
  for (const palette of [LOOK.hairs, LOOK.shirts, LOOK.unders, LOOK.accents, LOOK.frames, LOOK.skins, LOOK.pants, LOOK.shoes]) {
    assert.equal(new Set(palette).size, palette.length);
    assert.ok(palette.every((colour) => /^#[0-9a-f]{6}$/.test(colour)));
  }
  for (const colour of [sky, pale, peach]) for (const palette of [LOOK.shirts, LOOK.unders, LOOK.accents]) assert.ok(palette.includes(colour));
  assert.ok(LOOK.hairs.includes("#5fa3d6") && LOOK.hairs.includes("#c3e1f2") && LOOK.hairs.includes(peach));
  assert.ok(LOOK.frames.includes(pale) && LOOK.frames.includes(sky));
});

test("the track jacket and the chest emblem are offered, and the jacket takes an under layer", () => {
  assert.ok(LOOK.outfits.some(([id, label]) => id === "trackjacket" && label === "Track jacket, zipped"));
  assert.ok(LOOK.extras.some(([id, label]) => id === "emblem" && label === "Chest emblem"));
  assert.ok(LOOK.underOutfits.includes("trackjacket"));
});

test("the track jacket draws in every pose and frame inside the grid, with no marker colour left over and a body unlike a plain tee", () => {
  for (const pose of poses) {
    for (const frame of [0, 1]) {
      const model = charVox(jacket, pose, frame);
      assert.deepEqual([model.wd, model.dd, model.hd], [8, 7, 19]);
      assert.ok(cells(model).every(({ colour }) => colour === null || /^#[0-9a-f]{6}$/.test(colour)), pose);
      assert.ok(changedCells(model, charVox({ ...jacket, outfit: "tee" }, pose, frame)).length > 20, pose);
    }
  }
});

test("the track jacket: the centre of the body is the under colour, the sides are the shirt colour, the zip runs down the front and the collar stands around the neck", () => {
  const model = charVox(jacket, "still", 0);
  for (const z of [3, 5, 8]) {
    assert.equal(at(model, 2, 4, z), pale);
    assert.equal(at(model, 3, 4, z), pale);
    assert.equal(at(model, 5, 4, z), pale);
    assert.equal(at(model, 2, 1, z), pale);
  }
  assert.equal(at(model, 4, 4, 3), at(model, 4, 4, 8));
  assert.notEqual(at(model, 4, 4, 3), pale);
  assert.equal(at(model, 1, 2, 5), sky);
  assert.equal(at(model, 6, 2, 5), sky);
  for (const x of [2, 3, 4, 5]) assert.equal(at(model, x, 4, 9), pale);
  for (const [x, y] of [[2, 1], [5, 1], [2, 4], [5, 4]]) assert.equal(at(model, x, y, 9), pale);
});

test("the track jacket: a piping line in the accent colour runs down both sides of the front and round each sleeve at the shoulder seam, and the back and the arms stay plain", () => {
  const model = charVox(jacket, "still", 0);
  for (const z of [3, 4, 5, 6, 7]) for (const x of [1, 6]) assert.equal(at(model, x, 4, z), peach, `${x},4,${z}`);
  for (const x of [0, 7]) for (const y of [2, 3]) assert.equal(at(model, x, y, 8), peach, `${x},${y},8`);
  for (const x of [1, 6]) for (const z of [3, 5, 7]) assert.equal(at(model, x, 1, z), sky, `${x},1,${z}`);
  for (const x of [0, 7]) for (const y of [2, 3]) for (const z of [5, 6, 7]) assert.equal(at(model, x, y, z), sky, `${x},${y},${z}`);
  const other = charVox({ ...jacket, accent: "#112233" }, "still", 0);
  assert.equal(at(other, 1, 4, 5), "#112233");
});

test("the track jacket: each sleeve ends in a darker cuff next to the hand, in every pose", () => {
  for (const pose of poses) assert.ok(cuffsOf(charVox(jacket, pose, 0)).length >= 1, pose);
  assert.equal(cuffsOf(charVox(jacket, "wave0", 0)).length, 4);
  assert.equal(cuffsOf(charVox(jacket, "still", 0)).length, 4);
  assert.equal(at(charVox(jacket, "still", 0), 4, 4, 5), cuff);
});

test("the track jacket takes a pattern on its shirt colour without leaving a marker colour behind", () => {
  const striped = charVox({ ...jacket, pattern: "stripes" }, "still", 0);
  assert.ok(changedCells(striped, charVox(jacket, "still", 0)).length > 0);
  assert.ok(cells(striped).every(({ colour }) => colour === null || /^#[0-9a-f]{6}$/.test(colour)));
});

test("the emblem draws a small peach mark with a lighter highlight on the upper chest and touches nothing else", () => {
  for (const pose of poses) {
    const without = charVox(jacket, pose, 0);
    const withIt = charVox({ ...jacket, acc: ["emblem"] }, pose, 0);
    assert.deepEqual(changedCells(without, withIt), ["2,4,6", "3,4,6", "2,4,7", "3,4,7"], pose);
  }
  const model = charVox({ ...jacket, acc: ["emblem"] }, "still", 0);
  assert.equal(at(model, 3, 4, 7), peach);
  assert.equal(at(model, 2, 4, 6), peach);
  assert.notEqual(at(model, 2, 4, 7), peach);
  assert.notEqual(at(model, 3, 4, 6), peach);
});

test("the emblem is not the chest print: they draw different voxels, and the emblem stays visible beside a print apart from the one voxel the print covers", () => {
  const emblem = charVox({ ...plain, acc: ["emblem"] }, "still", 0);
  const print = charVox({ ...plain, acc: ["print"] }, "still", 0);
  const bare = charVox(plain, "still", 0);
  assert.notDeepEqual(changedCells(bare, emblem), changedCells(bare, print));
  const both = charVox({ ...plain, acc: ["emblem", "print"] }, "still", 0);
  for (const [x, y, z] of [[2, 4, 6], [2, 4, 7], [3, 4, 7]]) assert.equal(at(both, x, y, z), at(emblem, x, y, z), `${x},${y},${z}`);
  assert.equal(at(both, 3, 4, 6), at(print, 3, 4, 6));
});

test("the emblem is drawn in every pose, inside the grid, on every outfit", () => {
  for (const [outfit] of LOOK.outfits) {
    for (const pose of poses) {
      const model = charVox({ ...plain, outfit, acc: ["emblem"] }, pose, 0);
      assert.deepEqual([model.wd, model.dd, model.hd], [8, 7, 19]);
      assert.ok(changedCells(charVox({ ...plain, outfit }, pose, 0), model).length >= 1, `${outfit} ${pose}`);
    }
  }
});

test("the headset is the dark frame colour as before unless a frame colour is set, and then it takes that colour", () => {
  const dark = "#222638";
  const headset: Look = { ...plain, acc: ["headset"] };
  const model = charVox(headset, "still", 0);
  assert.equal(at(model, 0, 2, 11), dark);
  assert.equal(at(model, 7, 3, 12), dark);
  assert.equal(at(model, 1, 6, 10), dark);
  const framed = charVox({ ...headset, frame: pale }, "still", 0);
  assert.equal(at(framed, 0, 2, 11), pale);
  assert.equal(at(framed, 7, 3, 12), pale);
  assert.equal(at(framed, 1, 6, 10), pale);
});

test("the mic piece adds a boom of the headset's colour with a tip in the shirt colour, and only beside a headset", () => {
  const headset: Look = { ...plain, acc: ["headset"] };
  const bare = charVox(headset, "still", 0);
  const boomed = charVox({ ...headset, acc: ["headset", "mic"] }, "still", 0);
  assert.deepEqual(changedCells(bare, boomed), ["0,4,10", "0,5,10", "0,6,10", "2,6,10", "3,6,10"]);
  assert.equal(at(boomed, 3, 6, 10), sky);
  assert.equal(at(boomed, 0, 5, 10), "#222638");
  assert.equal(at(boomed, 3, 5, 11), at(bare, 3, 5, 11));
  const framed = charVox({ ...headset, acc: ["headset", "mic"], frame: pale }, "still", 0);
  assert.equal(at(framed, 0, 4, 10), pale);
  assert.equal(at(framed, 3, 6, 10), sky);
  assert.deepEqual(changedCells(charVox(plain, "still", 0), charVox({ ...plain, acc: ["mic"] }, "still", 0)), []);
  for (const pose of poses) assert.deepEqual(changedCells(charVox(plain, pose, 0), charVox({ ...plain, acc: ["mic"] }, pose, 0)), [], pose);
});

test("the mic's tip lands under the mouth and not on it, and in the sleeping pose only the cheek end is drawn", () => {
  const model = charVox({ ...plain, acc: ["headset", "mic"] }, "still", 0);
  assert.equal(at(model, 3, 5, 11), "#a8574a");
  assert.equal(at(model, 4, 5, 11), "#a8574a");
  assert.equal(at(model, 3, 6, 11), null);
  assert.equal(at(model, 2, 6, 11), null);
  const sleeping = (acc: string[]) => charVox({ ...plain, acc }, "sleep", 0);
  assert.deepEqual(changedCells(sleeping(["headset"]), sleeping(["headset", "mic"])), ["0,5,9", "0,6,9"]);
});

test("the headset with its mic draws in every pose inside the grid, and the figure of the owner (a headset, no frame colour, no mic) is unchanged", () => {
  for (const pose of poses) {
    const model = charVox(celeste, pose, 0);
    assert.deepEqual([model.wd, model.dd, model.hd], [8, 7, 19]);
    assert.ok(cells(model).every(({ colour }) => colour === null || /^#[0-9a-f]{6}$/.test(colour)));
    assert.ok(cells(model).filter(({ colour }) => colour === peach).length >= 4, pose);
  }
  const you = charVox(showPack.youLook, "work0", 0);
  assert.equal(at(you, 0, 2, 11), "#222638");
  assert.equal(at(you, 3, 6, 10), null);
});

test("the assembled Celeste draws every pose in two frames with a body, a head and the three colours of the reference", () => {
  for (const pose of poses) {
    for (const frame of [0, 1]) {
      const colours = new Set(cells(charVox(celeste, pose, frame)).map(({ colour }) => colour));
      for (const wanted of [sky, pale, peach, "#5fa3d6"]) assert.ok(colours.has(wanted), `${pose} ${frame} ${wanted}`);
    }
  }
});
