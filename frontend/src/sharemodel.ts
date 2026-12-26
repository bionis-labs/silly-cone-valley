export type ShareKind = "image" | "svg" | "markdown" | "text" | "html" | "pdf" | "file";
export type ShareView = "image" | "svg" | "markdown" | "table" | "text" | "html" | "pdf" | "file";

export type ShareFile = { n: number; name: string; kind: ShareKind; media: string; size: number; table: boolean; url: string; pair?: number; side?: Side; label?: string };
export type Side = "before" | "after";
export type SharePair = { n: number; label: string; before: ShareFile; after: ShareFile };
export type Share = { id: string; personaId: string; runId: string; taskId: string; title: string; note: string; createdAt: string; removedAt: string | null; files: ShareFile[] };
export type ShareList = { asOfSeq: number; shares: Share[] };

export const SHOWN_LINES = 40;
export const MAX_LINES = 10_000;
export const MAX_CHARS = 2_000_000;
export const MAX_TEXT_BYTES = 10 << 20;

const kinds: readonly ShareKind[] = ["image", "svg", "markdown", "text", "html", "pdf", "file"];

type Raw = Record<string, unknown>;

const isRecord = (value: unknown): value is Raw => typeof value === "object" && value !== null && !Array.isArray(value);
const text = (value: unknown): string => (typeof value === "string" ? value : "");

export const tabOrder = (files: readonly ShareFile[]): ShareFile[] => [...files].sort((a, b) => a.n - b.n);

function parseFile(raw: unknown): ShareFile | null {
  if (!isRecord(raw)) return null;
  const kind = kinds.find((candidate) => candidate === raw.kind);
  if (kind === undefined || typeof raw.n !== "number" || text(raw.url) === "") return null;
  const file: ShareFile = { n: raw.n, name: text(raw.name), kind, media: text(raw.media), size: typeof raw.size === "number" ? raw.size : 0, table: raw.table === true, url: text(raw.url) };
  const side = raw.side === "before" || raw.side === "after" ? raw.side : undefined;
  return typeof raw.pair === "number" && side !== undefined ? { ...file, pair: raw.pair, side, label: text(raw.label) } : file;
}

export const parseSharedFile = (raw: unknown): ShareFile | null => parseFile(isRecord(raw) ? { n: 0, ...raw } : raw);

export function parseShare(raw: unknown): Share | null {
  if (!isRecord(raw) || text(raw.id) === "") return null;
  const files = (Array.isArray(raw.files) ? raw.files : []).map(parseFile).filter((file): file is ShareFile => file !== null);
  return {
    id: text(raw.id),
    personaId: text(raw.persona_id),
    runId: text(raw.run_id),
    taskId: text(raw.task_id),
    title: text(raw.title),
    note: text(raw.note),
    createdAt: text(raw.created_at),
    removedAt: text(raw.removed_at) === "" ? null : text(raw.removed_at),
    files: tabOrder(files),
  };
}

export function parseShareList(raw: unknown): ShareList | null {
  if (!isRecord(raw) || typeof raw.as_of_seq !== "number") return null;
  return { asOfSeq: raw.as_of_seq, shares: (Array.isArray(raw.shares) ? raw.shares : []).map(parseShare).filter((share): share is Share => share !== null) };
}

export const readable = (file: ShareFile): boolean => file.size <= MAX_TEXT_BYTES;

export function viewOf(file: ShareFile): ShareView {
  if ((file.kind === "text" || file.kind === "markdown") && !readable(file)) return "file";
  return file.kind === "text" && file.table ? "table" : file.kind;
}

const viewWords: Record<ShareView, string> = { image: "Image", svg: "Drawing", markdown: "Document", table: "Table", text: "Text", html: "Web page", pdf: "PDF", file: "File" };

export const urlWith = (url: string, query: string): string => `${url}${url.includes("?") ? "&" : "?"}${query}`;

export const viewWord = (file: ShareFile): string => viewWords[viewOf(file)];

export function sizeText(bytes: number): string {
  if (bytes < 1000) return `${bytes} B`;
  if (bytes < 1_000_000) return `${Math.round(bytes / 100) / 10} KB`.replace(".0 ", " ");
  return `${Math.round(bytes / 100_000) / 10} MB`.replace(".0 ", " ");
}

export function pairsOf(share: Share): SharePair[] {
  const numbers = [...new Set(share.files.flatMap((file) => (file.pair === undefined ? [] : [file.pair])))].sort((a, b) => a - b);
  return numbers.flatMap((n) => {
    const [before, after, ...more] = share.files.filter((file) => file.pair === n).sort((a, b) => (a.side === b.side ? 0 : a.side === "before" ? -1 : 1));
    return before?.side === "before" && after?.side === "after" && more.length === 0 ? [{ n, label: before.label || after.label || "", before, after }] : [];
  });
}

export function plainFilesOf(share: Share): ShareFile[] {
  const paired = new Set(pairsOf(share).flatMap((pair) => [pair.before, pair.after]));
  return share.files.filter((file) => !paired.has(file));
}

const counted = (count: number, word: string): string => `${count} ${word}${count === 1 ? "" : "s"}`;

export function pillMeta(share: Share): string {
  const pairs = pairsOf(share).length;
  const [only] = share.files;
  if (pairs === 0 && share.files.length === 1 && only !== undefined) return `${viewWord(only)}, ${sizeText(only.size)}`;
  const plain = share.files.length - pairs * 2;
  const counts = [plain > 0 ? counted(plain, "file") : "", pairs > 0 ? counted(pairs, "before and after pair") : ""].filter((part) => part !== "").join(" and ");
  return `${counts}, ${sizeText(share.files.reduce((sum, file) => sum + file.size, 0))}`;
}

export const pillLabel = (share: Share, who: string): string => `${who} shared ${share.title}. ${pillMeta(share)}. Open`;

export const thumbnailOf = (share: Share): ShareFile | null => share.files.find((file) => file.kind === "image") ?? null;

export const removedText = (share: Share): string => `${share.title} was removed. The files are gone.`;

export const removeWarning = "This deletes the shared files from the app. It cannot be undone.";

export type Excerpt = { lines: string[]; total: number; cut: boolean };

export function linesOf(source: string, all: boolean): Excerpt {
  const clipped = source.length > MAX_CHARS ? source.slice(0, MAX_CHARS) : source;
  const lines = clipped.split(/\r\n|\r|\n/);
  if (lines.length > 1 && lines[lines.length - 1] === "") lines.pop();
  return { lines: lines.slice(0, all ? MAX_LINES : SHOWN_LINES), total: lines.length, cut: clipped.length < source.length || lines.length > MAX_LINES };
}

export function cellsOfLine(line: string, separator: "," | "\t"): string[] {
  const cells: string[] = [];
  let cell = "";
  let quoted = false;
  for (let i = 0; i < line.length; i += 1) {
    const char = line[i];
    if (quoted) {
      if (char === '"' && line[i + 1] === '"') {
        cell += '"';
        i += 1;
      } else if (char === '"') quoted = false;
      else cell += char;
    } else if (char === '"' && cell === "") quoted = true;
    else if (char === separator) {
      cells.push(cell);
      cell = "";
    } else cell += char;
  }
  cells.push(cell);
  return cells;
}

export const separatorOf = (name: string): "," | "\t" => (name.toLowerCase().endsWith(".tsv") ? "\t" : ",");

export function tableRows(lines: readonly string[], separator: "," | "\t"): { head: string[]; body: string[][] } {
  const rows = lines.map((line) => cellsOfLine(line, separator));
  const width = rows.reduce((most, row) => Math.max(most, row.length), 0);
  const padded = rows.map((row) => Array.from({ length: width }, (_, at) => row[at] ?? ""));
  return { head: padded[0] ?? [], body: padded.slice(1) };
}

export const moreLabel = (total: number): string => `Show all ${total} lines`;

export function sharedOfTask(shares: readonly Share[], taskId: string): Share[] {
  return shares.filter((share) => share.taskId === taskId && share.removedAt === null).sort((a, b) => (a.createdAt === b.createdAt ? (a.id < b.id ? 1 : -1) : a.createdAt < b.createdAt ? 1 : -1));
}

export const CARD_PAIRS = 4;

export type TaskPair = { taskId: string; shareId: string; pair: SharePair };

export function newestPairs(shares: readonly Share[], taskIds: readonly string[]): TaskPair[] {
  return taskIds.flatMap((taskId) => {
    const found = sharedOfTask(shares, taskId).flatMap((share) => pairsOf(share).map((pair) => ({ taskId, shareId: share.id, pair })));
    return found.slice(0, 1);
  });
}

export function pairsForCard(shares: readonly Share[], taskIds: readonly string[]): { shown: TaskPair[]; more: number } {
  const found = newestPairs(shares, taskIds);
  return { shown: found.slice(0, CARD_PAIRS), more: Math.max(0, found.length - CARD_PAIRS) };
}

export function imageRefUrl(runId: string, address: string): string | null {
  const path = address.trim();
  if (runId === "" || path === "" || path.length > 1024 || /^[a-z][a-z0-9+.-]*:/i.test(path) || path.startsWith("//") || path.startsWith("\\\\") || /\p{Cc}/u.test(path)) return null;
  return `/shared/ref?run=${encodeURIComponent(runId)}&path=${encodeURIComponent(path)}`;
}
