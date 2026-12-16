import { bdi, chip, h } from "../dom.ts";
import { hrefOf } from "../router.ts";
import { longAddressLine, noOpenText, sourcesHint, type SourceRow } from "../sourcemodel.ts";

export type SourcesState = { pending: string; problem: { id: string; text: string } | null };

export type SourceHandlers = { open(id: string): void };

export const noSources: SourcesState = { pending: "", problem: null };

export const openButtonId = (index: number) => `source-open-${index}`;

function item(row: SourceRow, index: number, state: SourcesState, handlers: SourceHandlers): HTMLElement {
  const target = row.open;
  const busy = target !== null && state.pending === row.id;
  const failure = state.problem?.id === row.id ? state.problem.text : "";
  const errorId = `source-error-${index}`;
  const open =
    target === null
      ? null
      : h(
          "button",
          { type: "button", class: "source-open", id: openButtonId(index), "aria-label": row.openLabel, "aria-disabled": String(busy), "aria-describedby": failure === "" ? undefined : errorId },
          ...(busy ? ["Opening…"] : ["Open ", target.hostHead === "" ? null : h("span", { class: "host-head" }, bdi(target.hostHead)), h("strong", {}, bdi(target.hostTail))]),
        );
  open?.addEventListener("click", () => {
    if (!busy) handlers.open(row.id);
  });
  return h(
    "li",
    { class: "source", "data-kind": row.kind },
    h("p", { class: "source-head" }, h("span", { class: "mono source-id" }, bdi(row.id)), " ", h("strong", { class: "source-title" }, bdi(row.title)), " ", chip(row.flag, row.flagTone)),
    h("p", { class: "source-address mono" }, bdi(row.address)),
    h("p", { class: "row-meta" }, row.meaning),
    row.record === "" ? null : h("p", { class: "row-meta" }, h("a", { href: hrefOf.record(row.record), "aria-label": `Read the record: ${row.title}` }, "Read the record")),
    row.open === null && row.kind !== "record" ? h("p", { class: "row-meta" }, noOpenText) : null,
    target === null || target.note === "" ? null : h("p", { class: "row-meta" }, target.note),
    target?.long === true ? h("p", { class: "row-meta" }, longAddressLine) : null,
    open === null ? null : h("div", { class: "actions" }, open),
    failure === "" ? null : h("p", { class: "field-error", role: "alert", id: errorId }, failure),
  );
}

export function sourcesSection(rows: SourceRow[], state: SourcesState, handlers: SourceHandlers): HTMLElement | null {
  if (rows.length === 0) return null;
  return h(
    "section",
    { class: "record-sources", "aria-labelledby": "record-sources-title" },
    h("h2", { id: "record-sources-title" }, "Sources"),
    h("p", { class: "hint" }, sourcesHint),
    h("ul", { class: "rows source-list", "aria-label": "Sources" }, ...rows.map((row, index) => item(row, index, state, handlers))),
  );
}
