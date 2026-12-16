export type DropKind = "file" | "folder" | "unknown";

export type DropItem = { name: string; path: string | null; kind: DropKind; size: number | null };

export const MAX_DROPPED = 20;

const CONTROL = /[\u0000-\u001f\u007f-\u009f\u2028\u2029]/g;

export const clean = (text: string): string => text.replace(CONTROL, " ").trim();

export function baseName(path: string): string {
  const parts = path.split(/[\\/]/).filter((part) => part !== "");
  return clean(parts[parts.length - 1] ?? path);
}

export const itemOfPath = (path: string): DropItem => ({ name: baseName(path), path: clean(path), kind: "unknown", size: null });

export const itemOfFile = (file: { name: string; size: number }, folder: boolean): DropItem => ({ name: clean(file.name), path: null, kind: folder ? "folder" : "file", size: folder ? null : file.size });

const keyOf = (item: DropItem): string => item.path ?? `${item.name}\u0000${item.size ?? ""}`;

export function addItems(current: readonly DropItem[], incoming: readonly DropItem[]): { items: DropItem[]; left: number } {
  const items = [...current];
  const seen = new Set(items.map(keyOf));
  let left = 0;
  for (const item of incoming) {
    if (item.name === "" || seen.has(keyOf(item))) continue;
    if (items.length >= MAX_DROPPED) {
      left += 1;
      continue;
    }
    seen.add(keyOf(item));
    items.push(item);
  }
  return { items, left };
}

export function sizeText(bytes: number): string {
  if (bytes < 1000) return `${bytes} B`;
  const units = ["KB", "MB", "GB", "TB"];
  let value = bytes / 1000;
  let unit = 0;
  while (value >= 1000 && unit < units.length - 1) {
    value /= 1000;
    unit += 1;
  }
  return `${value >= 100 ? Math.round(value) : Math.round(value * 10) / 10} ${units[unit]}`;
}

export function chipText(item: DropItem): string {
  if (item.kind === "folder") return `${item.name}, folder`;
  if (item.size !== null) return `${item.name}, ${sizeText(item.size)}`;
  return item.name;
}

export const chipTitle = (item: DropItem): string => item.path ?? `${item.name}: the browser does not give the folder it came from`;

export const leftText = (left: number): string => (left === 0 ? "" : left === 1 ? "1 more was not added. A message takes 20 items." : `${left} more were not added. A message takes 20 items.`);

export const countLine = (items: readonly DropItem[]): string => (items.length === 1 ? "1 item will go with your message." : `${items.length} items will go with your message.`);

export const unknownPaths = (items: readonly DropItem[]): number => items.filter((item) => item.path === null).length;

const lineOf = (item: DropItem): string => {
  if (item.path === null) return `- ${item.name}${item.kind === "folder" ? " (folder)" : ""} (name only, the path is not known)`;
  return `- ${item.path}`;
};

export function messageOf(items: readonly DropItem[], text: string): string {
  const body = text.trim();
  if (items.length === 0) return body;
  const head = "Files from the owner. These are paths on this computer: read what you need, nothing was uploaded.";
  const section = [head, ...items.map(lineOf)].join("\n");
  return body === "" ? section : `${section}\n\n${body}`;
}

export function hasFiles(types: readonly string[] | null | undefined): boolean {
  return types !== null && types !== undefined && Array.from(types).includes("Files");
}
