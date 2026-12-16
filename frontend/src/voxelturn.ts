import type { VoxelModel } from "./voxel.js";

export const FACING_STEPS: readonly (readonly [number, number])[] = [
  [0, 1],
  [-1, 0],
  [0, -1],
  [1, 0],
];

export const quarterOf = (turns: number): number => ((Math.round(turns) % 4) + 4) % 4;

function quarterTurn(model: VoxelModel): VoxelModel {
  const { wd, dd, hd } = model;
  const vox = Array.from({ length: hd }, () => Array.from({ length: wd }, () => new Array<string | null>(dd).fill(null)));
  for (let z = 0; z < hd; z++) for (let j = 0; j < dd; j++) for (let i = 0; i < wd; i++) vox[z][i][dd - 1 - j] = model.vox[z][j][i];
  return { wd: dd, dd: wd, hd, vox };
}

export function turnModel(model: VoxelModel, turns: number): VoxelModel {
  let turned = model;
  for (let n = quarterOf(turns); n > 0; n--) turned = quarterTurn(turned);
  return turned;
}
