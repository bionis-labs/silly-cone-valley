import { pathOf, type City, type Lotless } from "./citymodel.ts";
import { visible } from "./format.ts";

const changes = ["added", "changed", "deleted"] as const;
const phases = ["building", "checking", "done"] as const;

export type Site = { root: string; path: string; change: (typeof changes)[number]; phase: (typeof phases)[number]; size: number; taskId: string; goalId: string; personaId: string };
export type CityWork = { roots: { id: string; commit: string; sites: Site[] }[] };

const DONE = "Done, not in your checkout yet";
const verbs = { added: ["adding", "added", "Being added"], changed: ["changing", "changed", "Being changed"], deleted: ["deleting", "deleted", "Being deleted"] } as const;
const list = new Intl.ListFormat("en", { style: "long", type: "conjunction" });

const openOf = (sites: readonly Site[]): Site[] => sites.filter((site) => site.phase !== "done");

const namesOf = (sites: readonly Site[], nameOf: (id: string) => string): string[] => [...new Set(sites.flatMap((site) => (site.personaId === "" ? [] : [visible(nameOf(site.personaId))])))];

const peopleOf = (sites: readonly Site[]): number => new Set(sites.flatMap((site) => (site.personaId === "" ? [] : [site.personaId]))).size;

function leadOf(open: readonly Site[]): Site {
  const theirs = peopleOf(open) === 1 ? open.filter((site) => site.personaId !== "") : open;
  return theirs.find((site) => site.phase === "building") ?? theirs[0];
}

export function siteLine(sites: readonly Site[], nameOf: (id: string) => string): string {
  const open = openOf(sites);
  if (open.length === 0) return sites.length === 0 ? "" : DONE;
  const names = namesOf(open, nameOf);
  if (names.length === 0) return verbs.changed[2];
  const lead = leadOf(open);
  const [doing, did] = verbs[names.length === 1 ? lead.change : "changed"];
  const who = list.format(names);
  if (lead.phase === "checking") return `${who} ${did} this, being checked`;
  return `${who} ${names.length === 1 ? "is" : "are"} ${doing} this`;
}

export function siteState(sites: readonly Site[]): string {
  const open = openOf(sites);
  if (open.length === 0) return DONE;
  const lead = leadOf(open);
  if (lead.phase === "checking") return "Being checked";
  return verbs[peopleOf(open) > 1 ? "changed" : lead.change][2];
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
    const { id, commit, sites } = fields(entry) ?? {};
    if (typeof id !== "string" || typeof commit !== "string" || !Array.isArray(sites)) return null;
    const read = sites.map((site) => parseSite(id, site));
    if (!read.every((site) => site !== null)) return null;
    out.push({ id, commit, sites: read });
  }
  return { roots: out };
}
