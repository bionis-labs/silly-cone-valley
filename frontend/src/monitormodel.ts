export type MonitorLineKind = "add" | "remove" | "context" | "hunk";

export type MonitorLine = { kind: MonitorLineKind; text: string };

export type MonitorFile = { path: string; added: number; removed: number; lines: MonitorLine[] };

export type MonitorRoot = { root: string; branch: string; files: MonitorFile[] };

export type MonitorView = { personaId: string; taskId: string; roots: MonitorRoot[]; more: boolean };

export type RowKind = "root" | "file" | "hunk" | "add" | "remove" | "context" | "more";

export type Row = { kind: RowKind; text: string; stat?: string };

export const REFRESH_MS = 4000;
export const SCROLL_ROWS_PER_SECOND = 2;
export const SCROLL_PAUSE_SECONDS = 2.5;

const KINDS: readonly string[] = ["add", "remove", "context", "hunk"];

const record = (value: unknown): value is Record<string, unknown> => typeof value === "object" && value !== null && !Array.isArray(value);

const counted = (value: unknown): value is number => typeof value === "number" && Number.isInteger(value) && value >= 0;

const lineOf = (raw: unknown): MonitorLine | null => (record(raw) && typeof raw.kind === "string" && KINDS.includes(raw.kind) && typeof raw.text === "string" ? { kind: raw.kind as MonitorLineKind, text: raw.text } : null);

function fileOf(raw: unknown): MonitorFile | null {
  if (!record(raw) || typeof raw.path !== "string" || !counted(raw.added) || !counted(raw.removed) || !Array.isArray(raw.lines)) return null;
  const lines = raw.lines.map(lineOf);
  return lines.includes(null) ? null : { path: raw.path, added: raw.added, removed: raw.removed, lines: lines as MonitorLine[] };
}

function rootOf(raw: unknown): MonitorRoot | null {
  if (!record(raw) || typeof raw.root !== "string" || typeof raw.branch !== "string" || !Array.isArray(raw.files)) return null;
  const files = raw.files.map(fileOf);
  return files.includes(null) ? null : { root: raw.root, branch: raw.branch, files: files as MonitorFile[] };
}

export function parseMonitor(raw: unknown): MonitorView | null {
  if (!record(raw) || typeof raw.persona_id !== "string" || typeof raw.task_id !== "string" || typeof raw.more !== "boolean" || !Array.isArray(raw.roots)) return null;
  const roots = raw.roots.map(rootOf);
  return roots.includes(null) ? null : { personaId: raw.persona_id, taskId: raw.task_id, roots: roots as MonitorRoot[], more: raw.more };
}

export function rowsOf(view: MonitorView): Row[] {
  const named = view.roots.length > 1;
  const rows = view.roots.flatMap((root) => [
    ...(named ? [{ kind: "root" as const, text: root.branch === "" ? root.root : `${root.root} ${root.branch}` }] : []),
    ...root.files.flatMap((file) => [{ kind: "file" as const, text: file.path, stat: `+${file.added} -${file.removed}` }, ...file.lines]),
  ]);
  return view.more && rows.length > 0 ? [...rows, { kind: "more", text: "" }] : rows;
}

export const isIdle = (view: MonitorView | null): boolean => view === null || view.taskId === "" || rowsOf(view).length === 0;

export function scrollOffset(rows: number, visible: number, seconds: number): number {
  const overflow = rows - visible;
  if (overflow <= 0 || !Number.isFinite(seconds) || seconds < 0) return 0;
  const travel = overflow / SCROLL_ROWS_PER_SECOND;
  const at = seconds % (SCROLL_PAUSE_SECONDS * 2 + travel);
  if (at < SCROLL_PAUSE_SECONDS) return 0;
  return Math.min(overflow, (at - SCROLL_PAUSE_SECONDS) * SCROLL_ROWS_PER_SECOND);
}

const SPOKEN: Record<RowKind, string> = { root: "Repository", file: "File", hunk: "Section", add: "Added", remove: "Removed", context: "Unchanged", more: "More changes are not shown" };

export function spokenLine(row: Row): string {
  if (row.kind === "more") return SPOKEN.more;
  if (row.kind === "file") return `${SPOKEN.file}: ${row.text}, ${row.stat ?? ""}`.replace(/, $/, "");
  return `${SPOKEN[row.kind]}: ${row.text}`;
}

export const monitorLabel = (name: string, view: MonitorView | null): string => (isIdle(view) ? `${name}'s monitor, no changes yet` : `${name}'s monitor, the changes in their working folder`);
