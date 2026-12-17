import { fetchSettings, isSessionEnded, messageOf, type EngineSettings, type Persona } from "../api.ts";
import { personaBust } from "../bust.ts";
import { announce, bdi, h } from "../dom.ts";
import { stateLabel, tabTitle, visible } from "../format.ts";
import { factsOfRole, historyOf, memoryRows, modelRows, shellWarning, type SettingRow } from "../profilemodel.ts";
import { modelOverrideNote } from "../personaeditmodel.ts";
import { renameForm, type RenameHooks } from "../roster.ts";
import { hrefOf } from "../router.ts";
import { hostStaysText, withLook, withProps, withTitle } from "../teammodel.ts";
import type { Store } from "../store.ts";
import { createAwayNote } from "./awaynote.ts";
import { createBriefEditor } from "./briefeditor.ts";
import { createDeskEditor } from "./deskeditor.ts";
import { runInPlace } from "./inplace.ts";
import { createLookEditor, personaLook } from "./lookeditor.ts";
import { memoryPanel } from "./memory.ts";
import { createPersonaSettings, type PersonaSettings } from "./personasettings.ts";
import { createPendingLine } from "./pending.ts";
import { sectionNav, type NavPart } from "./sectionnav.ts";
import { emptyState, pageHead, skeleton } from "./ui.ts";


function part(id: string, title: string, ...body: (HTMLElement | null)[]) {
  const heading = h("h3", { id, tabindex: -1 }, title);
  return { node: h("div", { class: "profile-part", role: "group", "aria-labelledby": id }, heading, ...body), heading };
}

function section(id: string, title: string, ...body: (HTMLElement | null)[]) {
  const heading = h("h2", { id, tabindex: -1 }, title);
  return { node: h("section", { class: "panel settings-section profile-section", "aria-labelledby": id }, heading, ...body), heading };
}

function fact(label: string, ...value: (Node | string)[]): HTMLElement[] {
  return [h("dt", {}, label), h("dd", {}, ...value)];
}

function settingFacts(rows: SettingRow[]): HTMLElement {
  const meta = (row: SettingRow) => h("span", { class: "row-meta" }, " Set with ", h("code", {}, row.variable), ".");
  return h("dl", { class: "facts" }, ...rows.flatMap((row) => fact(row.label, h("span", { class: "mono" }, row.value), meta(row))));
}

type SettingsPart = { kind: "model" | "memory"; heading: HTMLElement; body: HTMLElement; problem: HTMLElement; retry: HTMLButtonElement; actions: HTMLElement };

function settingsPart(kind: SettingsPart["kind"], heading: HTMLElement): SettingsPart {
  const retry = h("button", { type: "button", hidden: true }, "Try again");
  return {
    kind,
    heading,
    body: h("div", {}, h("p", { class: "hint" }, "Reading the engine settings.")),
    problem: h("p", { class: "field-error", hidden: true }),
    retry,
    actions: h("div", { class: "actions" }, retry),
  };
}

const profileParts: NavPart[] = [
  { id: "profile-identity", title: "Conversation", parts: [{ id: "profile-brief", title: "Brief" }, { id: "profile-history", title: "History" }] },
  { id: "profile-lookdesk", title: "Look and desk", parts: [{ id: "profile-look", title: "Look" }, { id: "profile-desk", title: "Desk" }] },
  { id: "profile-settings", title: "Settings", parts: [{ id: "profile-model", title: "Model defaults" }, { id: "profile-permissions", title: "Permissions" }] },
  { id: "profile-memory", title: "Memory", parts: [{ id: "profile-memory-defaults", title: "Memory defaults" }] },
];

export type ProfileHooks = RenameHooks & { sendHome?: (persona: Persona) => Promise<string> };

export function mountProfile(host: HTMLElement, store: Store, personaId: string, hooks: ProfileHooks, scrollTo?: "memory" | "skills"): () => void {
  const conversationLink = h("a", { class: "link-button quiet", href: hrefOf.persona(personaId) }, "Open conversation");
  const settingsLink = h("a", { class: "link-button quiet", href: hrefOf.settings }, "Engine settings");
  const head = pageHead({ title: "Profile", purpose: "", actions: [conversationLink, settingsLink] });
  head.className = "page-head record-head profile-page-head";
  const title = head.querySelector<HTMLElement>("h1")!;
  const purpose = head.querySelector<HTMLElement>("p")!;
  const intro = { set hidden(value: boolean) { conversationLink.hidden = settingsLink.hidden = value; } };
  head.hidden = true;
  const gone = emptyState({ icon: "team", title: "That persona doesn't exist", body: "It may have been sent home or never added.", action: h("a", { class: "link-button", href: hrefOf.team }, "Back to the team") });
  gone.hidden = true;
  const loading = skeleton(3, "Loading the profile");
  const away = createAwayNote(store, personaId, () => title.focus({ preventScroll: true }));
  const sections = h("div", { class: "profile-sections" });
  const nav = sectionNav("Profile sections", hrefOf.profile(personaId), profileParts);
  const layout = h("div", { class: "settings-layout profile-layout", hidden: true }, nav.node, sections);
  host.append(h("p", { class: "crumb" }, h("a", { href: hrefOf.team }, "Team")), head, loading, gone, away.node, layout);

  const closers: (() => void)[] = [];
  let refresh: ((persona: Persona) => void) | null = null;
  let role = "";
  let settings: EngineSettings | null = null;
  let closed = false;
  let latest = 0;
  let parts: SettingsPart[] = [];
  let editor: PersonaSettings | null = null;

  function paintSettings() {
    if (settings === null) return;
    for (const part of parts) {
      const rows = part.kind === "model" ? modelRows(role, settings) : memoryRows(role, settings);
      const nothing = part.kind === "model" ? "The engine did not say which model this role uses." : factsOfRole(role).keeps;
      part.body.replaceChildren(rows.length > 0 ? settingFacts(rows) : h("p", { class: "hint" }, nothing));
    }
  }

  async function loadSettings(from: HTMLElement | null) {
    const mine = ++latest;
    for (const part of parts) {
      part.retry.disabled = true;
      part.problem.hidden = true;
    }
    try {
      const data = await fetchSettings();
      if (closed || mine !== latest) return;
      settings = data;
      for (const part of parts) part.retry.hidden = true;
      paintSettings();
      editor?.setSettings(settings);
      if (from !== null) {
        announce("Engine settings loaded.");
        from.focus({ preventScroll: true });
      }
    } catch (error) {
      if (closed || mine !== latest) return;
      settings = null;
      editor?.setSettings(null);
      const problem = `Could not read the engine settings. ${messageOf(error)}`;
      for (const part of parts) {
        part.problem.textContent = problem;
        part.problem.hidden = false;
        part.retry.hidden = false;
        part.body.replaceChildren();
      }
      announce(problem);
    } finally {
      for (const part of parts) part.retry.disabled = false;
    }
  }

  function build(persona: Persona): (current: Persona) => void {
    role = persona.role;
    const facts = factsOfRole(role);
    const nameId = `profile-name-${persona.id}`;
    const nameText = h("span", { id: nameId });
    const renameProblem = h("p", { class: "field-error", role: "alert", hidden: true });
    const form = renameForm(
      persona,
      nameId,
      {
        async rename(id, name) {
          renameProblem.hidden = true;
          const renamed = await hooks.rename(id, name);
          store.upsertPersona(renamed);
          return renamed;
        },
        onError(error) {
          if (isSessionEnded(error)) return hooks.onError(error);
          renameProblem.textContent = messageOf(error);
          renameProblem.hidden = false;
        },
      },
      (on) => identity.node.setAttribute("aria-busy", String(on)),
      `profile-${persona.id}`,
    );
    const roleText = h("span", {}, facts.title);
    const jobText = h("span", {}, facts.job);
    let headBust = personaBust(persona, "md", "idle");
    let headLook = JSON.stringify(persona.look ?? null);
    const titleTerm = h("dt", { hidden: true }, "Title");
    const titleValue = h("dd", { dir: "auto", hidden: true });
    const sendHome = h("button", { type: "button", class: "send-home quiet-danger", id: "profile-send-home" }, "Send home");
    const hostNote = h("p", { class: "hint host-note", id: "profile-host-note", hidden: true });
    const sendHomeProblem = h("p", { class: "field-error", id: "profile-send-home-problem", hidden: true });
    const danger = h("div", { class: "profile-danger" }, h("div", { class: "actions" }, sendHome), sendHomeProblem);
    runInPlace(sendHome, sendHomeProblem, async () => (await hooks.sendHome?.(store.personaOf(personaId) ?? persona)) ?? "", () => away.node.querySelector<HTMLElement>("button")?.focus({ preventScroll: true }));
    const pending = createPendingLine(store, "profile", () => title.focus({ preventScroll: true }));
    const briefEditor = createBriefEditor(persona.id, hooks.onError);
    closers.push(briefEditor.close);
    void briefEditor.load();
    const historyFacts = h("dl", { class: "facts" });
    const latestRun = h("p", { class: "hint" });
    const brief = part("profile-brief", "Brief", briefEditor.node);
    const history = part("profile-history", "History", historyFacts, latestRun);
    const identity = section(
      "profile-identity",
      "Conversation",
      h("div", { class: "profile-head" }, headBust, h("dl", { class: "facts" }, ...fact("Name", nameText), titleTerm, titleValue, ...fact("Role", roleText), ...fact("What it does", jobText))),
      form.form,
      renameProblem,
      pending.element,
      hostNote,
      brief.node,
      history.node,
      danger,
    );

    const lookPart = part("profile-look", "Look");
    const lookHeading = lookPart.heading;
    const lookEditor = createLookEditor(personaLook(persona), {
      onSaved: (look) => {
        const current = store.personaOf(personaId);
        if (current !== undefined) store.upsertPersona(withLook(current, look));
      },
      onEnded: hooks.onError,
      afterSave: () => lookHeading.focus({ preventScroll: true }),
    });
    closers.push(lookEditor.close);
    const deskPart = part("profile-desk", "Desk");
    const deskHeading = deskPart.heading;
    const deskEditor = createDeskEditor(persona, {
      onSaved: (desk) => {
        const current = store.personaOf(personaId);
        if (current !== undefined) store.upsertPersona(withProps(withTitle(current, desk.title), desk.props));
      },
      onEnded: hooks.onError,
      afterSave: () => deskHeading.focus({ preventScroll: true }),
    });
    closers.push(deskEditor.close);
    lookPart.node.append(lookEditor.node);
    deskPart.node.append(deskEditor.node);
    const lookDesk = section("profile-lookdesk", "Look and desk", lookPart.node, deskPart.node);

    const tierNote = h("p", { class: "hint", id: "profile-model-tier-note", hidden: true });
    editor = createPersonaSettings(store, persona.id, hooks.onError, (tier, named) => {
      tierNote.textContent = modelOverrideNote(store.personaOf(personaId)?.name ?? personaId, tier, named);
      tierNote.hidden = tierNote.textContent === "";
    });
    closers.push(editor.close);
    editor.setSettings(settings);

    const modelDefaults = part("profile-model", "Model defaults", tierNote);
    const memoryDefaults = part("profile-memory-defaults", "Memory defaults");
    parts = [settingsPart("model", modelDefaults.heading), settingsPart("memory", memoryDefaults.heading)];
    const [modelPart, memoryPart] = parts;
    modelDefaults.node.append(modelPart.body, modelPart.problem, modelPart.actions);
    memoryDefaults.node.append(memoryPart.body, memoryPart.problem, memoryPart.actions);
    for (const each of parts) each.retry.addEventListener("click", () => void loadSettings(each.heading));

    const permissions = part("profile-permissions", "Permissions", h("p", { class: "hint" }, shellWarning));
    const settingsSection = section("profile-settings", "Settings", editor.node, modelDefaults.node, permissions.node);

    const memoryOf = memoryPanel(persona.id);
    closers.push(memoryOf.close);
    const memory = section("profile-memory", "Memory", memoryDefaults.node, memoryOf.node);

    sections.replaceChildren(identity.node, lookDesk.node, settingsSection.node, memory.node);

    let shownName: string | null = null;
    let shownHistory = "";
    return (current) => {
      if (current.name !== shownName) {
        shownName = current.name;
        nameText.replaceChildren(bdi(current.name));
        form.setName(current.name);
      }
      form.form.hidden = !store.can("persona.rename");
      const isHost = current.role === "host";
      sendHome.hidden = isHost || hooks.sendHome === undefined || !store.can("persona.dismiss");
      danger.hidden = sendHome.hidden;
      hostNote.hidden = !isHost;
      hostNote.textContent = isHost ? hostStaysText(current.name) : "";
      pending.show(current, store.roster);
      if (current.role !== role) {
        role = current.role;
        const now = factsOfRole(role);
        roleText.textContent = now.title;
        jobText.textContent = now.job;
        paintSettings();
      }
      briefEditor.setName(current.name);
      lookEditor.setSubject(personaLook(current));
      deskEditor.setPersona(current);
      titleTerm.hidden = titleValue.hidden = (current.title ?? "") === "";
      if (titleValue.textContent !== visible(current.title ?? "")) titleValue.textContent = visible(current.title ?? "");
      const lookNow = JSON.stringify(current.look ?? null);
      if (lookNow !== headLook) {
        headLook = lookNow;
        const next = personaBust(current, "md", "idle");
        headBust.replaceWith(next);
        headBust = next;
      }
      editor?.render(current);

      const { rows } = historyOf(personaId, store.usage, store.runs, store.tasks);
      const last = store.latestRunOf(personaId);
      const historyKey = JSON.stringify([rows, last === undefined ? "asking" : last]);
      if (historyKey !== shownHistory) {
        shownHistory = historyKey;
        historyFacts.replaceChildren(...rows.flatMap((row) => fact(row.label, row.value)));
        latestRun.replaceChildren(...(last === undefined ? [] : last === null ? ["No run yet."] : [h("a", { href: hrefOf.run(last.id) }, "Open the latest run"), ` · ${stateLabel(last.state)}, ${last.turns} ${last.turns === 1 ? "turn" : "turns"}, ${last.model}`]));
      }
    };
  }

  let shownTitle: string | null = null;

  function render() {
    if (closed) return;
    const persona = store.roster.find((candidate) => candidate.id === personaId);
    if (persona === undefined) {
      const notYet = store.roster.length === 0;
      const sentHome = !notYet && away.render();
      head.hidden = notYet;
      loading.hidden = !notYet;
      title.textContent = notYet ? "Loading…" : sentHome ? store.nameOf(personaId) : "Persona not found";
      purpose.textContent = sentHome ? "Sent home." : "";
      purpose.hidden = !sentHome;
      shownTitle = null;
      gone.hidden = notYet || sentHome;
      layout.hidden = true;
      intro.hidden = true;
      return;
    }
    away.render();
    gone.hidden = true;
    head.hidden = false;
    loading.hidden = true;
    layout.hidden = false;
    intro.hidden = false;
    if (refresh === null) {
      refresh = build(persona);
      void loadSettings(null);
      if (scrollTo !== undefined) window.setTimeout(() => document.getElementById(scrollTo === "memory" ? "profile-memory" : "skills-heading")?.scrollIntoView?.({ block: "start" }), 0);
    }
    if (persona.name !== shownTitle) {
      shownTitle = persona.name;
      title.textContent = persona.name;
      title.setAttribute("title", persona.name);
      document.title = tabTitle(`${persona.name}, profile`);
    }
    purpose.hidden = false;
    purpose.textContent = factsOfRole(persona.role).title;
    refresh(persona);
  }

  render();
  const unwatch = nav.watch(sections);
  void store.refreshUsage();
  const unfollowUsage = store.followUsage();
  const stop = store.subscribe(render);
  return () => {
    closed = true;
    unwatch();
    stop();
    unfollowUsage();
    for (const close of closers) close();
  };
}
