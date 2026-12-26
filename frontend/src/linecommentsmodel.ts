import type { DraftStore } from "./prefs.ts";

export type Side = "new" | "old";
export type LineAnchor = { path: string; side: Side; line: number; quote: string };
export type DraftComment = LineAnchor & { text: string; typing?: string };
export type DraftsByCommit = Record<string, DraftComment[]>;
export type CommentRoute = "task" | "goal" | "pull_request" | "new_goal";

export const maxCommentLength = 4000;
export const maxComments = 50;
const quoteLength = 200;

export const quoteOf = (line: string): string => [...line.replace(/\r$/, "")].slice(0, quoteLength).join("");

export const anchorKey = (anchor: LineAnchor): string => JSON.stringify([anchor.path, anchor.side, anchor.line]);

export const lineName = (anchor: { side: string; line: number }): string => `${anchor.side === "old" ? "old line" : "line"} ${anchor.line}`;

export const draftAt = (drafts: readonly DraftComment[], key: string): DraftComment | undefined => drafts.find((draft) => anchorKey(draft) === key);

const swapped = (drafts: readonly DraftComment[], key: string, next: DraftComment | null): DraftComment[] => {
  if (draftAt(drafts, key) === undefined) return next === null ? [...drafts] : [...drafts, next];
  return drafts.flatMap((draft) => (anchorKey(draft) !== key ? [draft] : next === null ? [] : [next]));
};

const bare = ({ path, side, line, quote }: LineAnchor): LineAnchor => ({ path, side, line, quote });

export const savedDrafts = (drafts: readonly DraftComment[]): DraftComment[] => drafts.filter((draft) => draft.text !== "").map((draft) => ({ ...bare(draft), text: draft.text }));

export const withText = (drafts: readonly DraftComment[], anchor: LineAnchor, text: string): DraftComment[] => swapped(drafts, anchorKey(anchor), { ...bare(anchor), text });

export function withTyping(drafts: readonly DraftComment[], anchor: LineAnchor, typing: string): DraftComment[] {
  const key = anchorKey(anchor);
  const text = draftAt(drafts, key)?.text ?? "";
  const unsaved = typing !== "" && typing !== text;
  if (!unsaved && text === "") return swapped(drafts, key, null);
  return swapped(drafts, key, { ...bare(anchor), text, ...(unsaved ? { typing } : {}) });
}

export const withoutDraft = (drafts: readonly DraftComment[], key: string): DraftComment[] => swapped(drafts, key, null);

export const withoutSent = (drafts: readonly DraftComment[], sent: readonly DraftComment[]): DraftComment[] =>
  drafts.flatMap((draft) => {
    const gone = sent.find((other) => anchorKey(other) === anchorKey(draft) && other.text === draft.text);
    if (gone === undefined) return [draft];
    return draft.typing !== undefined && draft.typing !== gone.text ? [{ ...draft, text: "" }] : [];
  });

export function lengthProblem(text: string): string {
  const length = [...text.trim()].length;
  return length > maxCommentLength ? `A comment takes ${maxCommentLength} characters at most. This one has ${length}.` : "";
}

export const commentCount = (count: number): string => `${count} ${count === 1 ? "comment" : "comments"}`;

export function destinationWords(route: CommentRoute, builder: string): string {
  if (route === "task") return `to ${builder || "the builder"}`;
  if (route === "goal") return "as a new task in this goal";
  return route === "pull_request" ? "as a goal on the pull request" : "as a new goal";
}

const isDraft = (value: unknown): value is DraftComment => {
  const draft = value as Partial<DraftComment> | null;
  if (typeof draft?.path !== "string" || (draft.side !== "new" && draft.side !== "old") || !Number.isInteger(draft.line) || typeof draft.quote !== "string" || typeof draft.text !== "string") return false;
  return draft.typing === undefined ? draft.text !== "" : typeof draft.typing === "string";
};

const storageKeyOf = (taskId: string) => `scv.linecomments.${taskId}`;

function parseDrafts(raw: string | null): DraftsByCommit {
  try {
    const found: unknown = JSON.parse(raw ?? "{}");
    if (typeof found !== "object" || found === null) return {};
    return Object.fromEntries(Object.entries(found).map(([commit, list]) => [commit, Array.isArray(list) ? list.filter(isDraft) : []]).filter(([, list]) => list!.length > 0));
  } catch {
    return {};
  }
}

const refused = new WeakMap<DraftStore, Map<string, DraftsByCommit>>();

export function draftBook(storage: DraftStore, taskId: string) {
  const key = storageKeyOf(taskId);
  const unwritten = refused.get(storage) ?? new Map<string, DraftsByCommit>();
  refused.set(storage, unwritten);
  let seen: DraftsByCommit = {};

  function all(): DraftsByCommit {
    const held = unwritten.get(key);
    if (held !== undefined) return held;
    try {
      seen = parseDrafts(storage.getItem(key));
    } catch {
      return seen;
    }
    return seen;
  }

  function write(next: DraftsByCommit) {
    seen = next;
    try {
      if (Object.keys(next).length === 0) storage.removeItem(key);
      else storage.setItem(key, JSON.stringify(next));
      unwritten.delete(key);
    } catch {
      unwritten.set(key, next);
    }
  }

  return {
    key,
    all,
    of: (commit: string): DraftComment[] => all()[commit] ?? [],
    change(commit: string, edit: (drafts: DraftComment[]) => DraftComment[]) {
      const { [commit]: list = [], ...others } = all();
      const next = edit(list);
      write(next.length === 0 ? others : { ...others, [commit]: next });
    },
    keepOnly(commit: string) {
      const list = all()[commit];
      write(list === undefined ? {} : { [commit]: list });
    },
  };
}
