import { type ModelOption, fetchModels, fetchPersona, isSessionEnded, messageOf, setPersonaMemory, setPersonaModel, setPersonaNoteProposals, setPersonaRuntime, setPersonaSetup, type EngineSettings, type ModelChoice, type ModelTier, type Persona, type PersonaDetail } from "../api.ts";
import { announce, bdi, h } from "../dom.ts";
import {
  choiceOfModel,
  conversationMemoryNote,
  modelProfileOf,
  noMemoryCapability,
  noModelCapability,
  noSetupCapability,
  notesHelp,
  notesSavedText,
  pinnedNote,
  setupHelp,
  setupSavedText,
  sourceLabel,
  modelNameProblem,
  tierSavedText,
  tierWarning,
  type TierChoice,
} from "../personaeditmodel.ts";
import { leftWaitingNote, noProposalsCapability, pendingOf, proposalsHelp, proposalsSavedText, proposalsScope, toAcceptText } from "../proposalsmodel.ts";
import { hrefOf } from "../router.ts";
import { runtimeKinds, runtimeLabel } from "../runtimemodel.ts";
import type { Store } from "../store.ts";
import { planFailure } from "../teammodel.ts";
import { createPersonaSkills } from "./personaskills.ts";
import { toast } from "./ui.ts";

export type PersonaSettings = {
  node: HTMLElement;
  render: (persona: Persona) => void;
  setSettings: (settings: EngineSettings | null) => void;
  close: () => void;
};

function group(id: string, title: string, ...body: (HTMLElement | null)[]) {
  const heading = h("h3", { id, tabindex: -1 }, title);
  return { node: h("div", { class: "settings-group", role: "group", "aria-labelledby": id }, heading, ...body), heading };
}

export function createPersonaSettings(store: Store, personaId: string, onEnded: (error: unknown) => void, onTier: (tier: ModelTier | null, named: string | null) => void = () => {}): PersonaSettings {
  let persona: Persona | null = null;
  let detail: PersonaDetail | null = null;
  let settings: EngineSettings | null = null;
  let busy = false;
  let closed = false;
  let seenRevision = store.editRevision;
  let latest = 0;

  const loading = h("p", { class: "hint", role: "status" }, "Reading this persona's settings.");
  const retry = h("button", { type: "button", id: "settings-retry", hidden: true }, "Try again");
  const loadProblem = h("p", { class: "field-error", role: "alert", hidden: true });

  const tier = h("select", { id: "settings-tier", "aria-describedby": "settings-tier-help settings-tier-block" });
  let shownOptions = "";
  let listedModels: ModelOption[] = [];
  const listAsked = new Set<string>();
  const kindOf = () => detail?.runtime || "claude";
  const profile = () => modelProfileOf(detail?.runtime);
  const optionsOf = () => profile().options;
  const modelList = h("datalist", { id: "settings-model-list" });
  function paintOptions() {
    const kind = kindOf();
    if (kind === shownOptions) return;
    shownOptions = kind;
    const keep = tier.value;
    tier.replaceChildren(...optionsOf().map((option) => h("option", { value: option.value }, option.label)));
    tier.value = keep || "default";
    modelNameHelpText.textContent = profile().namedHelp;
    if (profile().listsModels && !listAsked.has(kind)) {
      listAsked.add(kind);
      void fetchModels(kind).then((listed) => {
        listedModels = listed.models;
        modelList.replaceChildren(...listed.models.map((model) => h("option", { value: model.id }, model.name)));
        if (!closed) paintTier();
      }).catch(() => {});
    }
  }
  const tierLabel = h("label", { class: "field-label", for: "settings-tier" }, "Model");
  const modelName = h("input", { type: "text", id: "settings-model-name", spellcheck: false, autocomplete: "off", maxlength: 64, list: "settings-model-list", "aria-describedby": "settings-model-name-help settings-model-name-problem" });
  const modelNameHelpText = h("p", { class: "hint", id: "settings-model-name-help" }, profile().namedHelp);
  const modelNameProblemText = h("p", { class: "field-error", id: "settings-model-name-problem", hidden: true });
  const modelNameField = h(
    "div",
    { class: "field", hidden: true },
    h("label", { class: "field-label", for: "settings-model-name" }, "Model name"),
    modelName,
    modelNameHelpText,
    modelList,
    modelNameProblemText,
  );
  const tierHelp = h("p", { class: "hint", id: "settings-tier-help" });
  const tierWarn = h("p", { class: "hint", id: "settings-tier-warning", hidden: true });
  const tierEffective = h("p", { id: "settings-tier-effective" });
  const tierSource = h("p", { class: "row-meta", id: "settings-tier-source" });
  const tierPinned = h("p", { class: "hint", id: "settings-tier-pinned", hidden: true });
  const tierBlock = h("p", { class: "hint", id: "settings-tier-block", hidden: true });
  const tierSave = h("button", { type: "button", class: "primary", id: "settings-tier-save" }, "Save model");
  const tierStatus = h("p", { class: "hint", id: "settings-tier-status" });
  const tierProblem = h("p", { class: "field-error", id: "settings-tier-problem", role: "alert", hidden: true });
  const model = group(
    "settings-model-group",
    "Model",
    h("p", { class: "hint" }, "Choose which model this persona uses, whatever the setting for their role."),
    h("div", { class: "field" }, tierLabel, tier),
    tierHelp,
    modelNameField,
    tierWarn,
    h("div", { class: "actions" }, tierSave),
    tierBlock,
    tierProblem,
    tierStatus,
    tierEffective,
    tierSource,
    tierPinned,
  );

  const notes = h("input", { type: "checkbox", role: "switch", id: "settings-notes", "aria-describedby": "settings-notes-help settings-notes-block" }) as HTMLInputElement;
  const notesText = h("label", { for: "settings-notes" });
  const notesHelpText = h("p", { class: "hint", id: "settings-notes-help" });
  const notesBlock = h("p", { class: "hint", id: "settings-notes-block", hidden: true });
  const notesStatus = h("p", { class: "hint", id: "settings-notes-status" });
  const notesProblem = h("p", { class: "field-error", id: "settings-notes-problem", role: "alert", hidden: true });
  const conversation = h("p", { class: "hint", id: "settings-conversation-note" });
  const proposals = h("input", { type: "checkbox", role: "switch", id: "settings-notes-proposals", "aria-describedby": "settings-notes-proposals-help settings-notes-proposals-block" }) as HTMLInputElement;
  const proposalsText = h("label", { for: "settings-notes-proposals" });
  const proposalsHelpText = h("p", { class: "hint", id: "settings-notes-proposals-help" });
  const proposalsBlock = h("p", { class: "hint", id: "settings-notes-proposals-block", hidden: true });
  const proposalsScopeText = h("p", { class: "hint", id: "settings-notes-scope" });
  const waiting = h("p", { class: "hint", id: "settings-notes-waiting", hidden: true });
  const memory = group(
    "settings-memory-group",
    "Notes",
    h("div", { class: "switch-row" }, notes, notesText),
    notesHelpText,
    notesBlock,
    h("div", { class: "switch-row" }, proposals, proposalsText),
    proposalsHelpText,
    proposalsBlock,
    proposalsScopeText,
    waiting,
    notesProblem,
    notesStatus,
    conversation,
  );

  const setup = h("input", { type: "checkbox", role: "switch", id: "settings-setup", "aria-describedby": "settings-setup-help settings-setup-block" }) as HTMLInputElement;
  const setupText = h("label", { for: "settings-setup" }, "Use my Claude setup");
  const setupHelpText = h("p", { class: "hint", id: "settings-setup-help" });
  const setupBlock = h("p", { class: "hint", id: "settings-setup-block", hidden: true });
  const setupStatus = h("p", { class: "hint", id: "settings-setup-status" });
  const setupProblem = h("p", { class: "field-error", id: "settings-setup-problem", role: "alert", hidden: true });
  const claudeSetup = group("settings-setup-group", "Claude setup", h("div", { class: "switch-row" }, setup, setupText), setupHelpText, setupBlock, setupProblem, setupStatus);

  const runtime = h("select", { id: "settings-runtime", "aria-describedby": "settings-runtime-block" }, ...runtimeKinds.map((kind) => h("option", { value: kind }, runtimeLabel(kind)))) as HTMLSelectElement;
  const runtimeBlock = h("p", { class: "hint", id: "settings-runtime-block", hidden: true }, "Changing the runtime is not available.");
  const runtimeProblem = h("p", { class: "field-error", id: "settings-runtime-problem", role: "alert", hidden: true });
  const runtimeGroup = group("settings-runtime-group", "Runtime", h("div", { class: "field" }, h("label", { class: "field-label", for: "settings-runtime" }, "Runs on"), runtime), runtimeBlock, runtimeProblem);

  const skills = createPersonaSkills(store, personaId, onEnded);

  const body = h("div", { class: "settings-body", hidden: true }, runtimeGroup.node, claudeSetup.node, model.node, memory.node);
  const node = h("div", { class: "persona-settings" }, h("p", { class: "hint" }, "A change applies from the next run. A run that is already going keeps what it started with."), loading, loadProblem, h("div", { class: "actions" }, retry), body, skills.node);

  const name = () => persona?.name ?? personaId;

  function choice(): TierChoice {
    return (tier.value === "fast" || tier.value === "deep" || tier.value === "named" ? tier.value : "default") as TierChoice;
  }

  function paintTier() {
    if (detail === null) return;
    const role = persona?.role ?? detail.role;
    const who = name();
    paintOptions();
    const option = optionsOf().find((candidate) => candidate.value === choice())!;
    tierHelp.textContent = option.help(who);
    const warning = tierWarning(role, choice());
    tierWarn.textContent = warning;
    tierWarn.hidden = warning === "";
    const allowed = store.can("persona.set_model");
    tier.disabled = busy || !allowed;
    const named = choice() === "named";
    const typed = modelName.value.trim();
    const problem = named && typed !== "" ? modelNameProblem(typed) : "";
    modelNameField.hidden = !named;
    modelName.disabled = busy || !allowed;
    modelName.setAttribute("aria-invalid", problem === "" ? "false" : "true");
    modelNameProblemText.textContent = problem;
    modelNameProblemText.hidden = problem === "";
    const unchanged = choice() === choiceOfModel(detail.model_tier, detail.model_name) && (!named || typed === (detail.model_name ?? ""));
    tierSave.disabled = busy || !allowed || unchanged || (named && modelNameProblem(typed) !== "");
    tierBlock.textContent = allowed ? "" : noModelCapability;
    tierBlock.hidden = allowed;
    tierEffective.replaceChildren(profile().effective(who, role, detail.model, listedModels, settings));
    tierSource.textContent = sourceLabel(detail.model.source);
    const pinned = pinnedNote(role);
    tierPinned.textContent = pinned;
    tierPinned.hidden = pinned === "";
  }

  function paintNotes() {
    if (detail === null) return;
    const who = name();
    const allowed = store.can("persona.set_memory");
    notesText.replaceChildren("Let ", bdi(who), " save notes");
    notes.checked = detail.notes_enabled;
    notes.disabled = busy || !allowed;
    notesHelpText.textContent = notesHelp(who, detail.notes_enabled);
    notesBlock.textContent = allowed ? "" : noMemoryCapability;
    notesBlock.hidden = allowed;
    conversation.textContent = conversationMemoryNote(persona?.role ?? detail.role);
    const proposalsAllowed = store.can("persona.set_memory") && store.can("memory.accept");
    proposalsText.replaceChildren("Hold ", bdi(who), "'s new notes for my approval");
    proposals.checked = detail.notes_proposals;
    proposals.disabled = busy || !proposalsAllowed || !detail.notes_enabled;
    proposalsHelpText.textContent = proposalsHelp(who, detail.notes_proposals, detail.notes_enabled);
    proposalsScopeText.textContent = proposalsScope(who);
    proposalsBlock.textContent = proposalsAllowed ? "" : noProposalsCapability;
    proposalsBlock.hidden = proposalsAllowed;
    const count = pendingOf(store.proposals ?? [], personaId).length;
    waiting.replaceChildren(h("a", { href: hrefOf.inbox }, toAcceptText(count)), count > 0 && detail.notes_mode !== "proposals" ? ` ${leftWaitingNote(count)}` : "");
    waiting.hidden = count === 0;
  }

  function paintSetup() {
    if (detail === null) return;
    const allowed = store.can("persona.set_setup");
    setup.checked = detail.own_setup;
    setup.disabled = busy || !allowed;
    setupHelpText.textContent = setupHelp(name(), detail.own_setup, detail.custom === true);
    setupBlock.textContent = allowed ? "" : noSetupCapability;
    setupBlock.hidden = allowed;
  }

  function paintRuntime() {
    if (detail === null) return;
    const allowed = store.can("persona.set_runtime");
    runtime.value = kindOf();
    runtime.disabled = busy || !allowed;
    runtimeBlock.hidden = allowed;
  }

  function paint() {
    paintRuntime();
    paintSetup();
    paintTier();
    paintNotes();
  }

  async function load(announceIt: boolean) {
    const mine = ++latest;
    retry.hidden = true;
    loadProblem.hidden = true;
    try {
      const fresh = await fetchPersona(personaId);
      if (closed || mine !== latest) return;
      detail = fresh;
      paintOptions();
      tier.value = choiceOfModel(fresh.model_tier, fresh.model_name);
      modelName.value = fresh.model_name ?? "";
      onTier(fresh.model_tier, fresh.model_name ?? null);
      loading.hidden = true;
      body.hidden = false;
      paint();
      if (announceIt) announce(`The settings of ${name()} changed.`);
    } catch (error) {
      if (closed || mine !== latest) return;
      if (isSessionEnded(error)) return onEnded(error);
      loading.hidden = true;
      loadProblem.textContent = `Could not read the settings. ${messageOf(error)}`;
      loadProblem.hidden = false;
      retry.hidden = false;
    }
  }

  async function saveTier() {
    if (busy || detail === null) return;
    const picked = choice();
    const chosen: ModelChoice = picked === "named" ? { model: modelName.value.trim() } : { tier: picked === "default" ? null : picked };
    busy = true;
    tierProblem.hidden = true;
    tierStatus.textContent = "Saving.";
    paint();
    let focus: HTMLElement = tier;
    try {
      const saved = await setPersonaModel(personaId, chosen);
      if (closed) return;
      detail = saved;
      paintOptions();
      tier.value = choiceOfModel(saved.model_tier, saved.model_name);
      modelName.value = saved.model_name ?? "";
      onTier(saved.model_tier, saved.model_name ?? null);
      tierStatus.textContent = tierSavedText(name(), saved.model);
      toast(tierStatus.textContent);
      tierStatus.textContent = "";
    } catch (error) {
      if (closed) return;
      if (isSessionEnded(error)) return onEnded(error);
      tierStatus.textContent = "Not changed.";
      tierProblem.textContent = planFailure(error, messageOf);
      tierProblem.hidden = false;
      if (picked === "named") focus = modelName;
      else tier.value = choiceOfModel(detail.model_tier, detail.model_name);
    }
    busy = false;
    paint();
    focus.focus({ preventScroll: true });
  }

  async function saveRuntime() {
    if (busy || detail === null) return;
    const wanted = runtime.value;
    busy = true;
    runtimeProblem.hidden = true;
    paint();
    try {
      detail = await setPersonaRuntime(personaId, wanted);
      if (closed) return;
      toast(`${name()} runs on ${runtimeLabel(wanted)} from the next run.`);
    } catch (error) {
      if (closed) return;
      if (isSessionEnded(error)) return onEnded(error);
      runtimeProblem.textContent = planFailure(error, messageOf);
      runtimeProblem.hidden = false;
    }
    busy = false;
    paint();
    runtime.focus({ preventScroll: true });
  }

  async function saveSetup() {
    if (busy || detail === null) return;
    const wanted = setup.checked;
    busy = true;
    setupProblem.hidden = true;
    setupStatus.textContent = "Saving.";
    paint();
    try {
      detail = await setPersonaSetup(personaId, wanted);
      if (closed) return;
      setupStatus.textContent = setupSavedText(name(), detail.own_setup);
      toast(setupStatus.textContent);
      setupStatus.textContent = "";
    } catch (error) {
      if (closed) return;
      if (isSessionEnded(error)) return onEnded(error);
      setupStatus.textContent = "Not changed.";
      setupProblem.textContent = planFailure(error, messageOf);
      setupProblem.hidden = false;
    }
    busy = false;
    paint();
    setup.focus({ preventScroll: true });
  }

  async function saveNotes() {
    if (busy || detail === null) return;
    const wanted = notes.checked;
    busy = true;
    notesProblem.hidden = true;
    notesStatus.textContent = "Saving.";
    paint();
    try {
      detail = await setPersonaMemory(personaId, wanted);
      if (closed) return;
      notesStatus.textContent = notesSavedText(name(), detail.notes_enabled);
      toast(notesStatus.textContent);
      notesStatus.textContent = "";
    } catch (error) {
      if (closed) return;
      if (isSessionEnded(error)) return onEnded(error);
      notesStatus.textContent = "Not changed.";
      notesProblem.textContent = planFailure(error, messageOf);
      notesProblem.hidden = false;
    }
    busy = false;
    paint();
    notes.focus({ preventScroll: true });
  }

  async function saveProposals() {
    if (busy || detail === null) return;
    const wanted = proposals.checked;
    busy = true;
    notesProblem.hidden = true;
    notesStatus.textContent = "Saving.";
    paint();
    try {
      detail = await setPersonaNoteProposals(personaId, wanted);
      if (closed) return;
      notesStatus.textContent = proposalsSavedText(name(), detail.notes_proposals);
      toast(notesStatus.textContent);
      notesStatus.textContent = "";
    } catch (error) {
      if (closed) return;
      if (isSessionEnded(error)) return onEnded(error);
      notesStatus.textContent = "Not changed.";
      notesProblem.textContent = planFailure(error, messageOf);
      notesProblem.hidden = false;
    }
    busy = false;
    paint();
    proposals.focus({ preventScroll: true });
  }

  tier.addEventListener("change", () => {
    tierProblem.hidden = true;
    tierStatus.textContent = "";
    paintTier();
  });
  tierSave.addEventListener("click", () => void saveTier());
  modelName.addEventListener("input", () => {
    tierStatus.textContent = "";
    paintTier();
  });
  modelName.addEventListener("keydown", (event) => {
    if (event.key === "Enter" && !tierSave.disabled) void saveTier();
  });
  setup.addEventListener("change", () => void saveSetup());
  runtime.addEventListener("change", () => void saveRuntime());
  notes.addEventListener("change", () => void saveNotes());
  proposals.addEventListener("change", () => void saveProposals());
  retry.addEventListener("click", () => void load(false));
  void load(false);

  return {
    node,
    render(current) {
      persona = current;
      skills.render(current);
      if (detail !== null) {
        paint();
        if (!busy && store.editRevision !== seenRevision) {
          seenRevision = store.editRevision;
          void load(true);
        }
      } else {
        seenRevision = store.editRevision;
      }
    },
    setSettings(next) {
      settings = next;
      paintTier();
    },
    close() {
      closed = true;
      skills.close();
    },
  };
}
