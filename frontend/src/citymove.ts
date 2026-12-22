import type { CityCamera } from "./citycamera.ts";
import { pathOf, type Building, type City, type Rect } from "./citymodel.ts";

export const MOVE_MS = 600;
export const FADE_OVER_MS = 33;

export const eased = (part: number): number => 1 - (1 - Math.min(1, Math.max(0, part))) ** 3;

const mix = (from: number, to: number, share: number): number => from + (to - from) * share;

const between = (from: Rect, to: Rect, share: number): Rect => ({ x: mix(from.x, to.x, share), y: mix(from.y, to.y, share), w: mix(from.w, to.w, share), d: mix(from.d, to.d, share) });

const sameRect = (a: Rect, b: Rect): boolean => a.x === b.x && a.y === b.y && a.w === b.w && a.d === b.d;

const standing = (city: City): Map<string, Building> => new Map(city.buildings.map((building) => [pathOf(building), building]));

export function hasMoved(from: City, to: City): boolean {
  const was = standing(from);
  return to.buildings.some((building) => {
    const old = was.get(pathOf(building));
    return old === undefined || !sameRect(old.rect, building.rect) || !sameRect(old.footprint, building.footprint);
  });
}

export function movedBetween(from: City, to: City, part: number): City {
  if (part >= 1) return to;
  const share = eased(part);
  const was = standing(from);
  const folders = new Map(from.districts.map((district) => [district.path, district]));
  const across = from.world.w / to.world.w;
  const deep = from.world.d / to.world.d;
  const onOldGround = (rect: Rect): Rect => ({ x: rect.x * across, y: rect.y * deep, w: rect.w * across, d: rect.d * deep });
  return {
    ...to,
    bare: true,
    world: { w: mix(from.world.w, to.world.w, share), d: mix(from.world.d, to.world.d, share) },
    tallest: mix(from.tallest, to.tallest, share),
    districts: to.districts.map((district) => ({ ...district, rect: between(folders.get(district.path)?.rect ?? onOldGround(district.rect), district.rect, share) })),
    buildings: to.buildings.map((building) => {
      const old = was.get(pathOf(building));
      const rect = between(old?.rect ?? onOldGround(building.rect), building.rect, share);
      const footprint = between(old?.footprint ?? onOldGround(building.footprint), building.footprint, share);
      return { ...building, rect, footprint, rise: old === undefined ? share : 1 };
    }),
  };
}

export function cameraBetween(from: CityCamera, to: CityCamera, part: number): CityCamera {
  const share = eased(part);
  return { x: mix(from.x, to.x, share), y: mix(from.y, to.y, share), k: mix(from.k, to.k, share), r: to.r };
}
