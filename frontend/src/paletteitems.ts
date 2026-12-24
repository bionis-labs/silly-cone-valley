import type { Project } from "./api.ts";
import { taskStateLabels } from "./format.ts";
import { goalStateLabel, goalTitle } from "./goalmodel.ts";
import { clip, type PaletteItem } from "./palettemodel.ts";
import { motionAllowed, nightOn, type PrefStore } from "./prefs.ts";
import { hrefOf, type Route } from "./router.ts";
import { roomStateLabel } from "./roommodel.ts";
import type { Store } from "./store.ts";

export type ItemsEnv = {
  go: (href: string) => void;
  chatWith: (personaId: string) => void;
  prefs: Pick<PrefStore, "get" | "set">;
  route: () => Route;
  systemDark: () => boolean;
  systemReduced: () => boolean;
  openSkillInstall: () => void;
  resetFloor: () => void;
  scrollTo: (id: string) => void;
};

const destinations: [string, string, PaletteItem["icon"]][] = [
  ["the Floor", hrefOf.floor, "floor"],
  ["the Inbox", hrefOf.inbox, "inbox"],
  ["Search", hrefOf.search(), "search"],
  ["Goals", hrefOf.goals, "goals"],
  ["Tasks", hrefOf.tasks, "tasks"],
  ["Projects", hrefOf.projects, "projects"],
  ["Records", hrefOf.records, "records"],
  ["the Weekly wrap", hrefOf.wrap(), "records"],
  ["Knowledge", hrefOf.knowledge(), "knowledge"],
  ["Runs", hrefOf.runs, "activity"],
  ["Skills", hrefOf.skills, "skills"],
  ["Schedules", hrefOf.schedules, "hourglass"],
  ["Usage", hrefOf.usage, "usage"],
  ["the Team", hrefOf.team, "team"],
  ["the Footprint", hrefOf.footprint, "footprint"],
  ["Settings", hrefOf.settings, "settings"],
];

const settingsParts: [string, string][] = [
  ["Appearance", "settings-appearance"],
  ["Floor", "settings-floor"],
  ["Keyboard", "settings-keyboard"],
  ["Accessibility", "settings-accessibility"],
  ["Notifications", "settings-notifications"],
  ["Lane", "settings-lane"],
  ["Engine", "settings-engine"],
  ["Projects", "settings-projects"],
  ["Footprint", "settings-footprint"],
];

export function currentProjectId(route: Route, store: Store): string {
  if (route.name === "project" || route.name === "city") return route.id;
  if (route.name === "task") return store.tasks.find((task) => task.id === route.id)?.project_id ?? "";
  if (route.name === "goal") return store.goals?.find((goal) => goal.id === route.id)?.project_id ?? "";
  const projects = store.board?.projects ?? [];
  return projects.length === 1 ? projects[0]!.id : "";
}

export const projectsOf = (store: Store): Project[] => store.board?.projects ?? [];

export function itemsOf(store: Store, env: ItemsEnv): PaletteItem[] {
  const go = (href: string) => () => env.go(href);
  const items: PaletteItem[] = [];
  const add = (item: PaletteItem) => items.push(item);

  add({ id: "act-inbox", label: "Open the Inbox", hint: "what needs you", group: "Actions", icon: "inbox", preview: "Opens the Inbox.", run: go(hrefOf.inbox) });
  add({ id: "act-new-goal", label: "New goal", hint: "ask the host to plan", group: "Actions", icon: "goals", preview: "Opens Goals with the form ready. Type goal: and your text to send it from here.", run: go(hrefOf.goals) });
  add({ id: "act-new-task", label: "New task", hint: "write a task yourself", group: "Actions", icon: "tasks", preview: "Opens Tasks with the new task form.", run: go(hrefOf.tasksNew) });
  add({ id: "act-tasks-needing", label: "Show tasks that need you", hint: "filtered Tasks page", keywords: "needs attention waiting", group: "Actions", icon: "tasks", preview: "Opens Tasks with only the tasks that need you.", run: go(hrefOf.tasksWhere({ needsYou: true })) });
  add({ id: "act-new-room", label: "New war room", hint: "two people argue it out", group: "Actions", icon: "room", preview: "Opens the war room form.", run: go(hrefOf.roomNew()) });
  add({ id: "act-new-note", label: "New knowledge entry", hint: "something the next run should know", group: "Actions", icon: "knowledge", preview: "Opens the knowledge editor on a new entry.", run: go(hrefOf.knowledge({ create: true })) });
  add({ id: "act-add-project", label: "Add a project", hint: "repository or folder", group: "Actions", icon: "plus", preview: "Opens Projects with the add form.", run: go(hrefOf.projects) });
  add({ id: "act-hire", label: "Hire people", hint: "the cast and people sent home", keywords: "team staff hire", group: "Actions", icon: "plus", preview: "Opens the Team page, where the hire list is.", run: () => { env.go(hrefOf.team); env.scrollTo("team-hire-title"); } });

  const night = nightOn(env.prefs.get().theme, env.systemDark());
  add({ id: "act-theme", label: night ? "Switch to daylight" : "Switch to night", hint: "toggle theme", keywords: "theme dark light", group: "Actions", icon: "settings", preview: night ? "Sets the theme to daylight in this browser." : "Sets the theme to night in this browser.", run: () => env.prefs.set({ theme: night ? "daylight" : "night" }) });

  const moving = motionAllowed(env.prefs.get().motion, env.systemReduced());
  add({ id: "act-motion", label: moving ? "Turn Motion off" : "Turn Motion on", hint: "toggle motion", keywords: "animation reduced", group: "Actions", icon: "settings", preview: moving ? "Stops every animation in this browser." : "Keeps every animation, even when your device asks for less.", run: () => env.prefs.set({ motion: moving ? "reduced" : "full" }) });

  const list = env.prefs.get().floorView === "list";
  add({ id: "act-floor-view", label: list ? "Show the map" : "Show the list", hint: "Floor view", keywords: "floor map list", group: "Actions", icon: "floor", chord: "L", preview: list ? "Shows the Floor as the map." : "Shows the Floor as the list.", run: () => { env.prefs.set({ floorView: list ? "map" : "list" }); env.go(hrefOf.floor); } });
  add({ id: "act-reset-floor", label: "Reset the Floor view", hint: "fit the office", keywords: "fit zoom", group: "Actions", icon: "floor", chord: "0", preview: "Opens the Floor and fits the office to the window.", run: () => { env.go(hrefOf.floor); env.resetFloor(); } });
  add({ id: "act-skills", label: "Install recommended skills", hint: "review, then install", keywords: "skills bulk", group: "Actions", icon: "skills", preview: "Opens Skills and its install dialog.", run: () => { env.go(hrefOf.skills); env.openSkillInstall(); } });

  const project = currentProjectId(env.route(), store);
  if (project !== "") {
    const name = store.projectNameOf(project);
    add({ id: `act-city-${project}`, label: `Open the City for ${name}`, hint: "voxel map of the project", keywords: "city", group: "Actions", icon: "projects", preview: `Opens the City page of ${name}.`, run: go(hrefOf.city(project)) });
  }

  for (const [name, href, icon] of destinations) add({ id: `go-${href}`, label: `Go to ${name}`, hint: "", group: "Go to", icon, preview: `Opens ${name}.`, run: go(href) });

  for (const persona of store.roster) {
    add({ id: `chat-${persona.id}`, label: `Chat with ${persona.name}`, hint: persona.role, keywords: persona.title ?? "", group: "People", icon: "chat", preview: `Opens the chat with ${persona.name}.`, run: () => env.chatWith(persona.id) });
    add({ id: `profile-${persona.id}`, label: `Open ${persona.name}'s page`, hint: persona.role, keywords: persona.title ?? "", group: "People", icon: "profile", preview: `Opens ${persona.name}'s page.`, run: go(hrefOf.persona(persona.id)) });
    add({ id: `tasks-of-${persona.id}`, label: `Show ${persona.name}'s tasks`, hint: persona.role, keywords: `${persona.title ?? ""} tasks`, group: "People", icon: "tasks", preview: `Opens Tasks filtered to ${persona.name}.`, run: go(hrefOf.tasksWhere({ persona: persona.id })) });
  }

  for (const entry of projectsOf(store)) {
    add({ id: `project-${entry.id}`, label: entry.name, hint: entry.roots.length === 1 ? "1 root" : `${entry.roots.length} roots`, group: "Projects", icon: "projects", preview: `Opens the project ${entry.name}.`, run: go(hrefOf.project(entry.id)) });
    add({ id: `tasks-of-project-${entry.id}`, label: `Show tasks of ${entry.name}`, hint: "filtered Tasks page", keywords: "tasks", group: "Projects", icon: "tasks", preview: `Opens Tasks filtered to ${entry.name}.`, run: go(hrefOf.tasksWhere({ project: entry.id })) });
  }

  for (const goal of store.goals ?? []) {
    const label = clip(goalTitle(goal.brief), 70);
    add({ id: `goal-${goal.id}`, label, hint: goalStateLabel(goal), keywords: goal.id, group: "Goals", icon: "goals", preview: `Opens the goal: ${clip(goal.brief, 90)}`, run: go(hrefOf.goal(goal.id)) });
    add({ id: `tasks-of-goal-${goal.id}`, label: `Show tasks of ${label}`, hint: "filtered Tasks page", keywords: `${goal.id} tasks`, group: "Goals", icon: "tasks", preview: `Opens Tasks filtered to this goal.`, run: go(hrefOf.tasksOf(goal.id)) });
  }

  for (const task of store.tasks) {
    if (task.state === "done" || task.state === "cancelled") continue;
    add({ id: `task-${task.id}`, label: task.title, hint: taskStateLabels[task.state] ?? task.state, keywords: task.id, group: "Tasks", icon: "tasks", preview: `Opens the task: ${clip(task.title, 90)}`, run: go(hrefOf.task(task.id)) });
  }

  for (const room of store.rooms ?? []) {
    if (room.state === "closed" || room.state === "decided") continue;
    add({ id: `room-${room.id}`, label: clip(room.topic, 70), hint: roomStateLabel(room.state), keywords: room.id, group: "Rooms", icon: "room", preview: `Opens the war room: ${clip(room.topic, 90)}`, run: go(hrefOf.room(room.id)) });
  }

  for (const [name, id] of settingsParts) add({ id: `settings-${id}`, label: name, hint: "Settings", keywords: "settings", group: "Settings", icon: "settings", preview: `Opens the ${name} section of Settings.`, run: () => { env.go(hrefOf.settings); env.scrollTo(id); } });
  add({ id: "figure", label: "Your figure", hint: "Floor", keywords: "look avatar", group: "Settings", icon: "profile", preview: "Opens the editor for your look.", run: go(hrefOf.figure) });

  return items;
}
