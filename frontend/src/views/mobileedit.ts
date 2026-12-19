import { editRecord, fetchRecord, type EditResult, type RecordDetail, type RecordEdit } from "../api.ts";
import { legalMoves } from "../board.ts";
import { h } from "../dom.ts";
import { routeHref } from "../mobilemodel.ts";
import { savedText } from "../recordeditmodel.ts";
import { titleOf } from "../recordsmodel.ts";
import type { Store } from "../store.ts";
import { recordEditor, type RecordEditor } from "./recordedit.ts";
import { createEditTaskForm } from "./taskforms.ts";
import { emptyState, skeleton, toast } from "./ui.ts";

export type MobileEdit = { node: HTMLElement; render: () => void; stop: () => void };

export function createMobileEditTask(store: Store, id: string): MobileEdit {
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, "Task");
  const back = h("a", { class: "mobile-back", href: routeHref("task", id) }, "Back to the task");
  const body = h("div", { class: "mobile-goal-body" });
  const node = h("section", { class: "mobile-screen mobile-goal", "aria-labelledby": "mobile-title" }, h("div", { class: "mobile-talk-head" }, back, heading), body);
  let built = false;

  const done = () => {
    window.location.hash = routeHref("task", id);
  };

  function render() {
    if (built) return;
    const task = store.tasks.find((candidate) => candidate.id === id);
    if (task === undefined) {
      heading.textContent = "Task not found";
      body.replaceChildren(emptyState({ icon: "tasks", title: "This task is gone.", body: "It may have been merged or cancelled." }));
      return;
    }
    heading.textContent = task.title;
    built = true;
    body.replaceChildren(
      legalMoves(task).has("edit")
        ? createEditTaskForm(task, { onSaved: done, onCancel: done })
        : emptyState({ icon: "tasks", title: "This task can't be edited now.", body: "Its contract is locked while the work is in this stage." }),
    );
  }

  return { node, render, stop: () => {} };
}

export function createMobileEditRecord(store: Store, id: string, load: (id: string) => Promise<RecordDetail> = fetchRecord, save: (edit: RecordEdit, key?: string) => Promise<EditResult> = editRecord): MobileEdit {
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, "Record");
  const back = h("a", { class: "mobile-back", href: routeHref("record", id) }, "Back to the record");
  const body = h("div", { class: "mobile-goal-body" }, skeleton(3, "Loading the record"));
  const node = h("section", { class: "mobile-screen mobile-goal", "aria-labelledby": "mobile-title" }, h("div", { class: "mobile-talk-head" }, back, heading), body);
  let editor: RecordEditor | null = null;
  let stopped = false;

  const leave = (to = routeHref("record", id)) => {
    window.location.hash = to;
  };

  function open() {
    load(id).then(
      (detail) => {
        if (stopped) return;
        editor?.dispose();
        heading.textContent = titleOf(detail.record);
        if (!detail.editable || !store.can("record.edit")) {
          editor = null;
          body.replaceChildren(emptyState({ icon: "records", title: "This record can't be edited.", body: "It is read-only." }));
          return;
        }
        editor = recordEditor({
          id,
          detail,
          save,
          onSaved: () => {
            toast(savedText);
            leave();
          },
          onClose: () => leave(),
          onReload: () => open(),
          onLeave: (to) => leave(to),
        });
        body.replaceChildren(editor.node);
        editor.focus();
      },
      () => {
        if (!stopped) body.replaceChildren(emptyState({ icon: "records", title: "The record could not be loaded.", body: "Go back and open it again." }));
      },
    );
  }

  open();

  return {
    node,
    render: () => {},
    stop: () => {
      stopped = true;
      editor?.dispose();
    },
  };
}
