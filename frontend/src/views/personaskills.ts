import { fetchGlobalSkills, fetchSkills, isSessionEnded, messageOf, setPersonaSkill, type Persona } from "../api.ts";
import { announce, chip, h, keepFocus } from "../dom.ts";
import { visible } from "../format.ts";
import { onceKey } from "../idempotency.ts";
import { hrefOf } from "../router.ts";
import {
  bulkResultText,
  installedToast,
  missingCount,
  noCapabilityNote,
  offeredNote,
  recommendedGroups,
  skillProblem,
  switchHint,
  switchState,
  userRunNote,
  whyListNote,
  type CatalogueSkill,
  type RecommendedGroup,
  type RecommendedRow,
  type SkillInfo,
  type SkillPersona,
  type SkillsSnapshot,
  type Tier,
} from "../skillsmodel.ts";
import type { Store } from "../store.ts";
import { createBulk } from "./skillbulk.ts";
import { createReviewFlow } from "./skillreview.ts";
import { toast } from "./ui.ts";

export type PersonaSkills = { node: HTMLElement; heading: HTMLElement; render: (persona: Persona) => void; close: () => void };

export function createPersonaSkills(store: Store, personaId: string, onEnded: (error: unknown) => void): PersonaSkills {
  let persona: Persona | null = null;
  let snapshot: SkillsSnapshot | null = null;
  let onComputer: ReadonlySet<string> = new Set();
  let busy = "";
  let reading = "";
  const installProblems = new Map<string, string>();
  const attempt = onceKey();
  let closed = false;
  let latest = 0;
  let installingTier: Tier = "core";

  const heading = h("h3", { id: "skills-heading", tabindex: -1 }, "Recommended skills");
  const lead = h("p", { class: "hint" }, whyListNote);
  const loading = h("p", { class: "hint", role: "status" }, "Reading the skills.");
  const loadProblem = h("p", { class: "field-error", id: "skills-load-problem", role: "alert", hidden: true });
  const retry = h("button", { type: "button", id: "skills-retry", hidden: true }, "Try again");
  const groups = h("div", { class: "skill-groups", hidden: true });
  const problem = h("p", { class: "field-error", id: "skills-switch-problem", role: "alert", hidden: true });
  const status = h("p", { class: "hint", id: "skills-switch-status", role: "status" });
  const block = h("p", { class: "hint", id: "skills-switch-block", hidden: true });
  const note = h("p", { class: "hint" }, offeredNote);
  const link = h("p", {}, h("a", { href: hrefOf.skills }, "Open the skill library, to read, install or remove skills"));
  const flow = createReviewFlow(store, {
    id: "persona-skill-dialog",
    onInstalled(installed) {
      toast(installedToast(installed.id, installingTier, name()));
      void load(false);
    },
  });
  const bulk = createBulk(store, {
    id: "persona-bulk-dialog",
    onDone(result) {
      toast(bulkResultText(result));
      void load(false);
    },
    onChange: () => paint(),
  });
  const node = h("div", { class: "settings-group", role: "group", "aria-labelledby": "skills-heading" }, heading, lead, loading, loadProblem, h("div", { class: "actions" }, retry), block, groups, problem, status, note, link);

  const name = () => persona?.name ?? personaId;
  const mine = (): SkillPersona | undefined => snapshot?.personas.find((entry) => entry.id === personaId);

  function switchRow(skill: SkillInfo, entry: SkillPersona, recommended: CatalogueSkill | null): HTMLElement {
    const state = switchState(skill, entry);
    const id = `skill-switch-${skill.id}`;
    const input = h("input", { type: "checkbox", role: "switch", id, "aria-describedby": `${id}-text ${id}-hint` }) as HTMLInputElement;
    input.checked = state.on;
    const allowed = store.can("persona.set_skill");
    input.disabled = busy !== "" || !allowed || state.reason !== "";
    input.addEventListener("change", () => void toggle(skill, input.checked));
    const hint = state.reason !== "" ? state.reason : switchHint(skill, state);
    return h(
      "li",
      { class: "skill-switch-row" },
      h("div", { class: "switch-row" }, input, h("label", { for: id }, h("code", { class: "mono" }, skill.id), " ", chip(skill.source === "shipped" ? "Ships with the app" : "Installed", skill.source === "shipped" ? "idle" : "signal"))),
      h("p", { class: "row-meta", id: `${id}-text` }, visible(skill.description)),
      h("p", { class: "row-meta", id: `${id}-hint` }, [hint, recommended?.user_run ? userRunNote : ""].filter((part) => part !== "").join(" ")),
    );
  }

  function availableRow(entry: CatalogueSkill, here: boolean, tier: Tier): HTMLElement {
    const id = `skill-available-${entry.name}`;
    const failure = installProblems.get(entry.name);
    const button = h("button", { type: "button", id: `${id}-install`, "aria-label": `Install ${entry.name}`, "aria-haspopup": "dialog" }, reading === entry.name ? "Reading it" : "Install");
    button.disabled = reading !== "" || !store.can("skill.preview");
    button.addEventListener("click", () => {
      installProblems.delete(entry.name);
      installingTier = tier;
      if (flow.dialog.parentElement === null) node.append(flow.dialog);
      void flow.start({ kind: "catalogue", name: entry.name }, button, {
        busy(on) {
          reading = on ? entry.name : "";
          paint();
        },
        problem(message) {
          installProblems.set(entry.name, message);
          paint();
        },
      });
    });
    return h(
      "li",
      { class: "skill-switch-row", id },
      h("p", { class: "skill-title" }, h("code", { class: "mono" }, entry.name), " ", ...(here ? [chip("On this computer", "signal")] : [chip("Not installed", "idle")])),
      h("p", { class: "row-meta" }, visible(entry.description)),
      h("p", { class: "row-meta" }, [here ? "Your own copy in your Claude folder is used. Nothing to install." : "", entry.user_run ? userRunNote : ""].filter((part) => part !== "").join(" ")),
      ...(here ? [] : [h("div", { class: "actions" }, button)]),
      failure === undefined ? null : h("p", { class: "field-error", role: "alert" }, failure),
    );
  }

  function rowOf(row: RecommendedRow, entry: SkillPersona, tier: Tier): HTMLElement {
    return row.skill === null ? availableRow(row.entry, row.onComputer, tier) : switchRow(row.skill, entry, row.entry);
  }

  function missingButton(group: RecommendedGroup, entry: SkillPersona): HTMLElement | null {
    const missing = group.tier === "core" ? missingCount(group) : 0;
    if (missing === 0) return null;
    const button = h("button", { type: "button", id: "skill-group-core-missing", "aria-haspopup": "dialog" }, `Install missing (${missing})`);
    button.disabled = bulk.busy() || !store.can("skill.preview_recommended");
    button.addEventListener("click", () => {
      if (bulk.dialog.parentElement === null) node.append(bulk.dialog);
      void bulk.start({ scope: "role", role: entry.role }, button);
    });
    return h("div", { class: "actions" }, button);
  }

  function groupNode(group: RecommendedGroup, entry: SkillPersona): HTMLElement {
    const id = `skill-group-${group.tier}`;
    return h(
      "div",
      { class: "skill-group", role: "group", "aria-labelledby": `${id}-title` },
      h("h4", { id: `${id}-title` }, `${group.title} (${group.rows.length})`),
      h("p", { class: "hint" }, group.hint),
      missingButton(group, entry),
      h("ul", { class: "rows skill-switches", "aria-label": `${group.title} for this persona` }, ...group.rows.map((row) => rowOf(row, entry, group.tier))),
    );
  }

  function paint() {
    const entry = mine();
    if (snapshot === null || entry === undefined) return;
    const allowed = store.can("persona.set_skill");
    block.textContent = allowed ? "" : noCapabilityNote;
    block.hidden = allowed;
    const shown = snapshot;
    keepFocus(node, () => groups.replaceChildren(...recommendedGroups(shown, entry.role, onComputer).map((group) => groupNode(group, entry))));
    loading.hidden = true;
    groups.hidden = false;
  }

  async function load(announceIt: boolean) {
    const request = ++latest;
    retry.hidden = true;
    loadProblem.hidden = true;
    try {
      const [fresh, found] = await Promise.all([fetchSkills(), fetchGlobalSkills().catch(() => ({ skills: [] }))]);
      if (closed || request !== latest) return;
      snapshot = fresh;
      onComputer = new Set(found.skills.filter((skill) => skill.damaged === "").map((skill) => skill.name));
      paint();
      if (announceIt) announce(`The skills of ${name()} changed.`);
    } catch (error) {
      if (closed || request !== latest) return;
      if (isSessionEnded(error)) return onEnded(error);
      loading.hidden = true;
      loadProblem.textContent = `Could not read the skills. ${messageOf(error)}`;
      loadProblem.hidden = false;
      retry.hidden = false;
    }
  }

  async function toggle(skill: SkillInfo, enabled: boolean) {
    if (busy !== "" || snapshot === null) return;
    busy = skill.id;
    problem.hidden = true;
    status.textContent = "Saving.";
    paint();
    try {
      const saved = await setPersonaSkill(personaId, skill.id, enabled, attempt.for(`${skill.id}:${enabled}`));
      attempt.done();
      if (closed) return;
      const next = { ...snapshot, personas: snapshot.personas.map((entry) => (entry.id === personaId ? { ...entry, enabled: saved.enabled } : entry)) };
      next.skills = next.skills.map((candidate) => ({ ...candidate, enabled_for: next.personas.filter((p) => p.enabled.includes(candidate.id)).map((p) => p.id) }));
      snapshot = next;
      status.textContent = `${enabled ? "Switched on" : "Switched off"}: ${skill.id}. ${name()} gets this change from their next run.`;
      toast(status.textContent);
      status.textContent = "";
    } catch (error) {
      if (closed) return;
      if (isSessionEnded(error)) return onEnded(error);
      status.textContent = "Not changed.";
      problem.textContent = skillProblem(error, messageOf);
      problem.hidden = false;
    }
    busy = "";
    paint();
  }

  retry.addEventListener("click", () => void load(false));
  void load(false);

  return {
    node,
    heading,
    render(current) {
      persona = current;
      if (snapshot !== null) {
        if (current.role !== mine()?.role && busy === "") {
          void load(true);
        } else {
          paint();
        }
      }
    },
    close() {
      closed = true;
      flow.close();
      bulk.close();
    },
  };
}
