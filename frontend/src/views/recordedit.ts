import type { EditResult, RecordDetail, RecordEdit } from "../api.ts";
import { announce, bdi, h } from "../dom.ts";
import { onceKey } from "../idempotency.ts";
import { guardLeaving } from "../leaveguard.ts";
import {
  askLeave, askReload, bodyProblem, canSave, conflictDiff, conflictHint, conflictNoText, conflictSameText, conflictTitle, copiedText, copyFailedText, copyTextOf, counterText, failed, isDirty,
  keepEditing, keepMine, leaveAsk, openEdit, overLimitAnnouncement, overwriteHint, payloadOf, reloadAsk, sameBodies, saveButton, saving, stayHere, titleProblem, typed, underLimitAnnouncement,
  attemptKeyOf, untrustedEditHint, type EditState,
} from "../recordeditmodel.ts";
import type { DiffMode, DiffText } from "../redlinemodel.ts";
import { diffContent } from "./diffpanel.ts";
import { isUntrusted } from "../sourcemodel.ts";

export type EditorInput = {
  id: string;
  detail: RecordDetail;
  save(edit: RecordEdit, key: string): Promise<EditResult>;
  onSaved(result: EditResult, state: EditState): void;
  onClose(): void;
  onReload(): void;
  onLeave(to: string): void;
};

export type RecordEditor = { node: HTMLElement; focus(): void; dispose(): void; dirty(): boolean };

export const editorIds = {
  section: "record-editor",
  title: "record-edit-title",
  body: "record-edit-body",
  counter: "record-edit-counter",
  problem: "record-edit-problem",
  retry: "record-edit-retry",
  save: "record-edit-save",
  cancel: "record-edit-cancel",
  conflict: "record-edit-conflict",
  reload: "record-edit-reload",
  keep: "record-edit-keep",
  copy: "record-edit-copy",
  reloadYes: "record-edit-reload-yes",
  reloadNo: "record-edit-reload-no",
  leave: "record-edit-leave",
  leaveYes: "record-edit-leave-yes",
  leaveNo: "record-edit-leave-no",
};

function button(id: string, text: string, kind = ""): HTMLButtonElement {
  return h("button", { type: "button", id, class: kind || undefined }, text);
}

export function recordEditor(input: EditorInput): RecordEditor {
  let state = openEdit(input.detail);
  const attempts = onceKey();
  let mode: DiffMode = "redline";
  let shown: { conflict: unknown; diff: DiffText | null } | null = null;
  let overLimit = false;
  let removeGuard: (() => void) | null = null;
  let beforeUnload: ((event: BeforeUnloadEvent) => void) | null = null;
  let closed = false;

  const title = h("input", { id: editorIds.title, type: "text", autocomplete: "off", "aria-describedby": editorIds.problem });
  const body = h("textarea", { id: editorIds.body, rows: 16, spellcheck: true, class: "record-edit-text mono", "aria-describedby": `${editorIds.counter} ${editorIds.problem}${isUntrusted(input.detail.record) ? " record-edit-untrusted" : ""}` });
  title.value = state.title;
  body.value = state.body;
  const counter = h("p", { id: editorIds.counter, class: "hint record-edit-counter" });
  const problem = h("p", { id: editorIds.problem, class: "field-error", role: "alert", hidden: true });
  const retry = button(editorIds.retry, "Try again");
  retry.hidden = true;
  const save = button(editorIds.save, "Save", "primary");
  const cancel = button(editorIds.cancel, "Cancel", "quiet");
  const overwrite = h("p", { class: "hint", hidden: true }, overwriteHint);
  const conflict = h("div", { id: editorIds.conflict, class: "record-edit-conflict", role: "group", tabindex: -1, "aria-labelledby": "record-edit-conflict-title", hidden: true });
  const leave = h("div", { id: editorIds.leave, class: "record-edit-ask", role: "group", "aria-labelledby": "record-edit-leave-title", hidden: true });
  const leaveYes = button(editorIds.leaveYes, "Discard changes and leave", "quiet-danger");
  const leaveNo = button(editorIds.leaveNo, "Keep editing");
  leave.append(h("p", { id: "record-edit-leave-title" }, leaveAsk), h("div", { class: "actions" }, leaveYes, leaveNo));
  const actions = h("div", { class: "actions" }, save, cancel, retry);

  const node = h(
    "section",
    { id: editorIds.section, class: "record-editor panel", "aria-labelledby": "record-edit-heading" },
    h("h2", { id: "record-edit-heading" }, "Edit this record"),
    h("div", { class: "field" }, h("label", { class: "field-label", for: editorIds.title }, "Title"), title),
    h(
      "div",
      { class: "field" },
      h("label", { class: "field-label", for: editorIds.body }, "Text"),
      body,
      counter,
      h("p", { class: "hint" }, "Plain text with Markdown. Write [[a record id]] to link to another record."),
      isUntrusted(input.detail.record) ? h("p", { class: "hint", id: "record-edit-untrusted" }, untrustedEditHint) : null,
    ),
    problem,
    overwrite,
    conflict,
    actions,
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
    } else if (!dirty && removeGuard !== null) {
      dropGuards();
    }
  }

  function dropGuards() {
    removeGuard?.();
    removeGuard = null;
    if (beforeUnload !== null) window.removeEventListener("beforeunload", beforeUnload);
    beforeUnload = null;
  }

  function requestLeave(to: string): boolean {
    if (closed || !isDirty(state)) return true;
    state = askLeave(state, to);
    paint();
    leaveYes.focus({ preventScroll: true });
    return false;
  }

  function conflictNodes(): (HTMLElement | null)[] {
    const theirs = state.conflict;
    if (theirs === null) return [];
    const reload = button(editorIds.reload, "Reload their version");
    const keep = button(editorIds.keep, "Keep editing");
    const copy = button(editorIds.copy, "Copy my text");
    reload.addEventListener("click", () => {
      state = askReload(state);
      paint();
      content(editorIds.reloadYes)?.focus({ preventScroll: true });
    });
    keep.addEventListener("click", () => {
      state = keepEditing(state);
      paint();
      body.focus({ preventScroll: true });
    });
    copy.addEventListener("click", () => void copyMine());
    const yes = button(editorIds.reloadYes, "Discard my text and reload", "quiet-danger");
    const no = button(editorIds.reloadNo, "Keep my text");
    yes.addEventListener("click", () => {
      state = keepMine(state);
      finish(() => input.onReload());
    });
    no.addEventListener("click", () => {
      state = keepMine(state);
      paint();
      content(editorIds.reload)?.focus({ preventScroll: true });
    });
    const ask = h("div", { class: "record-edit-ask", role: "group", "aria-labelledby": "record-edit-reload-title" }, h("p", { id: "record-edit-reload-title" }, reloadAsk), h("div", { class: "actions" }, yes, no));
    return [
      h("h3", { id: "record-edit-conflict-title" }, conflictTitle),
      theirs.hasText ? h("p", { class: "hint" }, conflictHint) : h("p", { class: "hint" }, conflictNoText),
      theirs.hasText && theirs.title.trim() !== state.title.trim()
        ? h("p", { class: "record-edit-titles" }, "Their title: ", bdi(theirs.title), h("br"), "Your title: ", bdi(state.title.trim()))
        : null,
      state.reloading ? ask : h("div", { class: "actions" }, reload, keep, copy),
      ...theirVersion(),
    ];
  }

  function theirVersion(): (HTMLElement | null)[] {
    const theirs = state.conflict;
    if (theirs === null || !theirs.hasText) return [];
    if (sameBodies(theirs.body, state.body)) return [h("p", { class: "hint" }, conflictSameText)];
    if (shown?.conflict !== theirs) shown = { conflict: theirs, diff: conflictDiff(theirs.body, state.body.replace(/\r\n/g, "\n").trim()) };
    const diff = shown.diff;
    if (diff === null) {
      return [
        h("h4", {}, "Their version"),
        h("pre", { class: "command raw-text", tabindex: 0, "aria-label": "Their version" }, theirs.body),
        h("h4", {}, "Your text"),
        h("pre", { class: "command raw-text", tabindex: 0, "aria-label": "Your text" }, state.body),
      ];
    }
    return diffContent({
      diff,
      mode,
      cutNote: "",
      choose(next) {
        mode = next;
        paint();
        content(`diff-mode-${next}`)?.focus({ preventScroll: true });
      },
    });
  }

  function content(id: string): HTMLElement | null {
    return node.querySelector<HTMLElement>(`#${id}`);
  }

  function paint() {
    const editable = state.phase === "editing";
    title.readOnly = !editable;
    body.readOnly = !editable;
    title.setAttribute("aria-readonly", String(!editable));
    body.setAttribute("aria-readonly", String(!editable));
    const titleIssue = titleProblem(state.title);
    const bodyIssue = bodyProblem(state.body);
    const flagged = state.problem?.field ?? "";
    title.setAttribute("aria-invalid", String(flagged === "title" || titleIssue !== ""));
    body.setAttribute("aria-invalid", String(flagged === "body" || bodyIssue !== ""));
    counter.textContent = counterText(state.body);
    counter.dataset.tone = bodyIssue === "" ? "" : "over";
    const shownProblem = state.problem?.text ?? (editable ? bodyIssue || titleIssue : "");
    problem.textContent = shownProblem;
    problem.hidden = shownProblem === "";
    retry.hidden = state.problem?.retry !== true;
    const view = saveButton(state);
    save.textContent = view.label;
    save.setAttribute("aria-disabled", String(!view.enabled));
    save.setAttribute("aria-busy", String(view.busy));
    cancel.setAttribute("aria-disabled", String(state.phase === "saving"));
    overwrite.hidden = !(state.overwrites && editable);
    conflict.hidden = state.phase !== "conflict";
    if (state.phase === "conflict") conflict.replaceChildren(...conflictNodes().filter((n): n is HTMLElement => n !== null));
    leave.hidden = state.leaving === null;
    const over = bodyIssue !== "";
    if (over !== overLimit) {
      overLimit = over;
      announce(over ? overLimitAnnouncement : underLimitAnnouncement);
    }
    sync();
  }

  function finish(done: () => void) {
    closed = true;
    dropGuards();
    done();
  }

  async function submit() {
    if (!canSave(state)) return;
    const payload = payloadOf(input.id, state);
    state = saving(state);
    paint();
    try {
      const result = await input.save(payload, attempts.for(attemptKeyOf(payload)));
      if (closed) return;
      attempts.done();
      finish(() => input.onSaved(result, state));
    } catch (error) {
      if (closed) return;
      state = failed(state, error);
      paint();
      if (state.phase === "conflict") content(editorIds.conflict)?.focus({ preventScroll: true });
      else if (state.problem?.field === "title") title.focus({ preventScroll: true });
      else if (state.problem?.field === "body") body.focus({ preventScroll: true });
      else if (state.problem?.retry === true) retry.focus({ preventScroll: true });
      else save.focus({ preventScroll: true });
    }
  }

  async function copyMine() {
    try {
      await navigator.clipboard.writeText(copyTextOf(state));
      announce(copiedText);
    } catch {
      body.focus({ preventScroll: true });
      body.select();
      announce(copyFailedText);
    }
  }

  function requestCancel() {
    if (state.phase === "saving") return;
    if (!isDirty(state)) {
      finish(() => input.onClose());
      return;
    }
    state = askLeave(state, null);
    paint();
    leaveYes.focus({ preventScroll: true });
  }

  title.addEventListener("input", () => {
    state = typed(state, { title: title.value });
    paint();
  });
  body.addEventListener("input", () => {
    state = typed(state, { body: body.value });
    paint();
  });
  save.addEventListener("click", () => void submit());
  retry.addEventListener("click", () => void submit());
  cancel.addEventListener("click", () => requestCancel());
  leaveNo.addEventListener("click", () => {
    state = stayHere(state);
    paint();
    body.focus({ preventScroll: true });
  });
  leaveYes.addEventListener("click", () => {
    const to = state.leaving?.to ?? null;
    finish(() => (to === null ? input.onClose() : input.onLeave(to)));
  });
  node.addEventListener("keydown", (raw) => {
    const event = raw as unknown as KeyboardEvent;
    if (event.key === "Enter" && (event.ctrlKey || event.metaKey) && (event.target === title || event.target === body)) {
      event.preventDefault();
      void submit();
    } else if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      if (state.leaving !== null) {
        state = stayHere(state);
        paint();
        body.focus({ preventScroll: true });
      } else if (state.reloading) {
        state = keepMine(state);
        paint();
        content(editorIds.reload)?.focus({ preventScroll: true });
      } else if (state.phase === "editing") requestCancel();
    }
  });

  paint();
  return {
    node,
    focus: () => body.focus({ preventScroll: true }),
    dirty: () => isDirty(state),
    dispose() {
      closed = true;
      dropGuards();
    },
  };
}
