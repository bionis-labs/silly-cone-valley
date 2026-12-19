import { ApiError, fetchRecord, fetchRecordDiff, type RecordDetail } from "../api.ts";
import { diffTextOf } from "../changesmodel.ts";
import { chip, h } from "../dom.ts";
import { markdownBody } from "../markdown.ts";
import { routeHref } from "../mobilemodel.ts";
import { authorLabel, recordStatusLabel, recordTypeLabel, titleOf, unreadableText } from "../recordsmodel.ts";
import type { Store } from "../store.ts";
import { changesControl } from "./changescontrol.ts";
import { historyNode } from "./revisionhistory.ts";
import { emptyState, skeleton } from "./ui.ts";

export type MobileRecord = { node: HTMLElement; render: () => void; stop: () => void };

export function createMobileRecord(store: Store, id: string, load: (id: string) => Promise<RecordDetail> = fetchRecord): MobileRecord {
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, "Record");
  const back = h("a", { class: "mobile-back", href: routeHref("records") }, "Back to Records");
  const body = h("div", { class: "mobile-goal-body" }, skeleton(3, "Loading the record"));
  const node = h("section", { class: "mobile-screen mobile-goal", "aria-labelledby": "mobile-title" }, h("div", { class: "mobile-talk-head" }, back, heading), body);
  let detail: RecordDetail | null = null;
  let outcome: "loading" | "failed" | "notfound" = "loading";
  let closed = false;
  const changes = changesControl({
    host: node,
    history: () => detail?.history ?? [],
    async fetch(commit) {
      const raw = await fetchRecordDiff(id, commit);
      return detail === null ? null : diffTextOf(detail.record, raw);
    },
    render: () => render(),
    closed: () => closed,
  });

  load(id).then(
    (loaded) => {
      detail = loaded;
      render();
    },
    (error: unknown) => {
      outcome = error instanceof ApiError && error.status === 404 ? "notfound" : "failed";
      render();
    },
  );

  function render() {
    if (detail === null) {
      heading.textContent = outcome === "notfound" ? "Record not found" : "Record";
      body.replaceChildren(
        outcome === "loading"
          ? skeleton(3, "Loading the record")
          : emptyState({ icon: "records", title: outcome === "notfound" ? "This record is gone." : "The record could not be loaded.", body: outcome === "notfound" ? "It may have been moved or deleted." : "Go back and open it again." }),
      );
      return;
    }
    const { record } = detail;
    heading.textContent = titleOf(record);
    const chips = [chip(recordTypeLabel(record.type), "idle"), record.status === "" ? null : chip(recordStatusLabel(record.status), record.status === "accepted" ? "ok" : "idle")].filter((node): node is HTMLElement => node !== null);
    const parts: (HTMLElement | null)[] = [
      h("p", { class: "chips" }, ...chips, record.author === "" ? "" : h("span", { class: "work-line" }, authorLabel(record.author, (personaId) => store.nameOf(personaId)))),
      record.readable ? markdownBody(detail.body, "record-body md") : h("p", { class: "mobile-note" }, unreadableText),
      detail.editable && store.can("record.edit") ? h("div", { class: "mobile-decide" }, h("button", { type: "button", id: "mobile-record-edit", onclick: () => void (window.location.hash = routeHref("recordedit", id)) }, "Edit record")) : null,
    ];
    parts.push(historyNode(detail, store, changes.view()));
    body.replaceChildren(...parts.filter((node): node is HTMLElement => node !== null));
  }

  return {
    node,
    render,
    stop() {
      closed = true;
    },
  };
}
