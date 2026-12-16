import { build } from "./floormodels.ts";
import type { Facing, Waypoint } from "./floorpath.ts";
import type { Animal, CatColour, DogColour, PetColour } from "./petmodel.ts";
import type { VoxelModel } from "./voxel.js";

export const PET_POSES = ["stand", "walk0", "walk1", "sit", "sleep", "petted"] as const;
export type PetPose = (typeof PET_POSES)[number];

export type PetSize = { w: number; d: number; h: number };

type Roles = { body: string; dark: string; light: string; spot: string; eye: string; nose: string };
type Piece = readonly [number, number, number, number, number, number, string | null];

const INK = "#1b1b22";
const GOLD_EYE = "#f2d34a";
const PINK = "#e8909f";

const cat = (body: string, dark: string, light: string, eye = INK, nose = PINK): Roles => ({ body, dark, light, spot: body, eye, nose });
const dog = (body: string, dark: string, light: string, spot = body, eye = INK, nose = "#2a2226"): Roles => ({ body, dark, light, spot, eye, nose });

export const CAT_ROLES: Record<CatColour, Roles> = {
  orange: cat("#e08a3c", "#b5601c", "#f6d9a8"),
  black: cat("#2c2c34", "#1b1b21", "#3d3d47", GOLD_EYE, "#6e4a55"),
  grey: cat("#8f949e", "#6a6e78", "#c8ccd4"),
  white: cat("#f4f4f1", "#d6d6d2", "#ffffff"),
  cream: cat("#f1dcab", "#d9b97c", "#fbf0d4"),
};

export const DOG_ROLES: Record<DogColour, Roles> = {
  golden: dog("#dba744", "#b37b22", "#f3dca0"),
  brown: dog("#7d4c2b", "#503018", "#b58f66"),
  black: dog("#2c2c34", "#1b1b21", "#50505a", "#2c2c34", GOLD_EYE, "#0d0d10"),
  white: dog("#f4f4f1", "#cfcfca", "#ffffff"),
  spotted: dog("#f4f4f1", "#3a3436", "#ffffff", "#3a3436"),
};

export const CAT_SIZE: PetSize = { w: 3, d: 8, h: 6 };
export const DOG_SIZE: PetSize = { w: 5, d: 9, h: 8 };
export const CURL_SIZE: PetSize = { w: 4, d: 5, h: 3 };

export const sizeOf = (animal: Animal, pose: PetPose): PetSize => (pose === "sleep" ? CURL_SIZE : animal === "cat" ? CAT_SIZE : DOG_SIZE);

function pieces(size: PetSize, list: readonly Piece[]): VoxelModel {
  return build(size.w, size.d, size.h, (x, y, z) => {
    let colour: string | undefined;
    for (const [x0, y0, z0, x1, y1, z1, paint] of list) if (x >= x0 && x <= x1 && y >= y0 && y <= y1 && z >= z0 && z <= z1) colour = paint ?? undefined;
    return colour;
  });
}

const lifted = (pose: PetPose, hindLeft: boolean, frontRight: boolean): boolean => (pose === "walk0" ? hindLeft : pose === "walk1" ? frontRight : false);

function catPieces(pose: PetPose, r: Roles): Piece[] {
  const up = pose === "walk0" || pose === "walk1";
  const swing = pose === "walk0" ? 0 : 2;
  const eyes = pose === "petted" ? r.dark : r.eye;
  if (pose === "sit" || pose === "petted") {
    return [
      [0, 1, 0, 2, 3, 1, r.body],
      [1, 0, 0, 1, 0, pose === "petted" ? 3 : 1, r.body],
      [1, 0, pose === "petted" ? 3 : 1, 1, 0, pose === "petted" ? 3 : 1, r.dark],
      [0, 3, 1, 2, 4, 3, r.body],
      [1, 2, 1, 1, 2, 1, r.dark],
      [0, 5, 0, 0, 5, 2, r.body],
      [2, 5, 0, 2, 5, 2, r.body],
      [1, 5, 0, 1, 5, 2, r.light],
      [0, 5, 0, 0, 5, 0, r.light],
      [2, 5, 0, 2, 5, 0, r.light],
      [0, 5, 3, 2, 7, 4, r.body],
      [0, 7, 3, 0, 7, 3, r.light],
      [2, 7, 3, 2, 7, 3, r.light],
      [0, 7, 4, 0, 7, 4, eyes],
      [2, 7, 4, 2, 7, 4, eyes],
      [1, 7, 3, 1, 7, 3, r.nose],
      [0, 6, 5, 0, 6, 5, r.dark],
      [2, 6, 5, 2, 6, 5, r.dark],
    ];
  }
  const legs: Piece[] = [
    [0, 1, lifted(pose, true, false) ? 1 : 0, 0, 1, 1, lifted(pose, true, false) ? r.body : r.light],
    [2, 1, lifted(pose, false, true) ? 1 : 0, 2, 1, 1, lifted(pose, false, true) ? r.body : r.light],
    [0, 4, lifted(pose, false, true) ? 1 : 0, 0, 4, 1, lifted(pose, false, true) ? r.body : r.light],
    [2, 4, lifted(pose, true, false) ? 1 : 0, 2, 4, 1, lifted(pose, true, false) ? r.body : r.light],
  ];
  if (pose === "sleep") {
    return [
      [0, 0, 0, 3, 4, 0, r.body],
      [0, 0, 0, 0, 0, 0, null],
      [3, 0, 0, 3, 0, 0, null],
      [0, 0, 1, 3, 2, 1, r.body],
      [1, 1, 1, 1, 1, 1, r.dark],
      [2, 0, 1, 2, 0, 1, r.dark],
      [1, 3, 0, 2, 4, 1, r.body],
      [1, 3, 2, 1, 3, 2, r.dark],
      [2, 3, 2, 2, 3, 2, r.dark],
      [1, 4, 1, 2, 4, 1, r.dark],
      [3, 1, 1, 3, 3, 1, r.dark],
    ];
  }
  return [
    ...legs,
    [0, 1, 2, 2, 4, 3, r.body],
    [1, 2, 3, 1, 2, 3, r.dark],
    [1, 4, 3, 1, 4, 3, r.dark],
    [0, 5, 3, 2, 7, 4, r.body],
    [0, 7, 3, 0, 7, 3, r.light],
    [2, 7, 3, 2, 7, 3, r.light],
    [0, 7, 4, 0, 7, 4, r.eye],
    [2, 7, 4, 2, 7, 4, r.eye],
    [1, 7, 3, 1, 7, 3, r.nose],
    [0, 6, 5, 0, 6, 5, r.dark],
    [2, 6, 5, 2, 6, 5, r.dark],
    [1, 0, 2, 1, 0, 4, r.body],
    up ? [swing, 0, 5, swing, 0, 5, r.dark] : [1, 0, 5, 1, 0, 5, r.dark],
  ];
}

function dogPieces(pose: PetPose, r: Roles): Piece[] {
  const up = pose === "walk0" || pose === "walk1";
  const wag = pose === "walk0" ? 1 : 3;
  const eyes = pose === "petted" ? r.dark : r.eye;
  const head: Piece[] = [
    [1, 6, 4, 3, 7, 6, r.body],
    [2, 7, 4, 2, 7, 4, r.light],
    [2, 8, 4, 2, 8, 5, r.light],
    [2, 8, 5, 2, 8, 5, r.nose],
    [1, 7, 5, 1, 7, 5, eyes],
    [3, 7, 5, 3, 7, 5, eyes],
    [0, 6, 4, 0, 6, 5, r.dark],
    [4, 6, 4, 4, 6, 5, r.dark],
  ];
  if (pose === "sit" || pose === "petted") {
    return [
      [1, 1, 0, 3, 4, 2, r.body],
      [1, 4, 1, 3, 5, 5, r.body],
      [1, 3, 2, 3, 4, 2, r.spot],
      [1, 6, 0, 1, 6, 3, r.body],
      [3, 6, 0, 3, 6, 3, r.body],
      [2, 6, 1, 2, 6, 3, r.light],
      [1, 6, 0, 1, 6, 0, r.light],
      [3, 6, 0, 3, 6, 0, r.light],
      ...head,
      [2, 0, 0, 2, 1, 0, r.body],
      pose === "petted" ? [2, 0, 1, 2, 0, 4, r.body] : [2, 0, 1, 2, 0, 1, r.dark],
    ];
  }
  if (pose === "sleep") {
    return [
      [0, 0, 0, 3, 4, 0, r.body],
      [0, 0, 0, 0, 0, 0, null],
      [3, 0, 0, 3, 0, 0, null],
      [0, 0, 1, 3, 2, 1, r.body],
      [1, 1, 1, 2, 2, 1, r.spot],
      [1, 3, 0, 2, 4, 1, r.body],
      [1, 4, 0, 2, 4, 0, r.light],
      [1, 4, 1, 2, 4, 1, r.dark],
      [0, 3, 1, 0, 3, 1, r.dark],
      [3, 3, 1, 3, 3, 1, r.dark],
      [3, 1, 1, 3, 3, 1, r.dark],
    ];
  }
  return [
    [1, 2, lifted(pose, true, false) ? 1 : 0, 1, 2, 2, r.body],
    [3, 2, lifted(pose, false, true) ? 1 : 0, 3, 2, 2, r.body],
    [1, 6, lifted(pose, false, true) ? 1 : 0, 1, 6, 2, r.body],
    [3, 6, lifted(pose, true, false) ? 1 : 0, 3, 6, 2, r.body],
    [1, 2, 0, 1, 2, 0, lifted(pose, true, false) ? null : r.light],
    [3, 2, 0, 3, 2, 0, lifted(pose, false, true) ? null : r.light],
    [1, 6, 0, 1, 6, 0, lifted(pose, false, true) ? null : r.light],
    [3, 6, 0, 3, 6, 0, lifted(pose, true, false) ? null : r.light],
    [1, 2, 3, 3, 6, 4, r.body],
    [1, 3, 4, 3, 5, 4, r.spot],
    ...head,
    [2, 1, 4, 2, 1, 4, r.body],
    up ? [wag, 0, 5, wag, 0, 6, r.body] : [2, 0, 5, 2, 0, 6, r.body],
    up ? [wag, 0, 6, wag, 0, 6, r.dark] : [2, 0, 6, 2, 0, 6, r.dark],
  ];
}

const made = new Map<string, VoxelModel>();

export function petModel(animal: Animal, colour: PetColour, pose: PetPose): VoxelModel {
  const key = `${animal}|${colour}|${pose}`;
  const known = made.get(key);
  if (known !== undefined) return known;
  const model = animal === "cat" ? pieces(sizeOf("cat", pose), catPieces(pose, CAT_ROLES[colour as CatColour])) : pieces(sizeOf("dog", pose), dogPieces(pose, DOG_ROLES[colour as DogColour]));
  made.set(key, model);
  return model;
}

export const HEART = "#e8506a";

export type PetDraw = { animal: Animal; colour: PetColour; pos: Waypoint; z: number; facing: Facing; heading?: number; pose: PetPose; petted: boolean };
