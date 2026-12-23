import { fetchSettings, isSessionEnded, messageOf, renamePersona, type EngineSettings, type Persona } from "../api.ts";
import { personaBust } from "../bust.ts";
import { bdi, chip, h } from "../dom.ts";
import { stateLabel, visible } from "../format.ts";
import { routeHref } from "../mobilemodel.ts";
import { factsOfRole, historyOf } from "../profilemodel.ts";
import { renameForm } from "../roster.ts";
import type { Store } from "../store.ts";
import { hostStaysText } from "../teammodel.ts";
import { createBriefEditor } from "./briefeditor.ts";
import { createMakeHost } from "./makehost.ts";
import { memoryPanel } from "./memory.ts";
import { createPendingLine } from "./pending.ts";
import { runInPlace } from "./inplace.ts";
import { createPersonaSettings } from "./personasettings.ts";
import { createSendHome } from "./sendhome.ts";
import { emptyState, sectionHead } from "./ui.ts";

export type MobilePerson = { node: HTMLElement; render: () => void; stop: () => void };

export function createMobilePerson(store: Store, id: string, rename: typeof renamePersona = renamePersona): MobilePerson {
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, store.nameOf(id));
  const back = h("a", { class: "mobile-back", href: routeHref("talk", id) }, "Back to the conversation");
  const body = h("div", { class: "mobile-goal-body" });
  const node = h("section", { class: "mobile-screen mobile-goal", "aria-labelledby": "mobile-title" }, h("div", { class: "mobile-talk-head" }, back, heading), body);
  const closers: (() => void)[] = [];
  const unfollowUsage = store.followUsage();
  let built: { update: (persona: Persona) => void } | null = null;
  let closed = false;

  const section = (title: string, ...children: Node[]) => {
    const head = sectionHead(title);
    return h("section", { class: "mobile-part" }, head.head, ...children);
  };

  function build(persona: Persona) {
    const nameText = h("span", { id: `person-name-${persona.id}` });
    const identity = h("div", { class: "mobile-goal-body" });
    const renameProblem = h("p", { class: "field-error", role: "alert", hidden: true });
    const form = renameForm(
      persona,
      nameText.id,
      {
        async rename(personaId, name) {
          renameProblem.hidden = true;
          const renamed = await rename(personaId, name);
          store.upsertPersona(renamed);
          return renamed;
        },
        onError(error) {
          if (isSessionEnded(error)) return;
          renameProblem.textContent = messageOf(error);
          renameProblem.hidden = false;
        },
      },
      () => {},
      `person-${persona.id}`,
    );
    const briefEditor = createBriefEditor(persona.id, () => {});
    closers.push(briefEditor.close);
    void briefEditor.load();
    const editor = createPersonaSettings(store, persona.id, () => {});
    closers.push(editor.close);
    const memory = memoryPanel(persona.id);
    closers.push(memory.close);
    const history = h("dl", { class: "mobile-facts" });
    const latest = h("p", { class: "mobile-note" });
    void fetchSettings().then(
      (loaded: EngineSettings) => {
        if (!closed) editor.setSettings(loaded);
      },
      () => {
        if (!closed) editor.setSettings(null);
      },
    );

    const pendingLine = createPendingLine(store, `person-${persona.id}`, () => heading.focus({ preventScroll: true }));
    const makeHostButton = h("button", { type: "button", id: "mobile-make-host" }, "Make host");
    const sendHomeButton = h("button", { type: "button", class: "quiet-danger", id: "mobile-send-home" }, "Send home");
    const hostNote = h("p", { class: "mobile-note", hidden: true });
    const teamProblem = h("p", { class: "field-error", id: "mobile-team-problem", role: "alert", hidden: true });
    const makeHost = createMakeHost(store, {
      swapped(swap) {
        for (const changed of [swap.old_host, swap.new_host]) store.upsertPersona(changed);
      },
      ended: () => {},
    });
    const sendHome = createSendHome(store, {
      sent(sentHome) {
        store.dismissed(sentHome.id);
        window.location.hash = routeHref("floor");
      },
      ended: () => {},
    });
    runInPlace(makeHostButton, teamProblem, () => makeHost(store.roster.find((candidate) => candidate.id === id) ?? persona));
    runInPlace(sendHomeButton, teamProblem, () => sendHome(store.roster.find((candidate) => candidate.id === id) ?? persona));

    const shown = { name: "", role: "", title: "", history: "" };
    body.replaceChildren(
      h("div", { class: "mobile-goal-body" }, personaBust(persona, "md", "idle"), identity),
      h("a", { class: "link-button", href: routeHref("talk", persona.id) }, "Open conversation"),
      section("Name", form.form, renameProblem),
      section("Brief", briefEditor.node),
      section("History", history, latest),
      section("Settings", h("details", { class: "memory" }, h("summary", {}, "Role, model, skills and notes"), editor.node)),
      section("Memory", memory.node),
      section("Team", pendingLine.element, hostNote, h("div", { class: "mobile-decide" }, makeHostButton, sendHomeButton), teamProblem),
    );

    return {
      update(current: Persona) {
        if (current.name !== shown.name) {
          shown.name = current.name;
          heading.textContent = current.name;
          nameText.replaceChildren(bdi(current.name));
          form.setName(current.name);
          briefEditor.setName(current.name);
        }
        form.form.hidden = !store.can("persona.rename");
        if (current.role !== shown.role || (current.title ?? "") !== shown.title) {
          shown.role = current.role;
          shown.title = current.title ?? "";
          const now = factsOfRole(current.role);
          identity.replaceChildren(
            h("p", { class: "chips" }, chip(now.title, "idle"), shown.title === "" ? "" : h("span", { class: "work-line", dir: "auto" }, visible(shown.title))),
            h("p", { class: "mobile-note" }, now.job),
          );
        }
        const isHost = current.role === "host";
        makeHostButton.hidden = isHost;
        sendHomeButton.hidden = isHost;
        makeHostButton.disabled = !store.can("persona.make_host");
        sendHomeButton.disabled = !store.can("persona.dismiss");
        hostNote.hidden = !isHost;
        hostNote.textContent = isHost ? hostStaysText(current.name) : "";
        pendingLine.show(current, store.roster);
        editor.render(current);
        const { rows } = historyOf(id, store.usage, store.runs, store.tasks);
        const last = store.latestRunOf(id);
        const key = JSON.stringify([rows, last === undefined ? "asking" : last]);
        if (key !== shown.history) {
          shown.history = key;
          history.replaceChildren(...rows.flatMap((row) => [h("dt", {}, row.label), h("dd", {}, row.value)]));
          latest.textContent = last === undefined ? "" : last === null ? "No run yet." : `Latest run: ${stateLabel(last.state)}, ${last.turns} ${last.turns === 1 ? "turn" : "turns"}.`;
        }
      },
    };
  }

  function render() {
    if (closed) return;
    const persona = store.roster.find((candidate) => candidate.id === id);
    if (persona === undefined) {
      if (built === null) {
        heading.textContent = store.roster.length === 0 ? "Loading…" : "Person not found";
        body.replaceChildren(store.roster.length === 0 ? h("p", { class: "mobile-note" }, "Loading…") : emptyState({ icon: "team", title: "This person is not on the floor.", body: "They may have been sent home." }));
      }
      return;
    }
    if (built === null) built = build(persona);
    built.update(persona);
  }

  return {
    node,
    render,
    stop() {
      closed = true;
      unfollowUsage();
      for (const close of closers) close();
    },
  };
}
