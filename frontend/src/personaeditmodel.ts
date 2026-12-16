import type { ModelOption, EffectiveModel, EngineSettings, ModelTier } from "./api.ts";
import { factsOfRole } from "./profilemodel.ts";

export type TierChoice = "default" | ModelTier | "named";

export type TierOption = { value: TierChoice; label: string; help: (name: string) => string };

export const tierOptions: TierOption[] = [
  { value: "default", label: "Follow the role", help: (name) => `${name} uses the model you set for their role.` },
  { value: "fast", label: "Fast", help: (name) => `${name} always uses the fast model: quicker and lighter, and less thorough on hard work.` },
  { value: "deep", label: "Deep", help: (name) => `${name} always uses the deep model: slower and more thorough, and it uses more of your plan.` },
  { value: "named", label: "A model you name", help: (name) => `${name} always uses the model you name below.` },
];

export const codexTierOptions: TierOption[] = [
  { value: "default", label: "Standard", help: (name) => `${name} uses the mid Codex model (Terra), or Luna if your account has no Terra.` },
  { value: "fast", label: "Fast", help: (name) => `${name} uses the fast Codex model (Luna): quicker and lighter.` },
  { value: "deep", label: "Deep", help: (name) => `${name} uses the deep Codex model (Sol), or the next one down (Terra, then Luna) if your account lacks it: slower and more thorough.` },
  { value: "named", label: "A model you name", help: (name) => `${name} always uses the model you name below.` },
];

export const antigravityTierOptions: TierOption[] = [
  { value: "default", label: "Standard", help: (name) => `${name} uses the mid Antigravity model (Neon), or Hydrogen if your account has no Neon.` },
  { value: "fast", label: "Fast", help: (name) => `${name} uses the fast Antigravity model (Hydrogen): quicker and lighter.` },
  { value: "deep", label: "Deep", help: (name) => `${name} uses the deep Antigravity model (Carbon), or the next one down (Neon, then Hydrogen) if your account lacks it: slower and more thorough.` },
  { value: "named", label: "A model you name", help: (name) => `${name} always uses the model you name below.` },
];

export const antigravityNamedHelp = "Antigravity gets this name as it is, for example gemini-4-carbon-high. If Antigravity does not know the model, the next run fails and says so.";

export const codexNamedHelp = "Codex gets this name as it is. If Codex does not know the model, the next run fails and says so.";

export function listedEffectiveText(runtime: string, name: string, model: EffectiveModel, models: ModelOption[]): string {
  const chosen = model.effective === "" ? models.find((candidate) => candidate.default) : models.find((candidate) => candidate.id === model.effective);
  const shown = model.effective === "" ? (chosen?.name ?? `${runtime}'s default model`) : model.effective;
  return `${name} runs on ${shown}.${model.effective === "" ? ` That is ${runtime}'s own default.` : ""}`;
}

export const codexEffectiveText = (name: string, model: EffectiveModel, models: ModelOption[]): string => listedEffectiveText("Codex", name, model, models);

export const namedModelHelp = "Claude Code gets this name as it is, for example claude-sonnet-4-5 or opus[1m]. If Claude Code does not know the model, the next run fails and says so.";

export type ModelProfile = {
  options: TierOption[];
  namedHelp: string;
  listsModels: boolean;
  effective: (name: string, role: string, model: EffectiveModel, models: ModelOption[], settings: EngineSettings | null) => string;
};

export const modelProfiles: Record<string, ModelProfile> = {
  claude: { options: tierOptions, namedHelp: namedModelHelp, listsModels: false, effective: (name, role, model, _models, settings) => effectiveModelText(name, role, model, settings) },
  codex: { options: codexTierOptions, namedHelp: codexNamedHelp, listsModels: true, effective: (name, _role, model, models) => codexEffectiveText(name, model, models) },
  antigravity: { options: antigravityTierOptions, namedHelp: antigravityNamedHelp, listsModels: true, effective: (name, _role, model, models) => listedEffectiveText("Antigravity", name, model, models) },
};

export const modelProfileOf = (kind: string | undefined): ModelProfile => modelProfiles[kind || "claude"] ?? modelProfiles.claude!;

const modelNameShape = /^[A-Za-z0-9][A-Za-z0-9._[\]-]{0,63}$/;

export function modelNameProblem(text: string): string {
  if (text === "") return "Type a model name.";
  if (text.length > 64) return "A model name has at most 64 characters.";
  return modelNameShape.test(text) ? "" : "Use letters, digits, dots, dashes, underscores or square brackets, starting with a letter or a digit.";
}

export const choiceOfModel = (tier: ModelTier | null, name: string | null | undefined): TierChoice => (name ? "named" : (tier ?? "default"));

const groupPhrases: Record<string, string> = {
  host: "the host",
  reviewer: "reviewers",
  builder: "every role except the host and the reviewer",
  fast: "the fast tier",
  deep: "the deep tier",
};

export type SettingFacts = { label: string; variable: string } | null;

export function settingFactsOf(settings: EngineSettings | null, key: string): SettingFacts {
  const entry = settings?.entries.find((candidate) => candidate.key === key);
  return entry === undefined ? null : { label: entry.label, variable: entry.variable };
}

export function effectiveModelText(name: string, role: string, model: EffectiveModel, settings: EngineSettings | null): string {
  const facts = settingFactsOf(settings, model.setting);
  const variable = facts === null ? "" : ` (${facts.variable})`;
  const lead = `${name} runs on ${model.effective}.`;
  const group = groupPhrases[factsOfRole(role).group] ?? "this role";
  switch (model.source) {
    case "persona":
      if (model.setting === "") return `${lead} You named this model for ${name}.`;
      return `${lead} You chose the ${model.setting === "model_fast" ? "fast" : "deep"} tier for ${name}, and that tier uses the ${(facts?.label ?? "tier model").toLowerCase()}${variable}.`;
    case "role":
      return `${lead} It comes from the setting you made for ${group}${variable}.`;
    default:
      return `${lead} That is the app's own default for ${group}${variable}. Set that variable and restart the app to change it for all of them.`;
  }
}

export const sourceLabel = (source: EffectiveModel["source"]): string => ({ persona: "Chosen for this persona", role: "Your role setting", default: "App default" })[source];

export function pinnedNote(role: string): string {
  if (role === "host") return "A tier does not change the standup's one-sentence lede or the host's summary and proposal in a war room: the app picks those models itself.";
  if (role === "reviewer") return "A tier changes the run that writes a review's verdict. It does not change the fresh subagent that a review starts: that keeps the reviewer model.";
  return "";
}

export function modelOverrideNote(name: string, tier: ModelTier | null, named: string | null): string {
  if (named) return `You named ${named} for ${name}. It overrides the model below for their runs; the setting itself is unchanged.`;
  return tier === null ? "" : `You chose the ${tier} tier for ${name}. It overrides the model below for their runs; the setting itself is unchanged.`;
}

export function tierWarning(role: string, choice: TierChoice): string {
  if (role === "host" && choice === "fast") return "The host plans every goal. A fast model may write weaker plans.";
  return "";
}

export const tierSavedText = (name: string, model: EffectiveModel): string => `Saved. ${name} runs on ${model.effective} from their next run. A run already going keeps its model.`;

export const noModelCapability = "This engine cannot change a persona's model.";

export const notesHelp = (name: string, on: boolean): string =>
  on
    ? `${name} can save short notes and read them later. You can read and edit them under Memory.`
    : `${name} cannot save notes. A save is refused with a sentence that tells them to carry on. Notes already saved stay, and ${name} can still read them.`;

export const notesSavedText = (name: string, on: boolean): string => (on ? `${name} can save notes again.` : `${name} can no longer save notes.`);

export const noMemoryCapability = "This engine cannot change a notes setting.";

export function setupHelp(name: string, on: boolean, custom: boolean): string {
  const who = name || "This persona";
  return on
    ? `${who} runs as your own Claude session: your CLAUDE.md, rules, memory, hooks, settings and permission mode load as they do in your terminal. The app adds only ${name ? `${name}'s` : "their"} name, role and brief.`
    : `${who} runs without your CLAUDE.md, rules, memory and hooks, in auto mode, with your skills, plugins and permission rules. The app gives ${name || "them"} their name, role, ${custom ? "brief" : "voice, brief"} and the project's own CLAUDE.md.`;
}

export const setupSavedText = (name: string, on: boolean): string =>
  on ? `${name} uses your Claude setup from their next run.` : `${name} stops using your Claude setup from their next run.`;

export const noSetupCapability = "This engine cannot change whether a persona uses your Claude setup.";

export const conversationMemoryNote = (role: string): string => {
  const { title } = factsOfRole(role);
  return `Whether ${title.toLowerCase() === "qa" ? "QA" : title.toLowerCase()} conversations carry over between tasks is an app setting for every persona in the role. It is shown under Memory, and it is read when the app starts.`;
};
