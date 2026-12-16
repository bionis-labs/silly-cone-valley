import type { KnowledgeSave, KnowledgeSaved } from "../api.ts";
import { announce, fillSelect, h } from "../dom.ts";
import { visibleProse } from "../format.ts";
import { onceKey } from "../idempotency.ts";
import { guardLeaving } from "../leaveguard.ts";
import {
  askLeave, attemptKeyOf, canSave, conflictTitle, counterOf, isDirty, leaveAsk, levelOptions, liveProblem, optionValue, overwriteHint, payloadOf, saveButton, saving, stayHere, takeTheirBase,
  typed, useTheirs, failed, TEXT_LIMIT, TITLE_LIMIT, WHEN_LIMIT, type EditState, type Field, type Place,
} from "../knowledgemodel.ts";
import { hrefOf } from "../router.ts";

export type KnowledgeEditorInput = {
  state: EditState;
  touched?: readonly Field[];
  places: () => Place[];
  heading: string;
  save(payload: KnowledgeSave, key: string): Promise<KnowledgeSaved>;
  onSaved(result: KnowledgeSaved): void;
  onClose(): void;
  onLeave(to: string): void;
};

export type KnowledgeEditor = { node: HTMLElement; focus(): void; dispose(): void };

export const editIds = {
  section: "knowledge-editor",
  level: "knowledge-edit-level",
  title: "knowledge-edit-title",
  when: "knowledge-edit-when",
  text: "knowledge-edit-text",
  problem: "knowledge-edit-problem",
  save: "knowledge-edit-save",
  cancel: "knowledge-edit-cancel",
  retry: "knowledge-edit-retry",
  conflict: "knowledge-edit-conflict",
  keep: "knowledge-edit-keep",
  theirs: "knowledge-edit-theirs",
  leaveYes: "knowledge-edit-leave-yes",
  leaveNo: "knowledge-edit-leave-no",
};

const button = (id: string, text: string, kind = ""): HTMLButtonElement => h("button", { type: "button", id, class: kind || undefined }, text);

const limits: Record<Field, number> = { title: TITLE_LIMIT, when: WHEN_LIMIT, text: TEXT_LIMIT };
const names: Record<Field, string> = { title: "The title", when: "The when line", text: "The text" };

export function knowledgeEditor(input: KnowledgeEditorInput): KnowledgeEditor {
  let state = input.state;
  const attempts = onceKey();
  const touched = new Set<Field>(input.touched);
  const over: Record<Field, boolean> = { title: false, when: false, text: false };
  let removeGuard: (() => void) | null = null;
  let beforeUnload: ((event: BeforeUnloadEvent) => void) | null = null;
  let closed = false;

  const level = h("select", { id: editIds.level });
  const title = h("input", { id: editIds.title, type: "text", autocomplete: "off", "aria-describedby": `${editIds.title}-count ${editIds.problem}` });
  const when = h("input", { id: editIds.when, type: "text", autocomplete: "off", "aria-describedby": `${editIds.when}-count ${editIds.when}-hint` });
  const text = h("textarea", { id: editIds.text, rows: 10, spellcheck: true, class: "mono", "aria-describedby": `${editIds.text}-count ${editIds.problem}` });
  const inputs: Record<Field, HTMLInputElement | HTMLTextAreaElement> = { title, when, text };
  const counts: Record<Field, HTMLElement> = {
    title: h("p", { id: `${editIds.title}-count`, class: "hint record-edit-counter" }),
    when: h("p", { id: `${editIds.when}-count`, class: "hint record-edit-counter" }),
    text: h("p", { id: `${editIds.text}-count`, class: "hint record-edit-counter" }),
  };
  const problem = h("p", { id: editIds.problem, class: "field-error", role: "alert", hidden: true });
  const existing = h("a", { class: "link-button", id: "knowledge-edit-existing", hidden: true }, "Open the entry that has this title");
  const retry = button(editIds.retry, "Try again");
  retry.hidden = true;
  const save = button(editIds.save, "Save", "primary");
  const cancel = button(editIds.cancel, "Cancel", "quiet");
  const overwrite = h("p", { class: "hint", hidden: true }, overwriteHint);
  const conflict = h("div", { id: editIds.conflict, class: "record-edit-conflict", role: "group", tabindex: -1, "aria-labelledby": "knowledge-edit-conflict-title", hidden: true });
  const leave = h("div", { class: "record-edit-ask", role: "group", "aria-labelledby": "knowledge-edit-leave-title", hidden: true });
  const leaveYes = button(editIds.leaveYes, "Discard changes and leave", "quiet-danger");
  const leaveNo = button(editIds.leaveNo, "Keep editing");
  leave.append(h("p", { id: "knowledge-edit-leave-title" }, leaveAsk), h("div", { class: "actions" }, leaveYes, leaveNo));

  const node = h(
    "section",
    { id: editIds.section, class: "record-editor panel", "aria-labelledby": "knowledge-edit-heading" },
    h("h2", { id: "knowledge-edit-heading" }, input.heading),
    h("div", { class: "field" }, h("label", { class: "field-label", for: editIds.level }, "Level"), level),
    h("div", { class: "field" }, h("label", { class: "field-label", for: editIds.title }, "Title"), title, counts.title),
    h(
      "div",
      { class: "field" },
      h("label", { class: "field-label", for: editIds.when }, "When it matters (optional)"),
      when,
      counts.when,
      h("p", { class: "hint", id: `${editIds.when}-hint` }, "One line that tells a run when to read this entry."),
    ),
    h("div", { class: "field" }, h("label", { class: "field-label", for: editIds.text }, "Text"), text, counts.text, h("p", { class: "hint" }, "Plain text with Markdown.")),
    problem,
    existing,
    overwrite,
    conflict,
    h("div", { class: "actions" }, save, cancel, retry),
    leave,
  );

  function sync() {
    const dirty = isDirty(state);
    if (dirty && removeGuard === null && !closed) {
      removeGuard = guardLeaving(requestLeave);
      beforeUnload = (event) => {
        event.preventDefault();
        event.returnValue = "";
      };
      window.addEventListener("beforeunload", beforeUnload);
    } else if (!dirty && removeGuard !== null) dropGuards();
  }

  function dropGuards() {
    removeGuard?.();
    removeGuard = null;
    if (beforeUnload !== null) window.removeEventListener("beforeunload", beforeUnload);
    beforeUnload = null;
  }

  function requestLeave(to: string): boolean {
    if (closed || !isDirty(state)) return true;
    state = askLeave(state);
    leaveTo = to;
    paint();
    leaveYes.focus({ preventScroll: true });
    return false;
  }

  let leaveTo: string | null = null;

  function conflictNodes(): HTMLElement[] {
    const theirs = state.theirs;
    if (theirs === null) return [];
    const keep = button(editIds.keep, "Keep my text");
    const take = button(editIds.theirs, "Use their version", "quiet-danger");
    keep.addEventListener("click", () => {
      state = takeTheirBase(state);
      paint();
      text.focus({ preventScroll: true });
    });
    take.addEventListener("click", () => {
      state = useTheirs(state);
      syncInputs();
      paint();
      text.focus({ preventScroll: true });
    });
    return [
      h("h3", { id: "knowledge-edit-conflict-title" }, conflictTitle),
      h("p", { class: "hint" }, state.problem?.text ?? ""),
      h("h4", {}, "Their version"),
      h("pre", { class: "command raw-text", tabindex: 0, "aria-label": "Their version" }, visibleProse(`${theirs.title}\n${theirs.when === "" ? "" : `${theirs.when}\n`}\n${theirs.text}`)),
      h("h4", {}, "Your text"),
      h("pre", { class: "command raw-text", tabindex: 0, "aria-label": "Your text" }, visibleProse(`${state.draft.title}\n${state.draft.when === "" ? "" : `${state.draft.when}\n`}\n${state.draft.text}`)),
      h("div", { class: "actions" }, keep, take),
    ];
  }

  function syncInputs() {
    title.value = state.draft.title;
    when.value = state.draft.when;
    text.value = state.draft.text;
    level.value = optionValue(state.draft.place);
  }

  function paint() {
    const editable = state.phase === "editing";
    fillSelect(level, levelOptions(input.places(), state.draft.place).map(({ value, label }) => ({ value, label })));
    level.value = optionValue(state.draft.place);
    for (const field of ["title", "when", "text"] as const) {
      const element = inputs[field];
      element.readOnly = !editable;
      element.setAttribute("aria-readonly", String(!editable));
      const counter = counterOf(state.draft[field], limits[field]);
      counts[field].textContent = counter.text;
      counts[field].dataset.tone = counter.over ? "over" : "";
      if (counter.over !== over[field]) {
        over[field] = counter.over;
        announce(counter.over ? `${names[field]} is over the limit. Saving is off until it is shorter.` : `${names[field]} fits again.`);
      }
    }
    level.disabled = !editable;
    const live = liveProblem(state);
    const flagged = state.problem?.field ?? "";
    for (const field of ["title", "when", "text"] as const) {
      inputs[field].setAttribute("aria-invalid", String(flagged === field || (live?.field === field && touched.has(field))));
    }
    const shown = state.phase === "conflict" ? "" : (state.problem?.text ?? (live !== null && touched.has(live.field) ? live.text : ""));
    problem.textContent = shown;
    problem.hidden = shown === "";
    const duplicate = state.problem?.existing ?? "";
    existing.hidden = duplicate === "";
    if (duplicate !== "") existing.setAttribute("href", hrefOf.knowledgeEntry(duplicate));
    retry.hidden = state.problem?.retry !== true;
    const view = saveButton(state);
    save.textContent = view.label;
    save.setAttribute("aria-disabled", String(!view.enabled));
    save.setAttribute("aria-busy", String(view.busy));
    cancel.setAttribute("aria-disabled", String(state.phase === "saving"));
    overwrite.hidden = !(state.overwrites && editable);
    conflict.hidden = state.phase !== "conflict";
    if (state.phase === "conflict") conflict.replaceChildren(...conflictNodes());
    leave.hidden = !state.leaving;
    sync();
  }

  function finish(done: () => void) {
    closed = true;
    dropGuards();
    done();
  }

  function firstProblemField(): HTMLElement | null {
    const issue = liveProblem(state);
    return issue === null ? null : inputs[issue.field];
  }

  async function submit() {
    if (state.phase === "saving") return;
    if (!canSave(state)) {
      for (const field of ["title", "when", "text"] as const) touched.add(field);
      paint();
      firstProblemField()?.focus({ preventScroll: true });
      return;
    }
    const payload = payloadOf(state);
    state = saving(state);
    paint();
    try {
      const result = await input.save(payload, attempts.for(attemptKeyOf(payload)));
      if (closed) return;
      attempts.done();
      finish(() => input.onSaved(result));
    } catch (error) {
      if (closed) return;
      state = failed(state, error);
      paint();
      if (state.phase === "conflict") conflict.focus({ preventScroll: true });
      else if (state.problem?.field !== "" && state.problem !== null) inputs[state.problem.field as Field].focus({ preventScroll: true });
      else if (state.problem?.retry === true) retry.focus({ preventScroll: true });
      else save.focus({ preventScroll: true });
    }
  }

  function requestCancel() {
    if (state.phase === "saving") return;
    if (!isDirty(state)) {
      finish(() => input.onClose());
      return;
    }
    leaveTo = null;
    state = askLeave(state);
    paint();
    leaveYes.focus({ preventScroll: true });
  }

  function type(field: Field) {
    touched.add(field);
    state = typed(state, { [field]: inputs[field].value });
    paint();
  }

  title.addEventListener("input", () => type("title"));
  when.addEventListener("input", () => type("when"));
  text.addEventListener("input", () => type("text"));
  level.addEventListener("change", () => {
    const chosen = levelOptions(input.places(), state.draft.place).find((option) => option.value === level.value);
    if (chosen === undefined) return;
    state = typed(state, { place: chosen.place });
    paint();
  });
  save.addEventListener("click", () => void submit());
  retry.addEventListener("click", () => void submit());
  cancel.addEventListener("click", () => requestCancel());
  leaveNo.addEventListener("click", () => {
    state = stayHere(state);
    paint();
    text.focus({ preventScroll: true });
  });
  leaveYes.addEventListener("click", () => {
    const to = leaveTo;
    finish(() => (to === null ? input.onClose() : input.onLeave(to)));
  });
  node.addEventListener("keydown", (raw) => {
    const event = raw as unknown as KeyboardEvent;
    if (event.key === "Enter" && (event.ctrlKey || event.metaKey) && (event.target === title || event.target === when || event.target === text)) {
      event.preventDefault();
      void submit();
    } else if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      if (state.leaving) {
        state = stayHere(state);
        paint();
        text.focus({ preventScroll: true });
      } else if (state.phase === "editing") requestCancel();
    }
  });

  syncInputs();
  paint();
  return {
    node,
    focus: () => (state.id === null ? title : text).focus({ preventScroll: true }),
    dispose() {
      closed = true;
      dropGuards();
    },
  };
}
