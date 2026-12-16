import { clockTime } from "./format.ts";
import { shownName } from "./floordoing.ts";

export type AskKind = "question" | "plan";
export type AskState = "open" | "answered" | "dismissed" | "withdrawn";
export type AskedIn = "conversation" | "task" | "research" | "planning" | "review" | "room";
export type AskOption = { label: string; description: string; preview: string };
export type AskQuestion = { header: string; question: string; options: AskOption[]; recommended: string[]; multi: boolean };
export type AskPick = { picked: string[]; other: string };
export type Verdict = "approve" | "send_back";
export type AskAnswer = { answers: AskPick[]; verdict: Verdict | ""; note: string; at: string; by: string };
export type AskBody = { kind: "question"; questions: AskQuestion[] } | { kind: "plan"; title: string; plan: string };
export type AskWaits = "" | "free" | "hire";
export type AskBusy = { name: string; doing: string; project: string };
export type AskColleague = { role: string; handedTo: string; waits: AskWaits; busy: AskBusy[] };
export type Ask = {
  id: string;
  personaId: string;
  runId: string;
  taskId: string;
  goalId: string;
  roomId: string;
  askedIn: AskedIn;
  body: AskBody;
  why: string;
  blocking: boolean;
  decideBy: string | null;
  askedAt: string;
  state: AskState;
  answer: AskAnswer | null;
  withdrawnReason: string;
  colleague: AskColleague | null;
};
export type AskList = { asOfSeq: number; open: Ask[]; recent: Ask[] };
export type AskCard = { id: string; kind: AskKind; title: string; state: AskState; to: string; from: string };

export const OTHER_LIMIT = 4000;
export const NOTE_LIMIT = 4000;
const LINE_LIMIT = 60;
const OUTCOME_LIMIT = 80;

const askedPlaces: readonly AskedIn[] = ["conversation", "task", "research", "planning", "review", "room"];
const states: readonly AskState[] = ["open", "answered", "dismissed", "withdrawn"];

type Raw = Record<string, unknown>;

const isRecord = (value: unknown): value is Raw => typeof value === "object" && value !== null && !Array.isArray(value);
const text = (value: unknown): string => (typeof value === "string" ? value : "");
const strings = (value: unknown): string[] => (Array.isArray(value) ? value.filter((item): item is string => typeof item === "string") : []);

function optionOf(raw: unknown): AskOption | null {
  if (!isRecord(raw) || text(raw.label) === "") return null;
  return { label: text(raw.label), description: text(raw.description), preview: text(raw.preview) };
}

function questionOf(raw: unknown): AskQuestion | null {
  if (!isRecord(raw) || !Array.isArray(raw.options)) return null;
  const options = raw.options.map(optionOf);
  if (text(raw.question) === "" || options.length === 0 || options.some((option) => option === null)) return null;
  return { header: text(raw.header), question: text(raw.question), options: options as AskOption[], recommended: strings(raw.recommended), multi: raw.multi_select === true };
}

function bodyOf(kind: unknown, raw: unknown): AskBody | null {
  if (!isRecord(raw)) return null;
  if (kind === "plan") return typeof raw.title === "string" && typeof raw.plan === "string" ? { kind: "plan", title: raw.title, plan: raw.plan } : null;
  if (kind !== "question" || !Array.isArray(raw.questions) || raw.questions.length === 0) return null;
  const questions = raw.questions.map(questionOf);
  return questions.some((question) => question === null) ? null : { kind: "question", questions: questions as AskQuestion[] };
}

function answerOf(raw: unknown): AskAnswer | null {
  if (!isRecord(raw)) return null;
  const answers = Array.isArray(raw.answers) ? raw.answers.filter(isRecord).map((pick) => ({ picked: strings(pick.picked), other: text(pick.other) })) : [];
  const verdict = raw.verdict === "approve" || raw.verdict === "send_back" ? raw.verdict : "";
  return { answers, verdict, note: text(raw.note), at: text(raw.at), by: text(raw.by) };
}

function colleagueOf(raw: unknown): AskColleague | null {
  if (!isRecord(raw) || text(raw.role) === "") return null;
  const busy = Array.isArray(raw.busy) ? raw.busy.filter(isRecord).map((one) => ({ name: text(one.name), doing: text(one.doing), project: text(one.project) })) : [];
  return { role: text(raw.role), handedTo: text(raw.handed_to), waits: raw.waits === "free" || raw.waits === "hire" ? raw.waits : "", busy };
}

export function parseAsk(raw: unknown): Ask | null {
  if (!isRecord(raw) || text(raw.id) === "" || text(raw.persona_id) === "") return null;
  const body = bodyOf(raw.kind, raw.body);
  const state = states.find((candidate) => candidate === raw.state);
  if (body === null || state === undefined) return null;
  return {
    id: text(raw.id),
    personaId: text(raw.persona_id),
    runId: text(raw.run_id),
    taskId: text(raw.task_id),
    goalId: text(raw.goal_id),
    roomId: text(raw.room_id),
    askedIn: askedPlaces.find((place) => place === raw.asked_in) ?? "conversation",
    body,
    why: text(raw.why),
    blocking: raw.blocking === true,
    decideBy: typeof raw.decide_by === "string" && raw.decide_by !== "" ? raw.decide_by : null,
    askedAt: text(raw.asked_at),
    state,
    answer: answerOf(raw.answer),
    withdrawnReason: text(raw.withdrawn_reason),
    colleague: colleagueOf(raw.colleague),
  };
}

const asksOf = (raw: unknown): Ask[] => (Array.isArray(raw) ? raw.map(parseAsk).filter((ask): ask is Ask => ask !== null) : []);

export function parseAskList(raw: unknown): AskList | null {
  if (!isRecord(raw) || typeof raw.as_of_seq !== "number") return null;
  return { asOfSeq: raw.as_of_seq, open: [...asksOf(raw.open), ...asksOf(raw.past_deadline)], recent: asksOf(raw.recent) };
}

export function parseAskCard(raw: unknown): AskCard | null {
  if (!isRecord(raw) || text(raw.id) === "" || (raw.kind !== "question" && raw.kind !== "plan")) return null;
  return { id: text(raw.id), kind: raw.kind, title: text(raw.title), state: states.find((candidate) => candidate === raw.state) ?? "open", to: text(raw.to), from: text(raw.from) };
}

const at = (iso: string): number => Date.parse(iso) || 0;

export const isPastDeadline = (ask: Ask, now: number): boolean => ask.decideBy !== null && at(ask.decideBy) <= now;

export const isWaiting = (ask: Ask, now: number): boolean => ask.state === "open" && !isPastDeadline(ask, now);

export const forOwner = (ask: Pick<Ask, "colleague">): boolean => ask.colleague === null || ask.colleague.waits === "hire";

const colleagues: Record<string, string> = { host: "the host", architect: "an architect", pm: "a PM", qa: "a QA engineer", legal: "a lawyer", growth: "a growth lead", devops: "a devops engineer", ux: "a UX designer" };

export const colleagueWord = (role: string): string => colleagues[role] ?? `a ${role}`;

export type Names = (personaId: string) => string;

const ids: Names = (id) => id;

export function colleagueStatus(colleague: AskColleague, nameOf: Names = ids): string {
  if (colleague.handedTo !== "") return `Waiting for ${nameOf(colleague.handedTo)}'s answer`;
  if (colleague.waits === "hire") return `Waiting for you to hire ${colleagueWord(colleague.role)}`;
  return busyLine(colleague.busy) ?? `Waiting for ${colleagueWord(colleague.role)} to be free`;
}

const BUSY_NAME_LIMIT = 40;

function busyLine(busy: readonly AskBusy[]): string | null {
  const named = busy.filter((one) => one.name.trim() !== "");
  if (named.length === 0) return null;
  const [first] = named;
  if (named.length === 1) {
    const doing = shownName(first.doing, BUSY_NAME_LIMIT);
    const project = shownName(first.project, BUSY_NAME_LIMIT);
    const on = doing === "" ? "busy" : project === "" ? `on ${doing}` : `on ${doing} in ${project}`;
    return `Waiting for ${shownName(first.name, BUSY_NAME_LIMIT)}, who is ${on}`;
  }
  const shown = named.slice(0, 2).map((one) => shownName(one.name, BUSY_NAME_LIMIT));
  const rest = named.length - shown.length;
  return `Waiting for ${rest === 0 ? shown.join(" and ") : `${shown.join(", ")} and ${rest} more`}, who are busy`;
}

export function orderAsks(asks: readonly Ask[]): Ask[] {
  return [...asks].sort((a, b) => Number(b.blocking) - Number(a.blocking) || at(a.askedAt) - at(b.askedAt) || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));
}

export type AskGroup = { personaId: string; asks: Ask[] };

export function groupByPersona(asks: readonly Ask[]): AskGroup[] {
  const groups = new Map<string, Ask[]>();
  for (const ask of orderAsks(asks)) groups.set(ask.personaId, [...(groups.get(ask.personaId) ?? []), ask]);
  return [...groups].map(([personaId, mine]) => ({ personaId, asks: mine }));
}

export const groupLabel = (name: string, count: number): string => `${name}, ${count} open`;

export const titleOf = (ask: Pick<Ask, "body">): string => (ask.body.kind === "plan" ? ask.body.title : ask.body.questions[0].header || ask.body.questions[0].question);

export type ItemDraft = { picked: string[]; other: boolean; otherText: string };
export type AskDraft = { items: ItemDraft[]; note: string };

export function initialDraft(ask: Ask): AskDraft {
  if (ask.body.kind === "plan") return { items: [], note: "" };
  return {
    items: ask.body.questions.map((question) => {
      const labels = question.options.map((option) => option.label);
      const recommended = question.recommended.filter((label) => labels.includes(label));
      return { picked: question.multi ? recommended : recommended.slice(0, 1), other: false, otherText: "" };
    }),
    note: "",
  };
}

export const OPTION_KEYS = 5;

export function optionKeyIndex(key: string, optionCount: number): number | null {
  const index = key.length === 1 && key >= "1" && key <= String(OPTION_KEYS) ? Number(key) - 1 : -1;
  return index >= 0 && index < optionCount ? index : null;
}

export const keysHint = (optionCount: number, canClose: boolean): string =>
  `${optionCount === 1 ? "1 chooses" : `1 to ${Math.min(optionCount, OPTION_KEYS)} choose`} an option. Enter sends the chosen options; your own words go with Send answer.${canClose ? " Escape closes without answering." : ""}`;

export const isRecommended = (question: AskQuestion, label: string): boolean => question.recommended.includes(label);

export type AnswerPayload = { ask_id: string; answers: AskPick[]; note?: string } | { ask_id: string; verdict: Verdict; note?: string };
export type Checked = { payload: AnswerPayload } | { problem: string; item: number };

const length = (value: string): number => [...value].length;

const named = (question: AskQuestion): string => `“${shownName(question.header || question.question, LINE_LIMIT)}”`;

const withNote = (note: string): { note?: string } => (note.trim() === "" ? {} : { note: note.trim() });

export function checkAnswer(ask: Ask, draft: AskDraft, verdict: Verdict | null = null): Checked {
  if (length(draft.note.trim()) > NOTE_LIMIT) return { problem: `Your note is over ${NOTE_LIMIT} characters.`, item: -1 };
  if (ask.body.kind === "plan") {
    if (verdict === null) return { problem: "Choose Approve plan or Send back.", item: -1 };
    if (verdict === "send_back" && draft.note.trim() === "") return { problem: "Write a note to send the plan back, so they know what to change.", item: -1 };
    return { payload: { ask_id: ask.id, verdict, ...withNote(draft.note) } };
  }
  const answers: AskPick[] = [];
  for (const [index, question] of ask.body.questions.entries()) {
    const item = draft.items[index] ?? { picked: [], other: false, otherText: "" };
    const labels = question.options.map((option) => option.label);
    const picked = item.picked.filter((label) => labels.includes(label));
    const own = item.other ? item.otherText.trim() : "";
    if (item.other && own === "") return { problem: `Write your own answer to ${named(question)}, or choose an option.`, item: index };
    if (length(own) > OTHER_LIMIT) return { problem: `Your answer to ${named(question)} is over ${OTHER_LIMIT} characters.`, item: index };
    if (picked.length === 0 && own === "") return { problem: `Choose an answer to ${named(question)}, or write your own.`, item: index };
    answers.push({ picked: question.multi || own === "" ? picked : [], other: own });
  }
  return { payload: { ask_id: ask.id, answers, ...withNote(draft.note) } };
}

const pickText = (pick: AskPick): string => [...pick.picked, ...(pick.other === "" ? [] : [`“${pick.other}”`])].join(", ");

export function outcomeOf(ask: Ask, name: string, nameOf: Names = ids): string {
  switch (ask.state) {
    case "open":
      if (ask.colleague !== null) return colleagueStatus(ask.colleague, nameOf);
      return ask.blocking ? "Waiting for your answer" : "Not answered yet";
    case "answered": {
      if (ask.body.kind === "plan") return ask.answer?.verdict !== "send_back" ? "Plan approved" : ask.answer.note.trim() === "" ? "Plan sent back" : `Plan sent back: “${shownName(ask.answer.note, OUTCOME_LIMIT)}”`;
      const by = ask.answer?.by ?? "";
      return `${by === "" ? "Answered" : `${nameOf(by)} answered`}: ${shownName((ask.answer?.answers ?? []).map(pickText).join("; "), OUTCOME_LIMIT)}`;
    }
    case "dismissed":
      return "Dismissed";
    case "withdrawn":
      return ask.withdrawnReason.trim() === "" ? `${name} withdrew this` : `${name} withdrew this: ${shownName(ask.withdrawnReason, OUTCOME_LIMIT)}`;
  }
}

const closedWords: Record<AskState, string> = { open: "Not answered yet", answered: "Answered", dismissed: "Dismissed", withdrawn: "Withdrawn" };

export function markerText(card: AskCard, name: string, known: Ask | undefined, nameOf: Names = ids): string {
  if (card.to !== "") {
    const asker = card.from === "" ? name : nameOf(card.from);
    const outcome = known === undefined ? closedWords[card.state] : outcomeOf(known, asker, nameOf);
    return `${asker} asked ${colleagueWord(card.to)} a question: ${shownName(card.title, LINE_LIMIT)}. ${outcome}.`;
  }
  const what = card.kind === "plan" ? "proposed a plan" : "asked you a question";
  const outcome = known === undefined ? closedWords[card.state] : outcomeOf(known, name);
  return `${name} ${what}: ${shownName(card.title, LINE_LIMIT)}. ${outcome}.`;
}

export type Part = { kind: "app" | "model"; text: string };

export function headingParts(ask: Ask, name: string, taskTitle: string): Part[] {
  const open = ask.state === "open";
  const whom = ask.colleague === null ? "you" : colleagueWord(ask.colleague.role);
  const lead: Part = { kind: "app", text: ask.body.kind === "plan" ? `${name} ${open ? "proposes" : "proposed"} a plan` : `${name} ${open ? "asks" : "asked"} ${whom}` };
  if (ask.askedIn !== "review" || taskTitle === "") return [lead];
  return [lead, { kind: "app", text: ", reviewing " }, { kind: "model", text: shownName(taskTitle, LINE_LIMIT) }];
}

export const statusText = (ask: Pick<Ask, "blocking" | "colleague">, nameOf: Names = ids): string => (ask.colleague !== null ? colleagueStatus(ask.colleague, nameOf) : ask.blocking ? "Waiting for your answer" : "Still working");

export function deadlineText(ask: Ask, now: number): string {
  if (ask.decideBy === null) return "";
  return isPastDeadline(ask, now) ? `Its deadline was ${clockTime(ask.decideBy, now)}. You can still answer.` : `Decide by ${clockTime(ask.decideBy, now)}.`;
}

export function needText(ask: Pick<Ask, "blocking" | "body" | "colleague">, name: string): string {
  if (ask.colleague !== null) return `${name}'s question for ${colleagueWord(ask.colleague.role)} waits for you to hire one.`;
  if (ask.blocking) return `${name} is waiting for your answer.`;
  return ask.body.kind === "plan" ? `${name} proposes a plan.` : `${name} asks you a question.`;
}

export function tagLine(ask: Ask): string {
  const lead = ask.body.kind === "plan" ? "Proposes" : ask.colleague === null ? "Asks" : `Asks ${colleagueWord(ask.colleague.role)}`;
  return `${lead}: ${shownName(titleOf(ask), LINE_LIMIT)}`;
}

export function tagDescription(ask: Ask): string {
  if (ask.colleague !== null) return `Asks ${colleagueWord(ask.colleague.role)} a question that waits for you to hire one`;
  const what = ask.body.kind === "plan" ? "Proposes a plan" : ask.body.questions.length === 1 ? "Asks you a question" : `Asks you ${ask.body.questions.length} questions`;
  return `${what}, ${ask.blocking ? "waiting for your answer" : "still working"}`;
}

export function askingText(asks: readonly Ask[]): string {
  if (asks.length === 0) return "";
  if (asks.length === 1) return tagDescription(asks[0]);
  const plans = asks.filter((ask) => ask.body.kind === "plan").length;
  const what = plans === 0 ? "questions" : plans === asks.length ? "plans" : "questions and plans";
  return `${asks.length} ${what}, ${asks.some((ask) => ask.blocking) ? "waiting for your answer" : "still working"}`;
}

export type RouteFacts = { onFloor: boolean; taskState: string; roomState: string };

const taskOver = new Set(["done", "cancelled"]);
const roomOver = new Set(["decided", "closed"]);

export function routeHint(ask: Ask, name: string, facts: RouteFacts, nameOf: Names = ids): string {
  if (!facts.onFloor) return `${name} was sent home. Your answer waits until you hire them back.`;
  if (ask.askedIn === "review" && facts.taskState !== "" && facts.taskState !== "verifying") return `This review is over. Your answer goes to ${name}'s conversation.`;
  if ((ask.askedIn === "task" || ask.askedIn === "research") && taskOver.has(facts.taskState)) return `${name} finished this task. Your answer goes to their conversation.`;
  if (ask.askedIn === "room" && roomOver.has(facts.roomState)) return `This war room has ended. Your answer goes to ${name}'s conversation.`;
  return ask.colleague === null ? "" : colleagueHint(ask.colleague, nameOf);
}

function colleagueHint(colleague: AskColleague, nameOf: Names): string {
  const word = colleagueWord(colleague.role);
  if (colleague.handedTo !== "") return `${nameOf(colleague.handedTo)} has the question. You can answer it instead, and the first answer counts.`;
  if (colleague.waits === "hire") return `Nobody on the floor is ${word}. Hire one and the question goes to them, or answer it yourself.`;
  return `It goes to ${word} as soon as one is free. You can answer it instead.`;
}

export function sentText(ask: Ask, name: string, choice: "answer" | Verdict | "dismiss"): string {
  if (choice === "dismiss") return ask.body.kind === "plan" ? `Dismissed ${name}'s plan.` : `Dismissed ${name}'s question.`;
  if (choice === "approve") return `Plan approved. ${name} hears it next.`;
  if (choice === "send_back") return `Plan sent back to ${name}.`;
  return `Answer sent to ${name}.`;
}

export function freshText(fresh: readonly Ask[], name: (personaId: string) => string): string {
  if (fresh.length === 0) return "";
  const first = needText(fresh[0], name(fresh[0].personaId));
  return fresh.length === 1 ? first : `${first} ${fresh.length} questions and plans are new.`;
}

type DraftListener = (askId: string, source: unknown) => void;

export class AskDrafts {
  private drafts = new Map<string, AskDraft>();
  private listeners = new Set<DraftListener>();

  get(ask: Ask): AskDraft {
    return this.drafts.get(ask.id) ?? initialDraft(ask);
  }

  set(askId: string, draft: AskDraft, source: unknown) {
    this.drafts.set(askId, draft);
    for (const listener of [...this.listeners]) listener(askId, source);
  }

  forget(askId: string) {
    this.drafts.delete(askId);
  }

  subscribe(listener: DraftListener): () => void {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  }
}
