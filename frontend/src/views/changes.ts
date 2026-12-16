import { changesCutNote, changesEmptyText, changesLoadingText, changesTitle, type ChangesState } from "../changesmodel.ts";
import { h } from "../dom.ts";
import type { DiffMode, DiffText } from "../redlinemodel.ts";
import { diffContent } from "./diffpanel.ts";

export type ChangesHandlers = { close(): void; retry(): void; choose(mode: DiffMode): void };

export const changesButtonId = (index: number) => `changes-open-${index}`;

export const changesPanelId = "record-changes";

const changesRetryId = "changes-retry";

function body(state: ChangesState, diff: DiffText | null, handlers: ChangesHandlers): (HTMLElement | null)[] {
  if (state.phase === "loading") return [h("p", { class: "empty", role: "status" }, changesLoadingText)];
  if (state.phase === "failed" || diff === null) {
    const retry = h("button", { type: "button", id: changesRetryId }, "Try again");
    retry.addEventListener("click", () => handlers.retry());
    return [h("p", { class: "field-error", role: "alert" }, state.problem), h("div", { class: "actions" }, retry)];
  }
  if (diff.text === "") return [h("p", { class: "hint" }, changesEmptyText)];
  return diffContent({ diff, mode: state.mode, choose: (mode) => handlers.choose(mode), cutNote: changesCutNote });
}

export function changesPanel(state: ChangesState, diff: DiffText | null, handlers: ChangesHandlers): HTMLElement {
  const panel = h(
    "div",
    { class: "record-changes", id: changesPanelId, role: "group", tabindex: -1, "aria-labelledby": "record-changes-title" },
    h("h3", { id: "record-changes-title" }, changesTitle),
    ...body(state, diff, handlers),
  );
  panel.addEventListener("keydown", (event) => {
    if ((event as KeyboardEvent).key === "Escape") {
      event.stopPropagation();
      handlers.close();
    }
  });
  return panel;
}
