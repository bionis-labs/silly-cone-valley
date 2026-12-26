import assert from "node:assert/strict";
import { test } from "node:test";

import { showPack } from "./pack.ts";
import { charVox, LOOK, type Look, type Pose, type VoxelModel } from "./voxel.js";

const poses: Pose[] = ["work0", "work1", "wave0", "wave1", "still", "sleep", "done0", "done1", "freeze", "walk0", "walk1", "carry0", "carry1"];
const skin = "#f6d6bd";
const blue = "#5fa3d6";
const ombre = "#2f5d9a";
const headband = "#c8574a";
const bald: Look = { skin, hair: blue, style: "bald", shirt: "#6fbbe3", under: "#cde4f1", accent: "#f6ae8c", frame: "#cde4f1", acc: [] };
const wavyOf = (look: Look): Look => ({ ...look, style: "wavy" });
const extraSets = [[], ["watch"], ["headset", "mic"], ["headphones", "earrings"], ["headband", "scarf", "backpack"], ["headset", "mic", "glasses", "freckles", "brows", "backpack", "scarf"]];

const cellsOf = (model: VoxelModel) => model.vox.flatMap((layer, z) => layer.flatMap((row, y) => row.flatMap((colour, x) => (colour === null ? [] : [{ x, y, z, colour }]))));
const key = (x: number, y: number, z: number) => `${x},${y},${z}`;
const hairOf = (look: Look, pose: Pose, frame = 0, style = "wavy") => {
  const bare = new Map(cellsOf(charVox({ ...look, style: "bald" }, pose, frame)).map(({ x, y, z, colour }) => [key(x, y, z), colour]));
  return cellsOf(charVox({ ...look, style }, pose, frame)).filter(({ x, y, z, colour }) => bare.get(key(x, y, z)) !== colour);
};
const unreachedFromHead = (model: VoxelModel, hair: { x: number; y: number; z: number }[]) => {
  const own = new Set(hair.map(({ x, y, z }) => key(x, y, z)));
  const head = cellsOf(model).filter(({ colour, z }) => colour === skin && z >= 9 && z <= 15);
  const band = cellsOf(model).filter(({ colour, z }) => colour === headband && z >= 13);
  const joinable = new Set([...own, ...head.map(({ x, y, z }) => key(x, y, z)), ...band.map(({ x, y, z }) => key(x, y, z))]);
  const seen = new Set(head.map(({ x, y, z }) => key(x, y, z)));
  const queue = head.map(({ x, y, z }) => ({ x, y, z }));
  while (queue.length > 0) {
    const { x, y, z } = queue.pop()!;
    for (const [dx, dy, dz] of [[1, 0, 0], [-1, 0, 0], [0, 1, 0], [0, -1, 0], [0, 0, 1], [0, 0, -1]]) {
      const next = key(x + dx, y + dy, z + dz);
      if (joinable.has(next) && !seen.has(next)) {
        seen.add(next);
        queue.push({ x: x + dx, y: y + dy, z: z + dz });
      }
    }
  }
  return hair.filter(({ x, y, z }) => !seen.has(key(x, y, z)));
};
const lowest = (cells: { z: number }[]) => Math.min(...cells.map(({ z }) => z));
const runs = (series: boolean[]) => {
  const lengths: number[] = [];
  for (const [index, on] of series.entries()) {
    if (index > 0 && on === series[index - 1]) lengths[lengths.length - 1] += 1;
    else lengths.push(1);
  }
  return lengths;
};

test("Long, wavy is offered in the Long group right after Long and before Very long", () => {
  const ids = LOOK.styles.map(([id]) => id);
  assert.deepEqual(LOOK.styles[ids.indexOf("wavy")], ["wavy", "Long, wavy", "Long"]);
  assert.equal(ids.indexOf("wavy"), ids.indexOf("long") + 1);
  assert.equal(ids.indexOf("waist"), ids.indexOf("wavy") + 1);
});

test("the wavy style is well formed in every pose and frame with every outfit, bottom, extras and a second hair colour: inside the grid, real colours, every hair voxel joined to the head", () => {
  let figures = 0;
  for (const [outfit] of LOOK.outfits)
    for (const bottom of ["pants", "skirt"])
      for (const acc of extraSets)
        for (const hair2 of [undefined, ombre])
          for (const pose of poses)
            for (const frame of [0, 1]) {
              const look: Look = { ...bald, outfit, bottom, acc, hair2 };
              const who = `${outfit} ${bottom} ${acc.join("+")} ${hair2 ?? "one colour"} ${pose} ${frame}`;
              const model = charVox(wavyOf(look), pose, frame);
              figures += 1;
              assert.deepEqual([model.wd, model.dd, model.hd], [8, 7, 19], who);
              assert.equal(model.vox.length, 19, who);
              assert.ok(model.vox.every((layer) => layer.length === 7 && layer.every((row) => row.length === 8)), who);
              assert.ok(cellsOf(model).every(({ colour }) => /^#[0-9a-f]{6}$/.test(colour)), `${who} has a voxel that is not a colour`);
              const hair = hairOf(look, pose, frame);
              assert.ok(hair.length > 60, `${who} draws hardly any hair`);
              assert.deepEqual(unreachedFromHead(model, hair), [], `${who} has hair that is not joined to the head`);
            }
  assert.equal(figures, 18 * 2 * 6 * 2 * 13 * 2);
});

test("the hair never takes a voxel from the face, the eyes, the brows, the freckles, the ear cups, the headphones, the mic or the glasses", () => {
  const everything = ["headset", "mic", "headphones", "earrings", "glasses", "freckles", "brows"];
  for (const pose of poses) {
    const hy = pose === "sleep" ? 1 : 0;
    const hz = pose === "sleep" ? -1 : 0;
    const wavy = charVox(wavyOf({ ...bald, acc: everything }), pose, 0);
    const bare = charVox({ ...bald, acc: everything }, pose, 0);
    const plainHead = charVox(bald, pose, 0);
    for (const { x, y, z, colour } of cellsOf(bare)) {
      const isFeature = plainHead.vox[z][y][x] !== colour;
      if (isFeature) assert.equal(wavy.vox[z][y][x], colour, `${pose} ${x},${y},${z}`);
    }
    for (const { x, y, z } of cellsOf(wavy)) {
      const face = x >= 1 && x <= 6 && y >= 5 + hy && z >= 10 + hz && z <= 14 + hz;
      if (face) assert.equal(wavy.vox[z][y][x], bare.vox[z][y][x], `${pose} the face at ${x},${y},${z}`);
    }
  }
});

test("the hair has a fuller crown than Long and reaches past the shoulders to the chest: lower than Long, higher than Very long, in front and behind", () => {
  const tee: Look = { ...bald, outfit: "tee" };
  const reach = (style: string, within: (cell: { y: number }) => boolean = () => true) => lowest(hairOf(tee, "still", 0, style).filter(within));
  const behind = ({ y }: { y: number }) => y <= 1;
  assert.deepEqual([reach("long"), reach("wavy"), reach("waist")], [8, 4, 3]);
  assert.ok(reach("wavy", behind) < reach("long", behind) && reach("wavy", behind) > reach("waist", behind));
  assert.ok(hairOf(tee, "still", 0).every(({ y, z }) => y < 4 || z >= 10), "nothing lies over the front of the body");
  const crown = (style: string) => hairOf(tee, "still", 0, style).filter(({ z }) => z === 16).length;
  assert.equal(crown("long"), 0);
  assert.ok(crown("wavy") >= 12);
});

test("the fall is calm: the same on both sides, a straight curtain beside the head and behind the arm down to the chest, with nothing over the front of the body", () => {
  for (const outfit of ["tee", "trackjacket", "apron", "overalls"]) {
    const hair = hairOf({ ...bald, outfit }, "still");
    const has = (x: number, y: number, z: number) => hair.some((cell) => cell.x === x && cell.y === y && cell.z === z);
    for (const { x, y, z } of hair) assert.ok(has(7 - x, y, z), `${outfit} ${x},${y},${z} has no twin on the other side`);
    for (const side of [0, 7]) for (let z = 4; z <= 14; z++) assert.ok(has(side, 0, z) && has(side, 1, z), `${outfit} the side column breaks at z ${z}`);
    assert.ok(hair.every(({ y, z }) => y < 4 || z >= 10), `${outfit} has hair over the front of the body`);
  }
});

test("the back carries lighter strands that run slantwise down the hair, and a second hair colour dips everything from the nape down and leaves the crown in the first", () => {
  const tee: Look = { ...bald, outfit: "tee" };
  const backOf = (look: Look) => cellsOf(charVox(wavyOf(look), "still", 0)).filter(({ x, y, z }) => y === 0 && z >= 5 && z <= 11 && x >= 1 && x <= 6);
  const strands = backOf(tee).filter(({ colour }) => colour !== blue);
  assert.ok(strands.length >= 6);
  assert.ok(backOf({ ...tee, hair2: ombre }).every(({ colour }) => colour !== blue));
  const dipped = hairOf({ ...tee, hair2: ombre }, "still");
  assert.ok(dipped.filter(({ z }) => z <= 11).every(({ colour }) => colour !== blue));
  assert.ok(dipped.filter(({ z }) => z >= 13 && z <= 14).every(({ colour }) => colour === blue));
});

test("the pack does not use the wavy style", () => {
  const looks = [...Object.values(showPack.looks), showPack.youLook, showPack.fallbackLook];
  assert.ok(looks.every(({ style }) => style !== "wavy"));
});

test("a watch stays on the sleeve and never paints a hair voxel, standing, waving, typing and walking", () => {
  const strap = "#3a4156";
  for (const pose of ["still", "wave0", "work0", "walk0", "walk1"] as const) {
    const model = charVox(wavyOf({ ...bald, outfit: "tee", acc: ["watch"] }), pose, 0);
    const bare = charVox(wavyOf({ ...bald, outfit: "tee" }), pose, 0);
    assert.ok(cellsOf(model).some(({ colour }) => colour === strap), `${pose} has no watch`);
    for (const { x, y, z, colour } of cellsOf(bare)) if (colour === blue) assert.equal(model.vox[z][y][x], blue, `${pose} the watch took the hair at ${x},${y},${z}`);
  }
});
