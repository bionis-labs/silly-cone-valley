import { ApiError, deleteKnowledge, fetchKnowledgeDiff, fetchKnowledgeEntry, messageOf, restoreKnowledge, retireKnowledge, saveKnowledge, type KnowledgeDetail } from "../api.ts";
import { diffTextOf } from "../changesmodel.ts";
import { announce, bdi, chip, h } from "../dom.ts";
import { dateTime, visible } from "../format.ts";
import { onceKey } from "../idempotency.ts";
import {
  actionsOf, deletedOf, deletedText, entryFailedText, factsOf, restoreFailed, restoredText, restoring, retiredText, staleLabel, stillRightPayload, stillRightText, undoLabel,
  type Deleted,
} from "../knowledgemodel.ts";
import { markdownBody } from "../markdown.ts";
import { routeHref } from "../mobilemodel.ts";
import { Latest } from "../snapshot.ts";
import type { Store } from "../store.ts";
import { changesControl } from "./changescontrol.ts";
import { historyNode } from "./revisionhistory.ts";
import { alertBox, emptyState, skeleton, toast } from "./ui.ts";
import { webLinks } from "./weblink.ts";

export type MobileEntry = { node: HTMLElement; render: () => void; stop: () => void };

type Outcome = "loading" | "failed" | "notfound" | "ok";

export function createMobileEntry(store: Store, id: string, load: (id: string) => Promise<KnowledgeDetail> = fetchKnowledgeEntry): MobileEntry {
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, "Entry");
  const back = h("a", { class: "mobile-back", href: routeHref("knowledge") }, "Back to Knowledge");
  const body = h("div", { class: "mobile-goal-body" }, skeleton(3, "Loading the entry"));
  const node = h("section", { class: "mobile-screen mobile-goal", "aria-labelledby": "mobile-title" }, h("div", { class: "mobile-talk-head" }, back, heading), body);
  const reasonInput = h("input", { id: "knowledge-retire-reason", type: "text", autocomplete: "off", "aria-label": "Why (optional, one line)" }) as HTMLInputElement;

  const loads = new Latest();
  const attempts = onceKey();
  let detail: KnowledgeDetail | null = null;
  let outcome: Outcome = "loading";
  let deleted: Deleted | null = null;
  let retiring = false;
  let working = false;
  let problem = "";
  let seenEpoch = store.epoch;
  let closed = false;

  const changes = changesControl({
    host: node,
    history: () => detail?.history ?? [],
    async fetch(commit) {
      return diffTextOf({ type: "note", untrusted: false }, await fetchKnowledgeDiff(id, commit));
    },
    render: () => render(),
    closed: () => closed,
  });

  async function reload() {
    const ticket = loads.begin();
    try {
      const next = await load(id);
      if (closed || !loads.accept(ticket)) return;
      detail = next;
      outcome = "ok";
      changes.reconcile(next.history);
    } catch (error) {
      if (closed || !loads.isCurrent(ticket)) return;
      outcome = error instanceof ApiError && (error.status === 404 || error.code === "not_found" || error.code === "invalid") ? "notfound" : "failed";
    }
    render();
  }

  async function act(work: () => Promise<void>, failure?: (error: unknown) => void) {
    if (working) return;
    working = true;
    problem = "";
    render();
    try {
      await work();
    } catch (error) {
      if (failure === undefined) toast(messageOf(error), { tone: "problem" });
      else failure(error);
    } finally {
      working = false;
      render();
    }
  }

  const button = (label: string, run: () => void, classes = "", disabled = false): HTMLButtonElement => {
    const node = h("button", { type: "button", class: classes }, label) as HTMLButtonElement;
    node.disabled = disabled;
    node.addEventListener("click", run);
    return node;
  };

  const stillRight = (detailNow: KnowledgeDetail) =>
    act(async () => {
      await saveKnowledge(stillRightPayload(detailNow.entry), attempts.for(`still:${detailNow.entry.base_hash}`));
      attempts.done();
      toast(stillRightText);
      await reload();
    });

  const restore = () =>
    act(async () => {
      await restoreKnowledge(id, attempts.for("restore"));
      attempts.done();
      toast(restoredText);
      await reload();
    });

  const remove = (detailNow: KnowledgeDetail) =>
    act(async () => {
      await deleteKnowledge(id, attempts.for("delete"));
      attempts.done();
      deleted = deletedOf(detailNow.entry);
      announce(deletedText(detailNow.entry.title));
    });

  const undo = () => {
    const gone = deleted;
    if (gone === null || gone.restoring) return;
    deleted = restoring(gone);
    render();
    void (async () => {
      try {
        await restoreKnowledge(gone.id, attempts.for("undo"));
        attempts.done();
        deleted = null;
        announce(restoredText);
        await reload();
      } catch (error) {
        deleted = restoreFailed(gone, error);
        render();
      }
    })();
  };

  const retire = () =>
    act(
      async () => {
        await retireKnowledge(id, reasonInput.value, attempts.for(`retire:${reasonInput.value}`));
        attempts.done();
        retiring = false;
        reasonInput.value = "";
        toast(retiredText);
        await reload();
      },
      (error) => {
        problem = messageOf(error);
      },
    );

  const retireForm = (): HTMLElement => {
    const form = h("form", { class: "panel knowledge-retire" }, h("h2", {}, "Retire this entry"), h("p", { class: "mobile-note" }, "Runs stop reading it."), h("div", { class: "field" }, h("label", { class: "field-label", for: "knowledge-retire-reason" }, "Why (optional, one line)"), reasonInput), problem === "" ? null : h("p", { class: "field-error", role: "alert" }, problem));
    const confirm = h("button", { type: "submit", class: "primary" }, "Retire") as HTMLButtonElement;
    confirm.disabled = working;
    form.append(h("div", { class: "mobile-decide" }, confirm, button("Cancel", () => {
      retiring = false;
      problem = "";
      reasonInput.value = "";
      render();
    }, "quiet")));
    form.addEventListener("submit", (event) => {
      event.preventDefault();
      void retire();
    });
    return form;
  };

  function render() {
    if (closed) return;
    if (store.epoch !== seenEpoch) {
      seenEpoch = store.epoch;
      void reload();
    }
    if (deleted !== null) {
      heading.textContent = visible(deleted.title);
      body.replaceChildren(
        h("div", { class: "panel knowledge-deleted", role: "group", "aria-label": "Deleted entry" }, h("p", {}, bdi(deletedText(deleted.title))), deleted.problem === "" ? null : h("p", { class: "field-error", role: "alert" }, deleted.problem), h("div", { class: "mobile-decide" }, button(undoLabel, undo, "primary", deleted.restoring), h("a", { class: "mobile-back", href: routeHref("knowledge") }, "Back to Knowledge"))),
      );
      return;
    }
    if (detail === null) {
      heading.textContent = outcome === "notfound" ? "Entry not found" : "Entry";
      body.replaceChildren(outcome === "loading" ? skeleton(3, "Loading the entry") : outcome === "notfound" ? emptyState({ icon: "knowledge", title: "That entry doesn't exist.", body: "It may have been deleted or moved." }) : alertBox("danger", "Entry unavailable", entryFailedText));
      return;
    }
    const current = detail;
    const { entry } = current;
    heading.textContent = visible(entry.title);
    const facts = factsOf(entry, { nameOf: (personaId) => store.nameOf(personaId), projectName: (projectId) => store.projectNameOf(projectId), taskTitle: (taskId) => store.taskById(taskId)?.title ?? null });
    const hrefOfFact = (label: string): string => (label === "Task" ? routeHref("task", entry.item) : label === "Run" ? routeHref("run", entry.run) : "");
    const allowed = actionsOf(entry, store.can("knowledge.save"));
    const markers = [entry.status === "retired" ? chip("Retired", "idle") : null, entry.stale && entry.status !== "retired" ? chip(staleLabel, "interrupted") : null].filter((part): part is HTMLElement => part !== null);
    const buttons: HTMLElement[] = [];
    if (!retiring) {
      if (allowed.stillRight) buttons.push(button("Still right", () => void stillRight(current), "primary", working));
      if (allowed.restore) buttons.push(button("Restore", () => void restore(), "primary", working));
      if (allowed.edit) {
        const edit = button("Edit", () => {
          window.location.hash = routeHref("entryedit", entry.id);
        }, allowed.stillRight || allowed.restore ? "" : "primary", working);
        edit.setAttribute("id", "mobile-knowledge-edit");
        buttons.push(edit);
      }
      if (allowed.retire) buttons.push(button("Retire", () => {
        retiring = true;
        render();
        reasonInput.focus({ preventScroll: true });
      }, "quiet", working));
      if (allowed.remove) buttons.push(button("Delete", () => void remove(current), "quiet-danger", working));
    }
    const text = markdownBody(entry.text, "record-body md", { link: webLinks });
    body.replaceChildren(
      ...[
        markers.length === 0 ? null : h("p", { class: "chips" }, ...markers),
        text,
        h("dl", { class: "mobile-facts" }, ...facts.flatMap((fact) => [h("dt", {}, fact.label), h("dd", {}, fact.time === undefined ? (hrefOfFact(fact.label) === "" ? bdi(visible(fact.text)) : h("a", { href: hrefOfFact(fact.label) }, bdi(visible(fact.text)))) : h("time", { datetime: fact.time }, dateTime(fact.time)))])),
        retiring ? retireForm() : null,
        buttons.length === 0 ? null : h("div", { class: "mobile-decide" }, ...buttons),
        historyNode(current, store, changes.view()),
        problem === "" || retiring ? null : h("p", { class: "field-error", role: "alert" }, problem),
      ].filter((part): part is HTMLElement => part !== null),
    );
  }

  void reload();
  return {
    node,
    render,
    stop() {
      closed = true;
    },
  };
}
