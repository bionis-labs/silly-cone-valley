import { charVox, type Look, type Voxel, type VoxelModel } from "./voxel.js";

export const OWNER_POSES = ["stretch0", "stretch1", "sip0", "sip1", "lean", "phone0", "phone1", "nod0", "nod1", "lookup", "slump", "cheer0", "cheer1"] as const;
export type OwnerPose = (typeof OWNER_POSES)[number];

type Part = 0 | 1 | 2 | 3 | 4 | 5;
type Bone = readonly [x: number, y: number, z: number, part: Part];
type Thing = readonly [x: number, y: number, z: number, colour: string];
type Shape = { arms?: readonly Bone[]; things?: readonly Thing[]; headphones?: boolean; nod?: boolean; raise?: boolean };

const ARM_X = [0, 7] as const;
const HAND = 3;
const HEAD = 10;
const MUG = "#e8504a";
const COFFEE = "#5a3522";
const PHONE = "#1c2030";
const SCREEN = "#8fd3f4";

const column = (x: number, ys: readonly number[], zs: readonly number[], part: Part): Bone[] => ys.flatMap((y) => zs.map((z): Bone => [x, y, z, part]));

const mirrored = (bones: readonly Bone[]): Bone[] => [...bones, ...bones.map(([x, y, z, part]): Bone => [7 - x, y, z, part])];

const upright = (x: number, from: number, parts: readonly Part[]): Bone[] => parts.flatMap((part, k) => column(x, [2, 3], [from + k], part));

const HANDS_TO_FACE: readonly Bone[] = mirrored([...upright(0, 6, [3, 4, 5]), ...column(0, [4], [7], 2), ...column(1, [5], [8], 1), ...column(2, [6], [8, 9], 0)]);
const ARM_UP = (x: number): Bone[] => [...upright(x, 8, [5, 4, 3, 3, 2]), ...column(x, [1, 2], [13, 14], 2), ...column(x, [1, 2], [15], 1), ...column(x, [0, 1], [16, 17], 0)];
const ARM_HALF = (x: number): Bone[] => [...upright(x, 8, [5, 4, 3]), ...column(x, [2, 3], [11], 2), ...column(x, [2, 3], [12], 1), ...column(x, [2, 3], [13], 0)];
const ARM_POINT: readonly Bone[] = [...ARM_UP(7), ...upright(0, 8, [5, 4, 3]), ...column(0, [2, 3], [11], 0)];

const SHAPES: Record<OwnerPose, Shape> = {
  stretch0: { arms: mirrored([...upright(0, 8, [5, 4, 3, 3, 2]), ...column(0, [1, 2], [13, 14], 2), ...column(0, [1, 2], [15], 1), ...column(0, [0, 1], [16, 17], 0)]) },
  stretch1: { arms: mirrored([...upright(0, 8, [5, 4, 3, 3, 2]), ...column(0, [1, 2], [13, 14, 15], 2), ...column(1, [0, 1], [16], 1), ...column(2, [0, 1], [17], 0), ...column(3, [0, 1], [17], 0)]) },
  sip0: {
    arms: [...column(0, [2, 3], [3], 0), ...upright(0, 4, [1, 2, 3, 4, 5]), ...upright(7, 6, [3, 4, 5]), ...column(7, [4], [7], 2), ...column(7, [5], [8], 1), ...column(7, [6], [8, 9], 0)],
    things: [...[5, 6].flatMap((x) => [8, 9].map((z): Thing => [x, 6, z, MUG])), [5, 6, 10, COFFEE], [6, 6, 10, COFFEE]],
  },
  sip1: {
    arms: [...column(0, [2, 3], [3], 0), ...upright(0, 4, [1, 2, 3, 4, 5]), ...column(7, [2, 3], [8], 5), ...column(7, [4], [8, 9], 4), ...column(7, [5], [9, 10], 2), ...column(6, [6], [10], 1), ...column(6, [6], [11], 0)],
    things: [...[4, 5].flatMap((x) => [10, 11].map((z): Thing => [x, 6, z, MUG])), [4, 6, 12, COFFEE], [5, 6, 12, COFFEE]],
  },
  lean: { arms: mirrored([...upright(0, 8, [5, 4, 3]), ...column(0, [1, 2, 3], [11, 12], 2), ...column(0, [1, 2], [13], 2), ...column(1, [0], [12, 13], 1), ...column(2, [0], [12, 13], 0)]) },
  phone0: {
    arms: mirrored([...upright(0, 6, [3, 4, 5]), ...column(0, [4], [7], 2), ...column(1, [5], [8], 1), ...column(2, [6], [8, 9], 0)]),
    things: [...[3, 4].flatMap((x) => [8, 9].map((z): Thing => [x, 6, z, PHONE])), [3, 6, 10, SCREEN], [4, 6, 10, SCREEN]],
    nod: true,
  },
  phone1: {
    arms: [...mirrored([...upright(0, 6, [3, 4, 5]), ...column(0, [4], [7], 2), ...column(1, [5], [8], 1)]), ...column(2, [6], [8, 9], 0), ...column(5, [6], [9, 10], 0)],
    things: [...[3, 4].flatMap((x) => [8, 9].map((z): Thing => [x, 6, z, PHONE])), [3, 6, 10, SCREEN], [4, 6, 10, PHONE]],
    nod: true,
  },
  nod0: { headphones: true },
  nod1: { headphones: true, nod: true },
  lookup: { arms: ARM_POINT, raise: true },
  slump: { arms: HANDS_TO_FACE, nod: true },
  cheer0: { arms: [...ARM_UP(0), ...ARM_HALF(7)] },
  cheer1: { arms: [...ARM_UP(7), ...ARM_HALF(0)] },
};

function lowered(vox: Voxel[][][]) {
  const moved: [number, number, number, string][] = [];
  for (let z = HEAD; z < vox.length; z++)
    for (let y = 0; y < vox[z].length; y++)
      for (let x = 0; x < vox[z][y].length; x++) {
        const colour = vox[z][y][x];
        if (colour === null) continue;
        moved.push([x, y, z - 1, colour]);
        vox[z][y][x] = null;
      }
  for (const [x, y, z, colour] of moved) vox[z][y][x] = colour;
}

function raised(vox: Voxel[][][]) {
  for (let z = vox.length - 2; z >= HEAD; z--) vox[z + 1] = vox[z].map((row) => [...row]);
  vox[HEAD] = vox[HEAD - 1].map((row) => [...row]);
}

export function ownerVox(look: Look, pose: OwnerPose): VoxelModel {
  const shape = SHAPES[pose];
  const worn = shape.headphones && !look.acc.includes("headphones") ? { ...look, acc: [...look.acc, "headphones"] } : look;
  const model = charVox(worn, "still", 0);
  const vox = model.vox;
  const sleeve = ARM_X.map((x) => Array.from({ length: 6 }, (_, part) => vox[HAND + part][2][x]));
  if (shape.arms !== undefined)
    for (const x of ARM_X)
      for (let z = HAND; z < HAND + 6; z++)
        for (const y of [2, 3]) vox[z][y][x] = null;
  if (shape.nod) lowered(vox);
  if (shape.raise) raised(vox);
  for (const [x, y, z, part] of shape.arms ?? []) vox[z][y][x] = sleeve[x < 4 ? 0 : 1][part];
  for (const [x, y, z, colour] of shape.things ?? []) vox[z][y][x] = colour;
  return model;
}
