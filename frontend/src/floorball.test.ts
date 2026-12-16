import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { test } from "node:test";

import { BALL_BLUE, BALL_GOLD, BALL_HEIGHT, BALL_SPINS, BALL_YELLOW, ballModel, ballSize, CLOSED_SIZE, openFrame, OPEN_SIZE, type BallState } from "./floorball.ts";
import type { VoxelModel } from "./voxel.js";

const colours = (model: VoxelModel): Map<string, number> => {
  const count = new Map<string, number>();
  for (const layer of model.vox) for (const row of layer) for (const voxel of row) if (voxel !== null) count.set(voxel, (count.get(voxel) ?? 0) + 1);
  return count;
};

const digest = (model: VoxelModel): string => createHash("sha256").update(JSON.stringify(model.vox)).digest("hex").slice(0, 16);

test("the three states are three different drawings: closed blue, open and closed yellow", () => {
  const states: BallState[] = ["blue", "open", "yellow"];
  const drawings = states.map((state) => digest(ballModel(state)));
  assert.equal(new Set(drawings).size, 3);
});

test("closed blue shows mostly blue, closed yellow mostly yellow, each with the gold trim and a little of the other colour", () => {
  const blue = colours(ballModel("blue"));
  const yellow = colours(ballModel("yellow"));
  assert.ok(blue.get(BALL_BLUE)! > blue.get(BALL_YELLOW)! * 4);
  assert.ok(yellow.get(BALL_YELLOW)! > yellow.get(BALL_BLUE)! * 4);
  for (const count of [blue, yellow]) {
    assert.ok(count.get(BALL_GOLD)! > 0);
    assert.ok(count.get(BALL_BLUE)! > 0 && count.get(BALL_YELLOW)! > 0);
  }
  for (const state of ["blue", "yellow"] as const) assert.deepEqual([ballModel(state).wd, ballModel(state).dd, ballModel(state).hd], [CLOSED_SIZE, CLOSED_SIZE, BALL_HEIGHT]);
});

test("open shows both colours in equal parts, wider than the closed ball, and it turns: every spin frame is a different drawing", () => {
  const count = colours(ballModel("open"));
  assert.ok(Math.abs(count.get(BALL_BLUE)! - count.get(BALL_YELLOW)!) <= count.get(BALL_BLUE)! * 0.35);
  assert.deepEqual([ballModel("open").wd, ballModel("open").dd, ballModel("open").hd], [OPEN_SIZE, OPEN_SIZE, BALL_HEIGHT]);
  assert.ok(OPEN_SIZE > CLOSED_SIZE);
  const frames = Array.from({ length: BALL_SPINS }, (_, spin) => digest(ballModel("open", spin)));
  assert.equal(new Set(frames).size, BALL_SPINS);
  assert.equal(ballModel("open", BALL_SPINS), ballModel("open", 0), "the frames wrap");
  assert.equal(ballModel("open", -1), ballModel("open", BALL_SPINS - 1));
  assert.equal(ballSize("open"), OPEN_SIZE);
  assert.equal(ballSize("blue"), CLOSED_SIZE);
});

test("the turn is seamless: one more frame than the last is the first again, voxel for voxel, and the colours do not swap anywhere in the loop", () => {
  assert.deepEqual(openFrame(BALL_SPINS).vox, openFrame(0).vox);
  const half = openFrame(BALL_SPINS / 2);
  assert.notDeepEqual(half.vox, openFrame(0).vox, "a quarter of the way round the petals have changed places");
  const blue = (frame: VoxelModel) => colours(frame).get(BALL_BLUE)!;
  const shares = Array.from({ length: BALL_SPINS + 1 }, (_, spin) => blue(openFrame(spin)));
  assert.ok(Math.max(...shares) - Math.min(...shares) <= 8, `the blue share stays steady along the loop: ${shares.join()}`);
});

test("a closed ball seen from above shows its own colour: the top is the body's, with one voxel of the other", () => {
  const top = (state: "blue" | "yellow") => ballModel(state).vox[BALL_HEIGHT - 1].flat();
  const own = (state: "blue" | "yellow", colour: string) => top(state).filter((voxel) => voxel === colour).length;
  assert.deepEqual([own("blue", BALL_BLUE), own("blue", BALL_YELLOW)], [4, 1]);
  assert.deepEqual([own("yellow", BALL_YELLOW), own("yellow", BALL_BLUE)], [4, 1]);
});

test("a model is built once and shared, so the drawer bakes one picture of it", () => {
  assert.equal(ballModel("blue"), ballModel("blue"));
  assert.equal(ballModel("open", 3), ballModel("open", 3));
});

test("the drawings are pinned: a change to a colour or a voxel is a change to the owner's ball", () => {
  assert.deepEqual(
    { blue: digest(ballModel("blue")), yellow: digest(ballModel("yellow")), open: Array.from({ length: BALL_SPINS }, (_, spin) => digest(ballModel("open", spin))) },
    {
      blue: "5bbbc97c5d03cec6",
      yellow: "2241a1e66eb875c0",
      open: ["a2f3aa94574eaa17", "72ec8316eb8951e2", "92b2022f9b755932", "7c9b5ded19815d97", "2145a19d7a65141a", "d5eb468b8552ac02", "c8244386e96c7586", "196e93b3fb99478b"],
    },
  );
});
