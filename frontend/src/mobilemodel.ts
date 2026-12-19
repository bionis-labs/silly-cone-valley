import type { Goal, Task } from "./api.ts";
import { stageOf, stageTitle } from "./board.ts";
import type { FloorView, StateKind } from "./floormodel.ts";
import { goalStateLabel, goalStateTone, goalTitle, progressOf, progressText } from "./goalmodel.ts";
import { tilesOf } from "./minimodel.ts";
import type { PixelIcon } from "./pixelart.ts";
import type { Store } from "./store.ts";
import type { Look } from "./voxel.js";

export type MobileScreen = "inbox" | "floor" | "talk" | "work" | "more" | "goal" | "task";
export type WorkPart = "goals" | "tasks";
export type MobileRoute = { screen: MobileScreen; persona: string | null; part: WorkPart | null; item: string | null };
export type PersonRow = { id: string; name: string; look: Look; state: StateKind; word: string; line: string; needsYou: boolean; href: string };
export type TabId = "inbox" | "floor" | "host" | "work" | "more";
export type Tab = { id: TabId; label: string; href: string; count: number; icon: PixelIcon | null };
export type WorkRow = { id: string; title: string; project: string; word: string; tone: string; line: string; href: string | null };

const inboxRoute: MobileRoute = { screen: "inbox", persona: null, part: null, item: null };
const floorRoute: MobileRoute = { screen: "floor", persona: null, part: null, item: null };
const moreRoute: MobileRoute = { screen: "more", persona: null, part: null, item: null };

const decoded = (part: string): string | null => {
  try {
    return decodeURIComponent(part);
  } catch {
    return null;
  }
};

export function parseRoute(hash: string): MobileRoute {
  const [screen = "", ...rest] = hash.startsWith("#/") ? hash.slice(2).split("/") : [];
  if (screen === "floor") return floorRoute;
  if (screen === "more") return moreRoute;
  if (screen === "work") return { screen: "work", persona: null, part: rest[0] === "tasks" ? "tasks" : "goals", item: null };
  if (screen === "goal" || screen === "task") {
    const item = rest.length === 0 ? null : decoded(rest.join("/"));
    if (item === null || item === "") return { screen: "work", persona: null, part: screen === "task" ? "tasks" : "goals", item: null };
    return { screen, persona: null, part: null, item };
  }
  if (screen !== "talk") return inboxRoute;
  const persona = rest.length === 0 ? null : decoded(rest.join("/"));
  return persona === null || persona === "" ? floorRoute : { screen: "talk", persona, part: null, item: null };
}

export function routeHref(screen: MobileScreen, persona = "", part: WorkPart = "goals"): string {
  if (screen === "talk" && persona !== "") return `#/talk/${encodeURIComponent(persona)}`;
  if ((screen === "goal" || screen === "task") && persona !== "") return `#/${screen}/${encodeURIComponent(persona)}`;
  if (screen === "work") return `#/work/${part}`;
  return screen === "inbox" ? "#/inbox" : screen === "more" ? "#/more" : "#/floor";
}

export const resolveRoute = (route: MobileRoute, known: ReadonlySet<string> | null): MobileRoute => (route.screen === "talk" && known !== null && !known.has(route.persona ?? "") ? floorRoute : route);

export const rowsOf = (view: FloorView): PersonRow[] =>
  tilesOf(view).map((tile) => ({ id: tile.id, name: tile.name, look: tile.look, state: tile.state, word: tile.word, line: tile.line, needsYou: tile.state === "needs_you", href: routeHref("talk", tile.id) }));

export const tabsOf = (hostId: string, needs: number, hostName = "Host"): Tab[] => [
  { id: "inbox", label: "Inbox", href: routeHref("inbox"), count: needs, icon: "inbox" },
  { id: "floor", label: "Floor", href: routeHref("floor"), count: 0, icon: "floor" },
  ...(hostId === "" ? [] : [{ id: "host" as const, label: hostName, href: routeHref("talk", hostId), count: 0, icon: null }]),
  { id: "work", label: "Work", href: routeHref("work"), count: 0, icon: "tasks" },
  { id: "more", label: "More", href: routeHref("more"), count: 0, icon: "more" },
];

export const currentTab = (route: MobileRoute, hostId: string): TabId => (route.screen === "talk" ? (hostId !== "" && route.persona === hostId ? "host" : "floor") : route.screen === "goal" || route.screen === "task" ? "work" : route.screen);

export const tabCounts = (store: Pick<Store, "attentionCount">): { inbox: number } => ({ inbox: store.attentionCount });

export const goalRowsOf = (goals: readonly Goal[], tasks: readonly Task[], projectName: (id: string) => string): WorkRow[] =>
  goals
    .filter((goal) => goal.state !== "cancelled" && goal.state !== "shipped")
    .map((goal) => ({
      id: goal.id,
      title: goalTitle(goal.brief),
      project: projectName(goal.project_id),
      word: goalStateLabel(goal),
      tone: goalStateTone(goal),
      line: progressText(progressOf(goal, tasks.filter((task) => task.goal_id === goal.id))),
      href: routeHref("goal", goal.id),
    }));

export const taskRowsOf = (tasks: readonly Task[], projectName: (id: string) => string, personaName: (id: string) => string): WorkRow[] =>
  tasks
    .filter((task) => stageOf(task) !== "off" && stageOf(task) !== "done")
    .map((task) => ({
      id: task.id,
      title: task.title,
      project: projectName(task.project_id),
      word: stageTitle(stageOf(task)),
      tone: task.waiting_needs_you || task.state === "verified" ? "signal" : task.state === "active" || task.state === "verifying" ? "live" : "idle",
      line: task.persona_id === "" ? "" : personaName(task.persona_id),
      href: routeHref("task", task.id),
    }));
