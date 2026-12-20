import { sizeText } from "./dropmodel.ts";

export type SharedFile = { id: number; name: string; type: string; size: number };

export type RefusalReason = "not_shareable" | "unreadable" | "too_many" | "too_large";

export type Refusal = { name: string; reason: RefusalReason };

export type Share = { text: string; subject: string; files: SharedFile[]; refused: Refusal[] };

const reasons: readonly RefusalReason[] = ["not_shareable", "unreadable", "too_many", "too_large"];

const isRecord = (value: unknown): value is Record<string, unknown> => typeof value === "object" && value !== null;

const textOf = (value: unknown): string => (typeof value === "string" ? value.trim() : "");

function fileOf(value: unknown): SharedFile | null {
  if (!isRecord(value)) return null;
  const { id, name, type, size } = value;
  if (typeof id !== "number" || !Number.isInteger(id) || id < 0) return null;
  if (typeof name !== "string" || name === "") return null;
  return { id, name, type: typeof type === "string" ? type : "", size: typeof size === "number" && size >= 0 ? size : 0 };
}

function refusalOf(value: unknown): Refusal | null {
  if (!isRecord(value) || typeof value.name !== "string") return null;
  const reason = reasons.find((known) => known === value.reason);
  return reason === undefined ? null : { name: value.name, reason };
}

const listOf = <T>(value: unknown, read: (item: unknown) => T | null): T[] => (Array.isArray(value) ? value.map(read).filter((item): item is T => item !== null) : []);

export function parseShare(raw: unknown): Share | null {
  if (!isRecord(raw)) return null;
  const share: Share = { text: textOf(raw.text), subject: textOf(raw.subject), files: listOf(raw.files, fileOf), refused: listOf(raw.refused, refusalOf) };
  return share.text === "" && share.subject === "" && share.files.length === 0 && share.refused.length === 0 ? null : share;
}

export function draftOf(share: Share): string {
  const subject = share.subject !== "" && !share.text.includes(share.subject) ? share.subject : "";
  return [subject, share.text].filter((part) => part !== "").join("\n");
}

export const linkOf = (share: Share): string | null => /https?:\/\/\S+/.exec(share.text)?.[0] ?? null;

export const joinDraft = (current: string, added: string): string => (current.trim() === "" ? added : added === "" ? current : `${current.trimEnd()}\n\n${added}`);

export function refusalText(refusal: Refusal): string {
  if (refusal.reason === "too_large") return `${refusal.name} is over 25 MB and was left out.`;
  if (refusal.reason === "too_many") return `${refusal.name} was left out. A message carries 20 files at most.`;
  if (refusal.reason === "unreadable") return `${refusal.name} could not be read and was left out.`;
  return `${refusal.name} belongs to another app and was left out.`;
}

export const fileLine = (file: SharedFile): string => `${file.name}, ${sizeText(file.size)}`;

export const sendable = (share: Share): boolean => share.files.length > 0 || draftOf(share) !== "";

export const shareTitle = (share: Share): string => {
  if (!sendable(share)) return "Nothing to send";
  if (share.files.length > 0) return share.files.length === 1 ? "1 file" : `${share.files.length} files`;
  return linkOf(share) !== null ? "A link" : "A note";
};
