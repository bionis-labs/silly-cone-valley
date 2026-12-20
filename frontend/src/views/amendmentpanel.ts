import { approveAmendment, rejectAmendment, stopAutoApproval, type Goal } from "../api.ts";
import { amendmentHeading, amendmentLines, amendmentSummary } from "../amendmentmodel.ts";
import { chip, h } from "../dom.ts";
import { amendmentHeldUntil } from "../holdmodel.ts";
import { holdCountdown } from "./shared.ts";

export type AmendmentControls = {
  act: (label: string, work: () => Promise<unknown>, done: string, classes: string, id: string) => HTMLButtonElement;
  panelClass: string;
  noteClass: string;
};

const marks = { add: "Add", drop: "Drop", brief: "New brief" } as const;

export function amendmentPanel(goal: Goal, controls: AmendmentControls): HTMLElement | null {
  const amendment = goal.amendment;
  if (!amendment) return null;
  const until = amendmentHeldUntil(goal);
  const lines = amendmentLines(amendment);
  return h(
    "section",
    { class: controls.panelClass, "aria-labelledby": "goal-amendment-title", id: "goal-amendment" },
    h("h2", { id: "goal-amendment-title" }, amendmentHeading(until !== null)),
    h("p", { class: controls.noteClass }, amendment.reason, ". ", amendmentSummary(amendment), "."),
    h("ul", { class: "plain-list amendment-lines" }, ...lines.map((line) => h("li", { "data-kind": line.kind }, chip(marks[line.kind], line.kind === "drop" ? "idle" : "live"), " ", line.text))),
    until === null ? null : h("p", { class: "hold-time" }, holdCountdown(until, "apply")),
    h(
      "div",
      { class: "actions" },
      until === null ? null : controls.act("Stop", () => stopAutoApproval(goal.id), "Auto-approval stopped. The change waits for you.", "", "goal-amendment-stop"),
      controls.act(until === null ? "Approve change" : "Approve now", () => approveAmendment(goal.id), "The change was applied.", until === null ? "primary" : "", "goal-amendment-approve"),
      controls.act("Reject change", () => rejectAmendment(goal.id, ""), "The change was rejected.", "quiet-danger", "goal-amendment-reject"),
    ),
  );
}
