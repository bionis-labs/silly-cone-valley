import { project, type CityLayout } from "../citycamera.ts";
import { drawDust, drawShell, dustRoom } from "../cityfxdraw.ts";
import { pathOf, type Building, type City } from "../citymodel.ts";
import { shapeOf } from "../cityshape.ts";
import { DUST_MS } from "../citysites.ts";
import { announce, h } from "../dom.ts";
import { admit, burstsAt, effectText, MOST_BURSTS, shipRuns, SHIP_MS, type EffectMark, type Spot } from "../floorcelebrate.ts";
import type { Store } from "../store.ts";

const LINE_MS = 8000;
const SINK_PART = 0.8;

type Ship = Extract<EffectMark, { kind: "ship" }>;
type Placed = Spot & { path: string };
type Topped = { path: string; start: number };
type Standing = { topped: { entry: Topped; building: Building }[]; fallers: Building[] };

export type CityEffectsEnv = { store: Store; projectId: string; playable(): boolean; wake(): void };

export function cityEffects({ store, projectId, playable, wake }: CityEffectsEnv) {
  const line = h("p", { class: "city-line", hidden: true });
  let clearing = 0;
  let seen = admit(null, store.effectMarks, true).seen;
  let ships: Ship[] = [];
  let playing: { id: string; spots: Placed[]; on: City } | null = null;
  let topped: Topped[] = [];
  let fall: { ids: ReadonlySet<number>; inPlace: boolean; start: number | null } | null = null;
  let found: (Standing & { on: City }) | null = null;

  const ours = (mark: Ship): boolean => (mark.what === "goal" ? store.goals?.find((goal) => goal.id === mark.goalId)?.project_id : store.taskById(mark.taskId)?.project_id) === projectId;

  const fallen = (): boolean => fall !== null && fall.start !== null && performance.now() - fall.start >= DUST_MS;

  const fromMiddle = (layout: CityLayout, x: number, y: number): number => {
    const [px, py] = project(layout, x, y, 0);
    return Math.hypot(px - layout.w / 2, py - layout.h / 2);
  };

  const spotOf = (building: Building): Placed => ({ path: pathOf(building), x: building.footprint.x + building.footprint.w / 2, y: building.footprint.y + building.footprint.d / 2, z: shapeOf(building).top });

  function spotsOf(goalId: string, city: City, layout: CityLayout): Placed[] {
    const changed = city.buildings.filter((building) => building.sites.some((site) => site.goalId === goalId)).map(spotOf);
    if (changed.length === 0) return [{ path: "", x: city.world.w / 2, y: city.world.d / 2, z: city.tallest / 2 }];
    return changed.sort((a, b) => fromMiddle(layout, a.x, a.y) - fromMiddle(layout, b.x, b.y)).slice(0, MOST_BURSTS);
  }

  const standing = (city: City, paths: ReadonlySet<string>): Map<string, Building> =>
    new Map(city.buildings.flatMap((building): [string, Building][] => (paths.has(pathOf(building)) ? [[pathOf(building), building]] : [])));

  function find(city: City, layout: CityLayout): Standing {
    if (found?.on === city) return found;
    const far = ({ footprint }: Building) => fromMiddle(layout, footprint.x + footprint.w / 2, footprint.y + footprint.d / 2);
    const known = standing(city, new Set(topped.map((entry) => entry.path)));
    found = {
      on: city,
      topped: topped.flatMap((entry) => (known.has(entry.path) ? [{ entry, building: known.get(entry.path)! }] : [])).sort((a, b) => far(a.building) - far(b.building)),
      fallers: [...(fall?.ids ?? [])].map((id) => city.buildings[id]).sort((a, b) => far(a) - far(b)),
    };
    return found;
  }

  function dust(ctx: CanvasRenderingContext2D, city: City, layout: CityLayout, night: boolean) {
    if (fall === null && topped.length === 0) return;
    const now = performance.now();
    let room = dustRoom(ships.length > 0);
    const raised = find(city, layout);
    if (fall !== null) {
      fall.start ??= now;
      const part = (now - fall.start) / DUST_MS;
      if (part < 1) {
        for (const building of raised.fallers.slice(0, room)) drawDust(ctx, layout, building, "demolished", part, night);
        room -= Math.min(room, raised.fallers.length);
      }
    }
    topped = topped.filter((entry) => now - entry.start < DUST_MS);
    for (const { entry, building } of raised.topped) {
      if (now - entry.start >= DUST_MS || room === 0) continue;
      room -= 1;
      drawDust(ctx, layout, building, "topped", (now - entry.start) / DUST_MS, night);
    }
  }

  function fireworks(ctx: CanvasRenderingContext2D, city: City, layout: CityLayout, night: boolean) {
    if (ships.length === 0) return;
    const now = store.effectEnv.wall();
    const runs = shipRuns(ships);
    const run = runs.find((candidate) => candidate.start <= now && now < candidate.start + SHIP_MS);
    if (run === undefined) {
      if (runs.every((candidate) => candidate.start + SHIP_MS <= now)) ships = [];
      return;
    }
    if (playing?.id !== run.id) playing = { id: run.id, spots: spotsOf(ships.find((mark) => mark.id === run.id)!.goalId, city, layout), on: city };
    if (playing.on !== city) {
      playing.on = city;
      const known = standing(city, new Set(playing.spots.map((spot) => spot.path)));
      for (const spot of playing.spots) if (known.has(spot.path)) Object.assign(spot, spotOf(known.get(spot.path)!));
    }
    const radius = Math.max(84, Math.min(140, layout.scale * 10));
    for (const burst of burstsAt(playing.spots, run.id, now - run.start)) {
      const [x, y] = project(layout, burst.x, burst.y, burst.z);
      if (x > -radius && x < layout.w + radius && y > -radius && y < layout.h + 2 * radius) drawShell(ctx, burst, x, y, radius, night);
    }
  }

  return {
    line,
    playable,
    dust,
    fireworks,
    playing: (): boolean => ships.length > 0 || topped.length > 0 || (fall !== null && !fallen()),
    hear() {
      const { seen: now, fresh } = admit(seen, store.effectMarks, !document.hidden);
      seen = now;
      const mine = fresh.flatMap((mark) => (mark.kind === "ship" && ours(mark) ? [mark] : []));
      if (mine.length === 0) return;
      const words = mine.map((mark) => effectText(mark, ""));
      announce(words.join(" "));
      line.textContent = words.at(-1)!;
      line.hidden = false;
      window.clearTimeout(clearing);
      clearing = window.setTimeout(() => {
        line.hidden = true;
      }, LINE_MS);
      if (!playable()) return;
      ships.push(...mine.filter((mark) => mark.what === "goal"));
      wake();
    },
    calm() {
      ships = [];
      playing = null;
      topped = [];
      found = null;
    },
    topOut(paths: readonly string[]) {
      if (paths.length === 0) return;
      const start = performance.now();
      topped = [...topped, ...paths.map((path) => ({ path, start }))];
      found = null;
    },
    fell(ids: ReadonlySet<number>, inPlace: boolean) {
      fall = { ids, inPlace, start: null };
      found = null;
    },
    felled: (): ReadonlySet<number> | undefined => fall?.ids,
    sunk: (): number => (fall === null || fall.start === null ? 0 : Math.min(1, (performance.now() - fall.start) / (DUST_MS * SINK_PART))),
    falling: (): boolean => fall !== null && !fallen(),
    hurry(): boolean {
      if (fall !== null) fall.start = -Infinity;
      return fall !== null;
    },
    land(): { inPlace: boolean } | null {
      const was = fall;
      fall = null;
      found = null;
      return was;
    },
    close() {
      window.clearTimeout(clearing);
    },
  };
}
