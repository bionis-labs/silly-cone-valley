import { ApiError, fetchKnowledgeEntry, saveKnowledge, type KnowledgeDetail, type KnowledgeSave, type KnowledgeSaved } from "../api.ts";
import { h } from "../dom.ts";
import { visible } from "../format.ts";
import { newDraft, openEdit, presetOf, projectsOf, savedText } from "../knowledgemodel.ts";
import { routeHref } from "../mobilemodel.ts";
import type { Store } from "../store.ts";
import { knowledgeEditor, type KnowledgeEditor } from "./knowledgeedit.ts";
import { emptyState, skeleton, toast } from "./ui.ts";

export type MobileEntryEdit = { node: HTMLElement; render: () => void; stop: () => void };

type Save = (payload: KnowledgeSave, key: string) => Promise<KnowledgeSaved>;

export function createMobileEntryEdit(store: Store, id: string | null, load: (id: string) => Promise<KnowledgeDetail> = fetchKnowledgeEntry, save: Save = saveKnowledge): MobileEntryEdit {
  const creating = id === null;
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, creating ? "New entry" : "Entry");
  const back = h("a", { class: "mobile-back", href: creating ? routeHref("knowledge") : routeHref("entry", id) }, creating ? "Back to Knowledge" : "Back to the entry");
  const body = h("div", { class: "mobile-goal-body" }, creating ? null : skeleton(3, "Loading the entry"));
  const node = h("section", { class: "mobile-screen mobile-goal", "aria-labelledby": "mobile-title" }, h("div", { class: "mobile-talk-head" }, back, heading), body);
  let editor: KnowledgeEditor | null = null;
  let stopped = false;

  const leave = (to: string) => {
    window.location.hash = to;
  };

  const open = (detail: KnowledgeDetail | null) => {
    editor?.dispose();
    const home = detail === null ? routeHref("knowledge") : routeHref("entry", detail.entry.id);
    editor = knowledgeEditor({
      state: detail === null ? newDraft(presetOf({ level: "", project: "", root: "", author: "", create: false })) : openEdit(detail.entry),
      places: () => projectsOf(store.board?.projects ?? []),
      heading: detail === null ? "New entry" : "Edit this entry",
      save,
      onSaved(result) {
        toast(savedText);
        leave(routeHref("entry", result.entry.id));
      },
      onClose: () => leave(home),
      onLeave: (to) => leave(to),
    });
    body.replaceChildren(editor.node);
    editor.focus();
  };

  if (creating) {
    if (store.can("knowledge.save")) open(null);
    else body.replaceChildren(emptyState({ icon: "knowledge", title: "Entries can't be added now.", body: "The engine is not accepting changes." }));
  } else {
    load(id).then(
      (detail) => {
        if (stopped) return;
        heading.textContent = visible(detail.entry.title);
        if (!store.can("knowledge.save")) {
          body.replaceChildren(emptyState({ icon: "knowledge", title: "This entry can't be edited.", body: "The engine is not accepting changes." }));
          return;
        }
        open(detail);
      },
      (error: unknown) => {
        if (stopped) return;
        const gone = error instanceof ApiError && (error.status === 404 || error.code === "not_found");
        body.replaceChildren(emptyState({ icon: "knowledge", title: gone ? "That entry doesn't exist." : "The entry could not be loaded.", body: gone ? "It may have been deleted or moved." : "Go back and open it again." }));
      },
    );
  }

  return {
    node,
    render: () => {},
    stop() {
      stopped = true;
      editor?.dispose();
    },
  };
}
