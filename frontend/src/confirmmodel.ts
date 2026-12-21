import { clockTime, visible } from "./format.ts";

export type ConfirmationState = "open" | "allowed" | "denied" | "closed";
export type ConfirmationOutcome = "" | "ok" | "failed" | "closed";
export type Confirmation = {
  id: string;
  command: string;
  text: string;
  personaId: string;
  approvalId: string;
  requestedAt: string;
  state: ConfirmationState;
  decidedAt: string;
  outcome: ConfirmationOutcome;
  reason: string;
  finishedAt: string;
  goalId: string;
  taskId: string;
};
export type ConfirmationList = { asOfSeq: number; open: Confirmation[]; recent: Confirmation[] };
export type Split = { sentence: string; request: string | null };
export type Piece = { text: string; rtl: boolean };
export type Decision = "allow" | "deny";

export const ALLOW_HINT = "Scroll to the end of the request to allow it";
export const END_MARK = "End of the request";

type Raw = Record<string, unknown>;

const states: readonly ConfirmationState[] = ["open", "allowed", "denied", "closed"];
const outcomes: readonly ConfirmationOutcome[] = ["", "ok", "failed", "closed"];

const isRecord = (value: unknown): value is Raw => typeof value === "object" && value !== null && !Array.isArray(value);
const text = (value: unknown): string => (typeof value === "string" ? value : "");

export function parseConfirmation(raw: unknown): Confirmation | null {
  if (!isRecord(raw) || text(raw.id) === "" || text(raw.command) === "") return null;
  const state = states.find((candidate) => candidate === raw.state);
  if (state === undefined) return null;
  return {
    id: text(raw.id),
    command: text(raw.command),
    text: text(raw.text),
    personaId: text(raw.persona_id),
    approvalId: text(raw.approval_id),
    requestedAt: text(raw.requested_at),
    state,
    decidedAt: text(raw.decided_at),
    outcome: outcomes.find((candidate) => candidate === raw.outcome) ?? "",
    reason: text(raw.reason),
    finishedAt: text(raw.finished_at),
    goalId: text(raw.goal_id),
    taskId: text(raw.task_id),
  };
}

const confirmationsOf = (raw: unknown): Confirmation[] => (Array.isArray(raw) ? raw.map(parseConfirmation).filter((confirmation): confirmation is Confirmation => confirmation !== null) : []);

export function parseConfirmationList(raw: unknown): ConfirmationList | null {
  if (!isRecord(raw) || typeof raw.as_of_seq !== "number") return null;
  return { asOfSeq: raw.as_of_seq, open: confirmationsOf(raw.open), recent: confirmationsOf(raw.recent) };
}

export function parseRequired(raw: unknown): Confirmation | null {
  return isRecord(raw) && raw.code === "confirmation_required" ? parseConfirmation(raw.confirmation) : null;
}

const at = (iso: string): number => Date.parse(iso) || 0;

export function orderConfirmations(list: readonly Confirmation[]): Confirmation[] {
  return [...list].sort((a, b) => at(a.requestedAt) - at(b.requestedAt) || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));
}

export function splitText(full: string): Split {
  const cut = full.indexOf("\n");
  if (cut < 0) return { sentence: full, request: null };
  return { sentence: full.slice(0, cut), request: full.slice(cut + 1) };
}

const NO_BREAK_SPACE = "\u00a0";

export const grouped = (count: number): string => String(count).replace(/\B(?=(\d{3})+(?!\d))/g, NO_BREAK_SPACE);

export function sizeLabel(request: string): string {
  let characters = 0;
  for (const _ of request) characters += 1;
  const lines = request.split("\n").length;
  return `${grouped(characters)} ${characters === 1 ? "character" : "characters"}, ${grouped(lines)} ${lines === 1 ? "line" : "lines"}`;
}

const rtlScripts = "Hebrew|Arabic|Syriac|Thaana|Nko|Samaritan|Mandaic|Adlam|Hanifi_Rohingya";
const rtlChar = `[${rtlScripts.split("|").map((script) => `\\p{Script=${script}}`).join("")}]`;
const rtlRun = new RegExp(`${rtlChar}+(?: +${rtlChar}+)*`, "gu");

export function rtlRuns(value: string): Piece[] {
  const runs: Piece[] = [];
  let from = 0;
  for (const match of value.matchAll(rtlRun)) {
    if (match.index > from) runs.push({ text: value.slice(from, match.index), rtl: false });
    runs.push({ text: match[0], rtl: true });
    from = match.index + match[0].length;
  }
  if (from < value.length) runs.push({ text: value.slice(from), rtl: false });
  return runs;
}

export function headerTime(confirmation: Confirmation, now: number): string {
  return confirmation.requestedAt === "" ? "" : clockTime(confirmation.requestedAt, now);
}

export function settledLine(confirmation: Confirmation): string {
  const reason = visible(confirmation.reason).trim();
  switch (confirmation.state) {
    case "open":
      return "";
    case "denied":
      return "Denied";
    case "closed":
      return reason === "" ? "Closed" : `Closed: ${reason}`;
    case "allowed":
      if (confirmation.outcome === "ok") return "Allowed and it ran";
      if (confirmation.outcome === "failed") return reason === "" ? "Allowed, but it did not run" : `Failed: ${reason}`;
      return "Allowed, running now";
  }
}

export const decidedWords = (decision: Decision): string => (decision === "allow" ? "Allowed." : "Denied.");

export const allowed = (confirmation: Confirmation): Confirmation => ({ ...confirmation, state: "allowed", outcome: "ok" });

export const denied = (confirmation: Confirmation): Confirmation => ({ ...confirmation, state: "denied" });

export const openOf = (list: ConfirmationList | null, personaId: string): Confirmation[] => orderConfirmations((list?.open ?? []).filter((confirmation) => confirmation.state === "open" && confirmation.personaId === personaId));

export const standalone = (open: readonly Confirmation[]): Confirmation[] => open.filter((confirmation) => confirmation.approvalId !== "" || (confirmation.command !== "goal.ship" && confirmation.command !== "task.approve"));

export function unconfirmedCards<T extends { approval: { id: string } }>(cards: readonly T[], open: readonly Confirmation[]): T[] {
  const confirming = new Set(open.filter((confirmation) => confirmation.state === "open" && confirmation.approvalId !== "").map((confirmation) => confirmation.approvalId));
  return cards.filter(({ approval }) => !confirming.has(approval.id));
}
