import type { EngineSettings, Run, Task, Usage } from "./api.ts";
import { isActive, tokens } from "./format.ts";
import { notKnownYet } from "./settingsmodel.ts";
import { kindsOfRole, takesLine } from "./kindroles.ts";

export type ModelGroup = "host" | "builder" | "reviewer";

export type RoleFacts = { title: string; job: string; group: ModelGroup; switches: string[]; keeps: string };

const builderSwitches = ["memory_builder", "compact_builder"];
const taskSwitches = (role: string): string[] => (kindsOfRole(role).includes("research") ? [...builderSwitches, "memory_research"] : builderSwitches);

const idleJob = "No task goes to this role. Talk to it in its conversation, or open a war room with it.";
const idleKeeps = "No memory switch applies. It keeps one conversation and the notes it saves.";
const taskRole = (title: string, role: string): RoleFacts => ({ title, job: `Takes ${takesLine(role)}.`, group: "builder", switches: taskSwitches(role), keeps: "" });

export const roleFacts: Record<string, RoleFacts> = {
  host: {
    title: "Host",
    job: "Turns your goals into plans, adds a one-sentence lede to the daily standup and moderates war rooms.",
    group: "host",
    switches: [],
    keeps: "No memory switch applies. It keeps one conversation and the notes it saves.",
  },
  architect: { title: "Architect", job: "Writes documents in a task's own git worktree, or in place in a folder.", group: "builder", switches: builderSwitches, keeps: "" },
  builder: { title: "Builder", job: "Does code and document tasks in a task's own git worktree, or in place in a folder.", group: "builder", switches: builderSwitches, keeps: "" },
  reviewer: {
    title: "Reviewer",
    job: "Reviews finished work against the task's contract and reports what it found. It reads and never edits.",
    group: "reviewer",
    switches: ["memory_reviewer"],
    keeps: "",
  },
  researcher: {
    title: "Researcher",
    job: "Runs research tasks: searches the web, opens pages and hands in a report with its sources.",
    group: "builder",
    switches: ["memory_research"],
    keeps: "",
  },
  pm: taskRole("PM", "pm"),
  qa: taskRole("QA", "qa"),
  legal: taskRole("Legal", "legal"),
  growth: taskRole("Growth", "growth"),
  devops: taskRole("DevOps", "devops"),
  ux: taskRole("UX", "ux"),
};

export const factsOfRole = (role: string): RoleFacts => roleFacts[role] ?? { title: role, job: idleJob, group: "builder", switches: [], keeps: idleKeeps };

export type SettingRow = { label: string; value: string; variable: string };

const rowOf = (settings: EngineSettings, key: string): SettingRow[] => {
  const entry = settings.entries.find((candidate) => candidate.key === key);
  return entry === undefined ? [] : [{ label: entry.label, value: entry.value, variable: entry.variable }];
};

export function modelRows(role: string, settings: EngineSettings): SettingRow[] {
  const { group } = factsOfRole(role);
  return [...rowOf(settings, `model_${group}`), ...rowOf(settings, `window_${group}`), ...(group === "host" ? rowOf(settings, "model_fast") : [])];
}

export const memoryRows = (role: string, settings: EngineSettings): SettingRow[] => factsOfRole(role).switches.flatMap((key) => rowOf(settings, key));

export const shellWarning = "With a shell, a persona can act as you through the app's API, including approving a push or deciding a card, and can change the app's own data.";

export type HistoryRow = { label: string; value: string };

export type History = { rows: HistoryRow[] };

export function historyOf(personaId: string, usage: Usage | null, runs: Run[], tasks: Task[]): History {
  const mine = usage?.personas.find((persona) => persona.persona_id === personaId);
  const known = (value: number | undefined) => (usage === null ? notKnownYet : tokens(value ?? 0));
  const own = tasks.filter((task) => task.persona_id === personaId);
  const live = runs.filter((run) => run.persona_id === personaId && isActive(run)).length;
  return {
    rows: [
      { label: "Runs", value: known(mine?.runs) },
      { label: "Running now", value: String(live) },
      { label: "Turns", value: known(mine?.turns) },
      { label: "Tokens in", value: known(mine?.input_tokens) },
      { label: "Tokens out", value: known(mine?.output_tokens) },
      { label: "Tasks", value: own.length === 0 ? "None given" : `${own.length} given, ${own.filter((task) => task.state === "done").length} done` },
    ],
  };
}
