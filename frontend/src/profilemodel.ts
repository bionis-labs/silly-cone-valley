import type { EngineSettings, Run, Task, Usage } from "./api.ts";
import { isActive, tokens } from "./format.ts";
import { notKnownYet } from "./settingsmodel.ts";
import { kindsOfRole, takesLine } from "./kindroles.ts";

export type ModelGroup = "host" | "builder" | "reviewer";

export type RoleFacts = { title: string; job: string; uses: string; group: ModelGroup; switches: string[]; keeps: string };

const builderSwitches = ["memory_builder", "compact_builder"];
const taskSwitches = (role: string): string[] => (kindsOfRole(role).includes("research") ? [...builderSwitches, "memory_research"] : builderSwitches);

const idleJob = "No task goes to this role. Talk to it in its conversation, or open a war room with it.";
const idleKeeps = "No memory switch applies. It keeps one conversation and the notes it saves.";
const builderUses = "Its tasks, its conversation and its war room turns use the builder model.";
const idleUses = "Its conversation and its war room turns use the builder model, which is what the engine uses for every role that is not the host or the reviewer.";
const taskRole = (title: string, role: string): RoleFacts => ({ title, job: `Takes ${takesLine(role)}.`, uses: builderUses, group: "builder", switches: taskSwitches(role), keeps: "" });

export const roleFacts: Record<string, RoleFacts> = {
  host: {
    title: "Host",
    job: "Turns your goals into plans, adds a one-sentence lede to the daily standup and moderates war rooms.",
    uses: "Its conversation, its plans and its war room proposals use the host model.",
    group: "host",
    switches: [],
    keeps: "No memory switch applies. It keeps one conversation and the notes it saves.",
  },
  architect: { title: "Architect", job: "Writes documents in a task's own git worktree, or in place in a folder.", uses: builderUses, group: "builder", switches: builderSwitches, keeps: "" },
  builder: { title: "Builder", job: "Does code and document tasks in a task's own git worktree, or in place in a folder.", uses: builderUses, group: "builder", switches: builderSwitches, keeps: "" },
  reviewer: {
    title: "Reviewer",
    job: "Reviews finished work against the task's contract and reports what it found. It reads and never edits.",
    uses: "Its reviews, its conversation and its war room turns use the reviewer model.",
    group: "reviewer",
    switches: ["memory_reviewer"],
    keeps: "",
  },
  researcher: {
    title: "Researcher",
    job: "Runs research tasks: searches the web, opens pages and hands in a report with its sources.",
    uses: builderUses,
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

export const factsOfRole = (role: string): RoleFacts => roleFacts[role] ?? { title: role, job: idleJob, uses: idleUses, group: "builder", switches: [], keeps: idleKeeps };

export type SettingRow = { label: string; value: string; variable: string; note: string };

const fastNote = "Writes the standup's one-sentence lede and the host's summary in a war room.";

const rowOf = (settings: EngineSettings, key: string, note = ""): SettingRow[] => {
  const entry = settings.entries.find((candidate) => candidate.key === key);
  return entry === undefined ? [] : [{ label: entry.label, value: entry.value, variable: entry.variable, note }];
};

export function modelRows(role: string, settings: EngineSettings): SettingRow[] {
  const { group } = factsOfRole(role);
  return [...rowOf(settings, `model_${group}`), ...rowOf(settings, `window_${group}`), ...(group === "host" ? rowOf(settings, "model_fast", fastNote) : [])];
}

const switchMeaning: Record<string, string> = {
  memory_builder: "On, a task continues the persona's own conversation, except a task that reads research, which always starts fresh. Off, every task starts fresh.",
  compact_builder: "On, the conversation is compacted after a task that ran in it. It needs builder memory on.",
  memory_reviewer: "On, a review continues the reviewer's own conversation, except a research review, which always starts fresh. Off, every review starts fresh.",
  memory_research: "On, a research run continues the persona's own conversation. Off, it starts fresh.",
};

export const memoryRows = (role: string, settings: EngineSettings): SettingRow[] => factsOfRole(role).switches.flatMap((key) => rowOf(settings, key, switchMeaning[key] ?? ""));

export const setBeforeStart = "Read when the engine starts. To change it, set its variable in the environment the app starts in, then restart the app.";

export type PolicyGroup = { id: string; title: string; lead: string; items: string[] };

const valueOf = (settings: EngineSettings | null, key: string): string | undefined => settings?.entries.find((entry) => entry.key === key)?.value;

export const policyIntro = "Every persona works as your regular Claude session, in a git worktree for each task or in place in a folder. Your Claude settings decide what runs without a question. The morning summary and war room turns that read no files start with fewer tools.";

export function policyGroups(settings: EngineSettings | null): PolicyGroup[] {
  const breakers = valueOf(settings, "breakers");
  const breakerItem =
    breakers === "off"
      ? "The circuit breakers are off, so a run that repeats one call or keeps failing is logged and goes on."
      : "A run that repeats one call, or fails again and again, is steered and then stopped, as for every persona.";
  return [
    {
      id: "restricts",
      title: "What the app still does",
      lead: "In your conversation with them.",
      items: [
        "Writes by file tools to the app's own folder are refused, because a broken event log or database cannot be got back. That is an accident guard, not a wall: a shell command can still write there. Reading the folder, searching it and shell commands that name it are left to Claude.",
        "Every tool call is logged in the run history and the event log. A usage limit, your pause and your stop apply.",
        "A question they ask with the question form, or a plan they show you, opens a card in your Inbox, where you answer it.",
        breakerItem,
      ],
    },
    {
      id: "leaves",
      title: "What the app leaves to Claude",
      lead: "Your own Claude settings decide. What they ask about comes to your Inbox, where you allow it once, for the rest of a task, or always for the repository.",
      items: [
        "Shell commands, files elsewhere on your computer, your Claude home and credentials, the web and your MCP servers.",
        "Read-only shell commands such as cat, grep, find and head run with no prompt in every mode, so no card appears for them.",
        "With a shell they can act as you through the app's API, including approving a push or deciding a card, and they can change the app's own data. No tool the app itself gives them can do either. A shell can.",
        "Allow for this task is kept by the app with the task. Always allow has Claude Code write the rule to the repository's .claude/settings.local.json. The app never writes your own Claude settings.",
      ],
    },
  ];
}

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
