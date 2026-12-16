import { ApiError, inputMessage, messageOf, type EditResult, type RecordDetail, type RecordEdit } from "./api.ts";
import type { DiffText } from "./redlinemodel.ts";
import { lcsOps } from "./worddiff.ts";

export const BODY_LIMIT_BYTES = 262144;
export const TITLE_LIMIT = 200;
export const DIFF_CELLS = 1_000_000;

export type Conflict = { hash: string; hasText: boolean; title: string; body: string };
export type Problem = { text: string; field: "title" | "body" | ""; terminal: boolean; retry: boolean };
export type Phase = "editing" | "saving" | "conflict";
export type EditState = {
  phase: Phase;
  title: string;
  body: string;
  base: { title: string; body: string; hash: string };
  overwrites: boolean;
  problem: Problem | null;
  conflict: Conflict | null;
  reloading: boolean;
  leaving: { to: string | null } | null;
};

export const savedText = "Saved.";
export const untrustedEditHint = "It stays marked Untrusted after you save. Keep the Sources list as it is to keep its sources and their opened flags.";
export const conflictTitle = "This record changed since you opened it.";
export const conflictHint = "Their version is shown against your text. Struck-through words are only in their version and are lost if you save yours. Underlined words are only in yours.";
export const conflictNoText = "Their version is too long or can't be read, so it can't be shown here. Reload it to read it, or copy your text first.";
export const conflictSameText = "The text is the same in both versions. Only the title differs.";
export const overwriteHint = "Saving replaces their version with your text.";
export const reloadAsk = "Discard your text and show their version?";
export const leaveAsk = "You have unsaved changes. Leave and lose them?";
export const copiedText = "Copied your text.";
export const copyFailedText = "Couldn't copy. Your text is selected: press Ctrl or Cmd and C.";
export const sendFailedText = "Couldn't save. Your text is still here. Try again.";
export const notFoundText = "This record is no longer in the vault. Copy your text before you leave.";
export const mismatchText = "The page and the engine disagree about this record. Reload the page. Your text stays here until you do.";
export const tooLargeText = `The text is over the limit of ${grouped(BODY_LIMIT_BYTES)} bytes. Cut it and save again.`;
export const overLimitAnnouncement = "The text is over the limit. Saving is off until it is shorter.";
export const underLimitAnnouncement = "The text fits again.";

function grouped(n: number): string {
  return n.toLocaleString("en-US");
}

const plain = (text: string) => text.replace(/\r\n/g, "\n").trim();

export const bytesOf = (body: string): number => new TextEncoder().encode(plain(body)).length;

export const openEdit = (detail: Pick<RecordDetail, "base_hash" | "body"> & { record: Pick<RecordDetail["record"], "title"> }): EditState => ({
  phase: "editing",
  title: detail.record.title,
  body: detail.body,
  base: { title: detail.record.title, body: detail.body, hash: detail.base_hash },
  overwrites: false,
  problem: null,
  conflict: null,
  reloading: false,
  leaving: null,
});

export const isDirty = (s: EditState): boolean => plain(s.title) !== plain(s.base.title) || plain(s.body) !== plain(s.base.body);

export function titleProblem(title: string): string {
  const trimmed = title.trim();
  if (trimmed === "") return "Give the record a title.";
  if ([...trimmed].length > TITLE_LIMIT) return `The title is over ${TITLE_LIMIT} characters.`;
  return "";
}

export const overLimitBy = (body: string): number => Math.max(0, bytesOf(body) - BODY_LIMIT_BYTES);

export function counterText(body: string): string {
  const used = bytesOf(body);
  if (used > BODY_LIMIT_BYTES) return `${grouped(used - BODY_LIMIT_BYTES)} bytes over the limit of ${grouped(BODY_LIMIT_BYTES)}`;
  return `${grouped(used)} of ${grouped(BODY_LIMIT_BYTES)} bytes`;
}

export function bodyProblem(body: string): string {
  return overLimitBy(body) === 0 ? "" : `The text is over the limit of ${grouped(BODY_LIMIT_BYTES)} bytes. Cut it to save.`;
}

export const typed = (s: EditState, change: Partial<Pick<EditState, "title" | "body">>): EditState => ({ ...s, ...change, problem: s.problem?.terminal ? s.problem : null });

export const canSave = (s: EditState): boolean =>
  s.phase === "editing" && s.problem?.terminal !== true && (isDirty(s) || s.overwrites) && titleProblem(s.title) === "" && bodyProblem(s.body) === "";

export type SaveButton = { label: string; busy: boolean; enabled: boolean };

export function saveButton(s: EditState): SaveButton {
  if (s.phase === "saving") return { label: "Saving…", busy: true, enabled: false };
  return { label: s.overwrites ? "Save mine over theirs" : "Save", busy: false, enabled: canSave(s) };
}

export const saving = (s: EditState): EditState => ({ ...s, phase: "saving", problem: null });

export const payloadOf = (id: string, s: EditState): RecordEdit => ({ id, base_hash: s.base.hash, title: s.title.trim(), body: s.body });

export const attemptKeyOf = (payload: RecordEdit): string => JSON.stringify(payload);

function problemOf(error: unknown): Problem {
  if (error instanceof ApiError && error.code === "too_large") return { text: tooLargeText, field: "body", terminal: false, retry: false };
  if (error instanceof ApiError && error.code === "read_only") return { text: error.message, field: "", terminal: true, retry: false };
  if (error instanceof ApiError && error.code === "not_found") return { text: notFoundText, field: "", terminal: true, retry: false };
  if (error instanceof ApiError && error.code === "invalid") {
    if (error.field === "title" || error.field === "body") return { text: inputMessage(error), field: error.field, terminal: false, retry: false };
    return { text: mismatchText, field: "", terminal: true, retry: false };
  }
  if (error instanceof ApiError && error.status === 401) return { text: messageOf(error), field: "", terminal: false, retry: true };
  if (error instanceof ApiError && error.status < 500 && error.status !== 409) return { text: messageOf(error), field: "", terminal: false, retry: true };
  return { text: sendFailedText, field: "", terminal: false, retry: true };
}

export function failed(s: EditState, error: unknown): EditState {
  if (error instanceof ApiError && error.code === "conflict") {
    const current = error.current;
    const conflict: Conflict = { hash: current?.base_hash ?? "", hasText: current?.has_text ?? false, title: current?.title ?? "", body: current?.body ?? "" };
    return { ...s, phase: "conflict", problem: null, conflict, reloading: false };
  }
  return { ...s, phase: "editing", problem: problemOf(error) };
}

export const keepEditing = (s: EditState): EditState =>
  s.conflict === null ? s : { ...s, phase: "editing", overwrites: s.conflict.hash !== "", base: { ...s.base, hash: s.conflict.hash === "" ? s.base.hash : s.conflict.hash }, conflict: null, reloading: false };

export const askReload = (s: EditState): EditState => ({ ...s, reloading: true });

export const keepMine = (s: EditState): EditState => ({ ...s, reloading: false });

export const askLeave = (s: EditState, to: string | null): EditState => ({ ...s, leaving: { to } });

export const stayHere = (s: EditState): EditState => ({ ...s, leaving: null });

export const copyTextOf = (s: EditState): string => `${s.title}\n\n${s.body}`;

export function savedDetail(detail: RecordDetail, s: EditState, result: EditResult): RecordDetail {
  return { ...detail, base_hash: result.base_hash, body: plain(s.body), record: { ...detail.record, title: s.title.trim(), updated: result.updated } };
}

export function conflictDiff(theirs: string, mine: string): DiffText | null {
  const before = theirs === "" ? [] : theirs.split("\n");
  const after = mine === "" ? [] : mine.split("\n");
  const ops = lcsOps(before, after, DIFF_CELLS);
  if (ops === null) return null;
  let i = 0;
  let j = 0;
  const lines = ops.map((op) => (op === "same" ? (j++, ` ${before[i++]}`) : op === "del" ? `-${before[i++]}` : `+${after[j++]}`));
  const kept = lines.filter((line) => line[0] !== "+").length;
  const grown = lines.filter((line) => line[0] !== "-").length;
  return { text: `--- a/Text\n+++ b/Text\n@@ -${kept === 0 ? 0 : 1},${kept} +${grown === 0 ? 0 : 1},${grown} @@\n${lines.join("\n")}\n`, truncated: false };
}

export const sameBodies = (theirs: string, mine: string): boolean => plain(theirs) === plain(mine);
