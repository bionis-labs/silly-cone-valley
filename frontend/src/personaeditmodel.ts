import type { ModelOption, EffectiveModel, EngineSettings, ModelTier, PersonaDetail } from "./api.ts";
import { factsOfRole } from "./profilemodel.ts";

export type TierChoice = "default" | ModelTier | "named";

export type TierOption = { value: TierChoice; label: string };

export const tierOptions: TierOption[] = [
  { value: "default", label: "Follow the role" },
  { value: "fast", label: "Fast" },
  { value: "deep", label: "Deep" },
  { value: "named", label: "A model you name" },
];

export const codexTierOptions: TierOption[] = [
  { value: "default", label: "Standard" },
  { value: "fast", label: "Fast" },
  { value: "deep", label: "Deep" },
  { value: "named", label: "A model you name" },
];

export const antigravityTierOptions: TierOption[] = [
  { value: "default", label: "Standard" },
  { value: "fast", label: "Fast" },
  { value: "deep", label: "Deep" },
  { value: "named", label: "A model you name" },
];

export function listedEffectiveText(runtime: string, name: string, model: EffectiveModel, models: ModelOption[]): string {
  const chosen = model.effective === "" ? models.find((candidate) => candidate.default) : models.find((candidate) => candidate.id === model.effective);
  const shown = model.effective === "" ? (chosen?.name ?? `${runtime}'s default model`) : model.effective;
  return `${name} runs on ${shown}.${model.effective === "" ? ` That is ${runtime}'s own default.` : ""}`;
}

export const codexEffectiveText = (name: string, model: EffectiveModel, models: ModelOption[]): string => listedEffectiveText("Codex", name, model, models);

export type ModelProfile = {
  options: TierOption[];
  listsModels: boolean;
  effective: (name: string, role: string, model: EffectiveModel, models: ModelOption[], settings: EngineSettings | null) => string;
};

export const modelProfiles: Record<string, ModelProfile> = {
  claude: { options: tierOptions, listsModels: false, effective: (name, role, model, _models, settings) => effectiveModelText(name, role, model, settings) },
  codex: { options: codexTierOptions, listsModels: true, effective: (name, _role, model, models) => codexEffectiveText(name, model, models) },
  antigravity: { options: antigravityTierOptions, listsModels: true, effective: (name, _role, model, models) => listedEffectiveText("Antigravity", name, model, models) },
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

export const notesSavedText = (name: string, on: boolean): string => (on ? `${name} can save notes again.` : `${name} can no longer save notes.`);

export const noMemoryCapability = "This engine cannot change a notes setting.";

export const setupSavedText = (name: string, on: boolean): string =>
  on ? `${name} uses your Claude setup from their next run.` : `${name} stops using your Claude setup from their next run.`;

export const chromeChoices = (everyone: boolean): { value: "" | "on" | "off"; label: string }[] => [
  { value: "", label: `Default (${everyone ? "on" : "off"})` },
  { value: "on", label: "On" },
  { value: "off", label: "Off" },
];

export const chromeSavedText = (name: string, saved: Pick<PersonaDetail, "chrome" | "chrome_everyone">): string => {
  if (saved.chrome === null) return `From the next run, ${name} follows the default (${saved.chrome_everyone ? "on" : "off"}).`;
  return saved.chrome === "on" ? `From the next run, ${name} can use your Chrome.` : `From the next run, ${name} works without your Chrome.`;
};

export const noSetupCapability = "This engine cannot change whether a persona uses your Claude setup.";
