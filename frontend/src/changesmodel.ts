import { ApiError, type RecordDiff, type RecordHeader, type RecordRevision } from "./api.ts";
import { shortHash } from "./format.ts";
import { inertLines, isUntrusted } from "./sourcemodel.ts";
import type { DiffMode, DiffText } from "./redlinemodel.ts";

export type ChangesState = { commit: string; phase: "loading" | "failed" | "ready"; mode: DiffMode; problem: string };

export const changesTitle = "Changes in this revision";

export const changesLoadingText = "Loading the changes…";

export const changesLoadedText = "Changes loaded.";

export const changesEmptyText = "This revision changed no lines of the text. It may only have moved the file.";

export const changesCutNote = "The changes are cut here because they are long. Use git in the vault folder to read the rest.";

export const changesButtonLabel = (revision: Pick<RecordRevision, "commit" | "subject">): string => `Changes in revision ${shortHash(revision.commit)}: ${revision.subject}`;

export function changesFailureText(error: unknown): string {
  if (error instanceof ApiError && error.status === 409) return "Git is busy right now. Try again in a moment.";
  if (error instanceof ApiError && error.status === 404) return "This revision is no longer in the history of the record. Reload the page.";
  return "The changes could not be loaded. Try again.";
}

export const opened = (commit: string): ChangesState => ({ commit, phase: "loading", mode: "redline", problem: "" });

export const withDiff = (state: ChangesState): ChangesState => ({ ...state, phase: "ready", problem: "" });

export const withFailure = (state: ChangesState, error: unknown): ChangesState => ({ ...state, phase: "failed", problem: changesFailureText(error) });

export const withMode = (state: ChangesState, mode: DiffMode): ChangesState => ({ ...state, mode });

export const stillThere = (state: ChangesState | null, history: RecordRevision[]): ChangesState | null =>
  state !== null && history.some((revision) => revision.commit === state.commit) ? state : null;

export const diffTextOf = (record: Pick<RecordHeader, "type" | "untrusted">, diff: RecordDiff): DiffText => ({
  text: isUntrusted(record) ? inertLines(diff.text) : diff.text,
  truncated: diff.truncated,
});

export const changesKey = (state: ChangesState | null, shown: DiffText | null): string =>
  state === null ? "" : JSON.stringify([state, shown === null ? 0 : shown.text.length, shown?.truncated ?? false]);
