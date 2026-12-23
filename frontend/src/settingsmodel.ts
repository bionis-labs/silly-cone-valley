import type { RuntimeCheck, Desk, EngineSetting, EngineSettings, Lane, Project } from "./api.ts";
import { runtimeChoice, runtimeKinds, runtimeLabel, runtimeNotice } from "./runtimemodel.ts";
import { clockTime, visible } from "./format.ts";
import { modelNameProblem } from "./personaeditmodel.ts";
import type { FloorView, Motion, Prefs, Theme } from "./prefs.ts";

export type Choice<T extends string> = { value: T; label: string };

export const themeChoices: Choice<Theme>[] = [
  { value: "system", label: "Match system" },
  { value: "night", label: "Night" },
  { value: "daylight", label: "Daylight" },
];

export const motionChoices: Choice<Motion>[] = [
  { value: "system", label: "Match system" },
  { value: "reduced", label: "Reduced" },
  { value: "full", label: "Full" },
];

export const viewChoices: Choice<FloorView>[] = [
  { value: "automatic", label: "Automatic" },
  { value: "map", label: "Map" },
  { value: "list", label: "List" },
];

export const textSizeText = (size: number): string => `${size}%`;

export const textSizeAnnouncement = (size: number): string => `Text size is ${textSizeText(size)}.`;

export const listPreferred = (prefs: Prefs): boolean => prefs.floorView === "list";

export const listPreference = (on: boolean): FloorView => (on ? "list" : "automatic");

export type LaneFact = { label: string; value: string };

export const notKnownYet = "Not known yet";


const runtimeLine = (check: RuntimeCheck): string => {
  if (check.state === "missing") return "Not found";
  const version = check.found === "" ? "Version not known" : check.found;
  return check.path === "" ? version : `${version} at ${check.path}`;
};

const checkLine = (check: RuntimeCheck): string => {
  const notice = runtimeNotice(check);
  if (notice === null) return "Passed";
  return notice.blocked ? `Blocked. ${notice.title}.` : `Passed. ${notice.title}.`;
};

const signInLine = (check: RuntimeCheck, lane: Lane): string => {
  if (check.state === "not_signed_in") return "Not signed in";
  if (lane.paused && lane.reason === "login") return "A run reported a failed sign-in.";
  return check.blocked ? "Not known until the check passes" : "No sign-in problem found";
};

export function laneLine(lane: Lane): string {
  if (!lane.paused) return "New runs start when a task is ready.";
  if (lane.reason === "owner") return "Paused by you. New runs start again when you resume them.";
  if (lane.reason === "login") return "Paused until you sign in again and confirm here.";
  return lane.resumes_at ? `Paused at the usage limit. New runs start again at ${clockTime(lane.resumes_at)}.` : "Paused at the usage limit.";
}

export const signInCovered = (desk: Desk | null): boolean => desk?.lane.reason === "login" && desk.runtimes.claude?.state === "not_signed_in";

export function laneFacts(desk: Desk | null): LaneFact[] {
  if (desk === null) return ["Claude Code", "Check", "Sign-in", "New runs"].map((label) => ({ label, value: notKnownYet }));
  const { lane } = desk;
  const runtime = desk.runtimes.claude;
  return [
    { label: "Claude Code", value: runtimeLine(runtime) },
    { label: "Check", value: checkLine(runtime) },
    { label: "Sign-in", value: signInLine(runtime, lane) },
    { label: "New runs", value: runtime.blocked ? "No runs start until Claude Code passes the check." : laneLine(lane) },
  ];
}

export type EngineGroup = { title: string; entries: EngineSetting[] };

export function engineGroups(settings: EngineSettings): EngineGroup[] {
  const groups: EngineGroup[] = [];
  for (const entry of settings.entries) {
    const last = groups[groups.length - 1];
    if (last?.title === entry.group) last.entries.push(entry);
    else groups.push({ title: entry.group, entries: [entry] });
  }
  return groups;
}

export function runtimeProgram(runtime: RuntimeCheck | undefined): string {
  if (runtime === undefined) return notKnownYet;
  if (runtime.state === "missing") return `${runtime.path}. Not found.`;
  return runtime.found === "" ? runtime.path : `${runtime.path}, version ${runtime.found}`;
}

export function runtimeUpdateText(runtime: RuntimeCheck | undefined): string {
  if (!runtime?.updated_at) return "";
  const at = clockTime(runtime.updated_at);
  return runtime.update_failure ? `Failed at ${at}. ${visible(runtime.update_failure)}` : at;
}

export const autoApprovalText = (project: Pick<Project, "auto_approval">): string => `Auto-approval ${project.auto_approval.on ? "on" : "off"}`;

export function sourceText(entry: EngineSetting): string {
  if (entry.source === "settings") return `Saved here. It wins over ${entry.variable}.`;
  if (entry.source === "environment") return `Set with ${entry.variable}.`;
  return entry.editable ? `The app's default. Change it here or set ${entry.variable}.` : `The app's default. Set with ${entry.variable}.`;
}

export const isOnOffSetting = (key: string): boolean => ["breakers", "chrome", "cli_updates", "skill_updates"].includes(key);

export function liveValueProblem(key: string, text: string): string {
  if (key === "max_live") return /^\d{1,6}$/.test(text) ? "" : "Type 0 for no limit, or a whole number of runs.";
  if (isOnOffSetting(key)) return text === "on" || text === "off" ? "" : "Choose on or off.";
  if (key === "default_runtime") return runtimeKinds.includes(text) ? "" : `Choose ${runtimeChoice()}.`;
  return modelNameProblem(text);
}

export const liveSettingHint = (key: string): string => (key === "breakers" ? "Off, a run that repeats itself or keeps failing is not stopped; each trip is only logged." : "");

export const movedEveryoneText = (runtime: string, moved: number): string =>
  moved === 0 ? `Everyone already uses ${runtimeLabel(runtime)}.` : `${moved} ${moved === 1 ? "person uses" : "people use"} ${runtimeLabel(runtime)} now.`;

export const liveSavedText = (entry: EngineSetting): string =>
  entry.key === "chrome" ? `${entry.label} is ${entry.value} from each persona's next run.` : `${entry.label} is ${entry.value} from now on. No restart needed.`;

export const liveResetText = (entry: EngineSetting): string =>
  `${entry.label} is back to ${entry.value}, ${entry.source === "environment" ? `from ${entry.variable}` : "the app's default"}.`;
