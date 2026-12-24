import { filtersFromQuery, filtersToQuery, noFilters, type BoardFilters } from "./board.ts";
import { parseStep, type Step } from "./firstrunmodel.ts";

export type KnowledgeFilter = { level: "" | "global" | "project"; project: string; root: string; author: string; create: boolean };

export const noKnowledgeFilter = (): KnowledgeFilter => ({ level: "", project: "", root: "", author: "", create: false });

export type Route =
  | { name: "floor" }
  | { name: "runs" }
  | { name: "run"; id: string }
  | { name: "inbox" }
  | { name: "questions" }
  | { name: "question"; id: string }
  | { name: "team" }
  | { name: "persona"; id: string; at?: number }
  | { name: "search"; q: string; persona: string }
  | { name: "profile"; id: string; section?: "memory" | "skills" }
  | { name: "footprint" }
  | { name: "settings" }
  | { name: "figure" }
  | { name: "projects" }
  | { name: "project"; id: string }
  | { name: "city"; id: string }
  | { name: "wrap"; week: string }
  | { name: "tasks"; filters: BoardFilters; create: boolean }
  | { name: "task"; id: string }
  | { name: "goals" }
  | { name: "goal"; id: string }
  | { name: "skills" }
  | { name: "schedules" }
  | { name: "schedule"; id: string }
  | { name: "usage" }
  | { name: "records"; author: string }
  | { name: "record"; id: string }
  | { name: "knowledge"; filter: KnowledgeFilter }
  | { name: "knowledgeEntry"; id: string }
  | { name: "room"; id: string }
  | { name: "roomnew"; persona: string }
  | { name: "welcome"; step: Step | null };

function decode(segment: string): string {
  try {
    return decodeURIComponent(segment);
  } catch {
    return segment;
  }
}

export function parseKnowledge(hash: string): Route | null {
  if (!hash.startsWith("#/knowledge")) return null;
  const rest = hash.slice("#/knowledge".length);
  if (rest !== "" && !rest.startsWith("/") && !rest.startsWith("?")) return null;
  const cut = rest.indexOf("?");
  const path = cut === -1 ? rest : rest.slice(0, cut);
  const id = path.split("/").filter((part) => part !== "").map(decode).join("/");
  if (id !== "") return { name: "knowledgeEntry", id };
  const params = new URLSearchParams(cut === -1 ? "" : rest.slice(cut + 1));
  const level = params.get("level");
  return {
    name: "knowledge",
    filter: { level: level === "global" || level === "project" ? level : "", project: params.get("project") ?? "", root: params.get("root") ?? "", author: params.get("author") ?? "", create: params.get("new") === "1" },
  };
}

function parseTasks(hash: string): Route | null {
  if (!hash.startsWith("#/tasks")) return null;
  const rest = hash.slice("#/tasks".length);
  if (rest !== "" && !rest.startsWith("?")) return null;
  const params = new URLSearchParams(rest.slice(1));
  return { name: "tasks", filters: filtersFromQuery(params), create: params.get("new") === "1" };
}

function parseRecords(hash: string): Route | null {
  if (!hash.startsWith("#/records")) return null;
  const rest = hash.slice("#/records".length);
  if (rest !== "" && rest !== "/" && !rest.startsWith("?")) return null;
  return { name: "records", author: new URLSearchParams(rest.startsWith("?") ? rest.slice(1) : "").get("author") ?? "" };
}

export function parseSearch(hash: string): { q: string; persona: string } | null {
  const found = /^#\/search(?:\?(.*))?$/.exec(hash);
  if (found === null) return null;
  const params = new URLSearchParams(found[1] ?? "");
  return { q: params.get("q") ?? "", persona: params.get("persona") ?? "" };
}

export function parseChatAt(hash: string, prefix: "team" | "talk"): { id: string; at: number } | null {
  const [path, query, ...extra] = hash.split("?");
  const found = new RegExp(`^#/${prefix}/([^/]+)$`).exec(path!);
  const at = /^at=(\d+)$/.exec(query ?? "");
  return found === null || at === null || extra.length > 0 ? null : { id: decode(found[1]!), at: Number(at[1]) };
}

export function parse(hash: string): Route {
  const search = parseSearch(hash);
  if (search !== null) return { name: "search", ...search };
  const chat = parseChatAt(hash, "team");
  if (chat !== null) return { name: "persona", ...chat };
  const knowledge = parseKnowledge(hash);
  if (knowledge !== null) return knowledge;
  const records = parseRecords(hash);
  if (records !== null) return records;
  const tasks = parseTasks(hash);
  if (tasks !== null) return tasks;
  const [, first = "", second, ...rest] = hash.replace(/^#/, "").split("/");
  if (first === "runs" && !second) return { name: "runs" };
  if (first === "records" && second) return { name: "record", id: [second, ...rest].map(decode).join("/") };
  if (first === "rooms" && second === "new") return { name: "roomnew", persona: decode(rest[0] ?? "") };
  if (first === "rooms" && second) return { name: "room", id: decode(second) };
  if (first === "runs" && second) return { name: "run", id: decode(second) };
  if (first === "tasks" && second) return { name: "task", id: decode(second) };
  if (first === "goals" && second) return { name: "goal", id: decode(second) };
  if (first === "goals") return { name: "goals" };
  if (first === "inbox") return { name: "inbox" };
  if (first === "questions" && second) return { name: "question", id: decode(second) };
  if (first === "questions") return { name: "questions" };
  if (first === "team" && second && rest[0] === "profile") return rest[1] === "memory" || rest[1] === "skills" ? { name: "profile", id: decode(second), section: rest[1] } : { name: "profile", id: decode(second) };
  if (first === "team" && second) return { name: "persona", id: decode(second) };
  if (first === "team") return { name: "team" };
  if (first === "footprint") return { name: "footprint" };
  if (first === "settings") return { name: "settings" };
  if (first === "figure") return { name: "figure" };
  if (first === "wrap") return { name: "wrap", week: decode(second ?? "") };
  if (first === "city" && second) return { name: "city", id: decode(second) };
  if (first === "projects" && second) return { name: "project", id: decode(second) };
  if (first === "projects") return { name: "projects" };
  if (first === "skills") return { name: "skills" };
  if (first === "schedules" && second) return { name: "schedule", id: second === "new" ? "" : decode(second) };
  if (first === "schedules") return { name: "schedules" };
  if (first === "usage") return { name: "usage" };
  if (first === "welcome") return { name: "welcome", step: parseStep(second) };
  return { name: "floor" };
}

export const isRouteHash = (hash: string): boolean => hash === "" || hash.startsWith("#/");

function tasksWhere(filters: Partial<BoardFilters>): string {
  const query = filtersToQuery({ ...noFilters, ...filters });
  return query === "" ? "#/tasks" : `#/tasks?${query}`;
}

const replaced = new Set<(hash: string) => void>();

export function replaceHash(hash: string): void {
  if (globalThis.location?.hash === hash) return;
  globalThis.history?.replaceState(null, "", hash);
  for (const listener of replaced) listener(hash);
}

export function onHashReplaced(listener: (hash: string) => void): () => void {
  replaced.add(listener);
  return () => replaced.delete(listener);
}

export const hrefOf = {
  floor: "#/floor",
  runs: "#/runs",
  inbox: "#/inbox",
  questions: "#/questions",
  question: (id: string) => `#/questions/${encodeURIComponent(id)}`,
  team: "#/team",
  footprint: "#/footprint",
  settings: "#/settings",
  figure: "#/figure",
  projects: "#/projects",
  tasks: "#/tasks",
  tasksNew: "#/tasks?new=1",
  tasksOf: (goalId: string) => tasksWhere({ goal: goalId }),
  tasksWhere,
  goals: "#/goals",
  skills: "#/skills",
  schedules: "#/schedules",
  scheduleNew: "#/schedules/new",
  schedule: (id: string) => `#/schedules/${encodeURIComponent(id)}`,
  usage: "#/usage",
  records: "#/records",
  recordsOf: (author: string) => `#/records?author=${encodeURIComponent(author)}`,
  welcome: (step?: Step) => (step === undefined ? "#/welcome" : `#/welcome/${step}`),
  persona: (id: string, at?: number) => `#/team/${encodeURIComponent(id)}${at === undefined ? "" : `?at=${at}`}`,
  search: (q = "", persona = "") => {
    const params = new URLSearchParams();
    if (q !== "") params.set("q", q);
    if (persona !== "") params.set("persona", persona);
    const text = params.toString();
    return text === "" ? "#/search" : `#/search?${text}`;
  },
  profile: (id: string, section?: "memory" | "skills") => `#/team/${encodeURIComponent(id)}/profile${section === undefined ? "" : `/${section}`}`,
  run: (id: string) => `#/runs/${encodeURIComponent(id)}`,
  task: (id: string) => `#/tasks/${encodeURIComponent(id)}`,
  goal: (id: string) => `#/goals/${encodeURIComponent(id)}`,
  project: (id: string) => `#/projects/${encodeURIComponent(id)}`,
  wrap: (week = "") => (week === "" ? "#/wrap" : `#/wrap/${encodeURIComponent(week)}`),
  city: (id: string) => `#/city/${encodeURIComponent(id)}`,
  room: (id: string) => `#/rooms/${encodeURIComponent(id)}`,
  roomNew: (personaId = "") => (personaId === "" ? "#/rooms/new" : `#/rooms/new/${encodeURIComponent(personaId)}`),
  record: (id: string) => `#/records/${id.split("/").map(encodeURIComponent).join("/")}`,
  knowledge: (filter: Partial<KnowledgeFilter> = {}) => {
    const params = new URLSearchParams();
    for (const [key, value] of [["level", filter.level], ["project", filter.project], ["root", filter.root], ["author", filter.author]] as const) {
      if (value !== undefined && value !== "") params.set(key, value);
    }
    if (filter.create === true) params.set("new", "1");
    const text = params.toString();
    return text === "" ? "#/knowledge" : `#/knowledge?${text}`;
  },
  knowledgeEntry: (id: string) => `#/knowledge/${id.split("/").map(encodeURIComponent).join("/")}`,
};
