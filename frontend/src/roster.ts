import { ApiError, type Persona } from "./api.ts";
import { personaBust } from "./bust.ts";
import { h, isShown } from "./dom.ts";
import type { WireEvent } from "./events";
import { hrefOf } from "./router.ts";
import { runInPlace } from "./views/inplace.ts";
import type { PendingLine } from "./views/pending.ts";
import { visible } from "./format.ts";
import { createCardFlip, type CardFlip, type RecordSource } from "./views/cardback.ts";
import { hostStaysText, isCustom, withLook, withProps, withTitle } from "./teammodel.ts";

export type PersonaEvent = WireEvent<"persona.created"> | WireEvent<"persona.updated"> | WireEvent<"persona.role_changed"> | WireEvent<"persona.look_set"> | WireEvent<"persona.title_set"> | WireEvent<"persona.props_set"> | WireEvent<"persona.dismissed"> | WireEvent<"persona.rehired">;

export type RenameHooks = {
  rename: (personaId: string, name: string) => Promise<Persona>;
  onError: (error: unknown) => void;
};

export type RosterHooks = RenameHooks & {
  makeHost: (persona: Persona) => Promise<string>;
  sendHome: (persona: Persona) => Promise<string>;
  pendingLine?: (personaId: string, restoreFocus: () => void) => PendingLine;
  record?: RecordSource;
};

type Card = {
  item: HTMLLIElement;
  portrait: HTMLElement;
  lookKey: string;
  title: HTMLElement;
  jobTitle: HTMLElement;
  role: HTMLElement;
  makeHost: HTMLButtonElement;
  sendHome: HTMLButtonElement;
  hostNote: HTMLElement;
  form: RenameForm;
  persona: Persona;
  pending: PendingLine | undefined;
  flip: CardFlip | undefined;
};

const lookKeyOf = (persona: Persona): string => JSON.stringify(persona.look ?? null);

export type RenameForm = {
  form: HTMLFormElement;
  setName: (name: string) => void;
};

export function renameForm(persona: Persona, nameId: string, hooks: RenameHooks, onBusy: (on: boolean) => void, scope = persona.id): RenameForm {
  const labelId = `label-${scope}`;
  const buttonId = `button-${scope}`;
  const errorId = `error-${scope}`;
  const input = h("input", { id: `field-${scope}`, value: persona.name, autocomplete: "off", spellcheck: "false", "aria-labelledby": `${labelId} ${nameId}`, "aria-describedby": errorId });
  const label = h("label", { class: "field-label", id: labelId, for: input.id }, "New name");
  const button = h("button", { id: buttonId, type: "submit", "aria-labelledby": `${buttonId} ${nameId}` }, "Rename");
  const error = h("p", { class: "field-error", id: errorId, hidden: true });
  const form = h("form", { class: "rename" }, label, h("div", { class: "field-row" }, input, button), error);
  let name = persona.name;
  let busy = false;

  function showFieldError(message: string) {
    error.textContent = message;
    error.hidden = message === "";
    if (message === "") input.removeAttribute("aria-invalid");
    else input.setAttribute("aria-invalid", "true");
  }

  function setBusy(on: boolean) {
    busy = on;
    button.disabled = on;
    button.textContent = on ? "Renaming…" : "Rename";
    onBusy(on);
  }

  async function submit() {
    if (busy) return;
    setBusy(true);
    showFieldError("");
    try {
      const renamed = await hooks.rename(persona.id, input.value);
      input.value = renamed.name;
    } catch (failure) {
      if (failure instanceof ApiError && failure.field) {
        showFieldError(failure.message);
        input.focus();
      } else {
        hooks.onError(failure);
      }
    } finally {
      setBusy(false);
    }
  }

  form.addEventListener("submit", (event) => {
    event.preventDefault();
    void submit();
  });
  return {
    form,
    setName(next) {
      if (input.value === name) input.value = next;
      name = next;
    },
  };
}

export function createRoster(list: HTMLElement, empty: HTMLElement, hooks: RosterHooks) {
  const cards = new Map<string, Card>();
  let appliedSeq = 0;
  let loaded = false;

  function build(persona: Persona): Card {
    const nameId = `name-${persona.id}`;
    const item = h("li", { class: "card", "data-drop-persona": persona.id });
    const title = h("h2", { class: "name", id: nameId, tabindex: "-1" }, persona.name);
    const jobTitle = h("p", { class: "card-job-title", dir: "auto", hidden: true });
    const role = h("p", { class: "role" }, persona.role);
    const form = renameForm(persona, nameId, hooks, (on) => item.setAttribute("aria-busy", String(on)));
    const threadId = `thread-link-${persona.id}`;
    const profileId = `profile-link-${persona.id}`;
    const thread = h("a", { class: "thread-link", id: threadId, href: hrefOf.persona(persona.id), "aria-labelledby": `${threadId} ${nameId}` }, "Open conversation");
    const profile = h("a", { class: "thread-link", id: profileId, href: hrefOf.profile(persona.id), "aria-labelledby": `${profileId} ${nameId}` }, "Open profile");
    const makeHostId = `make-host-${persona.id}`;
    const makeHost = h("button", { type: "button", class: "make-host", id: makeHostId, "aria-labelledby": `${makeHostId} ${nameId}` }, "Make host");
    const sendHomeId = `send-home-${persona.id}`;
    const sendHome = h("button", { type: "button", class: "send-home quiet-danger", id: sendHomeId, "aria-labelledby": `${sendHomeId} ${nameId}` }, "Send home");
    const makeHostProblem = h("p", { class: "field-error", id: `make-host-problem-${persona.id}`, hidden: true });
    const sendHomeProblem = h("p", { class: "field-error", id: `send-home-problem-${persona.id}`, hidden: true });
    const hostNote = h("p", { class: "hint host-note", hidden: true });
    const renameId = `rename-toggle-${persona.id}`;
    const renameToggle = h("button", { type: "button", class: "rename-toggle", id: renameId, "aria-expanded": "false", "aria-labelledby": `${renameId} ${nameId}` }, "Rename");
    form.form.setAttribute("id", `rename-${persona.id}`);
    form.form.hidden = true;
    renameToggle.setAttribute("aria-controls", `rename-${persona.id}`);
    const fold = (open: boolean) => {
      form.form.hidden = !open;
      renameToggle.setAttribute("aria-expanded", String(open));
    };
    renameToggle.addEventListener("click", () => {
      fold(form.form.hidden !== false);
      if (!form.form.hidden) form.form.querySelector("input")?.focus();
    });
    form.form.addEventListener("keydown", (event) => {
      if (event.key !== "Escape") return;
      fold(false);
      renameToggle.focus();
    });
    const portrait = personaBust(persona, "md", "idle");
    const pending = hooks.pendingLine?.(persona.id, () => title.focus({ preventScroll: true }));
    const head = h("div", { class: "card-head" }, portrait, h("div", { class: "card-who" }, title, jobTitle, role));
    const front = h("div", { class: "trade-face trade-front" },
      h("p", { class: "card-links" }, thread, profile),
      ...(pending === undefined ? [] : [pending.element]),
      hostNote,
      h("div", { class: "actions card-actions" }, makeHost, renameToggle, sendHome),
      form.form,
      makeHostProblem,
      sendHomeProblem,
    );
    const flip = hooks.record === undefined ? undefined : createCardFlip(item, head, front, persona.id, nameId, hooks.record);
    const card: Card = { item, portrait, lookKey: lookKeyOf(persona), title, jobTitle, role, makeHost, sendHome, hostNote, form, persona, pending, flip };
    runInPlace(makeHost, makeHostProblem, () => hooks.makeHost(card.persona), () => {
      if (!isShown(makeHost)) title.focus({ preventScroll: true });
    });
    runInPlace(sendHome, sendHomeProblem, () => hooks.sendHome(card.persona));
    item.append(head, ...(flip === undefined ? [] : [flip.row]), front, ...(flip === undefined ? [] : [flip.back]));
    show(card, persona);
    return card;
  }

  function show(card: Card, persona: Persona) {
    card.persona = persona;
    const lookKey = lookKeyOf(persona);
    if (lookKey !== card.lookKey) {
      const next = personaBust(persona, "md", "idle");
      card.portrait.replaceWith(next);
      card.portrait = next;
      card.lookKey = lookKey;
    }
    card.jobTitle.textContent = visible(persona.title ?? "");
    card.jobTitle.hidden = (persona.title ?? "") === "";
    card.role.textContent = isCustom(persona) ? `${persona.role}, added by you` : persona.role;
    const isHost = persona.role === "host";
    card.makeHost.hidden = isHost;
    card.sendHome.hidden = isHost;
    card.hostNote.hidden = !isHost;
    card.hostNote.textContent = isHost ? hostStaysText(persona.name) : "";
  }

  function sync() {
    empty.hidden = !loaded || cards.size > 0;
  }

  function setName(personaId: string, name: string) {
    const card = cards.get(personaId);
    if (!card) return;
    card.form.setName(name);
    card.title.textContent = name;
    card.persona = { ...card.persona, name };
    if (card.persona.role === "host") card.hostNote.textContent = hostStaysText(name);
  }

  function remove(personaId: string) {
    cards.get(personaId)?.item.remove();
    cards.delete(personaId);
    sync();
  }

  function add(persona: Persona) {
    const known = cards.get(persona.id);
    if (known) {
      setName(persona.id, persona.name);
      show(known, persona);
      return known;
    }
    const card = build(persona);
    cards.set(persona.id, card);
    return card;
  }

  function replace(personas: Persona[], asOfSeq: number) {
    const keep = new Set(personas.map((persona) => persona.id));
    for (const id of [...cards.keys()]) if (!keep.has(id)) cards.delete(id);
    list.replaceChildren(...personas.map((persona) => add(persona).item));
    appliedSeq = asOfSeq;
    loaded = true;
    sync();
  }

  function apply(event: PersonaEvent) {
    if (event.seq <= appliedSeq) return;
    appliedSeq = event.seq;
    if (event.type === "persona.created" || event.type === "persona.rehired") {
      const { persona_id, name, role, custom } = event.data;
      if (!cards.has(persona_id)) list.append(add({ id: persona_id, name, role, custom }).item);
    } else if (event.type === "persona.dismissed") {
      remove(event.data.persona_id);
    } else if (event.type === "persona.updated") {
      setName(event.data.persona_id, event.data.to);
    } else if (event.type === "persona.role_changed") {
      const card = cards.get(event.data.persona_id);
      if (card) show(card, { ...card.persona, role: event.data.to });
    } else if (event.type === "persona.look_set") {
      const card = cards.get(event.data.persona_id);
      if (card) show(card, withLook(card.persona, event.data.look));
    } else if (event.type === "persona.title_set") {
      const card = cards.get(event.data.persona_id);
      if (card) show(card, withTitle(card.persona, event.data.title));
    } else if (event.type === "persona.props_set") {
      const card = cards.get(event.data.persona_id);
      if (card) show(card, withProps(card.persona, event.data.props));
    }
    sync();
  }

  function update(persona: Persona) {
    const card = cards.get(persona.id);
    if (card) show(card, { ...card.persona, ...persona });
  }

  function showPending(roster: readonly Persona[]) {
    for (const [id, card] of cards) card.pending?.show(roster.find((persona) => persona.id === id), roster);
  }

  function refreshRecords() {
    for (const card of cards.values()) card.flip?.refresh();
  }

  return { replace, apply, setName, update, remove, showPending, refreshRecords };
}

export type Roster = ReturnType<typeof createRoster>;
