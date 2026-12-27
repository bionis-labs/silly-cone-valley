import { pathOf, type City, type Lotless } from "./citymodel.ts";
import { visible } from "./format.ts";

const changes = ["added", "changed", "deleted"] as const;
const phases = ["building", "checking", "done"] as const;

export type Site = { root: string; path: string; change: (typeof changes)[number]; phase: (typeof phases)[number]; size: number; taskId: string; goalId: string; personaId: string };
export type CityWork = { roots: { id: string; commit: string; truncated: boolean; sites: Site[] }[] };

export const DUST_MS = 900;

export type Moment = { path: string; kind: "topped" | "demolished" };

export function momentsOf(before: City, after: City): Moment[] {
  const standing = new Map(after.buildings.map((building) => [pathOf(building), building]));
  return before.buildings.flatMap((was): Moment[] => {
    const path = pathOf(was);
    const is = standing.get(path);
    if (is === undefined) return was.sites.some((site) => site.change === "deleted" && site.phase === "done") ? [{ path, kind: "demolished" }] : [];
    const open = was.sites.filter((site) => site.phase !== "done" && site.change !== "deleted");
    const finished = open.every((site) => is.sites.some((now) => now.taskId === site.taskId && now.phase === "done"));
    return open.length > 0 && finished && is.sites.every((site) => site.phase === "done") ? [{ path, kind: "topped" }] : [];
  });
}

const DONE = "Done, not in your checkout yet";
const verbs = { added: ["adding", "added", "Being added"], changed: ["changing", "changed", "Being changed"], deleted: ["deleting", "deleted", "Being deleted"] } as const;
const list = new Intl.ListFormat("en", { style: "long", type: "conjunction" });

const openOf = (sites: readonly Site[]): Site[] => sites.filter((site) => site.phase !== "done");

const namesOf = (sites: readonly Site[], nameOf: (id: string) => string): string[] => [...new Set(sites.flatMap((site) => (site.personaId === "" ? [] : [visible(nameOf(site.personaId))])))];

const peopleOf = (sites: readonly Site[]): number => new Set(sites.flatMap((site) => (site.personaId === "" ? [] : [site.personaId]))).size;

export function leadSite(sites: readonly Site[]): Site {
  const open = openOf(sites);
  return open.find((site) => site.personaId !== "") ?? open[0] ?? sites[0];
}

const stillBuilding = (open: readonly Site[]): boolean => (peopleOf(open) > 1 ? open.some((site) => site.phase === "building") : leadSite(open).phase === "building");

export function inspectorOf(sites: readonly Site[], facts: { reviewer(taskId: string): string; verifying(taskId: string): boolean }): string {
  const open = openOf(sites);
  if (open.length === 0 || peopleOf(open) === 0 || stillBuilding(open)) return "";
  const { taskId } = leadSite(open);
  return facts.verifying(taskId) ? facts.reviewer(taskId) : "";
}

export function siteLine(sites: readonly Site[], nameOf: (id: string) => string, inspector = ""): string {
  const open = openOf(sites);
  if (open.length === 0) return sites.length === 0 ? "" : DONE;
  const names = namesOf(open, nameOf);
  if (names.length === 0) return verbs.changed[2];
  const [doing, did] = verbs[names.length === 1 ? leadSite(open).change : "changed"];
  const who = list.format(names);
  if (!stillBuilding(open)) return `${who} ${did} this, being checked${inspector === "" ? "" : ` by ${visible(nameOf(inspector))}`}`;
  return `${who} ${names.length === 1 ? "is" : "are"} ${doing} this`;
}

export function siteState(sites: readonly Site[], checker = ""): string {
  const open = openOf(sites);
  if (open.length === 0) return DONE;
  if (!stillBuilding(open)) return checker === "" ? "Being checked" : `Being checked by ${visible(checker)}`;
  return verbs[peopleOf(open) > 1 ? "changed" : leadSite(open).change][2];
}

export function sitePeople(sites: readonly Site[], nameOf: (id: string) => string): string {
  const open = openOf(sites);
  return list.format(namesOf(open.length === 0 ? sites : open, nameOf));
}

export const buildingRows = (city: City): Lotless[] => [...city.buildings.filter((building) => building.sites.length > 0), ...city.lotless].sort((a, b) => (pathOf(a) < pathOf(b) ? -1 : 1));

const fields = (value: unknown): Record<string, unknown> | null => (typeof value === "object" && value !== null ? (value as Record<string, unknown>) : null);

const oneOf = <T extends string>(known: readonly T[], value: unknown): value is T => known.includes(value as T);

function parseSite(root: string, raw: unknown): Site | null {
  const { path, change, phase, size, task, goal, persona } = fields(raw) ?? {};
  if (typeof path !== "string" || !oneOf(changes, change) || !oneOf(phases, phase) || typeof size !== "number") return null;
  if (typeof task !== "string" || typeof goal !== "string" || typeof persona !== "string") return null;
  return { root, path, change, phase, size, taskId: task, goalId: goal, personaId: persona };
}

export function parseCityWork(raw: unknown): CityWork | null {
  const roots = fields(raw)?.roots;
  if (!Array.isArray(roots)) return null;
  const out: CityWork["roots"] = [];
  for (const entry of roots) {
    const { id, commit, truncated, sites } = fields(entry) ?? {};
    if (typeof id !== "string" || typeof commit !== "string" || typeof truncated !== "boolean" || !Array.isArray(sites)) return null;
    const read = sites.map((site) => parseSite(id, site));
    if (!read.every((site) => site !== null)) return null;
    out.push({ id, commit, truncated, sites: read });
  }
  return { roots: out };
}
