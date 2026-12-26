export type Pose = "work0" | "work1" | "wave0" | "wave1" | "still" | "sleep" | "done0" | "done1" | "freeze" | "walk0" | "walk1" | "carry0" | "carry1";

export type Look = {
  skin: string;
  hair: string;
  hair2?: string;
  style: string;
  shirt: string;
  outfit?: string;
  pattern?: string;
  accent?: string;
  under?: string;
  bottom?: string;
  pants?: string;
  shoes?: string;
  frame?: string;
  beard?: string;
  beard2?: string;
  hair_split?: string;
  beard_split?: string;
  acc_colours?: Record<string, string>;
  acc: string[];
};

export type Voxel = string | null;

export type VoxelModel = {
  wd: number;
  dd: number;
  hd: number;
  vox: Voxel[][][];
};

export const LOOK: {
  styles: [string, string, string][];
  skins: string[];
  hairs: string[];
  shirts: string[];
  pants: string[];
  shoes: string[];
  unders: string[];
  accents: string[];
  frames: string[];
  patterns: [string, string][];
  outfits: [string, string][];
  underOutfits: string[];
  bottoms: [string, string][];
  glasses: [string, string][];
  faces: [string, string][];
  extras: [string, string][];
  fun: [string, string][];
  splits: [string, string, string][];
  accDefaults: Record<string, string>;
  genAccs: string[][];
  genBottoms: string[];
  defaults: { pants: string; shoes: string; under: string; accent: string };
};

export function charVox(look: Look, pose: Pose, frame: number): VoxelModel;

export function bustTop(model: VoxelModel): number;
