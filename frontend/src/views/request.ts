import { ApiError, decideApproval, messageOf, type Approval, type ApprovalDecision, type ApprovalKeep, type Run } from "../api.ts";
import { h } from "../dom.ts";
import { unconfirmedCards } from "../confirmmodel.ts";
import { askTitle, everyField, expiresIn, visible } from "../format.ts";
import { onceKey } from "../idempotency.ts";
import { needKeyOf } from "../notifymodel.ts";
import type { Store } from "../store.ts";
import { settle } from "./confirmdialog.ts";
import { heldBy, holdsLine } from "./holdsup.ts";
import { shellNodes } from "./shared.ts";
import { approvalLabel } from "../needlabel.ts";
import { snoozeButton } from "./snooze.ts";
import { toast } from "./ui.ts";

type Names = (personaId: string) => string;

function failure(error: unknown): string {
  if (error instanceof ApiError && error.code === "approval_closed") return "This request was already closed. Nothing was sent.";
  return `Not sent. ${messageOf(error)}`;
}

function shellCommandOf(approval: Approval): string | null {
  if (approval.tool !== "Bash") return null;
  try {
    const parsed: unknown = JSON.parse(approval.input);
    const command = typeof parsed === "object" && parsed !== null ? (parsed as Record<string, unknown>).command : undefined;
    return typeof command === "string" ? command : null;
  } catch {
    return null;
  }
}

function commandNodes(approval: Approval): (Node | string)[] {
  const text = everyField(approval.input);
  const command = shellCommandOf(approval);
  if (command === null) return [text];
  const shown = visible(command);
  const multiline = shown.includes("\n");
  const lead = multiline ? "command:\n" : "command: ";
  const value = multiline ? shown.replace(/^/gm, "  ") : shown;
  const at = text.indexOf(lead + value);
  if (at < 0) return [text];
  const from = at + lead.length;
  return [text.slice(0, from), ...shellNodes(value), text.slice(from + value.length)];
}

let made = 0;

function onSingleClick(button: HTMLButtonElement, run: () => void) {
  button.addEventListener("click", (event) => {
    if ((event as MouseEvent).detail <= 1) run();
  });
}

export function requestCard(run: Run, approval: Approval, nameOf: Names, onDecided: () => void = () => {}, store?: Store, snoozing = false): HTMLElement {
  const name = nameOf(run.persona_id);
  const key = `${approval.id}-${++made}`;
  const noteId = `note-${key}`;
  const note = h("textarea", { id: noteId, rows: 2, maxlength: 500, autocomplete: "off" });
  const problem = h("p", { class: "field-error", role: "alert", hidden: true });
  const allow = h("button", { type: "button", class: "primary" }, "Allow once");
  const forTask = approval.keeps.includes("task") ? h("button", { type: "button" }, "Allow for this task") : null;
  const always = approval.keeps.includes("always") ? h("button", { type: "button", class: "quiet-warning" }, "Always allow") : null;
  const deny = h("button", { type: "button", class: "quiet-danger" }, "Deny");
  const buttons = [allow, forTask, always, deny].filter((button) => button !== null);
  const snooze = snoozing && store !== undefined && unconfirmedCards([{ approval }], store.openConfirmations).length === 1 ? snoozeButton(needKeyOf.approval(approval.id), { now: () => store.now(), place: "request", about: () => approvalLabel(name, approval), snoozed: onDecided }) : null;
  const send = sender(approval, buttons, problem, onDecided, store);
  const decide = (from: HTMLButtonElement, decision: "allow" | "deny", keep?: ApprovalKeep) =>
    send({ from, decision, keep, note: note.value.trim(), said: decision === "deny" ? `Denied for ${name}.` : allowedText(keep, name) });
  onSingleClick(allow, () => void decide(allow, "allow"));
  if (forTask !== null) onSingleClick(forTask, () => void decide(forTask, "allow", "task"));
  if (always !== null) onSingleClick(always, () => void decide(always, "allow", "always"));
  onSingleClick(deny, () => void decide(deny, "deny"));

  const command = h("pre", { class: "command", tabindex: 0, "aria-label": "What it will do" }, ...commandNodes(approval));
  const cue = h("p", { class: "scroll-cue", hidden: true }, "More below. Scroll the box to read all of it.");
  const syncCue = () => {
    cue.hidden = !(command.scrollHeight > command.clientHeight + 1 && command.scrollTop + command.clientHeight < command.scrollHeight - 1);
  };
  command.addEventListener("scroll", syncCue);
  if (typeof ResizeObserver !== "undefined") new ResizeObserver(syncCue).observe(command);
  if (typeof requestAnimationFrame !== "undefined") requestAnimationFrame(syncCue);

  const holds = store === undefined ? null : holdsLine(store, heldBy(store, run.persona_id, store.taskOfRun(run.id)?.id ?? ""));
  return h(
    "article",
    { class: "request", "aria-labelledby": `title-${key}`, "data-approval": approval.id },
    h("header", { class: "request-head" }, h("h3", { id: `title-${key}` }, askTitle(name, approval.tool, approval.input))),
    holds,
    command,
    cue,
    h("p", { class: "request-reason" }, reasonLine(approval)),
    h(
      "p",
      { class: "request-meta" },
      h("span", { "data-expires": approval.expires_at }, expiresIn(approval.expires_at, Date.now())),
      ", then it is denied. ",
      h("span", { class: "hash", title: approval.hash }, `Hash ${approval.hash.slice(0, 12)}`),
    ),
    h("label", { class: "field-label", for: noteId }, `Note for ${name} (optional)`),
    note,
    problem,
    h("div", { class: "actions" }, allow, forTask, always, snooze, deny),
    keepHint(approval),
  );
}

type Send = { from: HTMLButtonElement; decision: "allow" | "deny"; note: string; keep?: ApprovalKeep; said: string };

function sameButton(approvalId: string, from: HTMLButtonElement): HTMLElement | null {
  if (from.isConnected) return from;
  const card = [...document.querySelectorAll<HTMLElement>("[data-approval]")].find((node) => node.isConnected && node.getAttribute("data-approval") === approvalId);
  return [...(card?.querySelectorAll<HTMLElement>("button") ?? [])].find((button) => button.textContent === from.textContent) ?? null;
}

export const waitsInInbox = "This request waits for your confirmation in the Inbox.";

function sender(approval: Approval, buttons: HTMLButtonElement[], problem: HTMLElement, onDecided: () => void, store: Store | undefined) {
  const attempt = onceKey();
  return async ({ from, decision, note, keep, said }: Send) => {
    for (const button of buttons) button.disabled = true;
    problem.hidden = true;
    try {
      const body: ApprovalDecision = { approval_id: approval.id, decision, note, ...(keep === undefined ? {} : { keep }) };
      const pending = decideApproval(body, attempt.for(JSON.stringify(body)));
      const outcome = store === undefined ? await pending.then((sent) => (sent.kind === "done" ? ({ kind: "done" } as const) : ({ kind: "left" } as const))) : await settle(pending, store, () => sameButton(approval.id, from), attempt);
      if (outcome.kind === "done") {
        attempt.done();
        toast(said);
        onDecided();
        return;
      }
      if (outcome.kind === "left") toast(waitsInInbox, { tone: "info" });
      if (outcome.kind === "failed") {
        problem.textContent = outcome.reason;
        problem.hidden = false;
      }
      for (const button of buttons) button.disabled = false;
    } catch (error) {
      problem.textContent = failure(error);
      problem.hidden = false;
      for (const button of buttons) button.disabled = false;
    }
  };
}

function allowedText(keep: ApprovalKeep | undefined, name: string): string {
  switch (keep) {
    case "task":
      return `Allowed for the rest of this task for ${name}.`;
    case "always":
      return `Always allowed in this repository for ${name}.`;
  }
  return `Allowed once for ${name}.`;
}

function keepHint(approval: Approval): HTMLElement | null {
  if (approval.keeps.length === 0) return null;
  const rules = approval.rules.flatMap((rule, at) => [...(at === 0 ? [] : [", "]), h("code", { class: "mono" }, visible(rule))]);
  const lines: (Node | string)[][] = [["The rule Claude Code offers: ", ...rules, "."]];
  if (approval.keeps.includes("task")) lines.push(["Allow for this task gives the rule to this task's later runs too, until the task ends."]);
  if (approval.keeps.includes("always")) {
    lines.push(["Always allow has Claude Code write the rule to the repository's ", h("code", { class: "mono" }, ".claude/settings.local.json"), ", so no Claude Code session in it asks again, yours included."]);
  }
  return h("div", { class: "hint" }, ...lines.map((line) => h("p", {}, ...line)));
}

export function refreshExpiries(root: ParentNode) {
  for (const node of root.querySelectorAll<HTMLElement>("[data-expires]")) {
    node.textContent = expiresIn(node.getAttribute("data-expires") ?? "", Date.now());
  }
}

export function reasonLine(approval: Approval): string {
  return `Your Claude settings ask before ${visible(approval.tool)}.`;
}
