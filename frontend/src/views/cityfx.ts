import { project, unproject, type CityLayout } from "../citycamera.ts";
import { drawDust, drawShell, drawVeil, dustBounds, dustRoom, shellCost } from "../cityfxdraw.ts";
import { pathOf, type Building, type City } from "../citymodel.ts";
import { hash32, mixed, shapeOf } from "../cityshape.ts";
import { DUST_MS } from "../citysites.ts";
import { announce, h } from "../dom.ts";
import { admit, effectText, SHELL_MS, shipRuns, SHIP_MS, type Burst, type EffectMark, type Spot } from "../floorcelebrate.ts";
import type { Store } from "../store.ts";

const LINE_MS = 8000;
const SINK_PART = 0.8;
export const MOST_BURSTS = 12;
const LAUNCHES = [0, 550, 1050, 1500, 1880, 2240, 2580, 2920, 2920, 3260, 3260, 3600, 3600];
const SHELL_COLOURS = 6;

type Ship = Extract<EffectMark, { kind: "ship" }>;
type Topped = { path: string; start: number | null };
type Shelled = { path: string; id: number | undefined; spot: Spot };
type Standing = { on: City; topped: { entry: Topped; id: number }[]; fallers: number[] };
export type Hide = (building: Building, bounds: [number, number, number, number]) => number;

export type CityEffectsEnv = { store: Store; projectId: string; playable(): boolean; wake(): void };

export function burstsAt(marks: readonly Spot[], id: string, ms: number): Burst[] {
  if (marks.length === 0 || ms < 0 || ms >= SHIP_MS) return [];
  const over = marks.slice(0, MOST_BURSTS);
  const seed = hash32(id);
  return LAUNCHES.flatMap((launch, i): Burst[] => {
    const age = ms - launch;
    if (age < 0 || age >= SHELL_MS) return [];
    const { x, y, z } = over[(seed + i) % over.length];
    return [{ x, y, z, age, colour: (seed + i) % SHELL_COLOURS, seed: mixed(seed + i) }];
  });
}

export function cityEffects({ store, projectId, playable, wake }: CityEffectsEnv) {
  const line = h("p", { class: "city-line", hidden: true });
  let clearing = 0;
  let seen = admit(null, store.effectMarks, true).seen;
  let ships: Ship[] = [];
  let playing: { id: string; shells: Shelled[]; on: City } | null = null;
  let flying: Burst[] = [];
  let shown: number | null = null;
  let clock = 0;
  let topped: Topped[] = [];
  let fall: { ids: ReadonlySet<number>; inPlace: boolean; start: number | null } | null = null;
  let found: Standing | null = null;

  const ours = (mark: Ship): boolean => (mark.what === "goal" ? store.goals?.find((goal) => goal.id === mark.goalId)?.project_id : store.taskById(mark.taskId)?.project_id) === projectId;

  const fallen = (): boolean => fall !== null && fall.start !== null && clock - fall.start >= DUST_MS;

  const fromMiddle = (layout: CityLayout, x: number, y: number): number => {
    const [px, py] = project(layout, x, y, 0);
    return Math.hypot(px - layout.w / 2, py - layout.h / 2);
  };

  const spotOf = (building: Building): Spot => ({ x: building.footprint.x + building.footprint.w / 2, y: building.footprint.y + building.footprint.d / 2, z: shapeOf(building).top });

  const nearestFirst = (city: City, layout: CityLayout, ids: number[]): number[] => {
    const far = (id: number) => {
      const { x, y } = spotOf(city.buildings[id]);
      return fromMiddle(layout, x, y);
    };
    return ids.sort((a, b) => far(a) - far(b));
  };

  function find(city: City, layout: CityLayout): Standing {
    if (found?.on === city) return found;
    const wanted = new Map(topped.map((entry) => [entry.path, entry]));
    const entries = new Map(wanted.size === 0 ? [] : city.buildings.flatMap((building): [number, Topped][] => (wanted.has(pathOf(building)) ? [[building.id, wanted.get(pathOf(building))!]] : [])));
    const here = new Set([...entries.values()].map((entry) => entry.path));
    topped = topped.filter((entry) => entry.start !== null || here.has(entry.path));
    found = {
      on: city,
      topped: nearestFirst(city, layout, [...entries.keys()]).map((id) => ({ entry: entries.get(id)!, id })),
      fallers: nearestFirst(city, layout, [...(fall?.ids ?? [])]),
    };
    return found;
  }

  const inView = (layout: CityLayout, { x, y, z }: Spot): boolean => {
    const [px, py] = project(layout, x, y, z);
    return px >= 0 && px <= layout.w && py >= 0 && py <= layout.h;
  };

  function shellsFor(goalId: string, city: City, layout: CityLayout): Shelled[] {
    const changed = city.buildings.filter((building) => building.sites.some((site) => site.goalId === goalId)).map((building) => building.id);
    const chosen = nearestFirst(city, layout, changed).slice(0, MOST_BURSTS).map((id) => ({ path: pathOf(city.buildings[id]), id, spot: spotOf(city.buildings[id]) }));
    if (chosen.some(({ spot }) => inView(layout, spot))) return chosen;
    const [x, y] = unproject(layout, layout.w / 2, layout.h / 2);
    return [{ path: "", id: undefined, spot: { x, y, z: 0 } }];
  }

  function volley(city: City, view: City, layout: CityLayout): Burst[] {
    shown = null;
    if (ships.length === 0) return [];
    const now = store.effectEnv.wall();
    const runs = shipRuns(ships);
    const run = runs.find((candidate) => candidate.start <= now && now < candidate.start + SHIP_MS);
    if (run === undefined) {
      if (runs.every((candidate) => candidate.start + SHIP_MS <= now)) ships = [];
      return [];
    }
    if (playing?.id !== run.id) {
      playing = { id: run.id, on: city, shells: shellsFor(ships.find((mark) => mark.id === run.id)!.goalId, city, layout) };
    } else if (playing.on !== city) {
      const ids = new Map(city.buildings.map((building) => [pathOf(building), building.id]));
      playing.on = city;
      for (const shell of playing.shells) shell.id = ids.get(shell.path);
    }
    for (const shell of playing.shells) if (shell.id !== undefined) shell.spot = spotOf(view.buildings[shell.id]);
    const spots = playing.shells.map((shell) => shell.spot);
    if (!spots.some((spot) => inView(layout, spot))) return [];
    shown = now - run.start;
    return burstsAt(spots, run.id, shown).filter((burst) => inView(layout, burst));
  }

  function dust(ctx: CanvasRenderingContext2D, city: City, view: City, layout: CityLayout, night: boolean, hide: Hide) {
    flying = volley(city, view, layout);
    if (shown !== null) drawVeil(ctx, layout.w, layout.h, shown, night);
    if (fall === null && topped.length === 0) return;
    let room = dustRoom(flying.reduce((sum, burst) => sum + shellCost(burst), 0));
    const raised = find(city, layout);
    const puff = (id: number, kind: "topped" | "demolished", part: number) => {
      const building = view.buildings[id];
      ctx.save();
      const clear = hide(building, dustBounds(layout, building));
      drawDust(ctx, layout, building, kind, part, night, clear);
      ctx.restore();
    };
    if (fall !== null) {
      fall.start ??= clock;
      const part = (clock - fall.start) / DUST_MS;
      if (part < 1) {
        for (const id of raised.fallers.slice(0, room)) puff(id, "demolished", part);
        room -= Math.min(room, raised.fallers.length);
      }
    }
    for (const { entry, id } of raised.topped) {
      entry.start ??= clock;
      if (clock - entry.start >= DUST_MS || room === 0) continue;
      room -= 1;
      puff(id, "topped", (clock - entry.start) / DUST_MS);
    }
    topped = topped.filter((entry) => entry.start === null || clock - entry.start < DUST_MS);
  }

  function fireworks(ctx: CanvasRenderingContext2D, layout: CityLayout, night: boolean) {
    const radius = Math.max(120, Math.min(180, layout.scale * 12));
    for (const burst of flying) {
      const [x, y] = project(layout, burst.x, burst.y, burst.z);
      drawShell(ctx, burst, x, y, radius, night, layout.w, layout.h);
    }
  }

  return {
    line,
    playable,
    dust,
    fireworks,
    tick() {
      clock = performance.now();
    },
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
      flying = [];
      shown = null;
      topped = [];
      found = null;
    },
    topOut(paths: readonly string[]) {
      if (paths.length === 0) return;
      topped = [...topped.filter((entry) => !paths.includes(entry.path)), ...paths.map((path) => ({ path, start: null }))];
      found = null;
    },
    fell(ids: ReadonlySet<number>, inPlace: boolean) {
      fall = { ids, inPlace, start: null };
      found = null;
    },
    felled: (): ReadonlySet<number> | undefined => fall?.ids,
    sunk: (): number => (fall === null || fall.start === null ? 0 : Math.min(1, (clock - fall.start) / (DUST_MS * SINK_PART))),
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
