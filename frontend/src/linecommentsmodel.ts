import type { StorageLike } from "./prefs.ts";

export type Side = "new" | "old";
export type LineAnchor = { path: string; side: Side; line: number; quote: string };
export type DraftComment = LineAnchor & { text: string };
export type DraftsByCommit = Record<string, DraftComment[]>;
export type CommentRoute = "task" | "goal" | "pull_request";

export const maxCommentLength = 600;
const quoteLength = 200;

export const quoteOf = (line: string): string => [...line.replace(/\r$/, "")].slice(0, quoteLength).join("");

export const anchorKey = (anchor: LineAnchor): string => JSON.stringify([anchor.path, anchor.side, anchor.line]);

export const lineName = (anchor: LineAnchor): string => `${anchor.side === "old" ? "old line" : "line"} ${anchor.line}`;

export const draftAt = (drafts: readonly DraftComment[], key: string): DraftComment | undefined => drafts.find((draft) => anchorKey(draft) === key);

export function withDraft(drafts: readonly DraftComment[], draft: DraftComment): DraftComment[] {
  const key = anchorKey(draft);
  return draftAt(drafts, key) === undefined ? [...drafts, draft] : drafts.map((other) => (anchorKey(other) === key ? draft : other));
}

export const withoutDraft = (drafts: readonly DraftComment[], key: string): DraftComment[] => drafts.filter((draft) => anchorKey(draft) !== key);

export const withoutSent = (drafts: readonly DraftComment[], sent: readonly DraftComment[]): DraftComment[] =>
  drafts.filter((draft) => !sent.some((other) => anchorKey(other) === anchorKey(draft) && other.text === draft.text));

export const commentCount = (count: number): string => `${count} ${count === 1 ? "comment" : "comments"}`;

export function destinationWords(route: CommentRoute, builder: string): string {
  if (route === "task") return `to ${builder || "the builder"}`;
  return route === "goal" ? "as a new task in this goal" : "as a goal on the pull request";
}

const isDraft = (value: unknown): value is DraftComment => {
  const draft = value as Partial<DraftComment> | null;
  return typeof draft?.path === "string" && (draft.side === "new" || draft.side === "old") && Number.isInteger(draft.line) && typeof draft.quote === "string" && typeof draft.text === "string" && draft.text !== "";
};

const storageKeyOf = (taskId: string) => `scv.linecomments.${taskId}`;

export function readDrafts(storage: StorageLike, taskId: string): DraftsByCommit {
  try {
    const found: unknown = JSON.parse(storage.getItem(storageKeyOf(taskId)) ?? "{}");
    if (typeof found !== "object" || found === null) return {};
    return Object.fromEntries(Object.entries(found).map(([commit, list]) => [commit, Array.isArray(list) ? list.filter(isDraft) : []]).filter(([, list]) => list!.length > 0));
  } catch {
    return {};
  }
}

export function writeDrafts(storage: StorageLike, taskId: string, drafts: DraftsByCommit): void {
  const kept = Object.entries(drafts).filter(([, list]) => list.length > 0);
  try {
    storage.setItem(storageKeyOf(taskId), JSON.stringify(Object.fromEntries(kept)));
  } catch {
    return;
  }
}
