import type { RecordDetail, RecordEntry, RecordHeader, RecordLink, RecordsListing, RecordsQuery, RecordType } from "./api";
import type { AnyEvent } from "./events.ts";
import { onceKey, type AttemptKey } from "./idempotency.ts";
import { hrefOf } from "./router.ts";

export const LIST_LIMIT = 100;

export const emptyQuery = (): RecordsQuery => ({ type: "", author: "", item: "", status: "", q: "" });

export const nextQuery = (current: RecordsQuery, typed: string, change: Partial<RecordsQuery>): RecordsQuery => ({ ...current, q: typed, ...change });

export function isFiltered(query: RecordsQuery): boolean {
  return query.type !== "" || query.author !== "" || query.item !== "" || query.status !== "" || query.q.trim() !== "";
}

export function recordsQueryString(query: RecordsQuery): string {
  const params = new URLSearchParams();
  for (const [key, value] of [["type", query.type], ["author", query.author], ["item", query.item], ["status", query.status], ["q", query.q.trim()]] as const) {
    if (value !== "") params.set(key, value);
  }
  const text = params.toString();
  return text === "" ? "" : `?${text}`;
}

export type Segment =
  | { kind: "text"; text: string }
  | { kind: "link"; text: string; id: string; target: string }
  | { kind: "unresolved"; text: string };

export function bodySegments(body: string, links: RecordLink[]): Segment[] {
  const resolved = new Map(links.filter((link) => link.id !== "").map((link) => [link.target, link]));
  const out: Segment[] = [];
  let textFrom = 0;
  let scan = 0;
  let close = -2;
  let pipe = -2;
  const pushText = (to: number) => {
    if (to > textFrom) out.push({ kind: "text", text: body.slice(textFrom, to) });
  };
  for (;;) {
    const open = body.indexOf("[[", scan);
    if (open === -1) break;
    const inner = open + 2;
    if (close !== -1 && close < inner) close = body.indexOf("]]", inner);
    if (close === -1) break;
    if (pipe !== -1 && pipe < inner) pipe = body.indexOf("|", inner);
    const bar = pipe !== -1 && pipe < close ? pipe : -1;
    const raw = body.slice(inner, bar === -1 ? close : bar);
    if (raw.includes("[")) {
      scan = inner;
      continue;
    }
    const target = raw.trim();
    if (target === "" || target.includes("\n")) {
      scan = inner;
      continue;
    }
    pushText(open);
    const link = resolved.get(target);
    const label = bar === -1 ? "" : body.slice(bar + 1, close).trim();
    if (link) out.push({ kind: "link", id: link.id, target, text: label || link.title || target });
    else out.push({ kind: "unresolved", text: body.slice(open, close + 2) });
    textFrom = scan = close + 2;
  }
  pushText(body.length);
  return out;
}

export type SnippetParts = { before: string; match: string; after: string };

export function snippetParts(entry: Pick<RecordEntry, "snippet" | "snippet_start" | "snippet_end">): SnippetParts {
  const { snippet, snippet_start: start, snippet_end: end } = entry;
  const runes = Array.from(snippet);
  if (!Number.isInteger(start) || !Number.isInteger(end) || start < 0 || end > runes.length || end <= start) return { before: snippet, match: "", after: "" };
  return { before: runes.slice(0, start).join(""), match: runes.slice(start, end).join(""), after: runes.slice(end).join("") };
}

const typeLabels: Record<string, string> = { note: "Note", decision: "Decision", standup: "Standup", research: "Research" };
const statusLabels: Record<string, string> = { accepted: "Accepted", draft: "Draft", superseded: "Superseded" };

export const recordTypeLabel = (type: string) => typeLabels[type] ?? type;
export const recordStatusLabel = (status: string) => statusLabels[status] ?? status;

export const titleOf = (entry: Pick<RecordEntry, "title" | "id">) => (entry.title === "" ? entry.id : entry.title);

export function authorLabel(author: string, nameOf: (personaId: string) => string): string {
  if (author === "owner") return "You";
  if (author === "engine") return "The engine";
  return nameOf(author);
}

export const revisionSubject = (revision: { author: string; subject: string }): string =>
  revision.author !== "" && revision.subject.startsWith(`${revision.author}: `) ? revision.subject.slice(revision.author.length + 2) : revision.subject;

export type TypeTab = { value: "" | RecordType; label: string; count: number; pressed: boolean };

export function typeTabs(counts: RecordsListing["counts"] | null, chosen: RecordsQuery["type"]): TypeTab[] {
  const c = counts ?? { note: 0, decision: 0, standup: 0, research: 0, knowledge: 0 };
  const tabs: { value: "" | RecordType; label: string; count: number }[] = [
    { value: "", label: "All", count: c.note + c.decision + c.standup + c.research },
    { value: "note", label: "Notes", count: c.note },
    { value: "decision", label: "Decisions", count: c.decision },
    { value: "standup", label: "Standups", count: c.standup },
    { value: "research", label: "Research", count: c.research },
  ];
  return tabs.map((tab) => ({ ...tab, pressed: tab.value === chosen }));
}

export function authorOptions(roster: { id: string; name: string }[]): { value: string; label: string }[] {
  return [{ value: "", label: "Anyone" }, ...roster.map((p) => ({ value: p.id, label: p.name })), { value: "owner", label: "You" }, { value: "engine", label: "The engine" }];
}

export const statusOptions: { value: string; label: string }[] = [
  { value: "", label: "Any status" },
  { value: "accepted", label: "Accepted" },
  { value: "draft", label: "Draft" },
  { value: "superseded", label: "Superseded" },
];

export type Notice = { tone: "warn" | "info"; text: string };
export type ListBody = "loading" | "failed" | "indexing" | "empty" | "none" | "results";
export type ListView = { body: ListBody; summary: string; notices: Notice[] };

const plural = (n: number, one: string, many: string) => (n === 1 ? one : many);

const vaultProblems: Record<string, string> = {
  "git folder is not trusted": "Git does not trust the vault folder, so new records are saved but not committed.",
  "git is busy": "Git is busy in the vault. New records are saved and get committed when it is free.",
  "merge in progress": "The vault has a merge in progress, so nothing is committed until it is finished or aborted.",
  "cherry-pick in progress": "The vault has a cherry-pick in progress, so nothing is committed until it is finished or aborted.",
  "revert in progress": "The vault has a revert in progress, so nothing is committed until it is finished or aborted.",
  "rebase in progress": "The vault has a rebase in progress, so nothing is committed until it is finished or aborted.",
  "git is on a detached HEAD": "The vault's git is not on a branch, so nothing is committed until you check one out.",
  "git took too long": "Git took too long to answer. New records are saved and get committed when it recovers.",
  "git failed": "Git failed in the vault. New records are saved but not committed.",
  "some records could not be read": "Some records could not be read. They are listed as unreadable.",
  "the decisions of approved plans could not be checked against the vault's history": "The decisions of approved plans could not be checked against the vault's history, so one may be missing. The engine checks again the next time it starts.",
};

const vaultProblemPatterns = [
  "the folder * is a link or a file, so no record can be kept there. Replace it with a folder",
  "the folder * is named *, so its records are not listed. Rename it to *",
  "the folder * could not be made",
  "the folders * cannot hold records. Replace them with plain folders named in lower case",
];

const genericVaultProblem = "The vault reported a problem this version of the app does not know. Records are shown as they are.";

const matchesPattern = (pattern: string, text: string) => new RegExp(`^${pattern.split("*").map((part) => part.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join(".+")}$`).test(text);

const asSentence = (text: string) => {
  const sentence = text.charAt(0).toUpperCase() + text.slice(1);
  return sentence.endsWith(".") ? sentence : `${sentence}.`;
};

export const vaultProblemKeys = () => Object.keys(vaultProblems);

export const vaultProblemPatternList = () => [...vaultProblemPatterns];

export function vaultProblemText(problem: string): string {
  const known = vaultProblems[problem];
  if (known !== undefined) return known;
  return vaultProblemPatterns.some((pattern) => matchesPattern(pattern, problem)) ? asSentence(problem) : genericVaultProblem;
}

export function vaultNotices(listing: RecordsListing): Notice[] {
  const notices: Notice[] = [];
  const { problem, waiting } = listing.state;
  if (problem !== "") notices.push({ tone: "warn", text: vaultProblemText(problem) });
  if (waiting > 0) notices.push({ tone: "info", text: `${waiting} ${plural(waiting, "record is", "records are")} saved and not committed to git yet.` });
  return notices;
}

export function listView(input: { listing: RecordsListing | null; failed: boolean; query: RecordsQuery }): ListView {
  const { listing, failed, query } = input;
  if (listing === null) {
    return failed
      ? { body: "failed", summary: "Unable to load records. Retrying every 15 seconds.", notices: [] }
      : { body: "loading", summary: "Loading records", notices: [] };
  }
  const notices = vaultNotices(listing);
  if (listing.not_records > 0) {
    const n = listing.not_records;
    notices.push({ tone: "info", text: `${n} Markdown ${plural(n, "file", "files")} in the vault ${plural(n, "is", "are")} not ${plural(n, "a record", "records")} (the path is not a valid record name), so ${plural(n, "it is", "they are")} not listed.` });
  }
  if (listing.indexing) return { body: "indexing", summary: "Indexing records", notices };
  const searching = query.q.trim() !== "";
  const n = listing.records.length;
  if (listing.partial) notices.push({ tone: "warn", text: "The search stopped early, so there may be more results. Narrow it by type or author, or search for something more specific." });
  if (!searching && n >= LIST_LIMIT) notices.push({ tone: "info", text: `Showing the newest ${LIST_LIMIT} records. Search or filter to find older ones.` });
  if (n === 0) {
    if (!isFiltered(query)) return { body: "empty", summary: "No records yet", notices };
    return { body: "none", summary: searching ? `No records match “${query.q.trim()}”.` : "No records match these filters.", notices };
  }
  const summary = searching ? `${n} ${plural(n, "result", "results")} for “${query.q.trim()}”` : `${n} ${plural(n, "record", "records")}`;
  return { body: "results", summary, notices };
}

export type StripItem = { label: string; text: string; href?: string; time?: string; tone?: string; mono?: boolean };

const statusTones: Record<string, string> = { accepted: "ok", draft: "interrupted" };

export type Resolvers = {
  nameOf: (personaId: string) => string;
  projectName: (projectId: string) => string | null;
  goal: (id: string) => string | null;
  task: (id: string) => string | null;
  room: (id: string) => string | null;
};

export function headerStrip(header: RecordHeader, resolve: Resolvers): StripItem[] {
  const items: StripItem[] = [];
  if (header.status !== "") items.push({ label: "Status", text: recordStatusLabel(header.status), tone: statusTones[header.status] ?? "idle" });
  if (header.author !== "") items.push({ label: "Written by", text: authorLabel(header.author, resolve.nameOf) });
  if (header.decided_by !== "") items.push({ label: "Decided by", text: authorLabel(header.decided_by, resolve.nameOf) });
  if (header.item !== "") {
    const goal = resolve.goal(header.item);
    const task = goal === null ? resolve.task(header.item) : null;
    const room = goal === null && task === null ? resolve.room(header.item) : null;
    if (goal !== null) items.push({ label: "Goal", text: goal, href: hrefOf.goal(header.item) });
    else if (task !== null) items.push({ label: "Task", text: task, href: hrefOf.task(header.item) });
    else if (room !== null) items.push({ label: "War room", text: room, href: hrefOf.room(header.item) });
    else items.push({ label: "Item", text: header.item });
  }
  if (header.run !== "") items.push({ label: "Run", text: header.run.slice(0, 8), href: hrefOf.run(header.run), mono: true });
  const project = header.project === "" ? null : resolve.projectName(header.project);
  if (project !== null) items.push({ label: "Project", text: project });
  if (header.created !== "") items.push({ label: "Created", text: "", time: header.created });
  if (header.updated !== "" && header.updated !== header.created) items.push({ label: "Updated", text: "", time: header.updated });
  return items;
}

export type RecordBody = "loading" | "failed" | "notfound" | "unreadable" | "record";
export type RecordOutcome = "loading" | "failed" | "notfound" | "ok";

export const recordFailedText = "Unable to load this record. Retrying every 15 seconds.";

export function recordBody(detail: RecordDetail | null, outcome: RecordOutcome): RecordBody {
  if (outcome === "notfound") return "notfound";
  if (detail === null) return outcome === "failed" ? "failed" : "loading";
  return detail.record.readable ? "record" : "unreadable";
}

export const unreadableText = "This record's frontmatter can't be read. The raw file is below. Fix it in your editor and it is read again.";

export type HistoryView = { kind: "list" } | { kind: "problem"; text: string } | { kind: "empty"; text: string };

export function historyView(detail: Pick<RecordDetail, "history" | "history_problem">): HistoryView {
  if (detail.history_problem === "git is busy") return { kind: "problem", text: "The history is not available while git is busy. It loads on the next refresh." };
  if (detail.history_problem !== "") return { kind: "problem", text: "The history could not be read." };
  if (detail.history.length === 0) return { kind: "empty", text: "No commits yet. A new record is committed within seconds, or as soon as git is free." };
  return { kind: "list" };
}

export function refreshDelaysAfter(event: Pick<AnyEvent, "type">): number[] {
  if (event.type === "run.turn.completed") return [250];
  if (event.type === "goal.approved") return [250, 2000];
  return [];
}

export type StandupPhase = "idle" | "writing";

export type StandupButton = { label: string; busy: boolean; unavailable: boolean };

export const standupDoneText = "Standup written.";

export const showsStandupNow = (query: RecordsQuery): boolean => query.type === "standup";

export function standupButton(phase: StandupPhase, allowed: boolean): StandupButton {
  if (phase === "writing") return { label: "Writing the standup…", busy: true, unavailable: !allowed };
  return { label: "Standup now", busy: false, unavailable: !allowed };
}

export type StandupResult = { kind: "written"; id: string } | { kind: "failed"; error: unknown } | { kind: "busy" };

export type StandupFollowUp = { kind: "none" } | { kind: "navigate"; id: string } | { kind: "show-failure"; error: unknown };

export function standupFollowUp(result: StandupResult, pageLeft: boolean): StandupFollowUp {
  if (result.kind === "busy" || pageLeft) return { kind: "none" };
  if (result.kind === "written") return { kind: "navigate", id: result.id };
  return { kind: "show-failure", error: result.error };
}

export type StandupWriter = { readonly phase: StandupPhase; click(): Promise<StandupResult> };

export function standupWriter(write: (key: string) => Promise<{ record_id: string }>, attempt: AttemptKey = onceKey()): StandupWriter {
  let writing = false;
  return {
    get phase(): StandupPhase {
      return writing ? "writing" : "idle";
    },
    async click(): Promise<StandupResult> {
      if (writing) return { kind: "busy" };
      writing = true;
      try {
        const written = await write(attempt.for("standup"));
        attempt.done();
        return { kind: "written", id: written.record_id };
      } catch (error) {
        return { kind: "failed", error };
      } finally {
        writing = false;
      }
    },
  };
}
