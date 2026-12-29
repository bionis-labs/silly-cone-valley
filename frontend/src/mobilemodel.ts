import type { Goal, Project, Room, Run, Task } from "./api.ts";
import { parseChatAt, parseKnowledge, parseSearch } from "./router.ts";
import { stageOf, stageTitle } from "./board.ts";
import { byAttention, deskLine, stateWord, type Desk, type FloorView, type StateKind } from "./floormodel.ts";
import { dateTime, outcomeLabel, stateLabel } from "./format.ts";
import { isLive, partiesLine, roomStateLabel, roomStateTone } from "./roommodel.ts";
import { goalStateLabel, goalStateTone, goalTitle, progressOf, progressText } from "./goalmodel.ts";
import type { PixelIcon } from "./pixelart.ts";
import type { Store } from "./store.ts";
import type { Look } from "./voxel.js";

export type MobileScreen = "inbox" | "floor" | "talk" | "work" | "more" | "goal" | "task" | "projects" | "project" | "projectnew" | "runs" | "run" | "knowledge" | "entry" | "entrynew" | "entryedit" | "skills" | "skillnew" | "footprint" | "brief" | "incoming" | "records" | "record" | "person" | "rooms" | "room" | "goalnew" | "tasknew" | "roomnew" | "taskedit" | "recordedit" | "personnew" | "settings" | "search" | "schedules";
export type WorkPart = "goals" | "tasks";
export type MobileRoute = { screen: MobileScreen; persona: string | null; part: WorkPart | null; item: string | null };
export type PersonRow = { id: string; name: string; look: Look; state: StateKind; word: string; line: string; needsYou: boolean; href: string };
export type TabId = "inbox" | "floor" | "host" | "work" | "more";
export type Tab = { id: TabId; label: string; href: string; count: number; icon: PixelIcon | null };
export type WorkRow = { id: string; title: string; project: string; word: string; tone: string; line: string; href: string | null };

const inboxRoute: MobileRoute = { screen: "inbox", persona: null, part: null, item: null };
const floorRoute: MobileRoute = { screen: "floor", persona: null, part: null, item: null };
const moreRoute: MobileRoute = { screen: "more", persona: null, part: null, item: null };

const createdScreens: Record<string, MobileScreen> = { goal: "goalnew", task: "tasknew", room: "roomnew", person: "personnew", project: "projectnew", entry: "entrynew", skill: "skillnew" };
const editedScreens: Record<string, MobileScreen> = { task: "taskedit", record: "recordedit", entry: "entryedit" };

const decoded = (part: string): string | null => {
  try {
    return decodeURIComponent(part);
  } catch {
    return null;
  }
};

function knowledgeRoute(hash: string): MobileRoute | null {
  const parsed = parseKnowledge(hash);
  if (parsed === null) return null;
  if (parsed.name === "knowledgeEntry") return { screen: "entry", persona: null, part: null, item: parsed.id };
  const cut = hash.indexOf("?");
  return { screen: "knowledge", persona: null, part: null, item: cut < 0 || cut === hash.length - 1 ? null : hash.slice(cut + 1) };
}

export function parseRoute(hash: string): MobileRoute {
  const knowledge = knowledgeRoute(hash);
  if (knowledge !== null) return knowledge;
  if (parseSearch(hash) !== null) return { screen: "search", persona: null, part: null, item: null };
  const chat = parseChatAt(hash, "talk");
  if (chat !== null) return { screen: "talk", persona: chat.id, part: null, item: String(chat.at) };
  const [screen = "", ...rest] = hash.startsWith("#/") ? hash.slice(2).split("/") : [];
  if (screen === "floor") return floorRoute;
  if (screen === "more") return moreRoute;
  if (screen === "projects" || screen === "runs" || screen === "records" || screen === "rooms" || screen === "settings" || screen === "skills" || screen === "footprint" || screen === "brief" || screen === "incoming" || screen === "schedules") return { screen, persona: null, part: null, item: null };
  if (screen === "new") {
    const target = createdScreens[rest[0] ?? ""];
    return target === undefined ? inboxRoute : { screen: target, persona: null, part: null, item: null };
  }
  if (screen === "edit") {
    const target = editedScreens[rest[0] ?? ""];
    const item = rest.length < 2 ? null : decoded(rest.slice(1).join("/"));
    return target === undefined || item === null || item === "" ? inboxRoute : { screen: target, persona: null, part: null, item };
  }
  if (screen === "work") return { screen: "work", persona: null, part: rest[0] === "tasks" ? "tasks" : "goals", item: null };
  if (screen === "goal" || screen === "task" || screen === "record" || screen === "room" || screen === "run" || screen === "project") {
    const item = rest.length === 0 ? null : decoded(rest.join("/"));
    if (item === null || item === "") return screen === "record" ? { screen: "records", persona: null, part: null, item: null } : screen === "room" ? { screen: "rooms", persona: null, part: null, item: null } : screen === "run" ? { screen: "runs", persona: null, part: null, item: null } : screen === "project" ? { screen: "projects", persona: null, part: null, item: null } : { screen: "work", persona: null, part: screen === "task" ? "tasks" : "goals", item: null };
    return { screen, persona: null, part: null, item };
  }
  if (screen !== "talk" && screen !== "person") return inboxRoute;
  const persona = rest.length === 0 ? null : decoded(rest.join("/"));
  return persona === null || persona === "" ? floorRoute : { screen, persona, part: null, item: null };
}

export function routeHref(screen: MobileScreen, persona = "", part: WorkPart = "goals"): string {
  if ((screen === "talk" || screen === "person") && persona !== "") return `#/${screen}/${encodeURIComponent(persona)}`;
  if ((screen === "goal" || screen === "task" || screen === "run" || screen === "project") && persona !== "") return `#/${screen}/${encodeURIComponent(persona)}`;
  if (screen === "record" && persona !== "") return `#/record/${persona.split("/").map(encodeURIComponent).join("/")}`;
  if (screen === "room" && persona !== "") return `#/room/${encodeURIComponent(persona)}`;
  if (screen === "search" || screen === "projects" || screen === "runs" || screen === "records" || screen === "rooms" || screen === "settings" || screen === "skills" || screen === "knowledge" || screen === "footprint" || screen === "brief" || screen === "incoming" || screen === "schedules") return `#/${screen}`;
  if (screen === "entry" && persona !== "") return `#/knowledge/${persona.split("/").map(encodeURIComponent).join("/")}`;
  if (screen === "entrynew") return "#/new/entry";
  if (screen === "skillnew") return "#/new/skill";
  if (screen === "entryedit" && persona !== "") return `#/edit/entry/${persona.split("/").map(encodeURIComponent).join("/")}`;
  if (screen === "goalnew") return "#/new/goal";
  if (screen === "tasknew") return "#/new/task";
  if (screen === "roomnew") return "#/new/room";
  if (screen === "personnew") return "#/new/person";
  if (screen === "projectnew") return "#/new/project";
  if (screen === "taskedit" && persona !== "") return `#/edit/task/${encodeURIComponent(persona)}`;
  if (screen === "recordedit" && persona !== "") return `#/edit/record/${persona.split("/").map(encodeURIComponent).join("/")}`;
  if (screen === "work") return `#/work/${part}`;
  return screen === "inbox" ? "#/inbox" : screen === "more" ? "#/more" : "#/floor";
}

export const resolveRoute = (route: MobileRoute, known: ReadonlySet<string> | null): MobileRoute => ((route.screen === "person" || (route.screen === "talk" && route.item === null)) && known !== null && !known.has(route.persona ?? "") ? floorRoute : route);

const lineOfDesk = (desk: Desk): string => {
  if (desk.state.kind === "working" && desk.doingNow !== "") return desk.doingNow;
  if (desk.state.kind === "working" && desk.activity.length > 0) return desk.activity.map((part) => part.text).join("");
  return deskLine(desk);
};

export const rowsOf = (view: FloorView): PersonRow[] =>
  byAttention(view).flatMap((group) =>
    group.desks.map((desk) => ({ id: desk.personaId, name: desk.name, look: desk.look, state: desk.state.kind, word: stateWord(desk.state), line: lineOfDesk(desk), needsYou: desk.state.kind === "needs_you", href: routeHref("talk", desk.personaId) })),
  );

export const tabsOf = (hostId: string, needs: number, hostName = "Host", loaded = true): Tab[] => [
  { id: "inbox", label: "Inbox", href: routeHref("inbox"), count: needs, icon: "inbox" },
  { id: "floor", label: "Floor", href: routeHref("floor"), count: 0, icon: "floor" },
  ...(hostId === "" && loaded ? [] : [{ id: "host" as const, label: hostName, href: hostId === "" ? routeHref("floor") : routeHref("talk", hostId), count: 0, icon: null }]),
  { id: "work", label: "Work", href: routeHref("work"), count: 0, icon: "tasks" },
  { id: "more", label: "More", href: routeHref("more"), count: 0, icon: "more" },
];

export const currentTab = (route: MobileRoute, hostId: string): TabId => (route.screen === "talk" || route.screen === "person" || route.screen === "personnew" ? (hostId !== "" && route.persona === hostId ? "host" : "floor") : route.screen === "goal" || route.screen === "task" || route.screen === "goalnew" || route.screen === "tasknew" || route.screen === "taskedit" ? "work" : route.screen === "projects" || route.screen === "project" || route.screen === "projectnew" || route.screen === "runs" || route.screen === "run" || route.screen === "knowledge" || route.screen === "entry" || route.screen === "entrynew" || route.screen === "entryedit" || route.screen === "skills" || route.screen === "skillnew" || route.screen === "footprint" || route.screen === "brief" || route.screen === "incoming" || route.screen === "search" || route.screen === "schedules" || route.screen === "records" || route.screen === "record" || route.screen === "rooms" || route.screen === "room" || route.screen === "roomnew" || route.screen === "recordedit" || route.screen === "settings" ? "more" : route.screen);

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

export type ProjectRow = { id: string; name: string; home: string; auto: boolean; open: number };

export const projectRowsOf = (projects: readonly Project[], tasks: readonly Task[], homeOf: (project: Project) => string): ProjectRow[] =>
  projects.map((project) => ({
    id: project.id,
    name: project.name,
    home: homeOf(project),
    auto: project.auto_approval.on,
    open: tasks.filter((task) => task.project_id === project.id && !["done", "frozen", "cancelled"].includes(task.state)).length,
  }));

export type RunRow = { id: string; href: string; name: string; word: string; tone: string; needsYou: boolean; line: string };

const runOrder: Record<string, number> = { live: 1, starting: 1, resuming: 1, interrupted: 2, hibernated: 2, ended: 3 };
const outcomeTone: Record<string, string> = { handed_in: "ok", completed: "ok", start_failed: "danger", auth_failed: "danger", crashed: "danger" };

export function runRowsOf(live: readonly Run[], history: readonly Run[], nameOf: (personaId: string) => string): RunRow[] {
  const onDesk = new Set(live.map((run) => run.id));
  const ordered = [...live].sort((a, b) => Number(b.waiting) - Number(a.waiting) || (runOrder[a.state] ?? 3) - (runOrder[b.state] ?? 3));
  return [...ordered, ...history.filter((run) => !onDesk.has(run.id))].map((run) => ({
    id: run.id,
    href: routeHref("run", run.id),
    name: nameOf(run.persona_id),
    word: stateLabel(run.state),
    tone: run.state === "ended" ? (outcomeTone[run.ended_as] ?? "ended") : run.state,
    needsYou: run.waiting,
    line: [run.state === "ended" && run.ended_as !== "" ? outcomeLabel(run.ended_as) : "", `${run.turns} ${run.turns === 1 ? "turn" : "turns"}`, run.started_at === "" ? "" : dateTime(run.started_at)].filter((part) => part !== "").join(" · "),
  }));
}

export type RoomRow = { id: string; topic: string; word: string; tone: string; line: string; needsYou: boolean };

const roomSeenAt = (room: Room): number => Date.parse(room.ended_at ?? room.opened_at);

export function roomRowsOf(rooms: readonly Room[]): RoomRow[] {
  const rank = (room: Room) => (room.state === "escalated" ? 0 : isLive(room) ? 1 : 2);
  return [...rooms]
    .sort((a, b) => rank(a) - rank(b) || roomSeenAt(b) - roomSeenAt(a))
    .map((room) => ({ id: room.id, topic: room.topic, word: roomStateLabel(room.state), tone: roomStateTone(room.state), line: partiesLine(room), needsYou: room.state === "escalated" }));
}

const desktopToPhone: Record<string, MobileScreen> = { rooms: "room", tasks: "task", goals: "goal", records: "record", projects: "project" };

export function phoneHrefOf(desktopHash: string): string | null {
  if (!desktopHash.startsWith("#/")) return null;
  const [screen = "", ...rest] = desktopHash.slice(2).split("?")[0]!.split("/");
  const target = desktopToPhone[screen];
  if (target === undefined || rest.length === 0 || rest.join("/") === "") return null;
  const item = decoded(rest.join("/"));
  return item === null || item === "new" ? null : routeHref(target, item);
}
