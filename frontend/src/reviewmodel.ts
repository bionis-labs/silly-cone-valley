import type { Consult, ReviewChoice } from "./events.ts";
import { gateLabel } from "./format.ts";
import { factsOfRole } from "./profilemodel.ts";

export type ReviewLevel = "none" | "light" | "full";

export const reviewLevels: readonly { id: ReviewLevel; label: string; meaning: string }[] = [
  { id: "none", label: "None", meaning: "No reviewer reads this task. It is verified when the guard and the checklist pass." },
  { id: "light", label: "Light", meaning: "One reviewer reads the change once and asks for changes only for a blocker or a major problem." },
  { id: "full", label: "Full", meaning: "A reviewer reads the change against every category and can send it back for any finding." },
];

export function levelOf(choice: Pick<ReviewChoice, "level"> | undefined): ReviewLevel {
  return choice?.level === "none" || choice?.level === "light" ? choice.level : "full";
}

export const meaningOf = (level: ReviewLevel): string => reviewLevels.find((entry) => entry.id === level)?.meaning ?? "";

const labelOf = (level: ReviewLevel): string => reviewLevels.find((entry) => entry.id === level)?.label ?? "";

export const levelWord = (level: ReviewLevel): string => (level === "none" ? "No review" : `${labelOf(level)} review`);

const chosenBy: Record<string, string> = {
  host: "chosen by the host",
  builder: "raised by the builder",
  engine: "raised by the engine",
  owner: "set by you",
};

export type ChoiceLine = { summary: string; reason: string };

export function choiceLine(choice: ReviewChoice | undefined): ChoiceLine {
  const level = levelOf(choice);
  const who = choice === undefined ? undefined : chosenBy[choice.by];
  return { summary: who === undefined ? levelWord(level) : `${levelWord(level)}, ${who}`, reason: choice?.reason ?? "" };
}

export type Picks = ReadonlyMap<string, ReviewLevel>;

export const noPicks: Picks = new Map();

export function withPick(picks: Picks, key: string, level: ReviewLevel, planned: ReviewLevel): Picks {
  const next = new Map(picks);
  if (level === planned) next.delete(key);
  else next.set(key, level);
  return next;
}

export const pickedLevel = (item: { key: string; review?: ReviewChoice }, picks: Picks): ReviewLevel => picks.get(item.key) ?? levelOf(item.review);

export function reviewsToSend(items: readonly { key: string }[], picks: Picks): Record<string, ReviewLevel> | undefined {
  const sent = Object.fromEntries(items.filter((item) => picks.has(item.key)).map((item) => [item.key, picks.get(item.key)!]));
  return Object.keys(sent).length === 0 ? undefined : sent;
}

export function stopsHold(before: Picks, after: Picks): boolean {
  return before.size !== after.size || [...after].some(([key, level]) => before.get(key) !== level);
}

const closedStates = new Set(["verified", "done", "cancelled"]);

export const canSetReview = (task: { state: string }): boolean => !closedStates.has(task.state);

export function savedLine(level: ReviewLevel): string {
  return level === "none" ? "Review set to none. No reviewer will read this task." : `Review set to ${level}.`;
}

const consultPrefix = "consult-";

export const consultTitle = (role: string): string => `${factsOfRole(role).title} consult`;

export const consultRoleOf = (gate: string): string | undefined => (gate.startsWith(consultPrefix) ? gate.slice(consultPrefix.length) : undefined);

export function checkWord(gate: string): string {
  const role = consultRoleOf(gate);
  return role === undefined ? gateLabel(gate).toLowerCase() : consultTitle(role);
}

export type ConsultState = "approved" | "changes" | "waiting";

type ConsultReceipt = { gate: string; verdict: string; commit: string };

type StateWords = { label: string; tone: "ok" | "danger" | "idle"; note: string };

export type ConsultLine<R extends ConsultReceipt> = { role: string; title: string; ask: string; state: ConsultState; receipt: R | undefined } & StateWords;

const stateWords: Record<ConsultState, StateWords> = {
  approved: { label: "Approved", tone: "ok", note: "It is not asked again on this task." },
  changes: { label: "Asked for changes", tone: "danger", note: "The builder sees its findings in the next prompt." },
  waiting: { label: "Not read yet", tone: "idle", note: "It reads the work after the review passes." },
};

export function consultLines<R extends ConsultReceipt>(consults: readonly Consult[] | undefined, receipts: readonly R[], commit: string): ConsultLine<R>[] {
  return (consults ?? []).map(({ role, ask }) => {
    const own = receipts.filter((r) => r.gate === consultPrefix + role);
    const approved = own.find((r) => r.verdict === "pass");
    const latest = own.at(-1);
    const state: ConsultState = approved !== undefined ? "approved" : latest !== undefined && latest.verdict !== "pass" && latest.commit === commit ? "changes" : "waiting";
    return { role, title: consultTitle(role), ask, state, ...stateWords[state], receipt: approved ?? latest };
  });
}

const consultTitles = (consults: readonly Consult[]): string => consults.map(({ role }) => factsOfRole(role).title).join(", ");

function consultChange(change: { by: string; consults?: Consult[] }): string {
  const consults = change.consults ?? [];
  if (change.by === "builder") return `The builder asked for a consult. Consults: ${consultTitles(consults)}`;
  if (change.by === "owner") return consults.length === 0 ? "You removed the consults" : `You set the consults: ${consultTitles(consults)}`;
  return consults.length === 0 ? "The task has no consults" : `Consults: ${consultTitles(consults)}`;
}

export function changeLine(change: { from?: string; to: string; by: string; reason: string; consults?: Consult[] }): string {
  if (change.from !== undefined && change.from === change.to) return consultChange(change);
  const to = levelOf({ level: change.to });
  const reason = change.reason === "" ? "" : `: ${change.reason}`;
  switch (change.by) {
    case "owner":
      return `You set the review to ${to}${reason}`;
    case "builder":
      return `The builder raised the review to ${to}${reason}`;
    case "engine":
      return `The engine raised the review to ${to}${reason}`;
    default:
      return `The review is ${to}${reason}`;
  }
}

export const verifiedLine = (level: string | undefined): string => (level === "none" ? "Verified without a review" : "All checks passed");

export const maxConsultAsk = 200;

const everyRole = ["architect", "builder", "researcher", "pm", "qa", "legal", "growth", "devops", "ux"];

const ownRole = (task: { role: string }): string => task.role || "builder";

export const takesConsults = (task: { kind: string; state: string }): boolean => task.kind !== "research" && canSetReview(task);

export function consultChoices(task: { role: string; kind: string; review?: ReviewChoice }): string[] {
  if (task.kind === "research") return [];
  const taken = (task.review?.consults ?? []).map((consult) => consult.role);
  return everyRole.filter((role) => role !== ownRole(task) && !taken.includes(role));
}

export const askLength = (text: string): number => [...text.trim()].length;

export const askCountText = (text: string): string => `${askLength(text)} of ${maxConsultAsk}`;

export function askProblem(text: string): string {
  const length = askLength(text);
  if (length === 0) return "Write the question the consult answers.";
  if (length > maxConsultAsk) return `The question is ${length - maxConsultAsk} characters too long. It takes ${maxConsultAsk}.`;
  if (/[\p{Cc}\p{Zl}\p{Zp}]/u.test(text.trim())) return "The question must be on one line.";
  return "";
}

export const consultNote = (task: { kind: string; role: string }): string =>
  task.kind === "research"
    ? "A research task has no consults."
    : `Another role reads the work once after the review and answers one question. Not ${factsOfRole(ownRole(task)).title}, the task's own role.`;

export const consultsWith = (current: readonly Consult[] | undefined, role: string, ask: string): Consult[] => [...(current ?? []), { role, ask: ask.trim() }];

export const consultsWithout = (current: readonly Consult[] | undefined, role: string): Consult[] => (current ?? []).filter((consult) => consult.role !== role);

export const consultAddedLine = (role: string): string => `${consultTitle(role)} added.`;

export const consultRemovedLine = (role: string): string => `${consultTitle(role)} removed.`;

export const consultAddedNote = (role: string): string => `${consultTitle(role)}: it reads the work after the review.`;
