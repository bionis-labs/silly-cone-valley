import type { Receipt, Task } from "../api.ts";
import { chip, h, iconChip } from "../dom.ts";
import { gateLabel, shortHash, verdictLabel } from "../format.ts";
import { inRoot } from "../rootsmodel.ts";
import { sectionHead } from "./ui.ts";
import { categoryResultLabel, droppedNote, findingPlace, guardNotes, reviewVerdictLabel, sentence, severityInfo, type SplitReceipts } from "../goalmodel.ts";

export function receiptChip(receipt: Receipt, several = false): HTMLElement {
  const passed = receipt.verdict === "pass";
  return iconChip(passed ? "check" : "close", `${inRoot(gateLabel(receipt.gate), receipt.root, several)}: ${verdictLabel(receipt.verdict)}`, passed ? "ok" : "danger");
}

export function guardNotesBlock(receipts: Receipt[]): HTMLElement | null {
  const notes = guardNotes(receipts);
  if (notes.length === 0) return null;
  return h(
    "div",
    { class: "guard-notes" },
    h("p", { class: "row-meta" }, "The guard noticed this in the commit. It did not stop the work, so judge it yourself:"),
    h("ul", { class: "plain-list" }, ...notes.map((note) => h("li", {}, note))),
  );
}

export function reviewBody(receipt: Receipt, who = "The reviewer"): HTMLElement[] {
  const review = receipt.review;
  if (!review) return [];
  return [
    review.reasoning ? h("div", { class: "reasoning" }, h("h3", {}, `${who}'s reasoning`), h("p", { class: "said" }, review.reasoning)) : null,
    review.categories.length > 0
      ? h(
          "ul",
          { class: "categories" },
          ...review.categories.map((c) => {
            const result = categoryResultLabel(c.result);
            return h(
              "li",
              {},
              h("span", { class: "check" }, h("strong", {}, sentence(c.category)), iconChip(result.icon, result.label, result.tone)),
              c.evidence.length > 0
                ? h("ul", { class: "evidence", "aria-label": `Evidence for ${c.category}` }, ...c.evidence.map((e) => h("li", {}, h("span", { class: "mono" }, findingPlace(e)), e.quote ? h("span", { class: "row-meta" }, ` ${e.quote}`) : null)))
                : null,
            );
          }),
        )
      : null,
    review.findings.length > 0
      ? h(
          "div",
          {},
          h("h3", {}, `${review.findings.length} ${review.findings.length === 1 ? "finding" : "findings"}`),
          h(
            "ol",
            { class: "findings" },
            ...review.findings.map((f) => {
              const severity = severityInfo(f.severity);
              return h(
                "li",
                { class: "finding" },
                h("p", { class: "chips" }, iconChip(severity.icon, severity.label, severity.tone), chip(sentence(f.category), "idle"), h("span", { class: "mono" }, findingPlace(f))),
                h("p", {}, f.text),
                f.fix ? h("p", { class: "row-meta" }, `Suggested fix: ${f.fix}`) : null,
              );
            }),
          ),
        )
      : null,
    droppedNote(review.dropped) ? h("p", { class: "hint" }, droppedNote(review.dropped)) : null,
  ].filter((node) => node !== null);
}

export function reviewSection(split: SplitReceipts, task: Pick<Task, "state">): HTMLElement | null {
  const receipt = split.review;
  const review = receipt?.review;
  if (!receipt || !review) return null;
  const verdict = reviewVerdictLabel(review.verdict);
  return h(
    "section",
    { class: "panel review", "aria-label": "Review" },
    sectionHead("Review").head,
    h("p", { class: "chips" }, iconChip(verdict.icon, verdict.label, verdict.tone), split.reviewIsCurrent ? null : chip(`Of an earlier commit, ${shortHash(receipt.commit)}`, "idle")),
    ...reviewBody(receipt),
    task.state === "changes_requested" ? h("p", { class: "hint" }, "The builder sees these findings in its next prompt.") : null,
    ...split.earlierReviews.map((earlier) => {
      const earlierVerdict = reviewVerdictLabel(earlier.review?.verdict ?? "");
      return h("details", { class: "earlier-review" }, h("summary", {}, `Earlier review of ${shortHash(earlier.commit)}: ${earlierVerdict.label}`), ...reviewBody(earlier));
    }),
  );
}
