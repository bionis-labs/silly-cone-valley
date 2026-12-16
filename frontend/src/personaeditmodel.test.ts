import assert from "node:assert/strict";
import { test } from "node:test";

import type { EffectiveModel, EngineSettings } from "./api.ts";
import {
  antigravityTierOptions,
  codexEffectiveText,
  listedEffectiveText,
  modelProfileOf,
  codexTierOptions,
  choiceOfModel,
  conversationMemoryNote,
  effectiveModelText,
  notesHelp,
  modelOverrideNote,
  pinnedNote,
  sourceLabel,
  modelNameProblem,
  setupHelp,
  tierOptions,
  tierSavedText,
  tierWarning,
} from "./personaeditmodel.ts";

const settings: EngineSettings = {
  entries: [
    { group: "Models", key: "model_host", label: "Host model", value: "opus", variable: "SCV_MODEL_HOST" },
    { group: "Models", key: "model_builder", label: "Builder model", value: "sonnet", variable: "SCV_MODEL_BUILDER" },
    { group: "Models", key: "model_reviewer", label: "Reviewer model", value: "opus", variable: "SCV_MODEL_REVIEWER" },
    { group: "Models", key: "model_fast", label: "Fast model", value: "haiku", variable: "SCV_MODEL_FAST" },
    { group: "Models", key: "model_deep", label: "Deep model", value: "opus", variable: "SCV_MODEL_DEEP" },
  ],
};

const model = (effective: string, source: EffectiveModel["source"], setting: string): EffectiveModel => ({ effective, source, setting });

test("the choices are Follow the role, Fast, Deep and a model you name", () => {
  assert.deepEqual(tierOptions.map((option) => option.value), ["default", "fast", "deep", "named"]);
  assert.deepEqual([null, "fast", "deep"].map((tier) => choiceOfModel(tier as null, null)), ["default", "fast", "deep"]);
  assert.equal(choiceOfModel(null, "claude-haiku-4-5"), "named");
  for (const option of tierOptions) assert.match(option.help("Gilfoyle"), /^Gilfoyle /);
});

test("the effective line says the model and where it comes from, for each source, in plain words", () => {
  assert.equal(
    effectiveModelText("Gilfoyle", "reviewer", model("opus", "role", "model_reviewer"), settings),
    "Gilfoyle runs on opus. It comes from the setting you made for reviewers (SCV_MODEL_REVIEWER).",
  );
  assert.equal(
    effectiveModelText("Dinesh", "builder", model("sonnet", "default", "model_builder"), settings),
    "Dinesh runs on sonnet. That is the app's own default for every role except the host and the reviewer (SCV_MODEL_BUILDER). Set that variable and restart the app to change it for all of them.",
  );
  assert.equal(
    effectiveModelText("Dinesh", "builder", model("opus", "persona", "model_deep"), settings),
    "Dinesh runs on opus. You chose the deep tier for Dinesh, and that tier uses the deep model (SCV_MODEL_DEEP).",
  );
  assert.equal(
    effectiveModelText("Erlich", "host", model("haiku", "persona", "model_fast"), settings),
    "Erlich runs on haiku. You chose the fast tier for Erlich, and that tier uses the fast model (SCV_MODEL_FAST).",
  );
});

test("the effective line still reads well before the settings have loaded", () => {
  assert.equal(effectiveModelText("Erlich", "host", model("opus", "default", "model_host"), null), "Erlich runs on opus. That is the app's own default for the host. Set that variable and restart the app to change it for all of them.");
});

test("the source label has three plain names", () => {
  assert.deepEqual((["persona", "role", "default"] as const).map(sourceLabel), ["Chosen for this persona", "Your role setting", "App default"]);
});

test("only the host and the reviewer have jobs a tier does not change, and only a fast host gets a warning", () => {
  assert.match(pinnedNote("host"), /lede.*war room/);
  assert.match(pinnedNote("reviewer"), /fresh subagent/);
  assert.equal(pinnedNote("builder"), "");
  assert.match(tierWarning("host", "fast"), /weaker plans/);
  assert.equal(tierWarning("host", "deep"), "");
  assert.equal(tierWarning("builder", "fast"), "");
});

test("the saved sentence says it applies from the next run", () => {
  assert.equal(tierSavedText("Dinesh", model("haiku", "persona", "model_fast")), "Saved. Dinesh runs on haiku from their next run. A run already going keeps its model.");
});

test("the notes help says what each state means for saving and reading", () => {
  assert.match(notesHelp("Dinesh", true), /can save short notes/);
  assert.match(notesHelp("Dinesh", false), /cannot save notes.*can still read them/);
  assert.match(conversationMemoryNote("builder"), /builder conversations carry over/);
  assert.match(conversationMemoryNote("qa"), /QA conversations/);
});

test("the Model section says a chosen tier overrides the role's model, and says nothing when no tier is set", () => {
  assert.equal(modelOverrideNote("Gilfoyle", null, null), "");
  assert.equal(modelOverrideNote("Gilfoyle", "deep", null), "You chose the deep tier for Gilfoyle. It overrides the model below for their runs; the setting itself is unchanged.");
  assert.equal(modelOverrideNote("Gilfoyle", null, "claude-haiku-4-5"), "You named claude-haiku-4-5 for Gilfoyle. It overrides the model below for their runs; the setting itself is unchanged.");
  assert.match(pinnedNote("reviewer"), /changes the run that writes a review's verdict.*fresh subagent.*keeps the reviewer model/);
});

test("a model name takes only the shape the engine takes, so a name is never a flag", () => {
  for (const good of ["haiku", "claude-sonnet-4-5-20250929", "opus[1m]", "us.anthropic.runtime-opus-4_1", "a".repeat(64)]) assert.equal(modelNameProblem(good), "", good);
  for (const bad of ["-p", "--model", ".x", "opus 4", "a/b", "é", "a;b"]) assert.notEqual(modelNameProblem(bad), "", bad);
  assert.equal(modelNameProblem(""), "Type a model name.");
  assert.equal(modelNameProblem("a".repeat(65)), "A model name has at most 64 characters.");
});

test("a named model says it was named for the persona", () => {
  assert.equal(effectiveModelText("Gilfoyle", "builder", { effective: "claude-haiku-4-5", source: "persona", setting: "" }, null), "Gilfoyle runs on claude-haiku-4-5. You named this model for Gilfoyle.");
});

test("the setup help reads as a sentence before the persona has a name", () => {
  assert.match(setupHelp("", true, true), /^This persona runs as your own Claude session: .* The app adds only their name, role and brief\.$/);
  assert.match(setupHelp("", false, true), /^This persona runs without .* The app gives them their name, role, brief and/);
  assert.match(setupHelp("Celeste", true, true), /^Celeste runs as .* only Celeste's name/);
});

test("a codex persona's model line names the model, the default one by its catalogue name", () => {
  const models = [{ id: "gpt-6-luna", name: "GPT-6-Luna", description: "", default: true, efforts: ["low", "medium", "high"], default_effort: "medium" }];
  assert.equal(codexEffectiveText("Dinesh", { effective: "", source: "default", setting: "" }, models), "Dinesh runs on GPT-6-Luna. That is Codex's own default.");
  assert.equal(codexEffectiveText("Dinesh", { effective: "gpt-6-luna", source: "persona", setting: "" }, models), "Dinesh runs on gpt-6-luna.");
  assert.deepEqual(codexTierOptions.map((option) => option.label), ["Standard", "Fast", "Deep", "A model you name"]);
});


test("an antigravity persona's model line names the model, the default one by its catalogue name", () => {
  const models = [{ id: "gemini-4-neon-high", name: "Gemini 4 Neon (High)", description: "", default: true, efforts: ["low", "high"], default_effort: "high" }];
  assert.equal(listedEffectiveText("Antigravity", "Dinesh", { effective: "", source: "default", setting: "" }, models), "Dinesh runs on Gemini 4 Neon (High). That is Antigravity's own default.");
  assert.equal(listedEffectiveText("Antigravity", "Dinesh", { effective: "gemini-4-carbon-medium", source: "persona", setting: "" }, models), "Dinesh runs on gemini-4-carbon-medium.");
  assert.equal(modelProfileOf("antigravity").listsModels, true);
  assert.deepEqual(antigravityTierOptions.map((option) => option.label), ["Standard", "Fast", "Deep", "A model you name"]);
});
