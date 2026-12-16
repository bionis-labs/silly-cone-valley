import { saveKnowledge } from "../api.ts";
import { h } from "../dom.ts";
import { projectsOf } from "../knowledgemodel.ts";
import { goalDialogTitle, goalLabel, goalWords, keepDialogTitle, keepLabel, keepState, keptText, keepWords } from "../replyactions.ts";
import { hrefOf } from "../router.ts";
import type { Store } from "../store.ts";
import { formDialog } from "./formdialog.ts";
import { createGoalForm } from "./goalform.ts";
import { editIds, knowledgeEditor } from "./knowledgeedit.ts";
import { toast } from "./ui.ts";

const button = (action: string, label: string, text: string): HTMLButtonElement => h("button", { type: "button", class: "quiet reply-action", "data-action": action, "aria-label": label }, text);

function refocus(dialog: HTMLDialogElement, opener: HTMLElement, again: () => HTMLElement | null) {
  dialog.addEventListener("close", () => {
    window.setTimeout(() => {
      if (!opener.isConnected) again()?.focus();
    }, 0);
  });
}

function keepDialog(who: string, text: string, projectId: string, opener: HTMLElement, store: Store, again: () => HTMLElement | null) {
  const editor = knowledgeEditor({
    state: keepState(text, (store.board?.projects ?? []).some((project) => project.id === projectId) ? projectId : ""),
    touched: ["title", "text"],
    places: () => projectsOf(store.board?.projects ?? []),
    heading: "The entry",
    save: (payload, key) => saveKnowledge(payload, key),
    onSaved(result) {
      modal.close();
      toast(keptText(result.entry.title));
    },
    onClose: () => modal.close(),
    onLeave(to) {
      modal.close();
      window.location.hash = to;
    },
  });
  editor.node.querySelector("h2")?.classList.add("visually-hidden");
  const modal = formDialog("reply-keep-dialog", keepDialogTitle(who), true, editor.node);
  const { dialog } = modal;
  const cancel = () => editor.node.querySelector<HTMLButtonElement>(`#${editIds.cancel}`)?.click();
  dialog.addEventListener("cancel", (event) => {
    event.preventDefault();
    cancel();
  });
  dialog.addEventListener(
    "click",
    (event) => {
      if (!(event.target as Element).closest(".dialog-close")) return;
      event.stopPropagation();
      cancel();
    },
    true,
  );
  dialog.addEventListener("close", () => {
    editor.dispose();
    dialog.remove();
  });
  refocus(dialog, opener, again);
  document.body.append(dialog);
  modal.open(opener, () => editor.focus());
}

function goalDialog(who: string, text: string, opener: HTMLElement, store: Store, again: () => HTMLElement | null) {
  const made = createGoalForm(store, {
    prefix: "reply-goal",
    brief: text,
    onSubmitted(goal) {
      modal.close();
      window.location.hash = hrefOf.goal(goal.id);
    },
    onCancel: () => modal.close(),
  });
  const modal = formDialog("reply-goal-dialog", goalDialogTitle(who), true, made.form);
  const { dialog } = modal;
  const stop = store.subscribe(made.refresh);
  dialog.addEventListener("close", () => {
    stop();
    dialog.remove();
  });
  refocus(dialog, opener, again);
  document.body.append(dialog);
  modal.open(opener, () => made.brief.focus());
}

export type ReplyActionsInput = { key: string; who: string; text: string; projectId: string; store: Store; findRow: (key: string) => HTMLElement | null };

export function replyActions({ key, who, text, projectId, store, findRow }: ReplyActionsInput): HTMLElement | null {
  const keep = store.can("knowledge.save") ? button("keep", keepLabel(who), keepWords) : null;
  const goal = store.can("goal.submit") && (store.board?.projects.length ?? 0) > 0 ? button("goal", goalLabel(who), goalWords) : null;
  if (keep === null && goal === null) return null;
  const again = (action: string) => () => findRow(key)?.querySelector<HTMLElement>(`[data-action="${action}"]`) ?? null;
  keep?.addEventListener("click", () => keepDialog(who, text, projectId, keep, store, again("keep")));
  goal?.addEventListener("click", () => goalDialog(who, text, goal, store, again("goal")));
  return h("div", { class: "reply-actions" }, keep, goal);
}
