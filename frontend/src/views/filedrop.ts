import { hasFiles, itemOfFile, itemOfPath, type DropItem } from "../dropmodel.ts";

export type Mark = { setAttribute: (name: string, value: string) => void; removeAttribute: (name: string) => void };
export type Hit = { id: string; mark: Mark | null };
export type Resolver = (x: number, y: number) => Hit | null;

export type DropWindow = { _wails?: Record<string, unknown> };

export type FileDropEnv = {
  win: DropWindow;
  doc: { addEventListener: (type: string, listener: (event: Event) => void) => void; removeEventListener: (type: string, listener: (event: Event) => void) => void };
  at: Resolver;
  known: (personaId: string) => boolean;
  nameOf: (personaId: string) => string;
  given: (personaId: string, items: DropItem[]) => void;
  hint: (text: string | null, x: number, y: number) => void;
};

const OVER = "data-drop-over";
const STALE_MS = 1500;
const AFTER_DROP_MS = 400;

export const dropText = (name: string): string => `Drop to give to ${name}`;

function itemsOf(transfer: DataTransfer): DropItem[] {
  const entries = Array.from(transfer.items ?? []);
  if (entries.length > 0) {
    return entries.flatMap((entry) => {
      const file = entry.kind === "file" ? entry.getAsFile() : null;
      return file === null ? [] : [withBytes(file, entry.webkitGetAsEntry?.()?.isDirectory === true)];
    });
  }
  return Array.from(transfer.files ?? []).map((file) => withBytes(file, false));
}

const withBytes = (file: File, folder: boolean): DropItem => ({ ...itemOfFile(file, folder), ...(folder ? {} : { file }) });

export function createFileDrop(env: FileDropEnv) {
  let over: Hit | null = null;
  let stale = 0;
  let quietUntil = 0;

  function resolve(x: number, y: number): Hit | null {
    const hit = env.at(x, y);
    return hit !== null && env.known(hit.id) ? hit : null;
  }

  function clear() {
    clearTimeout(stale);
    over?.mark?.removeAttribute(OVER);
    over = null;
    env.hint(null, 0, 0);
  }

  function look(x: number, y: number): Hit | null {
    const hit = resolve(x, y);
    if (hit?.id !== over?.id || hit?.mark !== over?.mark) {
      over?.mark?.removeAttribute(OVER);
      over = hit;
      hit?.mark?.setAttribute(OVER, "");
    }
    env.hint(hit === null ? null : dropText(env.nameOf(hit.id)), x, y);
    clearTimeout(stale);
    if (hit !== null) stale = setTimeout(clear, STALE_MS) as unknown as number;
    return hit;
  }

  const onOver = (dragged: Event) => {
    const event = dragged as DragEvent;
    if (!hasFiles(event.dataTransfer?.types)) return;
    event.preventDefault();
    const hit = look(event.clientX, event.clientY);
    if (event.dataTransfer) event.dataTransfer.dropEffect = hit === null ? "none" : "copy";
  };
  const onLeave = (left: Event) => {
    if ((left as DragEvent).relatedTarget === null) clear();
  };
  const onDrop = (dropped: Event) => {
    const event = dropped as DragEvent;
    if (!hasFiles(event.dataTransfer?.types)) return;
    event.preventDefault();
    quietUntil = Date.now() + AFTER_DROP_MS;
    const hit = resolve(event.clientX, event.clientY);
    const items = hit === null || event.dataTransfer === null ? [] : itemsOf(event.dataTransfer);
    clear();
    if (hit !== null && items.length > 0) env.given(hit.id, items);
  };
  const onPaste = (pasted: Event) => {
    const event = pasted as ClipboardEvent;
    const files = Array.from(event.clipboardData?.files ?? []);
    const target = event.target as Element | null;
    const id = target?.closest?.("[data-drop-persona]")?.getAttribute("data-drop-persona") ?? "";
    if (files.length === 0 || id === "" || !env.known(id)) return;
    event.preventDefault();
    env.given(id, files.map((file) => withBytes(file, false)));
  };
  env.doc.addEventListener("paste", onPaste);
  env.doc.addEventListener("dragenter", onOver);
  env.doc.addEventListener("dragover", onOver);
  env.doc.addEventListener("dragleave", onLeave);
  env.doc.addEventListener("drop", onDrop);

  const wails = (env.win._wails ??= {});
  const shim: Record<string, unknown> = {
    handleDragEnter: () => {},
    handleDragOver: (x: number, y: number) => {
      if (Date.now() >= quietUntil) look(x, y);
    },
    handleDragLeave: () => {
      quietUntil = Date.now() + AFTER_DROP_MS;
      clear();
    },
    handlePlatformFileDrop: (paths: string[], x: number, y: number) => {
      quietUntil = Date.now() + AFTER_DROP_MS;
      const hit = resolve(x, y);
      clear();
      if (hit !== null && paths.length > 0) env.given(hit.id, paths.map(itemOfPath));
    },
  };
  for (const [name, value] of Object.entries(shim)) Object.defineProperty(wails, name, { configurable: true, get: () => value, set: () => {} });

  return {
    stop() {
      env.doc.removeEventListener("paste", onPaste);
      env.doc.removeEventListener("dragenter", onOver);
      env.doc.removeEventListener("dragover", onOver);
      env.doc.removeEventListener("dragleave", onLeave);
      env.doc.removeEventListener("drop", onDrop);
      for (const name of Object.keys(shim)) delete wails[name];
      clear();
    },
  };
}

const surfaces = new WeakMap<object, Resolver>();

export function addDropSurface(surface: object, resolver: Resolver) {
  surfaces.set(surface, resolver);
}

type Node = Element & { parentElement: Element | null };

export function resolvedAt(doc: { elementFromPoint: (x: number, y: number) => Element | null }, x: number, y: number): Hit | null {
  const over = doc.elementFromPoint(x, y);
  const mark = over?.closest("[data-drop-persona]") ?? null;
  const id = mark?.getAttribute("data-drop-persona") ?? "";
  if (mark !== null && id !== "") return { id, mark };
  for (let node = over as Node | null; node !== null; node = node.parentElement as Node | null) {
    const hit = surfaces.get(node)?.(x, y) ?? null;
    if (hit !== null) return hit;
  }
  return null;
}
