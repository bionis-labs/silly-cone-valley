import type { Receipt } from "../api.ts";
import { chip, h } from "../dom.ts";
import { gateLabel, verdictLabel } from "../format.ts";
import { inRoot } from "../rootsmodel.ts";

export function receiptRow(receipt: Receipt, several: boolean): HTMLElement {
  const summary = receipt.evidence.map((e) => e.summary).filter((text) => text !== "").join("\n");
  const notes = receipt.evidence.flatMap((e) => e.notes);
  const title = inRoot(gateLabel(receipt.gate), receipt.root, several);
  return h(
    "li",
    { class: "check" },
    h("strong", {}, title),
    chip(verdictLabel(receipt.verdict), receipt.verdict === "pass" ? "ok" : "danger"),
    summary ? h("pre", { class: "command small", tabindex: 0, "aria-label": `Output of ${title}` }, summary) : null,
    notes.length > 0 ? h("ul", { class: "plain-list", "aria-label": "Notes for the reviewer" }, ...notes.map((note) => h("li", {}, note))) : null,
  );
}

export const needsReading = (receipts: Receipt[]): boolean => receipts.some((receipt) => receipt.verdict !== "pass" || receipt.evidence.some((e) => e.notes.length > 0));

export const checksList = (receipts: Receipt[], several: boolean): HTMLElement => h("ul", { class: "checks" }, ...receipts.map((receipt) => receiptRow(receipt, several)));
