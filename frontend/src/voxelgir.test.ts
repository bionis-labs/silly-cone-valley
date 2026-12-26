import assert from "node:assert/strict";
import { test } from "node:test";

import { charVox, LOOK, type Look, type Pose } from "./voxel.js";

const poses: Pose[] = ["work0", "work1", "wave0", "wave1", "still", "sleep", "done0", "done1", "freeze", "walk0", "walk1", "carry0", "carry1"];
const base: Look = { skin: "#f6d6bd", hair: "#3a2a22", style: "part", shirt: "#6fbbe3", under: "#cde4f1", accent: "#f6ae8c", frame: "#cde4f1", acc: [] };
const withPiece = (id: string): Look => ({ ...base, acc: [id] });
const flat = (look: Look, pose: Pose) => JSON.stringify(charVox(look, pose, 0).vox);
const pieces = [
  ["girhood", "GIR hood", "#7ad82a"],
  ["pikachuhood", "Pikachu hood", "#f6d23a"],
  ["strawhat", "Straw hat", "#e0c068"],
  ["scoutcape", "Scout cloak", "#4f6b3a"],
  ["fawkes", "Guy Fawkes mask", "#f4f1ea"],
] as const;
const listed = (id: string) => [...LOOK.fun, ...LOOK.extras, ...LOOK.faces].some(([listedId]) => listedId === id);

test("each fan piece is listed with its label and changes the figure in every pose", () => {
  for (const [id, label, colour] of pieces) {
    assert.ok([...LOOK.fun, ...LOOK.extras, ...LOOK.faces].some(([listedId, listedLabel]) => listedId === id && listedLabel === label), id);
    assert.ok(listed(id));
    for (const pose of poses) {
      assert.notEqual(flat(withPiece(id), pose), flat(base, pose), `${id} ${pose}`);
      assert.ok(flat(withPiece(id), pose).includes(colour), `${id} ${pose} lacks ${colour}`);
    }
  }
});

test("the hoods stay inside the grid and leave the body below the neck alone", () => {
  for (const id of ["girhood", "pikachuhood"]) {
    for (const pose of poses) {
      const plain = charVox(base, pose, 0).vox, worn = charVox(withPiece(id), pose, 0).vox;
      assert.equal(worn.length, plain.length);
      for (let z = 0; z < 8; z++) assert.deepEqual(worn[z], plain[z], `${id} ${pose} z${z}`);
    }
  }
});
