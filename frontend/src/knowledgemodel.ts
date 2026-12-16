import { ApiError, messageOf, type KnowledgeCount, type KnowledgeEntry, type KnowledgeLevel, type KnowledgeListing, type KnowledgeSave, type Project } from "./api.ts";
import { visible } from "./format.ts";
import type { KnowledgeFilter } from "./router.ts";

export const TITLE_LIMIT = 80;
export const WHEN_LIMIT = 160;
export const TEXT_LIMIT = 1500;
export const STALE_DAYS = 60;
export const LIST_LIMIT = 500;

export const knowledgePurpose = "What the team keeps for whoever works on a project next. Every run starts with the entries for its project.";
export const emptyTitle = "No knowledge kept yet";
export const emptyBody = "Agents keep entries with a tool as they work, and you can add one yourself.";
export const failedText = "Unable to load knowledge. Retrying every 15 seconds.";
export const staleLabel = `Not changed in ${STALE_DAYS} days`;
export const retiredLabel = "Show retired";
export const restoredText = "Restored.";
export const savedText = "Saved.";
export const stillRightText = "Marked as still right.";
export const retiredText = "Retired.";
export const undoLabel = "Undo";

export type Query = { filter: KnowledgeFilter; text: string; stale: boolean; retired: boolean };

export const queryOf = (filter: KnowledgeFilter): Query => ({ filter, text: "", stale: false, retired: false });

export const isSearching = (query: Query): boolean => query.text.trim() !== "";

export function queryString(query: Query): string {
  const { filter } = query;
  const params = new URLSearchParams();
  if (filter.level === "global") params.set("level", "global");
  if (filter.project !== "") params.set("project", filter.project);
  if (filter.level === "project" && filter.project !== "") params.set("level", "project");
  if (filter.root !== "") params.set("root", filter.root);
  if (filter.author !== "") params.set("author", filter.author);
  if (isSearching(query)) params.set("query", query.text.trim());
  if (query.retired) params.set("retired", "1");
  if (query.stale) params.set("stale", "1");
  params.set("limit", String(LIST_LIMIT));
  return `?${params.toString()}`;
}

export const projectsOf = (projects: readonly Pick<Project, "id" | "name" | "roots">[]) => projects.map((project) => ({ id: project.id, name: project.name, roots: project.roots.map((root) => root.id) }));

export type Place = { id: string; name: string; roots: string[] };

const sum = (counts: readonly KnowledgeCount[], keep: (count: KnowledgeCount) => boolean): number => counts.filter(keep).reduce((total, count) => total + count.count, 0);

export type Tab = { key: string; label: string; count: number; current: boolean; href: string };

export function tabsOf(counts: readonly KnowledgeCount[], places: readonly Place[], filter: KnowledgeFilter, nameOf: (projectId: string) => string): Tab[] {
  const known = new Set(places.map((place) => place.id));
  const strays = [...new Set(counts.filter((count) => count.level !== "global" && !known.has(count.project_id)).map((count) => count.project_id))];
  const projects = [...places.map((place) => ({ id: place.id, name: place.name })), ...strays.map((id) => ({ id, name: nameOf(id) }))];
  const onGlobal = filter.level === "global";
  const anywhere = !onGlobal && filter.project === "";
  const keep = { author: filter.author };
  return [
    { key: "all", label: "Everything", count: sum(counts, () => true), current: anywhere, href: hrefFor({ ...keep }) },
    { key: "global", label: "All projects", count: sum(counts, (count) => count.level === "global"), current: onGlobal, href: hrefFor({ ...keep, level: "global" }) },
    ...projects.map((project) => ({
      key: `project:${project.id}`,
      label: project.name,
      count: sum(counts, (count) => count.level !== "global" && count.project_id === project.id),
      current: !onGlobal && filter.project === project.id,
      href: hrefFor({ ...keep, project: project.id }),
    })),
  ];
}

function hrefFor(filter: Partial<KnowledgeFilter>): string {
  const params = new URLSearchParams();
  for (const [key, value] of [["level", filter.level], ["project", filter.project], ["root", filter.root], ["author", filter.author]] as const) {
    if (value !== undefined && value !== "") params.set(key, value);
  }
  const text = params.toString();
  return text === "" ? "#/knowledge" : `#/knowledge?${text}`;
}

export type RootChip = { key: string; label: string; count: number; current: boolean; href: string };

export const rootLabel = (rootId: string): string => `Root ${rootId}`;

export function rootChipsOf(counts: readonly KnowledgeCount[], place: Place | null, filter: KnowledgeFilter): RootChip[] {
  if (place === null) return [];
  const mine = counts.filter((count) => count.level !== "global" && count.project_id === place.id);
  const roots = [...new Set([...place.roots, ...mine.filter((count) => count.level === "root").map((count) => count.root_id)])];
  const keep = { author: filter.author, project: place.id };
  const all = filter.level !== "project" && filter.root === "";
  return [
    { key: "all", label: "Everything here", count: sum(mine, () => true), current: all, href: hrefFor(keep) },
    { key: "project", label: "Whole project", count: sum(mine, (count) => count.level === "project"), current: filter.level === "project", href: hrefFor({ ...keep, level: "project" }) },
    ...roots.map((id) => ({ key: `root:${id}`, label: rootLabel(id), count: sum(mine, (count) => count.level === "root" && count.root_id === id), current: filter.root === id, href: hrefFor({ ...keep, root: id }) })),
  ];
}

export const withoutAuthor = (filter: KnowledgeFilter): string => hrefFor({ ...filter, author: "", create: false });

export type Group = { key: string; label: string; entries: KnowledgeEntry[] };

export function groupsOf(entries: readonly KnowledgeEntry[], filter: KnowledgeFilter, place: Place | null): Group[] {
  if (place === null || filter.level === "project" || filter.root !== "") return entries.length === 0 ? [] : [{ key: "", label: "", entries: [...entries] }];
  const whole = entries.filter((entry) => entry.level === "project");
  const roots = [...new Set([...place.roots, ...entries.filter((entry) => entry.level === "root").map((entry) => entry.root_id)])];
  const groups: Group[] = [{ key: "project", label: "Whole project", entries: whole }, ...roots.map((id) => ({ key: `root:${id}`, label: rootLabel(id), entries: entries.filter((entry) => entry.level === "root" && entry.root_id === id) }))];
  return groups.filter((group) => group.entries.length > 0);
}

export function inOrder(entries: readonly KnowledgeEntry[], query: Query): KnowledgeEntry[] {
  if (!query.stale) return [...entries];
  return [...entries].sort((a, b) => Date.parse(a.updated) - Date.parse(b.updated));
}

export function levelWords(entry: Pick<KnowledgeEntry, "level" | "project_id" | "root_id">, projectName: (id: string) => string, insideProject: boolean): string {
  if (entry.level === "global") return "All projects";
  if (entry.level === "project") return insideProject ? "Whole project" : projectName(entry.project_id);
  return insideProject ? rootLabel(entry.root_id) : `${projectName(entry.project_id)}, ${rootLabel(entry.root_id).toLowerCase()}`;
}

export function authorWords(author: string, nameOf: (personaId: string) => string): string {
  if (author === "owner") return "You";
  if (author === "engine") return "The engine";
  return nameOf(author);
}

export type Row = { title: string; level: string; when: string; author: string; updated: string; stale: string; retired: string; dimmed: boolean };

export function rowOf(entry: KnowledgeEntry, nameOf: (personaId: string) => string, projectName: (id: string) => string, insideProject: boolean): Row {
  const retired = entry.status === "retired";
  return {
    title: entry.title,
    level: levelWords(entry, projectName, insideProject),
    when: entry.when,
    author: authorWords(entry.author, nameOf),
    updated: entry.updated,
    stale: entry.stale && !retired ? staleLabel : "",
    retired: retired ? retiredLine(entry, nameOf) : "",
    dimmed: retired,
  };
}

export function retiredLine(entry: Pick<KnowledgeEntry, "retired_by" | "retired_reason">, nameOf: (personaId: string) => string): string {
  const by = entry.retired_by === "" ? "Retired" : `Retired by ${authorWords(entry.retired_by, nameOf)}`;
  return entry.retired_reason.trim() === "" ? `${by}.` : `${by}: ${entry.retired_reason.trim()}`;
}

export type ListBody = "loading" | "failed" | "empty" | "none" | "results";

export type ListView = { body: ListBody; summary: string; notices: string[] };

const plural = (n: number, one: string, many: string) => (n === 1 ? one : many);

export const totalOf = (counts: readonly KnowledgeCount[]): number => sum(counts, () => true);

export function listView(input: { listing: KnowledgeListing | null; failed: boolean; query: Query }): ListView {
  const { listing, failed, query } = input;
  if (listing === null) return failed ? { body: "failed", summary: failedText, notices: [] } : { body: "loading", summary: "Loading knowledge", notices: [] };
  const notices: string[] = [];
  if (listing.unreadable > 0) notices.push(`${listing.unreadable} ${plural(listing.unreadable, "entry file", "entry files")} could not be read, so ${plural(listing.unreadable, "it is", "they are")} not listed.`);
  const shown = listing.entries.length;
  if (listing.matched > shown) notices.push(`Showing ${shown} of ${listing.matched}. Search or open a narrower tab to find the rest.`);
  if (shown === 0) {
    const filtered = isSearching(query) || query.stale || query.retired || query.filter.level !== "" || query.filter.project !== "" || query.filter.root !== "" || query.filter.author !== "";
    if (!filtered && totalOf(listing.counts) === 0 && listing.retired === 0) return { body: "empty", summary: emptyTitle, notices };
    return { body: "none", summary: isSearching(query) ? `No entries match “${query.text.trim()}”.` : "No entries here.", notices };
  }
  const n = listing.matched > shown ? listing.matched : shown;
  const summary = isSearching(query) ? `${n} ${plural(n, "result", "results")} for “${query.text.trim()}”` : `${n} ${plural(n, "entry", "entries")}`;
  return { body: "results", summary, notices };
}

export const switchLabel = (label: string, count: number | null): string => (count === null || count === 0 ? label : `${label} (${count})`);

export type OptionPlace = { level: KnowledgeLevel; project_id: string; root_id: string };

export type LevelOption = { value: string; label: string; place: OptionPlace };

export const optionValue = (place: OptionPlace): string => (place.level === "global" ? "global" : place.level === "project" ? `project:${place.project_id}` : `root:${place.project_id}:${place.root_id}`);

export function levelOptions(places: readonly Place[], current: OptionPlace | null): LevelOption[] {
  const options: LevelOption[] = [{ value: "global", label: "All projects", place: { level: "global", project_id: "", root_id: "" } }];
  for (const place of places) {
    options.push({ value: `project:${place.id}`, label: `${place.name}: whole project`, place: { level: "project", project_id: place.id, root_id: "" } });
    for (const root of place.roots) options.push({ value: `root:${place.id}:${root}`, label: `${place.name}: ${rootLabel(root).toLowerCase()}`, place: { level: "root", project_id: place.id, root_id: root } });
  }
  if (current !== null && !options.some((option) => option.value === optionValue(current))) {
    options.push({ value: optionValue(current), label: current.level === "root" ? `Unknown project: ${rootLabel(current.root_id).toLowerCase()}` : "Unknown project: whole project", place: current });
  }
  return options;
}

export function presetOf(filter: KnowledgeFilter): OptionPlace {
  if (filter.project !== "" && filter.root !== "") return { level: "root", project_id: filter.project, root_id: filter.root };
  if (filter.project !== "") return { level: "project", project_id: filter.project, root_id: "" };
  return { level: "global", project_id: "", root_id: "" };
}

const plain = (text: string) => text.replace(/\r\n?/g, "\n").trim();

const characters = (text: string): number => [...plain(text)].length;

const grouped = (n: number): string => n.toLocaleString("en-US");

const NOT_ONE_LINE = /[\p{Cc}\u061C\u200E\u200F\u202A-\u202E\u2066-\u2069]/u;

export type Field = "title" | "when" | "text";

export type Problem = { field: Field; text: string };

export type Draft = { place: OptionPlace; title: string; when: string; text: string };

export function problemOf(draft: Pick<Draft, "title" | "when" | "text">): Problem | null {
  const title = plain(draft.title);
  const when = plain(draft.when);
  const text = plain(draft.text);
  if (title === "") return { field: "title", text: "An entry needs a title." };
  if (NOT_ONE_LINE.test(title)) return { field: "title", text: "The title must be one line, with no control or direction characters." };
  if (characters(title) > TITLE_LIMIT) return { field: "title", text: `The title is ${characters(title)} characters; it may have at most ${TITLE_LIMIT}.` };
  if (NOT_ONE_LINE.test(when)) return { field: "when", text: "The when line must be one line, with no control or direction characters." };
  if (characters(when) > WHEN_LIMIT) return { field: "when", text: `The when line is ${characters(when)} characters; it may have at most ${WHEN_LIMIT}.` };
  if (text === "") return { field: "text", text: "An entry needs a text." };
  if (text.includes("\u0000")) return { field: "text", text: "The text holds characters that are not text." };
  if (characters(text) > TEXT_LIMIT) return { field: "text", text: `The text is ${grouped(characters(text))} characters; it may have at most ${grouped(TEXT_LIMIT)}. Say less, or keep it as two entries.` };
  return null;
}

export type Counter = { text: string; over: boolean };

export function counterOf(value: string, limit: number): Counter {
  const used = characters(value);
  return { text: `${grouped(used)} of ${grouped(limit)}`, over: used > limit };
}

export type Phase = "editing" | "saving" | "conflict";

export type EditProblem = { field: Field | ""; text: string; retry: boolean; existing: string };

export type EditState = {
  phase: Phase;
  id: string | null;
  draft: Draft;
  base: { hash: string; draft: Draft };
  overwrites: boolean;
  problem: EditProblem | null;
  theirs: KnowledgeEntry | null;
  leaving: boolean;
};

const draftOfEntry = (entry: KnowledgeEntry): Draft => ({ place: { level: entry.level, project_id: entry.project_id, root_id: entry.root_id }, title: entry.title, when: entry.when, text: entry.text });

export const newDraft = (place: OptionPlace): EditState => {
  const draft: Draft = { place, title: "", when: "", text: "" };
  return { phase: "editing", id: null, draft, base: { hash: "", draft }, overwrites: false, problem: null, theirs: null, leaving: false };
};

export const openEdit = (entry: KnowledgeEntry): EditState => {
  const draft = draftOfEntry(entry);
  return { phase: "editing", id: entry.id, draft, base: { hash: entry.base_hash, draft }, overwrites: false, problem: null, theirs: null, leaving: false };
};

const sameDraft = (a: Draft, b: Draft) => optionValue(a.place) === optionValue(b.place) && plain(a.title) === plain(b.title) && plain(a.when) === plain(b.when) && plain(a.text) === plain(b.text);

export const isDirty = (state: EditState): boolean => !sameDraft(state.draft, state.base.draft);

export const typed = (state: EditState, change: Partial<Draft>): EditState => ({ ...state, draft: { ...state.draft, ...change }, problem: null });

export const liveProblem = (state: EditState): Problem | null => (isDirty(state) || state.id === null ? problemOf(state.draft) : null);

export const canSave = (state: EditState): boolean => state.phase === "editing" && (isDirty(state) || state.overwrites || state.id === null) && problemOf(state.draft) === null;

export type SaveButton = { label: string; busy: boolean; enabled: boolean };

export function saveButton(state: EditState): SaveButton {
  if (state.phase === "saving") return { label: "Saving…", busy: true, enabled: false };
  return { label: state.overwrites ? "Save mine over theirs" : "Save", busy: false, enabled: canSave(state) };
}

export const saving = (state: EditState): EditState => ({ ...state, phase: "saving", problem: null });

export function payloadOf(state: EditState): KnowledgeSave {
  const { draft } = state;
  const place = draft.place;
  const when = plain(draft.when);
  return {
    ...(state.id === null ? {} : { id: state.id, base_hash: state.base.hash }),
    level: place.level,
    ...(place.project_id === "" ? {} : { project_id: place.project_id }),
    ...(place.root_id === "" ? {} : { root_id: place.root_id }),
    title: plain(draft.title),
    ...(when === "" ? {} : { when }),
    text: plain(draft.text),
  };
}

export const attemptKeyOf = (payload: KnowledgeSave): string => JSON.stringify(payload);

export function failed(state: EditState, error: unknown): EditState {
  if (error instanceof ApiError && error.code === "conflict" && error.entry !== undefined) {
    if (state.id !== null && error.entry.id === state.id) return { ...state, phase: "conflict", problem: { field: "", text: error.message, retry: false, existing: "" }, theirs: error.entry };
    return { ...state, phase: "editing", problem: { field: "title", text: error.message, retry: false, existing: error.entry.id } };
  }
  if (error instanceof ApiError && error.code === "invalid" && (error.field === "title" || error.field === "when" || error.field === "text")) {
    return { ...state, phase: "editing", problem: { field: error.field, text: error.message.replace(/^invalid: /, ""), retry: false, existing: "" } };
  }
  return { ...state, phase: "editing", problem: { field: "", text: messageOf(error), retry: true, existing: "" } };
}

export function takeTheirBase(state: EditState): EditState {
  const theirs = state.theirs;
  if (theirs === null) return state;
  return { ...state, phase: "editing", overwrites: true, base: { ...state.base, hash: theirs.base_hash }, problem: null, theirs: null };
}

export const useTheirs = (state: EditState): EditState => (state.theirs === null ? state : openEdit(state.theirs));

export const askLeave = (state: EditState): EditState => ({ ...state, leaving: true });

export const stayHere = (state: EditState): EditState => ({ ...state, leaving: false });

export const leaveAsk = "You have unsaved changes. Leave and lose them?";
export const conflictTitle = "This entry changed since you opened it.";
export const overwriteHint = "Saving replaces their version with your text.";

export type Deleted = { id: string; title: string; restoring: boolean; problem: string };

export const deletedOf = (entry: Pick<KnowledgeEntry, "id" | "title">): Deleted => ({ id: entry.id, title: entry.title, restoring: false, problem: "" });

export const deletedText = (title: string): string => `Deleted "${visible(title)}".`;

export const restoring = (deleted: Deleted): Deleted => ({ ...deleted, restoring: true, problem: "" });

export const restoreFailed = (deleted: Deleted, error: unknown): Deleted => ({ ...deleted, restoring: false, problem: messageOf(error) });

export type Facts = { label: string; text: string; href?: string; time?: string }[];

export function factsOf(entry: KnowledgeEntry, input: { nameOf: (personaId: string) => string; projectName: (id: string) => string; taskTitle: (taskId: string) => string | null }): Facts {
  const facts: Facts = [{ label: "Level", text: levelWords(entry, input.projectName, false) }];
  if (entry.when !== "") facts.push({ label: "When", text: entry.when });
  if (entry.author !== "") facts.push({ label: "Kept by", text: authorWords(entry.author, input.nameOf) });
  if (entry.updated_by !== "" && entry.updated_by !== entry.author) facts.push({ label: "Last changed by", text: authorWords(entry.updated_by, input.nameOf) });
  if (entry.item !== "") facts.push({ label: "Task", text: input.taskTitle(entry.item) ?? entry.item, href: `#/tasks/${encodeURIComponent(entry.item)}` });
  if (entry.run !== "") facts.push({ label: "Run", text: entry.run.slice(0, 8), href: `#/runs/${encodeURIComponent(entry.run)}` });
  if (entry.created !== "") facts.push({ label: "Created", text: "", time: entry.created });
  if (entry.updated !== "" && entry.updated !== entry.created) facts.push({ label: "Changed", text: "", time: entry.updated });
  if (entry.status === "retired") facts.push({ label: "Status", text: retiredLine(entry, input.nameOf) });
  else if (entry.stale) facts.push({ label: "Status", text: staleLabel });
  return facts;
}

export type Actions = { edit: boolean; stillRight: boolean; retire: boolean; restore: boolean; remove: boolean };

export const actionsOf = (entry: KnowledgeEntry, allowed: boolean): Actions => ({
  edit: allowed,
  stillRight: allowed && entry.stale && entry.status !== "retired",
  retire: allowed && entry.status !== "retired",
  restore: allowed && entry.status === "retired",
  remove: allowed,
});

export const stillRightPayload = (entry: KnowledgeEntry): KnowledgeSave => ({
  id: entry.id,
  base_hash: entry.base_hash,
  level: entry.level,
  ...(entry.project_id === "" ? {} : { project_id: entry.project_id }),
  ...(entry.root_id === "" ? {} : { root_id: entry.root_id }),
  title: entry.title,
  ...(entry.when === "" ? {} : { when: entry.when }),
  text: entry.text,
});

export const entryFailedText = "Unable to load this entry. Retrying every 15 seconds.";

export function keptLine(count: number): string {
  return `Kept ${count} knowledge ${plural(count, "entry", "entries")}`;
}

export type LevelTally = { label: string; count: number };

export function tallyFor(counts: readonly KnowledgeCount[], place: Place): LevelTally[] {
  const mine = counts.filter((count) => count.level !== "global" && count.project_id === place.id);
  return [
    { label: "Whole project", count: sum(mine, (count) => count.level === "project") },
    ...place.roots.map((id) => ({ label: rootLabel(id), count: sum(mine, (count) => count.level === "root" && count.root_id === id) })),
  ];
}
