import type { Look, Pose, Voxel, VoxelModel } from "./voxel.js";
import { bustTop, charVox, LOOK } from "./voxel.js";

type Equal<A, B> = (<T>() => T extends A ? 1 : 2) extends <T>() => T extends B ? 1 : 2 ? true : false;
type Expect<T extends true> = T;

type Required_ = "skin" | "hair" | "style" | "shirt" | "acc";
type Optional_ = "hair2" | "outfit" | "pattern" | "accent" | "under" | "bottom" | "pants" | "shoes" | "frame" | "beard" | "beard2" | "hair_split" | "beard_split" | "acc_colours";

export type VoxelContract = [
  Expect<Equal<typeof charVox, (look: Look, pose: Pose, frame: number) => VoxelModel>>,
  Expect<Equal<typeof bustTop, (model: VoxelModel) => number>>,
  Expect<Equal<VoxelModel, { wd: number; dd: number; hd: number; vox: Voxel[][][] }>>,
  Expect<Equal<Voxel, string | null>>,
  Expect<Equal<Pose, "work0" | "work1" | "wave0" | "wave1" | "still" | "sleep" | "done0" | "done1" | "freeze" | "walk0" | "walk1" | "carry0" | "carry1">>,
  Expect<Equal<keyof Look, Required_ | Optional_>>,
  Expect<Equal<Required<Pick<Look, Required_>>, Pick<Look, Required_>>>,
  Expect<Equal<Partial<Pick<Look, Optional_>>, Pick<Look, Optional_>>>,
  Expect<Equal<Look["acc"], string[]>>,
  Expect<Equal<Look["hair"], string>>,
  Expect<Equal<typeof LOOK.styles, [string, string, string][]>>,
  Expect<Equal<typeof LOOK.defaults, { pants: string; shoes: string; under: string; accent: string }>>,
];
