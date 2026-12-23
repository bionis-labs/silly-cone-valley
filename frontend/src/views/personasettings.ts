import { type ModelOption, fetchModels, fetchPersona, isSessionEnded, messageOf, setPersonaChrome, setPersonaMemory, setPersonaModel, setPersonaNoteProposals, setPersonaRole, setPersonaRuntime, setPersonaSetup, type ChromeChoice, type EngineSettings, type ModelChoice, type ModelTier, type Persona, type PersonaDetail } from "../api.ts";
import { announce, bdi, h } from "../dom.ts";
import {
  choiceOfModel,
  chromeChoices,
  chromeSavedText,
  modelProfileOf,
  noMemoryCapability,
  noModelCapability,
  noSetupCapability,
  notesSavedText,
  setupSavedText,
  sourceLabel,
  modelNameProblem,
  tierSavedText,
  tierWarning,
  type TierChoice,
} from "../personaeditmodel.ts";
import { leftWaitingNote, noProposalsCapability, pendingOf, proposalsSavedText, toAcceptText } from "../proposalsmodel.ts";
import { hrefOf } from "../router.ts";
import { runtimeKinds, runtimeLabel } from "../runtimemodel.ts";
import type { Store } from "../store.ts";
import { addableRoles, changingRole, planFailure, roleChangedText, roleKeptText, roleWaitsText } from "../teammodel.ts";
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
  let seenEpoch = store.epoch;
  let shownTier = "default";
  let shownModelName = "";
  let latest = 0;

  const loading = h("p", { class: "hint", role: "status" }, "Reading this persona's settings.");
  const retry = h("button", { type: "button", id: "settings-retry", hidden: true }, "Try again");
  const loadProblem = h("p", { class: "field-error", role: "alert", hidden: true });

  const tier = h("select", { id: "settings-tier", "aria-describedby": "settings-tier-block" });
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
  const modelName = h("input", { type: "text", id: "settings-model-name", spellcheck: false, autocomplete: "off", maxlength: 64, list: "settings-model-list", "aria-describedby": "settings-model-name-problem" });
  const modelNameProblemText = h("p", { class: "field-error", id: "settings-model-name-problem", hidden: true });
  const modelNameField = h(
    "div",
    { class: "field", hidden: true },
    h("label", { class: "field-label", for: "settings-model-name" }, "Model name"),
    modelName,
    modelList,
    modelNameProblemText,
  );
  const tierWarn = h("p", { class: "hint", id: "settings-tier-warning", hidden: true });
  const tierEffective = h("p", { id: "settings-tier-effective" });
  const tierSource = h("p", { class: "row-meta", id: "settings-tier-source" });
  const tierBlock = h("p", { class: "hint", id: "settings-tier-block", hidden: true });
  const tierSave = h("button", { type: "button", class: "primary", id: "settings-tier-save" }, "Save model");
  const tierStatus = h("p", { class: "hint", id: "settings-tier-status" });
  const tierProblem = h("p", { class: "field-error", id: "settings-tier-problem", role: "alert", hidden: true });
  const model = group(
    "settings-model-group",
    "Model",
    h("div", { class: "field" }, tierLabel, tier),
    modelNameField,
    tierWarn,
    h("div", { class: "actions" }, tierSave),
    tierBlock,
    tierProblem,
    tierStatus,
    tierEffective,
    tierSource,
  );

  const notes = h("input", { type: "checkbox", role: "switch", id: "settings-notes", "aria-describedby": "settings-notes-block" }) as HTMLInputElement;
  const notesText = h("label", { for: "settings-notes" });
  const notesBlock = h("p", { class: "hint", id: "settings-notes-block", hidden: true });
  const notesStatus = h("p", { class: "hint", id: "settings-notes-status" });
  const notesProblem = h("p", { class: "field-error", id: "settings-notes-problem", role: "alert", hidden: true });
  const proposals = h("input", { type: "checkbox", role: "switch", id: "settings-notes-proposals", "aria-describedby": "settings-notes-proposals-block" }) as HTMLInputElement;
  const proposalsText = h("label", { for: "settings-notes-proposals" });
  const proposalsBlock = h("p", { class: "hint", id: "settings-notes-proposals-block", hidden: true });
  const waiting = h("p", { class: "hint", id: "settings-notes-waiting", hidden: true });
  const memory = group(
    "settings-memory-group",
    "Notes",
    h("div", { class: "switch-row" }, notes, notesText),
    notesBlock,
    h("div", { class: "switch-row" }, proposals, proposalsText),
    proposalsBlock,
    waiting,
    notesProblem,
    notesStatus,
  );

  const setup = h("input", { type: "checkbox", role: "switch", id: "settings-setup", "aria-describedby": "settings-setup-block" }) as HTMLInputElement;
  const setupText = h("label", { for: "settings-setup" }, "Use my Claude setup");
  const setupBlock = h("p", { class: "hint", id: "settings-setup-block", hidden: true });
  const setupStatus = h("p", { class: "hint", id: "settings-setup-status" });
  const setupProblem = h("p", { class: "field-error", id: "settings-setup-problem", role: "alert", hidden: true });
  const claudeSetup = group("settings-setup-group", "Claude setup", h("div", { class: "switch-row" }, setup, setupText), setupBlock, setupProblem, setupStatus);

  const role = h("select", { id: "settings-role" }, ...addableRoles.map((choice) => h("option", { value: choice.value }, choice.label))) as HTMLSelectElement;
  const roleProblem = h("p", { class: "field-error", id: "settings-role-problem", role: "alert", hidden: true });
  const roleGroup = group("settings-role-group", "Role", h("div", { class: "field" }, h("label", { class: "field-label", for: "settings-role" }, "Role"), role), roleProblem);

  const runtime = h("select", { id: "settings-runtime", "aria-describedby": "settings-runtime-block" }, ...runtimeKinds.map((kind) => h("option", { value: kind }, runtimeLabel(kind)))) as HTMLSelectElement;
  const runtimeBlock = h("p", { class: "hint", id: "settings-runtime-block", hidden: true }, "Changing the runtime is not available.");
  const runtimeProblem = h("p", { class: "field-error", id: "settings-runtime-problem", role: "alert", hidden: true });
  const runtimeGroup = group("settings-runtime-group", "Runtime", h("div", { class: "field" }, h("label", { class: "field-label", for: "settings-runtime" }, "Runs on"), runtime), runtimeBlock, runtimeProblem);

  const chromeOptions = chromeChoices(false).map((choice) => h("option", { value: choice.value }, choice.label));
  const chrome = h("select", { id: "settings-chrome" }, ...chromeOptions) as HTMLSelectElement;
  const chromeProblem = h("p", { class: "field-error", id: "settings-chrome-problem", role: "alert", hidden: true });
  const chromeGroup = group("settings-chrome-group", "Browser", h("div", { class: "field" }, h("label", { class: "field-label", for: "settings-chrome" }, "Use my Chrome"), chrome), chromeProblem);

  const skills = createPersonaSkills(store, personaId, onEnded);

  const body = h("div", { class: "settings-body", hidden: true }, roleGroup.node, runtimeGroup.node, claudeSetup.node, chromeGroup.node, model.node, memory.node);
  const node = h("div", { class: "persona-settings" }, loading, loadProblem, h("div", { class: "actions" }, retry), body, skills.node);

  const name = () => persona?.name ?? personaId;

  function choice(): TierChoice {
    return (tier.value === "fast" || tier.value === "deep" || tier.value === "named" ? tier.value : "default") as TierChoice;
  }

  function paintTier() {
    if (detail === null) return;
    const role = persona?.role ?? detail.role;
    const who = name();
    paintOptions();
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
  }

  function paintNotes() {
    if (detail === null) return;
    const who = name();
    const allowed = store.can("persona.set_memory");
    notesText.replaceChildren("Let ", bdi(who), " save notes");
    notes.checked = detail.notes_enabled;
    notes.disabled = busy || !allowed;
    notesBlock.textContent = allowed ? "" : noMemoryCapability;
    notesBlock.hidden = allowed;
    const proposalsAllowed = store.can("persona.set_memory") && store.can("memory.accept");
    proposalsText.replaceChildren("Hold ", bdi(who), "'s new notes for my approval");
    proposals.checked = detail.notes_proposals;
    proposals.disabled = busy || !proposalsAllowed || !detail.notes_enabled;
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
    setupBlock.textContent = allowed ? "" : noSetupCapability;
    setupBlock.hidden = allowed;
  }

  function paintRole() {
    roleGroup.node.hidden = persona === null || persona.role === "host";
    role.value = persona?.next_role ?? persona?.role ?? "";
    role.disabled = busy || !store.can("persona.set_role");
  }

  function paintRuntime() {
    if (detail === null) return;
    const allowed = store.can("persona.set_runtime");
    runtime.value = kindOf();
    runtime.disabled = busy || !allowed;
    runtimeBlock.hidden = allowed;
  }

  function paintChrome() {
    if (detail === null) return;
    chromeGroup.node.hidden = kindOf() !== "claude";
    chromeChoices(detail.chrome_everyone).forEach((choice, at) => {
      chromeOptions[at].textContent = choice.label;
    });
    chrome.value = detail.chrome ?? "";
    chrome.disabled = busy || !store.can("persona.set_chrome");
  }

  function paint() {
    paintRole();
    paintRuntime();
    paintSetup();
    paintChrome();
    paintTier();
    paintNotes();
  }

  function adopt(next: PersonaDetail, overwrite = false) {
    latest++;
    const replaced = overwrite || detail === null || detail.runtime !== next.runtime;
    detail = next;
    paintOptions();
    const nextTier = choiceOfModel(next.model_tier, next.model_name);
    const nextName = next.model_name ?? "";
    if (replaced || tier.value === shownTier) tier.value = nextTier;
    if (replaced || modelName.value === shownModelName) modelName.value = nextName;
    shownTier = nextTier;
    shownModelName = nextName;
    onTier(next.model_tier, next.model_name ?? null);
  }

  function refresh() {
    if (!busy && !closed && (store.editRevision !== seenRevision || store.epoch !== seenEpoch)) void load(true);
  }

  function settle(focus: HTMLElement) {
    busy = false;
    paint();
    focus.focus({ preventScroll: true });
    refresh();
  }

  async function load(announceIt: boolean) {
    const mine = ++latest;
    seenRevision = store.editRevision;
    seenEpoch = store.epoch;
    retry.hidden = true;
    loadProblem.hidden = true;
    try {
      const fresh = await fetchPersona(personaId);
      if (closed || mine !== latest) return;
      const changed = detail !== null && JSON.stringify(detail) !== JSON.stringify(fresh);
      adopt(fresh);
      loading.hidden = true;
      body.hidden = false;
      paint();
      if (announceIt && changed) announce(`The settings of ${name()} changed.`);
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
      adopt(saved, true);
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
    settle(focus);
  }

  async function saveRole() {
    if (busy || persona === null) return;
    const wanted = role.value;
    const before = persona;
    busy = true;
    roleProblem.hidden = true;
    role.disabled = true;
    try {
      const saved = await setPersonaRole(personaId, wanted);
      if (closed) return;
      const known = store.personaOf(personaId) ?? before;
      const told = before.next_role === saved.role && known.role === saved.role;
      persona = changingRole({ ...known, role: saved.role }, saved.next_role ?? null);
      store.upsertPersona(persona);
      if (saved.next_role !== undefined) toast(roleWaitsText(name(), saved.next_role));
      else if (saved.role === before.role) toast(roleKeptText(name(), saved.role));
      else if (!told) toast(roleChangedText(name(), saved.role));
    } catch (error) {
      if (closed) return;
      if (isSessionEnded(error)) return onEnded(error);
      roleProblem.textContent = planFailure(error, messageOf);
      roleProblem.hidden = false;
    }
    settle(role);
  }

  async function saveRuntime() {
    if (busy || detail === null) return;
    const wanted = runtime.value;
    busy = true;
    runtimeProblem.hidden = true;
    paint();
    try {
      const saved = await setPersonaRuntime(personaId, wanted);
      if (closed) return;
      adopt(saved);
      toast(`${name()} runs on ${runtimeLabel(wanted)} from the next run.`);
    } catch (error) {
      if (closed) return;
      if (isSessionEnded(error)) return onEnded(error);
      runtimeProblem.textContent = planFailure(error, messageOf);
      runtimeProblem.hidden = false;
    }
    settle(runtime);
  }

  async function saveChrome() {
    if (busy || detail === null) return;
    const wanted: ChromeChoice = chrome.value === "on" || chrome.value === "off" ? chrome.value : null;
    busy = true;
    chromeProblem.hidden = true;
    paint();
    try {
      const saved = await setPersonaChrome(personaId, wanted);
      if (closed) return;
      adopt(saved);
      toast(chromeSavedText(name(), saved));
    } catch (error) {
      if (closed) return;
      if (isSessionEnded(error)) return onEnded(error);
      chromeProblem.textContent = planFailure(error, messageOf);
      chromeProblem.hidden = false;
    }
    settle(chrome);
  }

  async function saveSetup() {
    if (busy || detail === null) return;
    const wanted = setup.checked;
    busy = true;
    setupProblem.hidden = true;
    setupStatus.textContent = "Saving.";
    paint();
    try {
      const saved = await setPersonaSetup(personaId, wanted);
      if (closed) return;
      adopt(saved);
      setupStatus.textContent = setupSavedText(name(), saved.own_setup);
      toast(setupStatus.textContent);
      setupStatus.textContent = "";
    } catch (error) {
      if (closed) return;
      if (isSessionEnded(error)) return onEnded(error);
      setupStatus.textContent = "Not changed.";
      setupProblem.textContent = planFailure(error, messageOf);
      setupProblem.hidden = false;
    }
    settle(setup);
  }

  async function saveNotes() {
    if (busy || detail === null) return;
    const wanted = notes.checked;
    busy = true;
    notesProblem.hidden = true;
    notesStatus.textContent = "Saving.";
    paint();
    try {
      const saved = await setPersonaMemory(personaId, wanted);
      if (closed) return;
      adopt(saved);
      notesStatus.textContent = notesSavedText(name(), saved.notes_enabled);
      toast(notesStatus.textContent);
      notesStatus.textContent = "";
    } catch (error) {
      if (closed) return;
      if (isSessionEnded(error)) return onEnded(error);
      notesStatus.textContent = "Not changed.";
      notesProblem.textContent = planFailure(error, messageOf);
      notesProblem.hidden = false;
    }
    settle(notes);
  }

  async function saveProposals() {
    if (busy || detail === null) return;
    const wanted = proposals.checked;
    busy = true;
    notesProblem.hidden = true;
    notesStatus.textContent = "Saving.";
    paint();
    try {
      const saved = await setPersonaNoteProposals(personaId, wanted);
      if (closed) return;
      adopt(saved);
      notesStatus.textContent = proposalsSavedText(name(), saved.notes_proposals);
      toast(notesStatus.textContent);
      notesStatus.textContent = "";
    } catch (error) {
      if (closed) return;
      if (isSessionEnded(error)) return onEnded(error);
      notesStatus.textContent = "Not changed.";
      notesProblem.textContent = planFailure(error, messageOf);
      notesProblem.hidden = false;
    }
    settle(proposals);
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
  role.addEventListener("change", () => void saveRole());
  runtime.addEventListener("change", () => void saveRuntime());
  chrome.addEventListener("change", () => void saveChrome());
  notes.addEventListener("change", () => void saveNotes());
  proposals.addEventListener("change", () => void saveProposals());
  retry.addEventListener("click", () => void load(false));
  void load(false);

  return {
    node,
    render(current) {
      persona = current;
      skills.render(current);
      if (detail !== null) paint();
      refresh();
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
